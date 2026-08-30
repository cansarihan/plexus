package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cansarihan/plexus/internal/hub"
	"github.com/cansarihan/plexus/internal/ws"
)

type BuildInfo struct {
	Version, Commit, GoVersion, Platform string
}

type Server struct {
	hub     *hub.Hub
	info    BuildInfo
	started time.Time
	clients int64
	feed    *feed
	rate    *rate
}

func New(h *hub.Hub, info BuildInfo) *Server {
	s := &Server{hub: h, info: info, started: time.Now(), feed: newFeed(2048), rate: &rate{}}
	h.OnPresence(func(p hub.Presence) {
		payload, _ := json.Marshal(map[string]any{"kind": "presence", "channel": p.Channel, "event": p.Event, "id": p.ID, "at": time.Now().UnixMilli()})
		s.feed.publish(payload)
	})
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /ws", s.handleWS)
	mux.HandleFunc("GET /api/v1/status", s.handleStatus)
	mux.HandleFunc("GET /api/v1/channels", s.handleChannels)
	mux.HandleFunc("POST /api/v1/publish", s.handlePublish)
	mux.HandleFunc("GET /api/v1/stream", s.handleStream)
	mux.Handle("GET /", uiHandler())
	return mux
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := ws.Upgrade(w, r)
	if err != nil {
		return
	}
	id := newID()
	atomic.AddInt64(&s.clients, 1)
	c := newClient(id, conn, s.hub)
	c.serve()
	atomic.AddInt64(&s.clients, -1)
}

type Status struct {
	Version   string  `json:"version"`
	Commit    string  `json:"commit"`
	GoVersion string  `json:"go_version"`
	Platform  string  `json:"platform"`
	Uptime    string  `json:"uptime"`
	Clients   int64   `json:"clients"`
	Channels  int     `json:"channels"`
	Published uint64  `json:"published"`
	Delivered uint64  `json:"delivered"`
	Rate      float64 `json:"rate"`
}

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	stats := s.hub.Stats()
	writeJSON(w, http.StatusOK, Status{
		Version:   s.info.Version,
		Commit:    s.info.Commit,
		GoVersion: s.info.GoVersion,
		Platform:  s.info.Platform,
		Uptime:    time.Since(s.started).Round(time.Second).String(),
		Clients:   atomic.LoadInt64(&s.clients),
		Channels:  stats.Channels,
		Published: stats.Published,
		Delivered: stats.Delivered,
		Rate:      s.rate.perSecond(),
	})
}

func (s *Server) handleChannels(w http.ResponseWriter, _ *http.Request) {
	channels := s.hub.Channels()
	type view struct {
		Name    string   `json:"name"`
		Members int      `json:"members"`
		IDs     []string `json:"ids"`
	}
	out := make([]view, 0, len(channels))
	for _, ch := range channels {
		out = append(out, view{Name: ch.Name, Members: ch.Members, IDs: s.hub.Presence(ch.Name)})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePublish(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Channel string          `json:"channel"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Channel == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "channel and data required"})
		return
	}
	out, _ := json.Marshal(map[string]any{"type": "message", "channel": body.Channel, "data": body.Data, "from": "server"})
	delivered := s.hub.Publish(body.Channel, out)
	s.rate.mark()
	event, _ := json.Marshal(map[string]any{"kind": "message", "channel": body.Channel, "delivered": delivered, "at": time.Now().UnixMilli()})
	s.feed.publish(event)
	writeJSON(w, http.StatusOK, map[string]int{"delivered": delivered})
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "no streaming"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	events, unsubscribe, history := s.feed.subscribe()
	defer unsubscribe()
	for _, e := range history {
		writeEvent(w, e)
	}
	flusher.Flush()
	if r.URL.Query().Get("stream") == "off" {
		return
	}
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case e, ok := <-events:
			if !ok {
				return
			}
			writeEvent(w, e)
			flusher.Flush()
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": keep alive\n\n")
			flusher.Flush()
		}
	}
}

func writeEvent(w http.ResponseWriter, data []byte) { _, _ = fmt.Fprintf(w, "data: %s\n\n", data) }
func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
func newID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

type rate struct {
	mu     sync.Mutex
	events []time.Time
}

func (r *rate) mark() {
	r.mu.Lock()
	r.events = append(r.events, time.Now())
	r.mu.Unlock()
}
func (r *rate) perSecond() float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	cutoff := time.Now().Add(-time.Second)
	kept := r.events[:0]
	for _, t := range r.events {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	r.events = kept
	return float64(len(kept))
}

type feed struct {
	limit   int
	mu      sync.Mutex
	history [][]byte
	subs    map[int]chan []byte
	seq     int
}

func newFeed(limit int) *feed { return &feed{limit: limit, subs: map[int]chan []byte{}} }
func (f *feed) publish(data []byte) {
	f.mu.Lock()
	if len(f.history) >= f.limit {
		f.history = f.history[1:]
	}
	f.history = append(f.history, data)
	targets := make([]chan []byte, 0, len(f.subs))
	for _, ch := range f.subs {
		targets = append(targets, ch)
	}
	f.mu.Unlock()
	for _, ch := range targets {
		select {
		case ch <- data:
		default:
		}
	}
}
func (f *feed) subscribe() (<-chan []byte, func(), [][]byte) {
	ch := make(chan []byte, 256)
	f.mu.Lock()
	recent := f.history
	if len(recent) > 50 {
		recent = recent[len(recent)-50:]
	}
	history := append([][]byte(nil), recent...)
	f.seq++
	id := f.seq
	f.subs[id] = ch
	f.mu.Unlock()
	return ch, func() { f.mu.Lock(); delete(f.subs, id); close(ch); f.mu.Unlock() }, history
}

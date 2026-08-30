package server

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cansarihan/plexus/internal/hub"
	"github.com/cansarihan/plexus/internal/ws"
)

func startServer(t *testing.T) (*Server, string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := New(hub.New(), BuildInfo{Version: "test"})
	server := &http.Server{Handler: s.Handler()}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close(); _ = listener.Close() })
	return s, listener.Addr().String()
}

func dial(t *testing.T, addr string) *ws.Conn {
	t.Helper()
	c, err := ws.Dial("ws://" + addr + "/ws")
	if err != nil {
		t.Fatal(err)
	}
	// consume welcome
	if _, err := c.Read(); err != nil {
		t.Fatal(err)
	}
	return c
}

func send(t *testing.T, c *ws.Conn, action, channel, data string) {
	t.Helper()
	payload := map[string]any{"action": action, "channel": channel}
	if data != "" {
		payload["data"] = data
	}
	raw, _ := json.Marshal(payload)
	if err := c.WriteText(raw); err != nil {
		t.Fatal(err)
	}
}

func TestFanOutOverWebSocket(t *testing.T) {
	_, addr := startServer(t)
	a := dial(t, addr)
	defer func() { _ = a.Close() }()
	b := dial(t, addr)
	defer func() { _ = b.Close() }()

	send(t, a, "subscribe", "room", "")
	send(t, b, "subscribe", "room", "")
	time.Sleep(80 * time.Millisecond)

	send(t, a, "publish", "room", "hello")

	for _, c := range []*ws.Conn{a, b} {
		got := readMessage(t, c)
		if got["type"] != "message" || got["channel"] != "room" {
			t.Fatalf("unexpected: %+v", got)
		}
		if data, _ := got["data"].(string); data != "hello" {
			t.Fatalf("data = %v", got["data"])
		}
	}
}

func TestHTTPPublish(t *testing.T) {
	_, addr := startServer(t)
	a := dial(t, addr)
	defer func() { _ = a.Close() }()
	send(t, a, "subscribe", "news", "")
	time.Sleep(80 * time.Millisecond)

	resp, err := http.Post("http://"+addr+"/api/v1/publish", "application/json",
		strings.NewReader(`{"channel":"news","data":"headline"}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	got := readMessage(t, a)
	if got["channel"] != "news" || got["from"] != "server" {
		t.Fatalf("http publish not delivered: %+v", got)
	}
}

func TestStatusAndChannels(t *testing.T) {
	s, addr := startServer(t)
	a := dial(t, addr)
	defer func() { _ = a.Close() }()
	send(t, a, "subscribe", "room", "")
	time.Sleep(80 * time.Millisecond)

	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/channels", nil))
	if !strings.Contains(rec.Body.String(), "room") {
		t.Fatalf("channels missing room: %s", rec.Body.String())
	}
}

func readMessage(t *testing.T, c *ws.Conn) map[string]any {
	t.Helper()
	_ = c
	done := make(chan map[string]any, 1)
	go func() {
		raw, err := c.Read()
		if err != nil {
			return
		}
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		done <- m
	}()
	select {
	case m := <-done:
		return m
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for message")
		return nil
	}
}

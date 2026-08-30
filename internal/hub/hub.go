package hub

import (
	"sort"
	"sync"
	"sync/atomic"
)

type Client interface {
	ID() string
	Send(data []byte)
}

type Presence struct {
	Channel string
	Event   string
	ID      string
}

type Hub struct {
	mu        sync.Mutex
	channels  map[string]map[string]Client
	observer  func(Presence)
	published uint64
	delivered uint64
}

func New() *Hub {
	return &Hub{channels: map[string]map[string]Client{}}
}

func (h *Hub) OnPresence(observer func(Presence)) {
	h.mu.Lock()
	h.observer = observer
	h.mu.Unlock()
}

func (h *Hub) Join(channel string, c Client) bool {
	h.mu.Lock()
	members := h.channels[channel]
	if members == nil {
		members = map[string]Client{}
		h.channels[channel] = members
	}
	_, existed := members[c.ID()]
	members[c.ID()] = c
	observer := h.observer
	h.mu.Unlock()

	if !existed && observer != nil {
		observer(Presence{Channel: channel, Event: "join", ID: c.ID()})
	}
	return !existed
}

func (h *Hub) Leave(channel, clientID string) {
	h.mu.Lock()
	members := h.channels[channel]
	_, existed := members[clientID]
	if existed {
		delete(members, clientID)
		if len(members) == 0 {
			delete(h.channels, channel)
		}
	}
	observer := h.observer
	h.mu.Unlock()

	if existed && observer != nil {
		observer(Presence{Channel: channel, Event: "leave", ID: clientID})
	}
}

func (h *Hub) Remove(clientID string) {
	h.mu.Lock()
	var left []string
	for channel, members := range h.channels {
		if _, ok := members[clientID]; ok {
			delete(members, clientID)
			left = append(left, channel)
			if len(members) == 0 {
				delete(h.channels, channel)
			}
		}
	}
	observer := h.observer
	h.mu.Unlock()

	if observer != nil {
		for _, channel := range left {
			observer(Presence{Channel: channel, Event: "leave", ID: clientID})
		}
	}
}

func (h *Hub) Publish(channel string, data []byte) int {
	h.mu.Lock()
	members := h.channels[channel]
	targets := make([]Client, 0, len(members))
	for _, c := range members {
		targets = append(targets, c)
	}
	atomic.AddUint64(&h.published, 1)
	atomic.AddUint64(&h.delivered, uint64(len(targets)))
	h.mu.Unlock()

	for _, c := range targets {
		c.Send(data)
	}
	return len(targets)
}

func (h *Hub) Presence(channel string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	members := h.channels[channel]
	ids := make([]string, 0, len(members))
	for id := range members {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

type ChannelView struct {
	Name    string `json:"name"`
	Members int    `json:"members"`
}

func (h *Hub) Channels() []ChannelView {
	h.mu.Lock()
	defer h.mu.Unlock()
	views := make([]ChannelView, 0, len(h.channels))
	for name, members := range h.channels {
		views = append(views, ChannelView{Name: name, Members: len(members)})
	}
	sort.Slice(views, func(i, j int) bool {
		if views[i].Members != views[j].Members {
			return views[i].Members > views[j].Members
		}
		return views[i].Name < views[j].Name
	})
	return views
}

type Stats struct {
	Channels  int
	Published uint64
	Delivered uint64
}

func (h *Hub) Stats() Stats {
	h.mu.Lock()
	channels := len(h.channels)
	h.mu.Unlock()
	return Stats{
		Channels:  channels,
		Published: atomic.LoadUint64(&h.published),
		Delivered: atomic.LoadUint64(&h.delivered),
	}
}

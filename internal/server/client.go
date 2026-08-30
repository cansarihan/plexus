package server

import (
	"encoding/json"
	"sync"

	"github.com/cansarihan/plexus/internal/hub"
	"github.com/cansarihan/plexus/internal/ws"
)

type inbound struct {
	Action  string          `json:"action"`
	Channel string          `json:"channel"`
	Data    json.RawMessage `json:"data"`
}

type client struct {
	id    string
	conn  *ws.Conn
	hub   *hub.Hub
	out   chan []byte
	once  sync.Once
	close chan struct{}
}

func newClient(id string, conn *ws.Conn, h *hub.Hub) *client {
	return &client{id: id, conn: conn, hub: h, out: make(chan []byte, 256), close: make(chan struct{})}
}

func (c *client) ID() string { return c.id }

func (c *client) Send(data []byte) {
	select {
	case c.out <- data:
	case <-c.close:
	default:
	}
}

func (c *client) serve() {
	go c.writeLoop()
	defer c.shutdown()

	welcome, _ := json.Marshal(map[string]string{"type": "welcome", "id": c.id})
	c.Send(welcome)

	for {
		raw, err := c.conn.Read()
		if err != nil {
			return
		}
		var msg inbound
		if json.Unmarshal(raw, &msg) != nil {
			continue
		}
		switch msg.Action {
		case "subscribe":
			c.hub.Join(msg.Channel, c)
		case "unsubscribe":
			c.hub.Leave(msg.Channel, c.id)
		case "publish":
			out, _ := json.Marshal(map[string]any{"type": "message", "channel": msg.Channel, "data": msg.Data, "from": c.id})
			c.hub.Publish(msg.Channel, out)
		}
	}
}

func (c *client) writeLoop() {
	for {
		select {
		case <-c.close:
			return
		case data := <-c.out:
			if err := c.conn.WriteText(data); err != nil {
				c.shutdown()
				return
			}
		}
	}
}

func (c *client) shutdown() {
	c.once.Do(func() {
		close(c.close)
		c.hub.Remove(c.id)
		_ = c.conn.Close()
	})
}

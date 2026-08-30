package hub

import (
	"sync"
	"testing"
)

type fake struct {
	id  string
	mu  sync.Mutex
	got [][]byte
}

func (f *fake) ID() string { return f.id }
func (f *fake) Send(data []byte) {
	f.mu.Lock()
	f.got = append(f.got, data)
	f.mu.Unlock()
}
func (f *fake) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.got)
}

func TestFanOut(t *testing.T) {
	h := New()
	a, b, c := &fake{id: "a"}, &fake{id: "b"}, &fake{id: "c"}
	h.Join("room", a)
	h.Join("room", b)
	h.Join("other", c)

	if n := h.Publish("room", []byte("hi")); n != 2 {
		t.Fatalf("room has two members, delivered %d", n)
	}
	if a.count() != 1 || b.count() != 1 || c.count() != 0 {
		t.Fatalf("fan-out wrong: a=%d b=%d c=%d", a.count(), b.count(), c.count())
	}
}

func TestPresence(t *testing.T) {
	h := New()
	var events []Presence
	var mu sync.Mutex
	h.OnPresence(func(p Presence) { mu.Lock(); events = append(events, p); mu.Unlock() })

	a, b := &fake{id: "a"}, &fake{id: "b"}
	h.Join("room", a)
	h.Join("room", b)
	if got := h.Presence("room"); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("presence = %v", got)
	}
	h.Leave("room", "a")
	if got := h.Presence("room"); len(got) != 1 || got[0] != "b" {
		t.Fatalf("presence after leave = %v", got)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(events) != 3 || events[0].Event != "join" || events[2].Event != "leave" {
		t.Fatalf("presence events = %+v", events)
	}
}

func TestJoinIdempotent(t *testing.T) {
	h := New()
	a := &fake{id: "a"}
	if !h.Join("room", a) {
		t.Fatal("first join is new")
	}
	if h.Join("room", a) {
		t.Fatal("second join of same client is not new")
	}
	if len(h.Presence("room")) != 1 {
		t.Fatal("duplicate join should not duplicate membership")
	}
}

func TestRemoveLeavesAllChannels(t *testing.T) {
	h := New()
	a := &fake{id: "a"}
	h.Join("r1", a)
	h.Join("r2", a)
	h.Remove("a")
	if len(h.Channels()) != 0 {
		t.Fatalf("remove should empty all channels: %+v", h.Channels())
	}
	if h.Publish("r1", []byte("x")) != 0 {
		t.Fatal("removed client receives nothing")
	}
}

package ws

import (
	"bufio"
	"bytes"
	"net"
	"testing"
	"time"
)

func TestAcceptRFCVector(t *testing.T) {
	if got := Accept("dGhlIHNhbXBsZSBub25jZQ=="); got != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" {
		t.Fatalf("accept = %q", got)
	}
}

type nopConn struct{ net.Conn }

func (nopConn) Write(p []byte) (int, error) { return len(p), nil }
func (nopConn) Close() error                { return nil }
func (nopConn) SetDeadline(time.Time) error { return nil }

func maskedTextFrame(payload string) []byte {
	mask := [4]byte{0x37, 0xfa, 0x21, 0x3d}
	frame := []byte{0x81, byte(0x80 | len(payload))}
	frame = append(frame, mask[:]...)
	for i := 0; i < len(payload); i++ {
		frame = append(frame, payload[i]^mask[i%4])
	}
	return frame
}

func TestReadMaskedText(t *testing.T) {
	c := &Conn{conn: nopConn{}, reader: bufio.NewReader(bytes.NewReader(maskedTextFrame("hello")))}
	msg, err := c.Read()
	if err != nil {
		t.Fatal(err)
	}
	if string(msg) != "hello" {
		t.Fatalf("read = %q", msg)
	}
}

func TestReadFragmented(t *testing.T) {
	frame1 := []byte{0x01, 0x80 | 3}
	m := [4]byte{1, 2, 3, 4}
	frame1 = append(frame1, m[:]...)
	for i, b := range []byte("abc") {
		frame1 = append(frame1, b^m[i%4])
	}
	frame2 := []byte{0x80, 0x80 | 2}
	frame2 = append(frame2, m[:]...)
	for i, b := range []byte("de") {
		frame2 = append(frame2, b^m[i%4])
	}
	c := &Conn{conn: nopConn{}, reader: bufio.NewReader(bytes.NewReader(append(frame1, frame2...)))}
	msg, err := c.Read()
	if err != nil {
		t.Fatal(err)
	}
	if string(msg) != "abcde" {
		t.Fatalf("fragmented read = %q", msg)
	}
}

func TestWriteTextFrame(t *testing.T) {
	var buf bytes.Buffer
	c := &Conn{conn: writeConn{&buf}}
	if err := c.WriteText([]byte("hi")); err != nil {
		t.Fatal(err)
	}
	out := buf.Bytes()
	if out[0] != 0x81 || out[1] != 2 || string(out[2:]) != "hi" {
		t.Fatalf("frame = %v", out)
	}
}

type writeConn struct{ w *bytes.Buffer }

func (c writeConn) Write(p []byte) (int, error)    { return c.w.Write(p) }
func (writeConn) Read([]byte) (int, error)         { return 0, nil }
func (writeConn) Close() error                     { return nil }
func (writeConn) LocalAddr() net.Addr              { return nil }
func (writeConn) RemoteAddr() net.Addr             { return nil }
func (writeConn) SetDeadline(time.Time) error      { return nil }
func (writeConn) SetReadDeadline(time.Time) error  { return nil }
func (writeConn) SetWriteDeadline(time.Time) error { return nil }

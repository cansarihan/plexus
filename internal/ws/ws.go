package ws

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
)

const magic = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

func Accept(key string) string {
	sum := sha1.Sum([]byte(key + magic))
	return base64.StdEncoding.EncodeToString(sum[:])
}

type Conn struct {
	conn   net.Conn
	reader *bufio.Reader
}

func Upgrade(w http.ResponseWriter, r *http.Request) (*Conn, error) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return nil, fmt.Errorf("not a websocket upgrade")
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		return nil, fmt.Errorf("missing Sec-WebSocket-Key")
	}

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		return nil, fmt.Errorf("connection does not support hijacking")
	}
	netConn, buffer, err := hijacker.Hijack()
	if err != nil {
		return nil, err
	}

	response := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + Accept(key) + "\r\n\r\n"
	if _, err := buffer.WriteString(response); err != nil {
		_ = netConn.Close()
		return nil, err
	}
	if err := buffer.Flush(); err != nil {
		_ = netConn.Close()
		return nil, err
	}
	return &Conn{conn: netConn, reader: buffer.Reader}, nil
}

const (
	opContinuation = 0x0
	opText         = 0x1
	opBinary       = 0x2
	opClose        = 0x8
	opPing         = 0x9
	opPong         = 0xA
)

const maxFrame = 1 << 20

type frame struct {
	fin    bool
	opcode byte
	data   []byte
}

func (c *Conn) readFrame() (frame, error) {
	header := make([]byte, 2)
	if _, err := io.ReadFull(c.reader, header); err != nil {
		return frame{}, err
	}
	fin := header[0]&0x80 != 0
	opcode := header[0] & 0x0f
	masked := header[1]&0x80 != 0
	length := int(header[1] & 0x7f)

	switch length {
	case 126:
		ext := make([]byte, 2)
		if _, err := io.ReadFull(c.reader, ext); err != nil {
			return frame{}, err
		}
		length = int(binary.BigEndian.Uint16(ext))
	case 127:
		ext := make([]byte, 8)
		if _, err := io.ReadFull(c.reader, ext); err != nil {
			return frame{}, err
		}
		length = int(binary.BigEndian.Uint64(ext))
	}
	if length > maxFrame {
		return frame{}, fmt.Errorf("frame too large")
	}

	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(c.reader, mask[:]); err != nil {
			return frame{}, err
		}
	}
	data := make([]byte, length)
	if _, err := io.ReadFull(c.reader, data); err != nil {
		return frame{}, err
	}
	if masked {
		for i := range data {
			data[i] ^= mask[i%4]
		}
	}
	return frame{fin: fin, opcode: opcode, data: data}, nil
}

func (c *Conn) Read() ([]byte, error) {
	var message []byte
	for {
		f, err := c.readFrame()
		if err != nil {
			return nil, err
		}
		switch f.opcode {
		case opClose:
			_ = c.writeFrame(opClose, nil)
			return nil, io.EOF
		case opPing:
			if err := c.writeFrame(opPong, f.data); err != nil {
				return nil, err
			}
		case opPong:
		case opText, opBinary, opContinuation:
			message = append(message, f.data...)
			if f.fin {
				return message, nil
			}
		}
	}
}

func (c *Conn) WriteText(data []byte) error { return c.writeFrame(opText, data) }

func (c *Conn) writeFrame(opcode byte, data []byte) error {
	header := []byte{0x80 | opcode}
	length := len(data)
	switch {
	case length < 126:
		header = append(header, byte(length))
	case length < 1<<16:
		header = append(header, 126, byte(length>>8), byte(length))
	default:
		header = append(header, 127)
		ext := make([]byte, 8)
		binary.BigEndian.PutUint64(ext, uint64(length))
		header = append(header, ext...)
	}
	if _, err := c.conn.Write(header); err != nil {
		return err
	}
	_, err := c.conn.Write(data)
	return err
}

func (c *Conn) Close() error {
	_ = c.writeFrame(opClose, nil)
	return c.conn.Close()
}

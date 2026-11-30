package browser

// A minimal Chrome DevTools Protocol client over one socket.

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
)

type message struct {
	ID        int             `json:"id,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type conn struct {
	s *socket

	mu      sync.Mutex
	next    int
	waiting map[int]chan message
	// events queue without bound so a reply can never be stuck behind
	// unread events.
	events []message
	closed bool
	// ready has one token when events or the close need attention.
	ready chan struct{}
}

func newConn(s *socket) *conn {
	c := &conn{s: s, waiting: map[int]chan message{}, ready: make(chan struct{}, 1)}
	go c.readLoop()
	return c
}

func (c *conn) signal() {
	select {
	case c.ready <- struct{}{}:
	default:
	}
}

func (c *conn) readLoop() {
	for {
		data, err := c.s.read()
		if err != nil {
			c.mu.Lock()
			c.closed = true
			for id, ch := range c.waiting {
				close(ch)
				delete(c.waiting, id)
			}
			c.mu.Unlock()
			c.signal()
			return
		}
		var m message
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		c.mu.Lock()
		if m.ID != 0 {
			if ch := c.waiting[m.ID]; ch != nil {
				ch <- m
				delete(c.waiting, m.ID)
			}
		} else {
			c.events = append(c.events, m)
		}
		c.mu.Unlock()
		c.signal()
	}
}

// drain takes the queued events and reports whether the socket closed.
func (c *conn) drain() ([]message, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ev := c.events
	c.events = nil
	return ev, c.closed
}

// call runs one command (on a target session when sessionID is set) and
// decodes its result into out when out is not nil.
func (c *conn) call(ctx context.Context, sessionID, method string, params, out any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	reply := make(chan message, 1)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return errSocketClosed
	}
	c.next++
	id := c.next
	c.waiting[id] = reply
	c.mu.Unlock()

	data, err := json.Marshal(message{ID: id, SessionID: sessionID, Method: method, Params: raw})
	if err != nil {
		return err
	}
	if err := c.s.write(opText, data); err != nil {
		return errSocketClosed
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case m, ok := <-reply:
		if !ok {
			return errSocketClosed
		}
		if m.Error != nil {
			return fmt.Errorf("browser: %s: %s", method, m.Error.Message)
		}
		if out != nil {
			return json.Unmarshal(m.Result, out)
		}
		return nil
	}
}

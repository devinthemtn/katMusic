package cast

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
)

const (
	senderID   = "sender-0"
	receiverID = "receiver-0"

	pingEvery = 5 * time.Second
	// readTimeout drops a connection that has gone quiet: the device answers
	// our pings, so it's never silent this long while it's there.
	readTimeout = 3 * pingEvery
)

// header is the part of every JSON payload that routing needs.
type header struct {
	Type      string `json:"type"`
	RequestID int    `json:"requestId"`
}

// conn is a connection to one Cast device: the TLS socket, heartbeats, and
// replies matched to requests by requestId.
type conn struct {
	nc      net.Conn
	handler func(message, header) // every message after routing, in the read goroutine

	wmu sync.Mutex // serializes writes

	mu      sync.Mutex
	nextID  int
	waiters map[int]chan message
	err     error // set when the connection ends

	done chan struct{}
}

// dial opens a connection to the device at addr ("host:port"). handler sees
// every incoming message (replies included) on the read goroutine; it must not
// block. onClose is called once when the connection ends, unless close was
// called first.
func dial(ctx context.Context, addr string, handler func(message, header), onClose func(error)) (*conn, error) {
	d := tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second},
		// Cast devices present a certificate signed by Google's device CA,
		// not one for their LAN address; every Cast sender skips verifying
		// it. The connection only carries playback commands.
		Config: &tls.Config{InsecureSkipVerify: true},
	}
	nc, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	c := &conn{
		nc:      nc,
		handler: handler,
		waiters: map[int]chan message{},
		done:    make(chan struct{}),
	}
	go c.readLoop(onClose)
	go c.heartbeat()
	if err := c.connect(receiverID); err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

// connect opens a virtual connection to dest (the receiver, or an app's
// transport).
func (c *conn) connect(dest string) error {
	return c.send(dest, nsConnection, map[string]any{"type": "CONNECT"})
}

// send writes a message without waiting for a reply.
func (c *conn) send(dest, ns string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if err := c.closedErr(); err != nil {
		return err
	}
	c.nc.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return writeFrame(c.nc, message{Source: senderID, Dest: dest, Namespace: ns, Payload: string(b)})
}

// newRequestID returns a fresh requestId.
func (c *conn) newRequestID() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextID++
	return c.nextID
}

// request sends payload with requestId id and waits for the reply that
// carries it.
func (c *conn) request(ctx context.Context, id int, dest, ns string, payload map[string]any) (message, error) {
	ch := make(chan message, 1)
	c.mu.Lock()
	if c.err != nil {
		c.mu.Unlock()
		return message{}, c.err
	}
	c.waiters[id] = ch
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.waiters, id)
		c.mu.Unlock()
	}()

	payload["requestId"] = id
	if err := c.send(dest, ns, payload); err != nil {
		return message{}, err
	}
	select {
	case m := <-ch:
		return m, nil
	case <-c.done:
		return message{}, c.closedErr()
	case <-ctx.Done():
		return message{}, ctx.Err()
	}
}

func (c *conn) readLoop(onClose func(error)) {
	var err error
	defer func() {
		c.mu.Lock()
		explicit := c.err != nil // close() was called
		if c.err == nil {
			c.err = fmt.Errorf("cast: connection lost: %w", err)
		}
		c.mu.Unlock()
		c.nc.Close()
		close(c.done)
		if !explicit && onClose != nil {
			onClose(err)
		}
	}()
	for {
		c.nc.SetReadDeadline(time.Now().Add(readTimeout))
		var m message
		m, err = readFrame(c.nc)
		if err != nil {
			return
		}
		var h header
		if json.Unmarshal([]byte(m.Payload), &h) != nil {
			continue
		}
		switch {
		case m.Namespace == nsHeartbeat && h.Type == "PING":
			go c.send(m.Source, nsHeartbeat, map[string]any{"type": "PONG"})
			continue
		case m.Namespace == nsHeartbeat:
			continue
		}
		if h.RequestID != 0 {
			c.mu.Lock()
			ch := c.waiters[h.RequestID]
			c.mu.Unlock()
			if ch != nil {
				select {
				case ch <- m:
				default:
				}
			}
		}
		if c.handler != nil {
			c.handler(m, h)
		}
	}
}

func (c *conn) heartbeat() {
	t := time.NewTicker(pingEvery)
	defer t.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-t.C:
			c.send(receiverID, nsHeartbeat, map[string]any{"type": "PING"})
		}
	}
}

func (c *conn) closedErr() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// close ends the connection; onClose isn't called.
func (c *conn) close() {
	c.mu.Lock()
	if c.err == nil {
		c.err = errors.New("cast: connection closed")
	}
	c.mu.Unlock()
	c.wmu.Lock()
	// a polite goodbye; the device would notice the socket close anyway
	c.nc.SetWriteDeadline(time.Now().Add(time.Second))
	b, _ := json.Marshal(map[string]any{"type": "CLOSE"})
	writeFrame(c.nc, message{Source: senderID, Dest: receiverID, Namespace: nsConnection, Payload: string(b)})
	c.wmu.Unlock()
	c.nc.Close()
	<-c.done
}

// headorder_conn.go 在 HTTP/1.1 连接层重排请求头块（best-effort，失败安全透传）。
package upstream

import (
	"bytes"
	"net"
	"strconv"
	"strings"
	"sync"
)

type connPhase int

const (
	phaseAwaitRequest connPhase = iota
	phaseInBody
)

type headOrderConn struct {
	net.Conn

	mu      sync.Mutex
	phase   connPhase
	pending []byte

	resp   respTracker
	respMu sync.Mutex
}

const maxPendingHead = 64 * 1024

func newHeadOrderConn(c net.Conn) net.Conn {
	return &headOrderConn{Conn: c}
}

func (c *headOrderConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.phase == phaseInBody {
		return c.Conn.Write(p)
	}

	c.pending = append(c.pending, p...)
	i := bytes.Index(c.pending, []byte("\r\n\r\n"))
	if i < 0 {
		if len(c.pending) > maxPendingHead {
			out := c.pending
			c.pending = nil
			c.phase = phaseInBody
			if _, err := c.Conn.Write(out); err != nil {
				return 0, err
			}
		}
		return len(p), nil
	}

	head := c.pending[:i+4]
	rest := c.pending[i+4:]
	c.pending = nil
	c.phase = phaseInBody

	if _, err := c.Conn.Write(reorderHeadBlock(head)); err != nil {
		return 0, err
	}
	if len(rest) > 0 {
		if _, err := c.Conn.Write(rest); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

func (c *headOrderConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		c.respMu.Lock()
		done := c.resp.feed(p[:n])
		if done {
			c.resp = respTracker{}
		}
		c.respMu.Unlock()
		if done {
			c.mu.Lock()
			if c.phase == phaseInBody {
				c.phase = phaseAwaitRequest
				c.pending = nil
			}
			c.mu.Unlock()
		}
	}
	return n, err
}

type respTracker struct {
	inHead   bool
	headBuf  []byte
	remain   int64
	chunked  bool
	chunkRem int64
	chunkSt  int
	unknown  bool
	started  bool
}

func (t *respTracker) feed(b []byte) bool {
	if t.unknown {
		return false
	}
	if !t.started {
		t.started = true
		t.inHead = true
	}
	if t.inHead {
		t.headBuf = append(t.headBuf, b...)
		i := bytes.Index(t.headBuf, []byte("\r\n\r\n"))
		if i < 0 {
			if len(t.headBuf) > maxPendingHead {
				t.unknown = true
			}
			return false
		}
		headBytes := t.headBuf[:i]
		over := t.headBuf[i+4:]
		t.headBuf = nil
		t.inHead = false

		lines := bytes.Split(headBytes, []byte("\r\n"))
		var clen int64 = -1
		for _, ln := range lines[1:] {
			l := string(ln)
			low := strings.ToLower(l)
			switch {
			case strings.HasPrefix(low, "content-length:"):
				n, err := strconv.ParseInt(strings.TrimSpace(l[len("content-length:"):]), 10, 64)
				if err != nil || n < 0 {
					t.unknown = true
					return false
				}
				clen = n
			case strings.HasPrefix(low, "transfer-encoding:") && strings.Contains(low, "chunked"):
				t.chunked = true
			}
		}
		switch {
		case t.chunked:
			t.chunkSt = 0
		case clen >= 0:
			t.remain = clen
		default:
			t.unknown = true
			return false
		}
		if len(over) == 0 {
			return !t.chunked && t.remain == 0
		}
		return t.feedBody(over)
	}
	return t.feedBody(b)
}

func (t *respTracker) feedBody(b []byte) bool {
	if t.chunked {
		return t.feedChunked(b)
	}
	if int64(len(b)) >= t.remain {
		t.remain = 0
		return true
	}
	t.remain -= int64(len(b))
	return false
}

func (t *respTracker) feedChunked(b []byte) bool {
	i := 0
	for i < len(b) {
		switch t.chunkSt {
		case 0:
			j := bytes.Index(b[i:], []byte("\r\n"))
			if j < 0 {
				return false
			}
			line := string(b[i : i+j])
			if k := strings.IndexByte(line, ';'); k >= 0 {
				line = line[:k]
			}
			n, err := strconv.ParseInt(strings.TrimSpace(line), 16, 64)
			if err != nil || n < 0 {
				t.unknown = true
				return false
			}
			i += j + 2
			if n == 0 {
				t.chunkSt = 3
				continue
			}
			t.chunkRem = n
			t.chunkSt = 1
		case 1:
			if int64(len(b)-i) < t.chunkRem {
				t.chunkRem -= int64(len(b) - i)
				return false
			}
			i += int(t.chunkRem)
			t.chunkRem = 0
			t.chunkSt = 2
		case 2:
			if len(b)-i < 2 {
				return false
			}
			i += 2
			t.chunkSt = 0
		case 3:
			j := bytes.Index(b[i:], []byte("\r\n"))
			if j < 0 {
				return false
			}
			if j == 0 {
				return true
			}
			i += j + 2
		}
	}
	return false
}

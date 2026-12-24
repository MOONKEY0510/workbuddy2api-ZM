// connpool.go 按「账号凭据」隔离出站连接池。
//
// Go 的 *http.Transport 默认按 (scheme, host, port, proxy) 复用空闲连接，
// 同一主机下账号 A 用完的 TCP/TLS 连接会被账号 B 复用。这里按账号凭据
// 派生独立 Transport（base.Clone()），实现连接层隔离并限制单号空闲预算。
package upstream

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"sync"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/auth"
)

// credKey 返回账号的连接池键：sha256(realm \x00 uid) 的前 16 个 hex 字符。
// 未传 *auth.Auth 时尝试从请求头 X-User-Id + Host 兜底派生，均为空则回落基座单池。
func credKey(a *auth.Auth, req *http.Request) string {
	if a != nil && a.UID != "" {
		sum := sha256.Sum256([]byte(a.Realm() + "\x00" + a.UID))
		return hex.EncodeToString(sum[:8])
	}
	if req != nil {
		if uid := req.Header.Get("X-User-Id"); uid != "" {
			host := ""
			if req.URL != nil {
				host = req.URL.Host
			}
			sum := sha256.Sum256([]byte(host + "\x00" + uid))
			return hex.EncodeToString(sum[:8])
		}
	}
	return ""
}

type credPoolEntry struct {
	tr   *http.Transport
	used time.Time
}

type credPools struct {
	mu      sync.Mutex
	base    *http.Transport
	entries map[string]*credPoolEntry
	enabled bool
	max     int
	idle    time.Duration
}

const (
	derivedMaxIdleConns   = 4
	derivedMaxIdlePerHost = 2
	defaultConnPoolMax    = 512
	defaultConnPoolIdle   = 5 * time.Minute
)

func newCredPools(base *http.Transport) *credPools {
	return &credPools{
		base:    base,
		entries: map[string]*credPoolEntry{},
		enabled: true,
		max:     defaultConnPoolMax,
		idle:    defaultConnPoolIdle,
	}
}

func (p *credPools) SetEnabled(on bool) {
	p.mu.Lock()
	if p.enabled == on {
		p.mu.Unlock()
		return
	}
	p.enabled = on
	old := p.entries
	p.entries = map[string]*credPoolEntry{}
	p.mu.Unlock()
	for _, e := range old {
		e.tr.CloseIdleConnections()
	}
}

func (p *credPools) SetLimits(max int, idle time.Duration) {
	p.mu.Lock()
	p.max, p.idle = max, idle
	p.mu.Unlock()
	p.evict()
}

func (p *credPools) transport(key string) *http.Transport {
	if key == "" {
		return p.baseTransport()
	}
	now := time.Now()
	p.mu.Lock()
	if !p.enabled || p.base == nil {
		base := p.base
		p.mu.Unlock()
		return base
	}
	if e := p.entries[key]; e != nil {
		e.used = now
		tr := e.tr
		p.mu.Unlock()
		return tr
	}
	tr := p.base.Clone()
	tr.MaxIdleConns = derivedMaxIdleConns
	tr.MaxIdleConnsPerHost = derivedMaxIdlePerHost
	p.entries[key] = &credPoolEntry{tr: tr, used: now}
	p.mu.Unlock()
	p.evict()
	return tr
}

func (p *credPools) evict() {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	var victims []*http.Transport
	if p.idle > 0 {
		for k, e := range p.entries {
			if now.Sub(e.used) > p.idle {
				victims = append(victims, e.tr)
				delete(p.entries, k)
			}
		}
	}
	if p.max > 0 && len(p.entries) > p.max {
		for len(p.entries) > p.max {
			var oldestKey string
			var oldest time.Time
			for k, e := range p.entries {
				if oldestKey == "" || e.used.Before(oldest) {
					oldestKey, oldest = k, e.used
				}
			}
			if e := p.entries[oldestKey]; e != nil {
				victims = append(victims, e.tr)
				delete(p.entries, oldestKey)
			}
		}
	}
	for _, tr := range victims {
		tr.CloseIdleConnections()
	}
}

func (p *credPools) closeKey(key string) {
	if key == "" {
		return
	}
	p.mu.Lock()
	e := p.entries[key]
	if e != nil {
		delete(p.entries, key)
	}
	p.mu.Unlock()
	if e != nil {
		e.tr.CloseIdleConnections()
	}
}

func (p *credPools) baseTransport() *http.Transport {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.base
}

func (p *credPools) size() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.entries)
}

func (c *Client) clientFor(base *http.Client, a *auth.Auth, req *http.Request) *http.Client {
	if c == nil || c.connPools == nil || base == nil {
		return base
	}
	baseTr := c.connPools.baseTransport()
	tr := c.connPools.transport(credKey(a, req))
	if tr == nil || tr == baseTr {
		return base
	}
	cp := *base
	cp.Transport = tr
	return &cp
}

// CloseIdleFor 回收指定账号的空闲连接池，不影响其他账号。
func (c *Client) CloseIdleFor(a *auth.Auth) {
	if c == nil || c.connPools == nil {
		return
	}
	c.connPools.closeKey(credKey(a, nil))
}

// ConnPoolSize 返回当前派生连接池数量（供测试与观测）。
func (c *Client) ConnPoolSize() int {
	if c == nil || c.connPools == nil {
		return 0
	}
	return c.connPools.size()
}

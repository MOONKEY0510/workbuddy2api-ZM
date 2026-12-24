package upstream

import (
	"bytes"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/linguo2625469/workbuddy2api-panel/internal/auth"
)

func TestCredPoolsIsolatesPerAccountAndEvicts(t *testing.T) {
	base := newTransport()
	p := newCredPools(base)
	p.SetLimits(2, 0)

	a1 := &auth.Auth{UID: "u1"}
	a2 := &auth.Auth{UID: "u2"}
	a3 := &auth.Auth{UID: "u3"}

	tr1 := p.transport(credKey(a1, nil))
	tr2 := p.transport(credKey(a2, nil))
	if tr1 == base || tr2 == base || tr1 == tr2 {
		t.Fatalf("expected distinct derived transports per account")
	}
	if tr1.MaxIdleConns != derivedMaxIdleConns || tr1.MaxIdleConnsPerHost != derivedMaxIdlePerHost {
		t.Fatalf("derived limits mismatch: %d/%d", tr1.MaxIdleConns, tr1.MaxIdleConnsPerHost)
	}
	if p.size() != 2 {
		t.Fatalf("size=%d want 2", p.size())
	}
	_ = p.transport(credKey(a3, nil))
	if p.size() != 2 {
		t.Fatalf("size after eviction=%d want 2", p.size())
	}
	if got := p.transport(credKey(nil, nil)); got != base {
		t.Fatalf("nil auth must fall back to base transport")
	}
}

func TestNormalizeHeaderSpellingPreservesCanonicalSpecials(t *testing.T) {
	req, _ := http.NewRequest(http.MethodPost, "https://www.workbuddy.cn/v2/chat/completions", nil)
	req.Header.Set("User-Agent", "WorkBuddy/5.13.1")
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("X-Request-Id", "abc")
	req.Header.Set("X-Stainless-Lang", "js")
	req.Header.Set("Traceparent", "00-1-2-01")

	cloned := normalizeHeaderSpelling(req)
	if _, ok := cloned.Header["User-Agent"]; !ok {
		t.Fatal("User-Agent must remain canonical")
	}
	if _, ok := cloned.Header["Accept-Encoding"]; !ok {
		t.Fatal("Accept-Encoding must remain canonical")
	}
	if _, ok := cloned.Header["X-Request-ID"]; !ok {
		t.Fatal("X-Request-ID should use official uppercase ID spelling")
	}
	if _, ok := cloned.Header["x-stainless-lang"]; !ok {
		t.Fatal("x-stainless-lang should be lowercase")
	}
	if _, ok := cloned.Header["traceparent"]; !ok {
		t.Fatal("traceparent should be lowercase")
	}
	// 原 req 不被原地修改
	if got := req.Header.Get("X-Request-ID"); got != "abc" {
		t.Fatalf("original req mutated: got %q", got)
	}
}

func TestHeadOrderConnReordersAcrossKeepAlive(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	wrapped := newHeadOrderConn(clientConn)

	rawReq := "POST /v2/report HTTP/1.1\r\n" +
		"Host: www.codebuddy.cn\r\n" +
		"User-Agent: WorkBuddy/5.13.1\r\n" +
		"Accept: application/json\r\n" +
		"X-Custom-Extra: 1\r\n" +
		"Content-Type: application/json\r\n\r\n{}"

	for round := 0; round < 2; round++ {
		gotCh := make(chan string, 1)
		go func() {
			buf := make([]byte, 1024)
			n, _ := serverConn.Read(buf)
			// 可能分两次 Write（head + body），读完直到 {}
			out := string(buf[:n])
			if !strings.HasSuffix(out, "{}") {
				n2, _ := serverConn.Read(buf)
				out += string(buf[:n2])
			}
			gotCh <- out
			_, _ = serverConn.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok"))
		}()

		if _, err := wrapped.Write([]byte(rawReq)); err != nil {
			t.Fatalf("round %d write: %v", round, err)
		}
		got := <-gotCh
		idxAccept := strings.Index(got, "Accept:")
		idxCT := strings.Index(got, "Content-Type:")
		idxUA := strings.Index(got, "User-Agent:")
		idxHost := strings.Index(got, "Host:")
		idxExtra := strings.Index(got, "X-Custom-Extra:")
		if !(idxAccept < idxCT && idxCT < idxUA && idxUA < idxHost && idxHost < idxExtra) {
			t.Fatalf("round %d unexpected header order:\n%s", round, got)
		}

		// 读完整响应以复位状态机，验证下一轮 keep-alive 仍能重排
		rbuf := make([]byte, 128)
		var respBuf bytes.Buffer
		for !strings.HasSuffix(respBuf.String(), "ok") {
			n, err := wrapped.Read(rbuf)
			if err != nil {
				t.Fatalf("round %d read: %v", round, err)
			}
			respBuf.Write(rbuf[:n])
		}
	}
}

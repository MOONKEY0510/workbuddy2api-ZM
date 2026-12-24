package server

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestContinueReaderLengthContinuationAndUsageMerge(t *testing.T) {
	origBody := []byte(`{"model":"glm-5.2","stream":true,"messages":[{"role":"user","content":"write long story"}]}`)
	seg1 := strings.Join([]string{
		`data: {"id":"c1","model":"glm-5.2","choices":[{"index":0,"delta":{"content":"Part 1. "},"finish_reason":null}]}`,
		`data: {"id":"c1","model":"glm-5.2","choices":[{"index":0,"delta":{},"finish_reason":"length"}],"usage":{"prompt_tokens":10,"completion_tokens":50,"total_tokens":60}}`,
		`data: [DONE]`,
		``,
	}, "\n\n")
	seg2 := strings.Join([]string{
		`data: {"id":"c2","model":"glm-5.2","choices":[{"index":0,"delta":{"reasoning_content":"hidden thought","content":"Part 2."},"finish_reason":null}]}`,
		`data: {"id":"c2","model":"glm-5.2","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":65,"completion_tokens":30,"total_tokens":95}}`,
		`data: [DONE]`,
		``,
	}, "\n\n")

	var openCalls int
	var gotNextBody []byte
	cr := newContinueReader(context.Background(), io.NopCloser(strings.NewReader(seg1)), func(ctx context.Context, nextBody []byte) (io.ReadCloser, error) {
		openCalls++
		gotNextBody = nextBody
		return io.NopCloser(strings.NewReader(seg2)), nil
	}, origBody)
	defer cr.Close()

	raw, err := io.ReadAll(cr)
	if err != nil {
		t.Fatalf("read error: %v", err)
	}
	out := string(raw)

	if openCalls != 1 {
		t.Fatalf("openCalls=%d want 1", openCalls)
	}
	if !strings.Contains(out, "Part 1. ") || !strings.Contains(out, "Part 2.") {
		t.Fatalf("missing stitched content:\n%s", out)
	}
	if strings.Contains(out, `"finish_reason":"length"`) {
		t.Fatalf("intermediate length finish_reason must be stripped:\n%s", out)
	}
	if strings.Contains(out, "hidden thought") {
		t.Fatalf("continuation reasoning_content after text started must be stripped:\n%s", out)
	}
	if strings.Count(out, "data: [DONE]") != 1 {
		t.Fatalf("want exactly one [DONE], got:\n%s", out)
	}
	if !strings.Contains(out, `"completion_tokens":80`) || !strings.Contains(out, `"total_tokens":145`) {
		t.Fatalf("merged usage missing (want completion=80, total=145):\n%s", out)
	}

	var nextReq struct {
		Messages []map[string]any `json:"messages"`
	}
	if err := json.Unmarshal(gotNextBody, &nextReq); err != nil {
		t.Fatalf("nextBody invalid json: %v", err)
	}
	if len(nextReq.Messages) != 3 || nextReq.Messages[1]["role"] != "assistant" || nextReq.Messages[1]["content"] != "Part 1. " {
		t.Fatalf("unexpected continuation messages: %+v", nextReq.Messages)
	}
}

func TestContinueReaderRespectsSmallMaxTokensAndToolCalls(t *testing.T) {
	seg := `data: {"id":"c1","choices":[{"index":0,"delta":{"content":"short"},"finish_reason":"length"}]}` + "\n\ndata: [DONE]\n\n"
	called := 0
	cr := newContinueReader(context.Background(), io.NopCloser(strings.NewReader(seg)), func(context.Context, []byte) (io.ReadCloser, error) {
		called++
		return nil, io.EOF
	}, []byte(`{"model":"glm-5.2","max_tokens":100,"messages":[{"role":"user","content":"hi"}]}`))
	defer cr.Close()
	_, _ = io.ReadAll(cr)
	if called != 0 {
		t.Fatalf("must not continue when client sets small max_tokens, called=%d", called)
	}

	toolSeg := `data: {"id":"c1","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"name":"read","arguments":"{\"a\":"}}]},"finish_reason":"length"}]}` + "\n\ndata: [DONE]\n\n"
	cr2 := newContinueReader(context.Background(), io.NopCloser(strings.NewReader(toolSeg)), func(context.Context, []byte) (io.ReadCloser, error) {
		called++
		return nil, io.EOF
	}, []byte(`{"model":"glm-5.2","messages":[{"role":"user","content":"hi"}]}`))
	defer cr2.Close()
	_, _ = io.ReadAll(cr2)
	if called != 0 {
		t.Fatalf("must not continue partial tool_calls, called=%d", called)
	}
}

func TestContinueReaderBlindRetryOnStreamCut(t *testing.T) {
	origBody := []byte(`{"model":"glm-5.2","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	cutSeg := `data: {"id":"c1","choices":[{"index":0,"delta":{"content":"Halfway "},"finish_reason":null}]}` + "\n\n"
	okSeg := `data: {"id":"c2","choices":[{"index":0,"delta":{"content":"done."},"finish_reason":"stop"}]}` + "\n\ndata: [DONE]\n\n"

	calls := 0
	cr := newContinueReader(context.Background(), io.NopCloser(strings.NewReader(cutSeg)), func(context.Context, []byte) (io.ReadCloser, error) {
		calls++
		return io.NopCloser(strings.NewReader(okSeg)), nil
	}, origBody)
	defer cr.Close()

	raw, err := io.ReadAll(cr)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if calls != 1 {
		t.Fatalf("calls=%d want 1", calls)
	}
	out := string(raw)
	if !strings.Contains(out, "Halfway ") || !strings.Contains(out, "done.") || strings.Count(out, "data: [DONE]") != 1 {
		t.Fatalf("unexpected blind-retry output:\n%s", out)
	}
}

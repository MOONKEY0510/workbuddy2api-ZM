package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"strings"
)

const (
	// maxContinueSegments 单次请求最多 3 段（1 段原始 + 最多 2 次自动续写）。
	maxContinueSegments = 3
	// clientLimitLongAnswer 客户端显式指定 >=32000 输出上限时视为长回答，允许 length 续写；
	// 显式指定更小 max_tokens 时尊重客户端上限，不越权续写。
	clientLimitLongAnswer = 32000

	continueNudge = "【内部续写指令·非用户输入】请紧接上文精确中断处继续输出，不要重复已输出的内容，也不要添加开场白或总结。"
)

// continueOpenFn 打开下一段上游 SSE 流的函数。
type continueOpenFn func(ctx context.Context, nextBody []byte) (io.ReadCloser, error)

// continueReader 包装在上游 SSE 流之上，在以下两种场景自动无缝续接：
//  1. length 截断：finish_reason=="length"、无 tool_calls、未触及客户端小 max_tokens 上限，
//     最多续写 2 次（总计 3 段），丢弃中间段 finish_reason/[DONE] 并合并 usage。
//  2. 异常断流：流在未收到 [DONE] / finish_reason / error 帧时提前 EOF 或读出错，
//     且已产出内容、无 tool_calls、客户端未断开，自动盲重试续接 1 次。
//
// 正常 stop/tool_calls 流零缓冲直通；异常或未触发条件时原样交回。
type continueReader struct {
	ctx  context.Context
	open continueOpenFn
	body []byte

	limit    int
	limitSet bool

	cur io.ReadCloser
	br  *bufio.Reader

	buf bytes.Buffer // 待交付给下游的字节

	seg          int
	blindRetried bool
	finished     bool

	text     strings.Builder
	reason   strings.Builder
	toolSeen bool
	errSeen  bool

	segFinish  string
	segHolding bool
	tail       []string // 暂存可能被续写替代的尾帧（仅 length 截断段启用）

	sawDone        bool
	lastPromptToks int64
	sumCompToks    int64
	hasMergedUsage bool
	lastChunkID    string
	lastModel      string
}

func newContinueReader(ctx context.Context, first io.ReadCloser, open continueOpenFn, origBody []byte) *continueReader {
	if ctx == nil {
		ctx = context.Background()
	}
	limit, limitSet := parseClientOutputLimit(origBody)
	return &continueReader{
		ctx:      ctx,
		open:     open,
		body:     origBody,
		limit:    limit,
		limitSet: limitSet,
		cur:      first,
		br:       bufio.NewReaderSize(first, 64*1024),
	}
}

func parseClientOutputLimit(body []byte) (int, bool) {
	if len(body) == 0 {
		return 0, false
	}
	var req struct {
		MaxTokens           *int `json:"max_tokens"`
		MaxCompletionTokens *int `json:"max_completion_tokens"`
	}
	if json.Unmarshal(body, &req) != nil {
		return 0, false
	}
	if req.MaxCompletionTokens != nil && *req.MaxCompletionTokens > 0 {
		return *req.MaxCompletionTokens, true
	}
	if req.MaxTokens != nil && *req.MaxTokens > 0 {
		return *req.MaxTokens, true
	}
	return 0, false
}

func (r *continueReader) Read(p []byte) (int, error) {
	for r.buf.Len() == 0 {
		if r.finished {
			return 0, io.EOF
		}
		if err := r.step(); err != nil {
			if r.buf.Len() > 0 {
				break
			}
			return 0, err
		}
	}
	return r.buf.Read(p)
}

func (r *continueReader) Close() error {
	r.finished = true
	if r.cur != nil {
		err := r.cur.Close()
		r.cur = nil
		return err
	}
	return nil
}

func (r *continueReader) step() error {
	if r.br == nil {
		r.finished = true
		return io.EOF
	}
	line, err := r.br.ReadString('\n')
	if line != "" {
		trimmed := strings.TrimRight(line, "\r\n")
		switch {
		case trimmed == "":
			// 空行分隔符由写入帧时统一补齐
		case strings.HasPrefix(trimmed, "data: [DONE]"):
			r.sawDone = true
			return r.onSegmentEnd(true, nil)
		case strings.HasPrefix(trimmed, "data: "):
			payload := strings.TrimPrefix(trimmed, "data: ")
			r.handleDataFrame(payload)
		default:
			// 注释/其他控制行原样透传并补空行
			r.buf.WriteString(trimmed)
			r.buf.WriteString("\n\n")
		}
	}
	if err != nil {
		if err == io.EOF {
			return r.onSegmentEnd(false, nil)
		}
		return r.onSegmentEnd(false, err)
	}
	return nil
}

func (r *continueReader) handleDataFrame(payload string) {
	var obj map[string]any
	if json.Unmarshal([]byte(payload), &obj) != nil {
		r.emitData(payload)
		return
	}
	if v, ok := obj["error"]; ok && v != nil {
		r.errSeen = true
		r.emitData(payload)
		return
	}
	if id, ok := obj["id"].(string); ok && id != "" {
		r.lastChunkID = id
	}
	if m, ok := obj["model"].(string); ok && m != "" {
		r.lastModel = m
	}

	// 记录用量用于跨段汇总
	if u, ok := obj["usage"].(map[string]any); ok && len(u) > 0 {
		if pt := asInt64(u["prompt_tokens"]); pt > 0 {
			r.lastPromptToks = pt
		}
		if ct := asInt64(u["completion_tokens"]); ct > 0 {
			r.sumCompToks += ct
			r.hasMergedUsage = true
		}
	}

	// 若本段已进入 length 暂存态，后续帧（如尾部的 usage 帧）一并暂存
	if r.segHolding {
		r.tail = append(r.tail, payload)
		return
	}

	strippedReasoning := false
	finishReason := ""
	if choices, ok := obj["choices"].([]any); ok && len(choices) > 0 {
		if c0, ok := choices[0].(map[string]any); ok {
			if fr, ok := c0["finish_reason"].(string); ok && fr != "" {
				finishReason = fr
			}
			if delta, ok := c0["delta"].(map[string]any); ok {
				if tc, ok := delta["tool_calls"]; ok && tc != nil {
					r.toolSeen = true
				}
				if fc, ok := delta["function_call"]; ok && fc != nil {
					r.toolSeen = true
				}
				if s, ok := delta["content"].(string); ok && s != "" {
					r.text.WriteString(s)
				}
				// 续写段若正文已开始，剥离 reasoning_content 防止下游重开思考块报错
				for _, rk := range []string{"reasoning_content", "reasoning"} {
					if s, ok := delta[rk].(string); ok && s != "" {
						if r.seg > 0 && r.text.Len() > 0 {
							delete(delta, rk)
							strippedReasoning = true
						} else {
							r.reason.WriteString(s)
						}
					}
				}
			}
		}
	}

	if strippedReasoning {
		if raw, err := json.Marshal(obj); err == nil {
			payload = string(raw)
		}
	}

	if finishReason != "" {
		r.segFinish = finishReason
		// 仅当 finish_reason=="length" 且可能续写时暂存尾帧；正常 stop/tool_calls 零缓冲直通
		if finishReason == "length" && r.canContinueLength() {
			r.segHolding = true
			r.tail = append(r.tail, payload)
			return
		}
	}
	r.emitData(payload)
}

func (r *continueReader) emitData(payload string) {
	r.buf.WriteString("data: ")
	r.buf.WriteString(payload)
	r.buf.WriteString("\n\n")
}

func (r *continueReader) canContinueLength() bool {
	if r.open == nil || r.errSeen || r.toolSeen || r.ctx.Err() != nil {
		return false
	}
	if r.seg+1 >= maxContinueSegments {
		return false
	}
	if r.text.Len() == 0 && r.reason.Len() == 0 {
		return false
	}
	if r.limitSet && r.limit < clientLimitLongAnswer {
		return false
	}
	return true
}

func (r *continueReader) canBlindRetry(sawDone bool) bool {
	if r.open == nil || r.errSeen || r.toolSeen || r.blindRetried || r.ctx.Err() != nil {
		return false
	}
	if sawDone || r.segFinish != "" {
		return false
	}
	if r.seg+1 >= maxContinueSegments {
		return false
	}
	return r.text.Len() > 0 || r.reason.Len() > 0
}

func (r *continueReader) onSegmentEnd(sawDone bool, readErr error) error {
	needLength := r.segFinish == "length" && r.canContinueLength()
	needBlind := !needLength && r.canBlindRetry(sawDone)

	if needLength || needBlind {
		nextBody, ok := buildContinuationBody(r.body, r.text.String(), r.reason.String())
		if ok {
			nextRC, err := r.open(r.ctx, nextBody)
			if err == nil && nextRC != nil {
				if r.cur != nil {
					_ = r.cur.Close()
				}
				r.cur = nextRC
				r.br = bufio.NewReaderSize(nextRC, 64*1024)
				r.seg++
				if needBlind {
					r.blindRetried = true
				}
				r.segFinish = ""
				r.segHolding = false
				r.tail = nil
				r.sawDone = false
				reason := "length"
				if needBlind {
					reason = "stream_cut"
				}
				log.Printf("INFO: [server] stream continuation seg=%d reason=%s text_bytes=%d", r.seg, reason, r.text.Len())
				return nil
			}
			if err != nil {
				log.Printf("WARN: [server] stream continuation failed seg=%d: %v", r.seg+1, err)
			}
		}
	}

	// 不再续写：回放暂存尾帧、必要时补跨段汇总 usage 与 [DONE]
	r.finished = true
	for _, frame := range r.tail {
		r.emitData(frame)
	}
	r.tail = nil
	r.segHolding = false

	if r.seg > 0 && r.hasMergedUsage {
		r.emitMergedUsage()
	}
	if sawDone {
		r.buf.WriteString("data: [DONE]\n\n")
		return nil
	}
	if readErr != nil {
		return readErr
	}
	return io.EOF
}

func (r *continueReader) emitMergedUsage() {
	id := r.lastChunkID
	if id == "" {
		id = "chatcmpl-wb2api"
	}
	u := map[string]any{
		"prompt_tokens":     r.lastPromptToks,
		"completion_tokens": r.sumCompToks,
		"total_tokens":      r.lastPromptToks + r.sumCompToks,
	}
	frame := map[string]any{
		"id":      id,
		"object":  "chat.completion.chunk",
		"model":   r.lastModel,
		"choices": []any{},
		"usage":   u,
	}
	if raw, err := json.Marshal(frame); err == nil {
		r.emitData(string(raw))
	}
}

func buildContinuationBody(origBody []byte, text, reason string) ([]byte, bool) {
	if len(origBody) == 0 {
		return nil, false
	}
	var obj map[string]any
	if json.Unmarshal(origBody, &obj) != nil {
		return nil, false
	}
	msgs, ok := obj["messages"].([]any)
	if !ok {
		return nil, false
	}
	assistantMsg := map[string]any{
		"role":    "assistant",
		"content": text,
	}
	if reason != "" {
		assistantMsg["reasoning_content"] = reason
	}
	nextMsgs := make([]any, 0, len(msgs)+2)
	nextMsgs = append(nextMsgs, msgs...)
	nextMsgs = append(nextMsgs, assistantMsg, map[string]any{
		"role":    "user",
		"content": continueNudge,
	})
	obj["messages"] = nextMsgs
	raw, err := json.Marshal(obj)
	if err != nil {
		return nil, false
	}
	return raw, true
}

func asInt64(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return i
		}
	}
	return 0
}

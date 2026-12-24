// headcase.go 出站请求头大小写拼写对齐官方客户端（Node/axios）。
//
// 逐名映射而非无差别小写化：Go net/http 的 Request.write 按 canonical key 特判
// User-Agent / Host / Content-Length / Transfer-Encoding / Trailer / Accept-Encoding，
// 表中这几项保留 canonical 首字母大写，其余按官方真机拼写写出。
package upstream

import (
	"net/http"
	"strings"
)

var officialHeaderSpelling = map[string]string{
	"accept":            "Accept",
	"accept-encoding":   "Accept-Encoding",
	"accept-language":   "Accept-Language",
	"authorization":     "Authorization",
	"content-encoding":  "Content-Encoding",
	"content-length":    "Content-Length",
	"content-type":      "Content-Type",
	"cookie":            "Cookie",
	"origin":            "Origin",
	"referer":           "Referer",
	"user-agent":        "User-Agent",
	"x-agent-intent":    "X-Agent-Intent",
	"x-agent-purpose":   "X-Agent-Purpose",
	"x-agent-runtime":   "X-Agent-Runtime",
	"x-agent-type":      "X-Agent-Type",
	"x-b3-sampled":      "X-B3-Sampled",
	"x-domain":          "X-Domain",
	"x-private-data":    "X-Private-Data",
	"x-product":         "X-Product",
	"x-requested-with":  "X-Requested-With",
	"x-user-id":         "X-User-Id",
	"x-client-platform": "X-Client-Platform",
	"x-client-product":  "X-Client-Product",
	"x-client-version":  "X-Client-Version",

	"x-stainless-arch":            "x-stainless-arch",
	"x-stainless-lang":            "x-stainless-lang",
	"x-stainless-os":              "x-stainless-os",
	"x-stainless-package-version": "x-stainless-package-version",
	"x-stainless-retry-count":     "x-stainless-retry-count",
	"x-stainless-runtime":         "x-stainless-runtime",
	"x-stainless-runtime-version": "x-stainless-runtime-version",
	"x-stainless-timeout":         "x-stainless-timeout",
	"acp-connection-id":           "acp-connection-id",
	"x-codebuddy-request":         "x-codebuddy-request",
	"baggage":                     "baggage",
	"traceparent":                 "traceparent",
	"b3":                          "b3",

	"x-conversation-id":         "X-Conversation-ID",
	"x-conversation-message-id": "X-Conversation-Message-ID",
	"x-conversation-request-id": "X-Conversation-Request-ID",
	"x-request-id":              "X-Request-ID",
	"x-root-request-id":         "X-Root-Request-ID",
	"x-trace-id":                "X-Trace-ID",
	"x-ide-type":                "X-IDE-Type",
	"x-ide-name":                "X-IDE-Name",
	"x-ide-version":             "X-IDE-Version",
	"x-b3-traceid":              "X-B3-TraceId",
	"x-b3-parentspanid":         "X-B3-ParentSpanId",
	"x-b3-spanid":               "X-B3-SpanId",
}

// normalizeHeaderSpelling 返回 header 拼写对齐官方的请求副本（不原地修改原 req）。
func normalizeHeaderSpelling(req *http.Request) *http.Request {
	if req == nil || len(req.Header) == 0 {
		return req
	}
	r2 := req.Clone(req.Context())
	h := make(http.Header, len(req.Header))
	for k, v := range req.Header {
		if want, ok := officialHeaderSpelling[strings.ToLower(k)]; ok {
			h[want] = v
			continue
		}
		h[k] = v
	}
	r2.Header = h
	return r2
}

package upstream

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/linguo2625469/workbuddy2api-panel/internal/auth"
)

// CheckinState 一次签到调用的结果归属。
type CheckinState string

const (
	// CheckinChecked 本次真的签上了，上游已发积分。
	CheckinChecked CheckinState = "checked"
	// CheckinAlready 今天早些时候已签过，本次一个积分都没发。
	CheckinAlready CheckinState = "already"
	// CheckinPending 上游「请求处理中」：没签成，可稍后重试。
	CheckinPending CheckinState = "pending"
	// CheckinFailed 上游拒签（业务错误 / 活动未开启 / 风控 / 参数）。
	CheckinFailed CheckinState = "failed"
)

// checkinFailureMarkers 「这次没签成」的失败硬词：优先于 already，防止把
// 「签到失败，已签到天数不足 7 天」误判为幂等已签。
var checkinFailureMarkers = []string{"失败", "fail", "not started", "未开启", "不支持"}

// billingProcessingMarkers 上游瞬态处理中文案。
var billingProcessingMarkers = []string{"处理中", "请勿重复", "processing", "in progress"}

// isAlreadyCheckinMsg 文案是否表示「今天已签到」：含已签词且不含失败硬词。
func isAlreadyCheckinMsg(msg string) bool {
	lower := strings.ToLower(msg)
	return containsAnyText(lower, alreadyCheckinMarkers) && !containsAnyText(lower, checkinFailureMarkers)
}

// CheckinReceipt 一次签到调用的四态回执。
type CheckinReceipt struct {
	State       CheckinState
	Credit      int
	CreditKnown bool
	StreakDays  int
	Code        int
	Msg         string
}

// CheckinReceipt 执行签到并返回四态回执。
// 先查签到活动状态（global 先无 /v2、404 回落 /v2）：
//   - active=false → failed；today_checked_in=true → already；
//   - 查询失败：CN fail-open 继续发签到，global fail-closed 直接返回错误；
//   - 返回的 error 保持与 DailyCheckin 一致（checked 返 nil，already/pending/failed 返非 nil）。
func (c *Client) CheckinReceipt(a *auth.Auth) (CheckinReceipt, error) {
	status, err := c.GetCheckinActivityStatus(a)
	if err == nil {
		if !status.Active {
			e := &Error{Kind: ErrClient, Status: http.StatusOK, Msg: "签到活动未开启"}
			return CheckinReceipt{State: CheckinFailed, Msg: e.Msg}, e
		}
		if status.TodayCheckedIn {
			e := &Error{Kind: ErrClient, Status: http.StatusOK, Msg: "今天已签到（签到状态）"}
			return CheckinReceipt{
				State:      CheckinAlready,
				StreakDays: int(status.StreakDays),
				Msg:        e.Msg,
			}, e
		}
	} else if c.globalOn(a) {
		return CheckinReceipt{State: CheckinFailed, Msg: err.Error()}, err
	}

	env, raw, e := c.billingMeterRawWithHeaders(a, c.checkinMeterPaths(a), http.MethodPost, map[string]any{}, c.authServiceJSONRaw, c.withDeviceToken(a))
	rec := classifyCheckin(env, raw, e)
	if e == nil && (rec.State == CheckinFailed || rec.State == CheckinAlready || rec.State == CheckinPending) {
		e = &Error{Kind: ErrClient, Status: http.StatusOK, Msg: rec.Msg}
	}
	return rec, e
}

// classifyCheckin 按 pending → failed → already → checked 顺序归类回执。
func classifyCheckin(env apiEnvelope, raw []byte, err error) CheckinReceipt {
	code, msg := envelopeCodeMsg(env, raw)
	rec := CheckinReceipt{State: CheckinFailed, Code: code, Msg: msg}
	if err != nil {
		if rec.Msg == "" {
			rec.Msg = err.Error()
		}
		text := strings.ToLower(rec.Msg)
		switch {
		case containsAnyText(text, billingProcessingMarkers):
			rec.State = CheckinPending
		case containsAnyText(text, checkinFailureMarkers):
			rec.State = CheckinFailed
		case isAlreadyCheckinMsg(rec.Msg) || IsAlreadyCheckin(err):
			rec.State = CheckinAlready
		}
		return rec
	}
	lower := strings.ToLower(rec.Msg)
	switch {
	case containsAnyText(lower, billingProcessingMarkers):
		rec.State = CheckinPending
		return rec
	case containsAnyText(lower, checkinFailureMarkers):
		rec.State = CheckinFailed
		return rec
	case isAlreadyCheckinMsg(rec.Msg):
		rec.State = CheckinAlready
		return rec
	}
	rec.State = CheckinChecked
	parseCheckinCredit(&rec, env.Data, raw)
	return rec
}

// parseCheckinCredit 取本次真实发放积分：优先 data 信封，其次平铺 body。
func parseCheckinCredit(rec *CheckinReceipt, data, raw []byte) {
	type creditBody struct {
		Credit     *int `json:"credit"`
		StreakDays int  `json:"streak_days"`
	}
	try := func(b []byte) bool {
		if len(b) == 0 {
			return false
		}
		var v creditBody
		if json.Unmarshal(b, &v) != nil {
			return false
		}
		if v.Credit != nil {
			rec.Credit, rec.CreditKnown = *v.Credit, true
		}
		if v.StreakDays > 0 {
			rec.StreakDays = v.StreakDays
		}
		return rec.CreditKnown
	}
	if try(data) {
		return
	}
	try(raw)
}

func envelopeCodeMsg(env apiEnvelope, raw []byte) (int, string) {
	code, msg := env.Code, env.Msg
	if code != 0 && msg != "" {
		return code, strings.TrimSpace(msg)
	}
	var v struct {
		Code    int    `json:"code"`
		Msg     string `json:"msg"`
		Message string `json:"message"`
	}
	if len(raw) > 0 && json.Unmarshal(raw, &v) == nil {
		if v.Code != 0 {
			code = v.Code
		}
		if msg == "" {
			msg = v.Msg
		}
		if msg == "" {
			msg = v.Message
		}
	}
	return code, strings.TrimSpace(msg)
}

func containsAnyText(lowerText string, markers []string) bool {
	for _, m := range markers {
		if strings.Contains(lowerText, strings.ToLower(m)) {
			return true
		}
	}
	return false
}

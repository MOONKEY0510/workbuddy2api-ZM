// checkin_global.go 国际版（global realm）每日签到。
//
// 与 CN 分支的差别：
//   - CN：先查状态（只读，失败 fail-open 照常签到）→ 签到 → 余额刷新 → 连登兑换抽奖
//   - 国际：跳过企业号 → 先查状态（失败直接返回，不盲发写请求）→ active 且未签才签到 → 余额刷新
//
// 国际版不跑连登礼包/抽奖（RunStreakBonusNow 走 CN 专属端点，仍按 IsGlobal() 跳过）。
package scheduler

import (
	"log"

	"github.com/linguo2625469/workbuddy2api-panel/internal/auth"
	"github.com/linguo2625469/workbuddy2api-panel/internal/logfmt"
	"github.com/linguo2625469/workbuddy2api-panel/internal/upstream"
)

// checkinGlobal 国际版签到：企业号跳过 → 状态查询 → 仅 active 且当日未签才 claim。
func (s *Scheduler) checkinGlobal(a *auth.Auth) {
	if a.IsEnterprise() {
		return
	}
	label := logfmt.Label(a.UID, a.Nickname)
	act, err := s.cfg.Upstream.GetCheckinActivityStatus(a)
	if err != nil {
		log.Printf("WARN: checkin %s: 国际版活动状态查询失败（不发签到请求）: %v", label, err)
		return
	}
	if !act.Active {
		log.Printf("checkin %s: 国际版签到活动未开启（每日 %d 积分），跳过", label, act.DailyCredit)
		return
	}
	if act.TodayCheckedIn {
		log.Printf("checkin %s: 国际版今天已签到（连登 %d 天，每日 %d 积分）", label, act.StreakDays, act.DailyCredit)
		return
	}
	if err := s.cfg.Upstream.ClaimDailyCheckin(a); err != nil {
		if upstream.IsAlreadyCheckin(err) {
			log.Printf("checkin %s: 国际版今天已签到（幂等）", label)
			return
		}
		log.Printf("WARN: checkin %s: 国际版签到失败: %v", label, err)
		return
	}
	log.Printf("checkin %s: 国际版签到成功（每日 %d 积分）", label, act.DailyCredit)
}

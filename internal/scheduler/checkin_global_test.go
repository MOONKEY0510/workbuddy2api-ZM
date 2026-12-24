package scheduler

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/auth"
	"github.com/linguo2625469/workbuddy2api-panel/internal/pool"
	"github.com/linguo2625469/workbuddy2api-panel/internal/upstream"
)

func parseGlobalTestAuth(t *testing.T, uid string, enterpriseID string) *auth.Auth {
	t.Helper()
	raw := `{"uid":"` + uid + `","accessToken":"at","refreshToken":"rt","realm":"global","domain":"www.workbuddy.ai","expiresAt":9999999999`
	if enterpriseID != "" {
		raw += `,"enterpriseId":"` + enterpriseID + `"`
	}
	raw += `}`
	a, err := auth.Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestRunCheckinNowGlobalActiveClaimsAndRefreshes(t *testing.T) {
	var statusCalls, claimCalls, resourceCalls, otherCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/billing/meter/checkin-activity-status":
			statusCalls.Add(1)
			_, _ = w.Write([]byte(`{"code":0,"msg":"OK","data":{"active":true,"today_checked_in":false,"daily_credit":25}}`))
		case "/billing/meter/daily-checkin":
			claimCalls.Add(1)
			_, _ = w.Write([]byte(`{"credit":25,"streak_days":1,"is_streak_day":false}`))
		case "/billing/meter/get-user-resource":
			resourceCalls.Add(1)
			_, _ = w.Write([]byte(`{"code":0,"data":{"Response":{"Data":{"Accounts":[{"CycleCapacitySize":1000,"CycleCapacityRemain":250,"CycleCapacityUsed":0}]}}}}`))
		default:
			otherCalls.Add(1)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := pool.New("")
	p.Add(parseGlobalTestAuth(t, "g1", ""))
	p.Cooldown("g1", pool.CoolHard, time.Hour, "余额不足")

	up := &upstream.Client{
		HTTP:              srv.Client(),
		ChatBaseCN:        srv.URL,
		BillingBaseCN:     srv.URL,
		ChatBaseGlobal:    srv.URL,
		BillingBaseGlobal: srv.URL,
		GlobalEnabled:     true,
	}
	New(Config{Pool: p, Upstream: up}).RunCheckinNow()

	if statusCalls.Load() != 1 || claimCalls.Load() != 1 || resourceCalls.Load() != 1 {
		t.Fatalf("calls status=%d claim=%d resource=%d want 1/1/1",
			statusCalls.Load(), claimCalls.Load(), resourceCalls.Load())
	}
	if otherCalls.Load() != 0 {
		t.Errorf("unexpected extra upstream calls=%d (CN streak/bonus must stay gated)", otherCalls.Load())
	}
	st, _ := p.Status("g1")
	if st.Cooling || st.Credits != 250 {
		t.Errorf("global account want revived with credits=250: %+v", st)
	}
}

func TestRunCheckinNowGlobalSkipsClaimWhenInactiveAlreadyOrError(t *testing.T) {
	cases := []struct {
		name         string
		enterpriseID string
		statusCode   int
		statusBody   string
		wantStatus   int32
	}{
		{
			name:       "inactive",
			statusCode: http.StatusOK,
			statusBody: `{"code":0,"msg":"OK","data":{"active":false,"today_checked_in":false,"daily_credit":25}}`,
			wantStatus: 1,
		},
		{
			name:       "already checked in",
			statusCode: http.StatusOK,
			statusBody: `{"code":0,"msg":"OK","data":{"active":true,"today_checked_in":true,"daily_credit":25}}`,
			wantStatus: 1,
		},
		{
			name:       "status error",
			statusCode: http.StatusInternalServerError,
			statusBody: `boom`,
			wantStatus: 1,
		},
		{
			name:         "enterprise skipped",
			enterpriseID: "ent-1",
			statusCode:   http.StatusOK,
			statusBody:   `{"code":0,"msg":"OK","data":{"active":true,"today_checked_in":false}}`,
			wantStatus:   0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var statusCalls, claimCalls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/billing/meter/checkin-activity-status":
					statusCalls.Add(1)
					w.WriteHeader(tc.statusCode)
					_, _ = w.Write([]byte(tc.statusBody))
				case "/billing/meter/daily-checkin":
					claimCalls.Add(1)
					_, _ = w.Write([]byte(`{"credit":25}`))
				case "/billing/meter/get-user-resource":
					_, _ = w.Write([]byte(`{"code":0,"data":{"Response":{"Data":{"Accounts":[{"CycleCapacitySize":1000,"CycleCapacityRemain":100,"CycleCapacityUsed":0}]}}}}`))
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()

			p := pool.New("")
			p.Add(parseGlobalTestAuth(t, "g1", tc.enterpriseID))

			up := &upstream.Client{
				HTTP:              srv.Client(),
				ChatBaseCN:        srv.URL,
				BillingBaseCN:     srv.URL,
				ChatBaseGlobal:    srv.URL,
				BillingBaseGlobal: srv.URL,
				GlobalEnabled:     true,
			}
			New(Config{Pool: p, Upstream: up}).RunCheckinNow()

			if statusCalls.Load() != tc.wantStatus {
				t.Errorf("statusCalls=%d want %d", statusCalls.Load(), tc.wantStatus)
			}
			if claimCalls.Load() != 0 {
				t.Errorf("claimCalls=%d want 0", claimCalls.Load())
			}
		})
	}
}

func TestRunActivityNowIncludesGlobalAndSkipsEnterprise(t *testing.T) {
	origDelay := activityAccountDelay
	activityAccountDelay = 0
	t.Cleanup(func() { activityAccountDelay = origDelay })

	var reportCalls, streakCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/report":
			reportCalls.Add(1)
			_, _ = w.Write([]byte(`{"code":0,"msg":"OK","data":{}}`))
		case "/v2/growth/streak":
			streakCalls.Add(1)
			_, _ = w.Write([]byte(`{"code":0,"msg":"OK","data":{"streak":{"days":2}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := pool.New("")
	p.Add(parseGlobalTestAuth(t, "g-personal", ""))
	p.Add(parseGlobalTestAuth(t, "g-ent", "ent-99"))

	up := &upstream.Client{
		HTTP:              srv.Client(),
		ChatBaseCN:        srv.URL,
		BillingBaseCN:     srv.URL,
		ChatBaseGlobal:    srv.URL,
		BillingBaseGlobal: srv.URL,
		GlobalEnabled:     true,
	}
	New(Config{Pool: p, Upstream: up}).RunActivityNow()

	if reportCalls.Load() != 1 {
		t.Errorf("reportCalls=%d want 1 (global personal reported, enterprise skipped)", reportCalls.Load())
	}
	if streakCalls.Load() != 0 {
		t.Errorf("streakCalls=%d want 0 (CN-only streak check skipped for global)", streakCalls.Load())
	}
}

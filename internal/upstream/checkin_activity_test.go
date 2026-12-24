package upstream

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/linguo2625469/workbuddy2api-panel/internal/auth"
)

func newGlobalAuth(t *testing.T, uid string) *auth.Auth {
	t.Helper()
	a, err := auth.Parse([]byte(`{"uid":"` + uid + `","accessToken":"at","refreshToken":"rt","realm":"global","domain":"www.workbuddy.ai","expiresAt":9999999999}`))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestGetCheckinActivityStatusCN(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if r.Method != http.MethodPost {
			t.Errorf("method=%s want POST", r.Method)
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"OK","data":{"active":true,"today_checked_in":true,"streak_days":17,"daily_credit":100,"today_credit":100,"week_checkin_days":5,"total_credits":1700,"end_time":"2026-10-31 23:59:59"}}`))
	}))
	defer srv.Close()

	c := &Client{HTTP: srv.Client(), ChatBaseCN: srv.URL, BillingBaseCN: srv.URL}
	st, err := c.GetCheckinActivityStatus(&auth.Auth{UID: "u1", AccessToken: "at", Domain: "www.codebuddy.cn"})
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if gotPath != "/v2/billing/meter/checkin-activity-status" {
		t.Errorf("path=%s want /v2/billing/meter/checkin-activity-status", gotPath)
	}
	if !st.Active || !st.TodayCheckedIn || st.StreakDays != 17 || st.DailyCredit != 100 ||
		st.TodayCredit != 100 || st.WeekCheckinDays != 5 || st.TotalCredits != 1700 ||
		st.EndTime != "2026-10-31 23:59:59" {
		t.Fatalf("unexpected status: %+v", st)
	}
}

func TestGetCheckinActivityStatusGlobalFallback(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/billing/meter/checkin-activity-status" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"OK","data":{"active":true,"today_checked_in":false,"daily_credit":25}}`))
	}))
	defer srv.Close()

	c := &Client{
		HTTP:              srv.Client(),
		ChatBaseCN:        srv.URL,
		BillingBaseCN:     srv.URL,
		ChatBaseGlobal:    srv.URL,
		BillingBaseGlobal: srv.URL,
		GlobalEnabled:     true,
	}
	st, err := c.GetCheckinActivityStatus(newGlobalAuth(t, "g1"))
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if !st.Active || st.TodayCheckedIn || st.DailyCredit != 25 {
		t.Fatalf("unexpected status: %+v", st)
	}
	if len(paths) != 2 || paths[0] != "/billing/meter/checkin-activity-status" || paths[1] != "/v2/billing/meter/checkin-activity-status" {
		t.Fatalf("paths=%v", paths)
	}
}

func TestDailyCheckinGlobalPolicies(t *testing.T) {
	cases := []struct {
		name      string
		statusFn  func(http.ResponseWriter)
		claimFn   func(http.ResponseWriter)
		wantErr   string
		wantClaim int
		wantPath  string
		already   bool
	}{
		{
			name: "status error fails closed",
			statusFn: func(w http.ResponseWriter) {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`boom`))
			},
			wantErr:   "boom",
			wantClaim: 0,
		},
		{
			name: "inactive skips claim",
			statusFn: func(w http.ResponseWriter) {
				_, _ = w.Write([]byte(`{"code":0,"msg":"OK","data":{"active":false,"today_checked_in":false,"daily_credit":25}}`))
			},
			wantErr:   "未开启",
			wantClaim: 0,
		},
		{
			name: "already checked in skips claim",
			statusFn: func(w http.ResponseWriter) {
				_, _ = w.Write([]byte(`{"code":0,"msg":"OK","data":{"active":true,"today_checked_in":true,"daily_credit":25}}`))
			},
			wantErr:   "已签到",
			wantClaim: 0,
			already:   true,
		},
		{
			name: "active unchecked claims flat body with fallback",
			statusFn: func(w http.ResponseWriter) {
				_, _ = w.Write([]byte(`{"code":0,"msg":"OK","data":{"active":true,"today_checked_in":false,"daily_credit":25}}`))
			},
			claimFn: func(w http.ResponseWriter) {
				_, _ = w.Write([]byte(`{"credit":25,"streak_days":1,"is_streak_day":false}`))
			},
			wantClaim: 1,
			wantPath:  "/billing/meter/daily-checkin",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var claims int
			var claimPath string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/billing/meter/checkin-activity-status":
					tc.statusFn(w)
				case "/billing/meter/daily-checkin":
					claims++
					claimPath = r.URL.Path
					if tc.claimFn != nil {
						tc.claimFn(w)
					}
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()

			c := &Client{
				HTTP:              srv.Client(),
				ChatBaseCN:        srv.URL,
				BillingBaseCN:     srv.URL,
				ChatBaseGlobal:    srv.URL,
				BillingBaseGlobal: srv.URL,
				GlobalEnabled:     true,
			}
			err := c.DailyCheckin(newGlobalAuth(t, "g1"))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected err=%v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err=%v want containing %q", err, tc.wantErr)
			}
			if tc.already && !IsAlreadyCheckin(err) {
				t.Errorf("IsAlreadyCheckin(%v)=false want true", err)
			}
			if claims != tc.wantClaim {
				t.Errorf("claims=%d want %d", claims, tc.wantClaim)
			}
			if tc.wantPath != "" && claimPath != tc.wantPath {
				t.Errorf("claimPath=%q want %q", claimPath, tc.wantPath)
			}
		})
	}
}

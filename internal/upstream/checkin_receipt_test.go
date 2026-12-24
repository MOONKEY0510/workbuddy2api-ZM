package upstream

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/linguo2625469/workbuddy2api-panel/internal/auth"
)

func TestCheckinReceiptFourStatesAndFailurePriority(t *testing.T) {
	t.Run("checked flat credit", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/billing/meter/checkin-activity-status":
				_, _ = w.Write([]byte(`{"code":0,"msg":"OK","data":{"active":true,"today_checked_in":false,"daily_credit":25}}`))
			case "/billing/meter/daily-checkin":
				_, _ = w.Write([]byte(`{"credit":25,"streak_days":3,"is_streak_day":false}`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()
		c := &Client{HTTP: srv.Client(), ChatBaseCN: srv.URL, BillingBaseCN: srv.URL, ChatBaseGlobal: srv.URL, BillingBaseGlobal: srv.URL, GlobalEnabled: true}
		rec, err := c.CheckinReceipt(newGlobalAuth(t, "g1"))
		if err != nil {
			t.Fatalf("err=%v", err)
		}
		if rec.State != CheckinChecked || !rec.CreditKnown || rec.Credit != 25 || rec.StreakDays != 3 {
			t.Fatalf("unexpected receipt: %+v", rec)
		}
	})

	t.Run("already 400", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v2/billing/meter/daily-checkin" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":10001,"msg":"今天已签到，请明天再来"}`))
				return
			}
			http.NotFound(w, r)
		}))
		defer srv.Close()
		c := &Client{HTTP: srv.Client(), ChatBaseCN: srv.URL, BillingBaseCN: srv.URL}
		rec, err := c.CheckinReceipt(&auth.Auth{UID: "c1", AccessToken: "at"})
		if err == nil || !IsAlreadyCheckin(err) {
			t.Fatalf("want already err, got %v", err)
		}
		if rec.State != CheckinAlready || rec.CreditKnown {
			t.Fatalf("unexpected receipt: %+v", rec)
		}
	})

	t.Run("pending processing", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v2/billing/meter/daily-checkin" {
				_, _ = w.Write([]byte(`{"code":10002,"msg":"请求处理中，请勿重复操作"}`))
				return
			}
			http.NotFound(w, r)
		}))
		defer srv.Close()
		c := &Client{HTTP: srv.Client(), ChatBaseCN: srv.URL, BillingBaseCN: srv.URL}
		rec, err := c.CheckinReceipt(&auth.Auth{UID: "c1", AccessToken: "at"})
		if err == nil || IsAlreadyCheckin(err) {
			t.Fatalf("pending must not be already: err=%v", err)
		}
		if rec.State != CheckinPending {
			t.Fatalf("state=%q want pending", rec.State)
		}
	})

	t.Run("failure word beats already", func(t *testing.T) {
		err := &Error{Kind: ErrClient, Status: http.StatusOK, Msg: "签到失败，已签到天数不足 7 天"}
		if IsAlreadyCheckin(err) {
			t.Fatal("IsAlreadyCheckin must return false when failure word is present")
		}
		rec := classifyCheckin(apiEnvelope{Code: 0, Msg: err.Msg}, nil, nil)
		if rec.State != CheckinFailed {
			t.Fatalf("state=%q want failed", rec.State)
		}
	})
}

func TestCodeBuddyAIDomainRouting(t *testing.T) {
	a, err := auth.Parse([]byte(`{"uid":"intl1","accessToken":"at","domain":"www.codebuddy.ai","expiresAt":9999999999}`))
	if err != nil {
		t.Fatal(err)
	}
	if !a.IsGlobal() {
		t.Fatalf("www.codebuddy.ai should be global, realm=%q", a.Realm())
	}
	c := New()
	if got := c.chatBase(a); got != "https://www.codebuddy.ai" {
		t.Errorf("chatBase=%q want https://www.codebuddy.ai", got)
	}
	if got := c.billingBase(a); got != "https://www.codebuddy.ai" {
		t.Errorf("billingBase=%q want https://www.codebuddy.ai", got)
	}
	if got := chatDomain(a); got != "www.codebuddy.ai" {
		t.Errorf("chatDomain=%q want www.codebuddy.ai", got)
	}
	if got := originRefererFor(a); got != "https://www.codebuddy.ai" {
		t.Errorf("originRefererFor=%q want https://www.codebuddy.ai", got)
	}
}

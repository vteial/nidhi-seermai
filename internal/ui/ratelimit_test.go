package ui

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/config"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/seed"
	_ "github.com/vteial/nidhi-seermai/migrations"
)

func TestPocketBaseDefaultRateLimitsDoNotCoverLogin(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	if app.Settings().RateLimits.Enabled {
		t.Fatal("expected PocketBase RateLimits to be disabled by default")
	}

	app.Settings().RateLimits.Enabled = true
	if rule, ok := app.Settings().RateLimits.FindRateLimitRule(
		[]string{"POST /login", "/login"},
		core.RateLimitRuleAudienceAll,
		core.RateLimitRuleAudienceGuest,
	); ok {
		t.Fatalf("expected default PocketBase RateLimits rules not to match POST /login, matched %+v", rule)
	}
}

func TestClientIP(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		headers    map[string]string
		want       string
	}{
		{name: "ipv4 with port", remoteAddr: "203.0.113.5:49152", want: "203.0.113.5"},
		{name: "ipv6 with port", remoteAddr: "[::1]:54321", want: "::1"},
		{name: "ipv4 mapped ipv6", remoteAddr: "[::ffff:127.0.0.1]:9999", want: "127.0.0.1"},
		{name: "bare ipv4", remoteAddr: "198.51.100.7", want: "198.51.100.7"},
		{name: "bare ipv6", remoteAddr: "::1", want: "::1"},
		{name: "empty remote addr", remoteAddr: "", want: "unknown"},
		{
			name:       "ignores proxy headers",
			remoteAddr: "198.51.100.7:1234",
			headers: map[string]string{
				"X-Forwarded-For": "203.0.113.99, 10.0.0.1",
				"X-Real-IP":       "203.0.113.88",
				"Forwarded":       "for=203.0.113.77",
			},
			want: "198.51.100.7",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/login", nil)
			req.RemoteAddr = tc.remoteAddr
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			if got := clientIP(req); got != tc.want {
				t.Errorf("clientIP() = %q, want %q", got, tc.want)
			}
		})
	}

	if got := clientIP(nil); got != "unknown" {
		t.Errorf("clientIP(nil) = %q, want unknown", got)
	}
}

func TestLoginLimiterUnit(t *testing.T) {
	t.Run("5 failures then block, other IP unaffected, window expiry", func(t *testing.T) {
		now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
		lim := newLoginLimiter(5, 15*time.Minute, 16, func() time.Time { return now })

		ipA := "203.0.113.10"
		ipB := "198.51.100.20"

		for i := range 5 {
			if ok, wait := lim.Allow(ipA); !ok || wait != 0 {
				t.Fatalf("attempt %d: Allow(%s) = (%v, %v), want (true, 0)", i+1, ipA, ok, wait)
			}
			lim.RecordFailure(ipA)
		}

		if ok, wait := lim.Allow(ipA); ok || wait != 15*time.Minute {
			t.Fatalf("after 5 failures: Allow(%s) = (%v, %v), want (false, 15m)", ipA, ok, wait)
		}
		if ok, wait := lim.Allow(ipB); !ok || wait != 0 {
			t.Fatalf("other IP affected: Allow(%s) = (%v, %v), want (true, 0)", ipB, ok, wait)
		}

		now = now.Add(14*time.Minute + 59*time.Second)
		if ok, wait := lim.Allow(ipA); ok || wait != time.Second {
			t.Fatalf("just before expiry: Allow(%s) = (%v, %v), want (false, 1s)", ipA, ok, wait)
		}

		now = now.Add(time.Second)
		if ok, wait := lim.Allow(ipA); !ok || wait != 0 {
			t.Fatalf("after window expiry: Allow(%s) = (%v, %v), want (true, 0)", ipA, ok, wait)
		}
		if _, exists := lim.entries[ipA]; exists {
			t.Errorf("expected expired bucket for %s to be cleaned up", ipA)
		}
	})

	t.Run("staggered partial expiry", func(t *testing.T) {
		now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
		lim := newLoginLimiter(5, 15*time.Minute, 16, func() time.Time { return now })
		ip := "203.0.113.11"

		for range 3 {
			lim.RecordFailure(ip)
		}
		now = now.Add(10 * time.Minute)
		for range 2 {
			lim.RecordFailure(ip)
		}

		if ok, wait := lim.Allow(ip); ok || wait != 5*time.Minute {
			t.Fatalf("Allow = (%v, %v), want (false, 5m)", ok, wait)
		}

		// First 3 expire at t=15m; 2 at t=10m remain active.
		now = now.Add(5 * time.Minute)
		if ok, _ := lim.Allow(ip); !ok {
			t.Fatal("expected IP to be allowed after oldest 3 failures expired")
		}
		for i := range 3 {
			if ok, _ := lim.Allow(ip); !ok {
				t.Fatalf("expected post-expiry failure %d to be allowed", i+1)
			}
			lim.RecordFailure(ip)
		}
		if ok, _ := lim.Allow(ip); ok {
			t.Fatal("expected IP to block again after 3 additional failures (5 total in window)")
		}
	})

	t.Run("reset clears failure count", func(t *testing.T) {
		now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
		lim := newLoginLimiter(5, 15*time.Minute, 16, func() time.Time { return now })
		ip := "203.0.113.12"

		for range 5 {
			lim.RecordFailure(ip)
		}
		if ok, _ := lim.Allow(ip); ok {
			t.Fatal("expected IP to be blocked before reset")
		}

		lim.Reset(ip)
		if ok, wait := lim.Allow(ip); !ok || wait != 0 {
			t.Fatalf("after Reset: Allow = (%v, %v), want (true, 0)", ok, wait)
		}
		for i := range 5 {
			if ok, _ := lim.Allow(ip); !ok {
				t.Fatalf("post-reset failure %d should be allowed", i+1)
			}
			lim.RecordFailure(ip)
		}
		if ok, _ := lim.Allow(ip); ok {
			t.Fatal("expected IP to block again after 5 post-reset failures")
		}
	})

	t.Run("bounded size evicts expired first then oldest active", func(t *testing.T) {
		now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
		lim := newLoginLimiter(5, 15*time.Minute, 3, func() time.Time { return now })

		lim.RecordFailure("203.0.113.1")
		now = now.Add(time.Second)
		lim.RecordFailure("203.0.113.2")
		now = now.Add(time.Second)
		lim.RecordFailure("203.0.113.3")
		now = now.Add(time.Second)
		lim.RecordFailure("203.0.113.4")

		if got := len(lim.entries); got != 3 {
			t.Fatalf("len(entries) = %d, want 3", got)
		}
		if _, ok := lim.entries["203.0.113.1"]; ok {
			t.Error("expected oldest active key 203.0.113.1 to be evicted")
		}

		// Advance to t=15m01s: .2 (at 1s) is expired (15m00s), while .3 (2s) and .4 (3s) remain active.
		now = now.Add(14*time.Minute + 58*time.Second)
		lim.RecordFailure("203.0.113.5")
		if got := len(lim.entries); got != 3 {
			t.Fatalf("len(entries) = %d, want 3", got)
		}
		if _, ok := lim.entries["203.0.113.2"]; ok {
			t.Error("expected expired key 203.0.113.2 to be evicted")
		}
		if _, ok := lim.entries["203.0.113.3"]; !ok {
			t.Error("expected still-active 203.0.113.3 to be kept")
		}
		if _, ok := lim.entries["203.0.113.4"]; !ok {
			t.Error("expected still-active 203.0.113.4 to be kept")
		}
	})

	t.Run("concurrent safety", func(t *testing.T) {
		lim := newLoginLimiter(5, 15*time.Minute, 4, time.Now)
		var wg sync.WaitGroup
		for g := range 8 {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				ip := "203.0.113." + strconv.Itoa(id)
				for i := range 50 {
					lim.Allow(ip)
					lim.RecordFailure(ip)
					if i%7 == 0 {
						lim.Reset(ip)
					}
				}
			}(g)
		}
		wg.Wait()
	})
}

func newRateLimitTestMux(t *testing.T, nowFn func() time.Time) (*tests.TestApp, http.Handler, config.Config) {
	t.Helper()
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	cfg := config.Config{
		Port:          8090,
		Bind:          "127.0.0.1",
		PBDataDir:     "./pb_data",
		AuthMode:      "single",
		AppTZ:         "Asia/Kolkata",
		AIMode:        "rules",
		AdminEmail:    "admin@example.invalid",
		AdminPassword: "admin-test-password",
		UserEmail:     "user@example.invalid",
		UserPassword:  "user-test-password",
	}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	if err := seed.Run(app, cfg, logger); err != nil {
		app.Cleanup()
		t.Fatalf("seed.Run failed: %v", err)
	}
	r, err := apis.NewRouter(app)
	if err != nil {
		app.Cleanup()
		t.Fatalf("apis.NewRouter failed: %v", err)
	}
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		app.Cleanup()
		t.Fatalf("LoadLocation failed: %v", err)
	}
	if err := RegisterWithOptions(r, Options{Location: loc, AIMode: "rules", Now: nowFn}, logger); err != nil {
		app.Cleanup()
		t.Fatalf("RegisterWithOptions failed: %v", err)
	}
	mux, err := r.BuildMux()
	if err != nil {
		app.Cleanup()
		t.Fatalf("BuildMux failed: %v", err)
	}
	return app, mux, cfg
}

func postLoginReq(mux http.Handler, remoteAddr, email, password, cookie, xff string) *httptest.ResponseRecorder {
	form := url.Values{
		"email":    {email},
		"password": {password},
	}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.RemoteAddr = remoteAddr
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func hasSessionCookie(res *http.Response) bool {
	for _, c := range res.Cookies() {
		if c.Name == SessionCookieName && c.Value != "" && c.MaxAge > 0 {
			return true
		}
	}
	return false
}

func TestLoginRateLimitHTTP(t *testing.T) {
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("5 failures then 429 block, ignores X-Forwarded-For, other IP unaffected, window expires", func(t *testing.T) {
		now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
		app, mux, cfg := newRateLimitTestMux(t, func() time.Time { return now })
		defer app.Cleanup()

		// 5 failed attempts from 203.0.113.10 with varying ports and spoofed XFF.
		for i := range 5 {
			rec := postLoginReq(
				mux,
				"203.0.113.10:"+strconv.Itoa(50001+i),
				cfg.UserEmail,
				"wrong-password",
				"",
				"198.51.100."+strconv.Itoa(100+i),
			)
			res := rec.Result()
			if res.StatusCode != http.StatusUnauthorized {
				t.Fatalf("attempt %d status = %d, want 401", i+1, res.StatusCode)
			}
			if !strings.Contains(rec.Body.String(), "Invalid email or password.") {
				t.Errorf("attempt %d missing invalid credentials error", i+1)
			}
			if hasSessionCookie(res) {
				t.Errorf("attempt %d set unexpected session cookie", i+1)
			}
		}

		// 6th attempt from same IP (even with valid password and fresh spoofed XFF) returns 429.
		recBlocked := postLoginReq(
			mux,
			"203.0.113.10:50006",
			cfg.UserEmail,
			cfg.UserPassword,
			"",
			"192.0.2.250",
		)
		resBlocked := recBlocked.Result()
		if resBlocked.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("6th attempt status = %d, want 429", resBlocked.StatusCode)
		}
		ra, err := strconv.Atoi(resBlocked.Header.Get("Retry-After"))
		if err != nil || ra <= 0 || ra > 900 {
			t.Errorf("Retry-After = %q, want integer in (0, 900]", resBlocked.Header.Get("Retry-After"))
		}
		wantEn := bundle.Translator("en").T("login.error_rate_limited", "minutes", retryAfterMinutes(time.Duration(ra)*time.Second))
		if !strings.Contains(recBlocked.Body.String(), wantEn) {
			t.Errorf("429 body missing %q: %s", wantEn, recBlocked.Body.String())
		}
		if strings.Contains(recBlocked.Body.String(), "Something went wrong") || strings.Contains(recBlocked.Body.String(), "{minutes}") {
			t.Error("429 body shows the generic error or an unreplaced placeholder")
		}
		if hasSessionCookie(resBlocked) {
			t.Error("blocked 429 response must not set session cookie")
		}

		// Blocked response respects Tamil cookie.
		recTa := postLoginReq(mux, "203.0.113.10:50007", cfg.UserEmail, cfg.UserPassword, "lang=ta", "")
		if recTa.Result().StatusCode != http.StatusTooManyRequests {
			t.Fatalf("Tamil blocked status = %d, want 429", recTa.Result().StatusCode)
		}
		raTa, _ := strconv.Atoi(recTa.Result().Header.Get("Retry-After"))
		wantTa := bundle.Translator("ta").T("login.error_rate_limited", "minutes", retryAfterMinutes(time.Duration(raTa)*time.Second))
		if !strings.Contains(recTa.Body.String(), `<html lang="ta">`) || !strings.Contains(recTa.Body.String(), wantTa) {
			t.Errorf("Tamil 429 response missing lang=ta or the Tamil lockout message %q", wantTa)
		}
		if strings.Contains(recTa.Body.String(), "login.error_rate_limited") || strings.Contains(recTa.Body.String(), "{minutes}") {
			t.Errorf("Tamil 429 response leaked the raw key or a placeholder")
		}

		// Another IP is unaffected and signs in normally.
		recOther := postLoginReq(mux, "198.51.100.20:4444", cfg.UserEmail, cfg.UserPassword, "", "")
		resOther := recOther.Result()
		if resOther.StatusCode != http.StatusSeeOther || resOther.Header.Get("Location") != "/" {
			t.Fatalf("other IP login = (%d, %q), want (303, /)", resOther.StatusCode, resOther.Header.Get("Location"))
		}
		if !hasSessionCookie(resOther) {
			t.Error("expected other IP login to set session cookie")
		}

		// Advance clock past the 15-minute window: blocked IP can now sign in.
		now = now.Add(15*time.Minute + time.Second)
		recAfter := postLoginReq(mux, "203.0.113.10:50008", cfg.UserEmail, cfg.UserPassword, "", "")
		resAfter := recAfter.Result()
		if resAfter.StatusCode != http.StatusSeeOther || resAfter.Header.Get("Location") != "/" {
			t.Fatalf("after expiry login = (%d, %q), want (303, /)", resAfter.StatusCode, resAfter.Header.Get("Location"))
		}
		if !hasSessionCookie(resAfter) {
			t.Error("expected post-expiry login to set session cookie")
		}
	})

	t.Run("successful login resets failure counter", func(t *testing.T) {
		now := time.Date(2026, 12, 5, 11, 0, 0, 0, time.UTC)
		app, mux, cfg := newRateLimitTestMux(t, func() time.Time { return now })
		defer app.Cleanup()

		// 4 failures -> 1 success -> should reset count so 5 more failures return 401 before 6th returns 429.
		for i := range 4 {
			rec := postLoginReq(mux, "203.0.113.55:100"+strconv.Itoa(i), cfg.UserEmail, "bad-pass", "", "")
			if rec.Result().StatusCode != http.StatusUnauthorized {
				t.Fatalf("pre-success failure %d status = %d, want 401", i+1, rec.Result().StatusCode)
			}
		}

		recOK := postLoginReq(mux, "203.0.113.55:1004", cfg.UserEmail, cfg.UserPassword, "", "")
		if recOK.Result().StatusCode != http.StatusSeeOther {
			t.Fatalf("valid login status = %d, want 303", recOK.Result().StatusCode)
		}

		for i := range 5 {
			rec := postLoginReq(mux, "203.0.113.55:200"+strconv.Itoa(i), cfg.UserEmail, "bad-pass", "", "")
			if rec.Result().StatusCode != http.StatusUnauthorized {
				t.Fatalf("post-reset failure %d status = %d, want 401", i+1, rec.Result().StatusCode)
			}
		}

		recBlocked := postLoginReq(mux, "203.0.113.55:2005", cfg.UserEmail, cfg.UserPassword, "", "")
		if recBlocked.Result().StatusCode != http.StatusTooManyRequests {
			t.Fatalf("6th post-reset failure status = %d, want 429", recBlocked.Result().StatusCode)
		}
	})
}

func TestRetryAfterMinutesRoundsUp(t *testing.T) {
	for _, tc := range []struct {
		d    time.Duration
		want int
	}{
		{0, 1},
		{time.Second, 1},
		{59 * time.Second, 1},
		{60 * time.Second, 1},
		{61 * time.Second, 2},
		{14*time.Minute + time.Second, 15},
		{15 * time.Minute, 15},
	} {
		if got := retryAfterMinutes(tc.d); got != tc.want {
			t.Errorf("retryAfterMinutes(%v) = %d, want %d", tc.d, got, tc.want)
		}
	}
}

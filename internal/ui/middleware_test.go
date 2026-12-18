package ui_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

func buildSeededMux(t testing.TB, app *tests.TestApp) http.Handler {
	t.Helper()
	baseRouter, err := apis.NewRouter(app)
	if err != nil {
		t.Fatalf("apis.NewRouter failed: %v", err)
	}
	var mux http.Handler
	se := &core.ServeEvent{
		App:    app,
		Router: baseRouter,
	}
	if err := app.OnServe().Trigger(se, func(e *core.ServeEvent) error {
		var berr error
		mux, berr = e.Router.BuildMux()
		return berr
	}); err != nil {
		t.Fatalf("OnServe failed: %v", err)
	}
	return mux
}

func TestCSRFMatrixRejectsCrossSiteAndMismatchedOrigin(t *testing.T) {
	app, user, tok := newSeededApp(t)
	defer app.Cleanup()
	cfg := testConfig()
	accID := user.GetString("account")
	foodID := getSeededCategoryID(t, app, accID, "Food & Dining")
	svc := ledger.New(app, ist(t))
	ctx := context.Background()

	activeEntry, err := svc.Create(ctx, accID, user.Id, ledger.Input{
		Amount:     "100",
		CategoryID: foodID,
		OccurredOn: "2026-12-04",
		Note:       "keep me",
	})
	if err != nil {
		t.Fatalf("create active entry: %v", err)
	}
	trashedEntry, err := svc.Create(ctx, accID, user.Id, ledger.Input{
		Amount:     "50",
		CategoryID: foodID,
		OccurredOn: "2026-12-03",
		Note:       "stay trashed",
	})
	if err != nil {
		t.Fatalf("create trashed entry: %v", err)
	}
	if _, err := svc.SoftDelete(ctx, accID, trashedEntry.ID); err != nil {
		t.Fatalf("soft-delete entry: %v", err)
	}

	mux := buildSeededMux(t, app)
	sessionCookie := ui.SessionCookieName + "=" + tok
	csvPayload := csvBOM + csvHeader + "\r\n2026-12-05,99.00,Food & Dining,cash,csrf-import\r\n"

	type routeCase struct {
		name string
		make func() (method, path, body, ctype string, htmx, auth bool)
	}
	routes := []routeCase{
		{
			name: "POST /login",
			make: func() (string, string, string, string, bool, bool) {
				f := url.Values{"email": {cfg.UserEmail}, "password": {cfg.UserPassword}}
				return http.MethodPost, "/login", f.Encode(), formEnc, false, false
			},
		},
		{
			name: "POST /logout",
			make: func() (string, string, string, string, bool, bool) {
				return http.MethodPost, "/logout", "", "", false, true
			},
		},
		{
			name: "POST /settings/name",
			make: func() (string, string, string, string, bool, bool) {
				f := url.Values{"name": {"Evil Name"}}
				return http.MethodPost, "/settings/name", f.Encode(), formEnc, false, true
			},
		},
		{
			name: "POST /settings/language",
			make: func() (string, string, string, string, bool, bool) {
				f := url.Values{"lang": {"ta"}}
				return http.MethodPost, "/settings/language", f.Encode(), formEnc, false, true
			},
		},
		{
			name: "POST /expenses (plain)",
			make: func() (string, string, string, string, bool, bool) {
				f := url.Values{"amount": {"250"}, "category_id": {foodID}, "occurred_on": {"2026-12-04"}, "note": {"csrf-new"}}
				return http.MethodPost, "/expenses", f.Encode(), formEnc, false, true
			},
		},
		{
			name: "POST /expenses (htmx)",
			make: func() (string, string, string, string, bool, bool) {
				f := url.Values{"amount": {"250"}, "category_id": {foodID}, "occurred_on": {"2026-12-04"}, "note": {"csrf-htmx"}}
				return http.MethodPost, "/expenses", f.Encode(), formEnc, true, true
			},
		},
		{
			name: "POST /parse (htmx)",
			make: func() (string, string, string, string, bool, bool) {
				f := url.Values{"text": {"250 lunch"}}
				return http.MethodPost, "/parse", f.Encode(), formEnc, true, true
			},
		},
		{
			name: "PUT /expenses/{id} (htmx)",
			make: func() (string, string, string, string, bool, bool) {
				f := url.Values{"amount": {"999"}, "category_id": {foodID}, "occurred_on": {"2026-12-04"}, "note": {"hijacked"}}
				return http.MethodPut, "/expenses/" + activeEntry.ID, f.Encode(), formEnc, true, true
			},
		},
		{
			name: "POST /expenses/{id} (plain)",
			make: func() (string, string, string, string, bool, bool) {
				f := url.Values{"amount": {"999"}, "category_id": {foodID}, "occurred_on": {"2026-12-04"}, "note": {"hijacked"}}
				return http.MethodPost, "/expenses/" + activeEntry.ID, f.Encode(), formEnc, false, true
			},
		},
		{
			name: "DELETE /expenses/{id} (htmx)",
			make: func() (string, string, string, string, bool, bool) {
				return http.MethodDelete, "/expenses/" + activeEntry.ID, "", "", true, true
			},
		},
		{
			name: "POST /expenses/{id}/delete",
			make: func() (string, string, string, string, bool, bool) {
				return http.MethodPost, "/expenses/" + activeEntry.ID + "/delete", "", "", false, true
			},
		},
		{
			name: "POST /expenses/{id}/restore (htmx)",
			make: func() (string, string, string, string, bool, bool) {
				return http.MethodPost, "/expenses/" + trashedEntry.ID + "/restore?from=trash", "", "", true, true
			},
		},
		{
			name: "POST /import",
			make: func() (string, string, string, string, bool, bool) {
				r, ct := uploadBody(t, nil, "file", "evil.csv", []byte(csvPayload))
				b, _ := io.ReadAll(r)
				return http.MethodPost, "/import", string(b), ct, false, true
			},
		},
		{
			name: "POST /import/confirm",
			make: func() (string, string, string, string, bool, bool) {
				r, ct := uploadBody(t, map[string]string{"csv_text": csvPayload}, "", "", nil)
				b, _ := io.ReadAll(r)
				return http.MethodPost, "/import/confirm", string(b), ct, false, true
			},
		},
	}

	attacks := []struct {
		name    string
		headers map[string]string
	}{
		{
			name:    "Sec-Fetch-Site cross-site",
			headers: map[string]string{"Sec-Fetch-Site": "cross-site"},
		},
		{
			name:    "Sec-Fetch-Site same-site",
			headers: map[string]string{"Sec-Fetch-Site": "same-site"},
		},
		{
			name:    "mismatched Origin host",
			headers: map[string]string{"Origin": "https://evil.example"},
		},
		{
			name:    "mismatched Origin port",
			headers: map[string]string{"Origin": "http://127.0.0.1:9999"},
		},
	}

	for _, rc := range routes {
		for _, atk := range attacks {
			t.Run(rc.name+" / "+atk.name, func(t *testing.T) {
				method, path, body, ctype, htmx, auth := rc.make()
				req := httptest.NewRequest(method, path, strings.NewReader(body))
				req.Host = "127.0.0.1:8090"
				if ctype != "" {
					req.Header.Set("Content-Type", ctype)
				}
				if htmx {
					req.Header.Set("HX-Request", "true")
				}
				if auth {
					req.Header.Set("Cookie", sessionCookie)
				}
				for k, v := range atk.headers {
					req.Header.Set(k, v)
				}

				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				if rec.Code != http.StatusForbidden {
					t.Fatalf("status = %d, want 403 (body=%q)", rec.Code, rec.Body.String())
				}
				if !strings.Contains(rec.Body.String(), "cross-origin") {
					t.Errorf("body = %q, want cross-origin rejection text", rec.Body.String())
				}
			})
		}
	}

	// Verify none of the rejected requests had side effects.
	if got := entryCount(t, app); got != 2 {
		t.Errorf("entryCount = %d, want 2 (no create/import side effects)", got)
	}
	gotActive, err := svc.Get(ctx, accID, activeEntry.ID)
	if err != nil {
		t.Fatalf("active entry missing after CSRF tests: %v", err)
	}
	if gotActive.Note != "keep me" || gotActive.AmountMinor != 10000 {
		t.Errorf("active entry mutated: %+v", gotActive)
	}
	trashRes, err := svc.Trash(ctx, accID, "", 10)
	if err != nil || len(trashRes.Entries) != 1 || trashRes.Entries[0].ID != trashedEntry.ID {
		t.Errorf("trashed entry state mutated: res=%+v err=%v", trashRes, err)
	}

	// Session token was NOT revoked by rejected POST /logout.
	reqCheck := httptest.NewRequest(http.MethodGet, "/add", nil)
	reqCheck.Host = "127.0.0.1:8090"
	reqCheck.Header.Set("Cookie", sessionCookie)
	recCheck := httptest.NewRecorder()
	mux.ServeHTTP(recCheck, reqCheck)
	if recCheck.Code != http.StatusOK {
		t.Fatalf("session token invalid after rejected logout: status=%d", recCheck.Code)
	}

	// Same-origin Origin matching Host (without Sec-Fetch-Site) and Sec-Fetch-Site: same-origin are allowed.
	t.Run("same-origin Origin matching Host is allowed", func(t *testing.T) {
		f := url.Values{"lang": {"en"}}
		req := httptest.NewRequest(http.MethodPost, "/settings/language", strings.NewReader(f.Encode()))
		req.Host = "127.0.0.1:8090"
		req.Header.Set("Content-Type", formEnc)
		req.Header.Set("Cookie", sessionCookie)
		req.Header.Set("Origin", "http://127.0.0.1:8090")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want 303", rec.Code)
		}
	})

	t.Run("Sec-Fetch-Site same-origin is allowed", func(t *testing.T) {
		f := url.Values{"text": {"250 lunch"}}
		req := httptest.NewRequest(http.MethodPost, "/parse", strings.NewReader(f.Encode()))
		req.Host = "127.0.0.1:8090"
		req.Header.Set("Content-Type", formEnc)
		req.Header.Set("Cookie", sessionCookie)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	})
}

func TestAuthenticatedPagesSetNoStoreCacheControl(t *testing.T) {
	app, _, tok := newSeededApp(t)
	defer app.Cleanup()
	mux := buildSeededMux(t, app)

	pages := []string{"/add", "/ledger", "/summary", "/trash", "/data", "/settings"}
	for _, p := range pages {
		t.Run("GET "+p, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, p, nil)
			req.Header.Set("Cookie", ui.SessionCookieName+"="+tok)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want 200", p, rec.Code)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("GET %s Cache-Control = %q, want no-store", p, got)
			}
		})
	}

	t.Run("static asset keeps public cache control", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/static/pico.min.css", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /static/pico.min.css status = %d, want 200", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=3600, must-revalidate" {
			t.Errorf("static Cache-Control = %q, want public, max-age=3600, must-revalidate", got)
		}
	})
}

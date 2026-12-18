package ui_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

func TestTrashPurgeHandlerEnAndTaHTMXAndPlain(t *testing.T) {
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, lang := range []string{"en", "ta"} {
		t.Run(lang, func(t *testing.T) {
			app, user, tok, logs := newLoggedApp(t)
			acc := user.GetString("account")
			svc := ledger.New(app, ist(t))
			ctx := context.Background()
			foodID := getSeededCategoryID(t, app, acc, "Food & Dining")
			tr := bundle.Translator(lang)
			cookie := ui.SessionCookieName + "=" + tok + "; lang=" + lang

			// Retention note on GET /trash reflects TP-6.
			runLang(t, app, lang+" retention note", langCall{
				method: http.MethodGet, url: "/trash", cookie: cookie, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, esc(tr.T("trash.retention_note")))
				},
			})

			// Create 3 trashed entries (first has a receipt, second is purged via plain POST, third triggers empty state)
			// plus 1 active entry.
			rcptFile, err := filesystem.NewFileFromBytes(testPNG, "receipt.png")
			if err != nil {
				t.Fatal(err)
			}
			e1, err := svc.Create(ctx, acc, user.Id, ledger.Input{
				Amount: "310", CategoryID: foodID, OccurredOn: "2026-12-04", Note: "purge htmx 1", Receipt: rcptFile,
			})
			if err != nil {
				t.Fatal(err)
			}
			rec1, err := app.FindRecordById("ledger_entries", e1.ID)
			if err != nil {
				t.Fatal(err)
			}
			receiptKey := rec1.BaseFilesPath() + "/" + rec1.GetString("receipt")
			if _, err := svc.SoftDelete(ctx, acc, e1.ID); err != nil {
				t.Fatal(err)
			}

			e2, err := svc.Create(ctx, acc, user.Id, ledger.Input{
				Amount: "420", CategoryID: foodID, OccurredOn: "2026-12-05", Note: "purge plain 2",
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.SoftDelete(ctx, acc, e2.ID); err != nil {
				t.Fatal(err)
			}

			e3, err := svc.Create(ctx, acc, user.Id, ledger.Input{
				Amount: "530", CategoryID: foodID, OccurredOn: "2026-12-06", Note: "purge htmx last 3",
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.SoftDelete(ctx, acc, e3.ID); err != nil {
				t.Fatal(err)
			}

			activeEntry, err := svc.Create(ctx, acc, user.Id, ledger.Input{
				Amount: "640", CategoryID: foodID, OccurredOn: "2026-12-07", Note: "active entry",
			})
			if err != nil {
				t.Fatal(err)
			}

			// Other account's trashed entry.
			accB, _ := createSecondAccountUser(t, app)
			usrB, err := app.FindAuthRecordByEmail("users", "second@example.invalid")
			if err != nil {
				t.Fatal(err)
			}
			catB, err := svc.CreateCategory(ctx, accB, "B Food")
			if err != nil {
				t.Fatal(err)
			}
			otherTrashed, err := svc.Create(ctx, accB, usrB.Id, ledger.Input{
				Amount: "99", CategoryID: catB.ID, OccurredOn: "2026-12-05", Note: "other trashed",
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.SoftDelete(ctx, accB, otherTrashed.ID); err != nil {
				t.Fatal(err)
			}

			// 1. Not-found cases: unknown id, other account's trashed entry, own active entry.
			for _, tc := range []struct {
				name string
				id   string
			}{
				{"unknown id", "doesnotexist123"},
				{"other account trashed", otherTrashed.ID},
				{"own active entry", activeEntry.ID},
			} {
				runLang(t, app, lang+" 404 "+tc.name, langCall{
					method: http.MethodPost, url: "/trash/" + tc.id + "/purge", cookie: cookie,
					headers: map[string]string{"HX-Request": "true"}, form: url.Values{}, status: http.StatusNotFound,
				})
			}
			if _, err := svc.Get(ctx, acc, activeEntry.ID); err != nil {
				t.Errorf("active entry missing after 404 purge: %v", err)
			}
			if _, err := svc.GetIncludingDeleted(ctx, accB, otherTrashed.ID); err != nil {
				t.Errorf("other account trashed entry missing after 404 purge: %v", err)
			}

			// 2. htmx purge on non-last card: removes card (empty main body), sets #trash-status oob, no empty state, receipt gone.
			runLang(t, app, lang+" htmx purge first card", langCall{
				method: http.MethodPost, url: "/trash/" + e1.ID + "/purge", cookie: cookie,
				headers: map[string]string{"HX-Request": "true"}, form: url.Values{}, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					wantStatus := tr.T("trash.purged_status", "amount", money.Format(e1.AmountMinor, money.List), "category", e1.CategoryName)
					mustContain(t, body, `id="trash-status"`, `role="status"`, `hx-swap-oob="outerHTML"`, esc(wantStatus))
					mustNotContain(t, body, `id="trash-row-`, `id="trash-rows"`, esc(tr.T("trash.empty")))
				},
			})
			if _, err := svc.GetIncludingDeleted(ctx, acc, e1.ID); !errors.Is(err, ledger.ErrNotFound) {
				t.Errorf("e1 still exists after htmx purge: %v", err)
			}
			fsys, err := app.NewFilesystem()
			if err != nil {
				t.Fatal(err)
			}
			exists, err := fsys.Exists(receiptKey)
			_ = fsys.Close()
			if err != nil || exists {
				t.Errorf("receipt %q still exists=%v err=%v after purge", receiptKey, exists, err)
			}

			// Second purge on same id returns 404.
			runLang(t, app, lang+" second purge 404", langCall{
				method: http.MethodPost, url: "/trash/" + e1.ID + "/purge", cookie: cookie,
				headers: map[string]string{"HX-Request": "true"}, form: url.Values{}, status: http.StatusNotFound,
			})

			// 3. Plain POST (non-htmx): redirects 303 to /trash and deletes entry.
			runLang(t, app, lang+" plain post purge", langCall{
				method: http.MethodPost, url: "/trash/" + e2.ID + "/purge", cookie: cookie,
				form: url.Values{}, status: http.StatusSeeOther,
				check: func(t testing.TB, res *http.Response, _ string) {
					if loc := res.Header.Get("Location"); loc != "/trash" {
						t.Errorf("Location = %q, want /trash", loc)
					}
				},
			})
			if _, err := svc.GetIncludingDeleted(ctx, acc, e2.ID); !errors.Is(err, ledger.ErrNotFound) {
				t.Errorf("e2 still exists after plain purge: %v", err)
			}

			// 4. htmx purge on last card: status banner + #trash-rows empty state.
			runLang(t, app, lang+" htmx purge last card", langCall{
				method: http.MethodPost, url: "/trash/" + e3.ID + "/purge", cookie: cookie,
				headers: map[string]string{"HX-Request": "true"}, form: url.Values{}, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					wantStatus := tr.T("trash.purged_status", "amount", money.Format(e3.AmountMinor, money.List), "category", e3.CategoryName)
					mustContain(t, body, `id="trash-status"`, `role="status"`, esc(wantStatus), `id="trash-rows"`, `hx-swap-oob="innerHTML"`, esc(tr.T("trash.empty")))
					mustNotContain(t, body, `id="trash-row-`)
				},
			})

			if out := logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, "odd number") || strings.Contains(out, `"level":"WARN"`) || strings.Contains(out, `"level":"ERROR"`) {
				t.Errorf("warnings or errors logged during trash purge tests:\n%s", out)
			}
		})
	}
}

func TestTrashPurgeSignedOutAndCSRF(t *testing.T) {
	app, user, tok := newSeededApp(t)
	defer app.Cleanup()
	acc := user.GetString("account")
	svc := ledger.New(app, ist(t))
	foodID := getSeededCategoryID(t, app, acc, "Food & Dining")

	trashed, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "150", CategoryID: foodID, OccurredOn: "2026-12-05", Note: "stay safe",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SoftDelete(context.Background(), acc, trashed.ID); err != nil {
		t.Fatal(err)
	}

	mux := buildSeededMux(t, app)

	// Signed out plain POST -> 303 redirect to /login.
	reqPlain := httptest.NewRequest(http.MethodPost, "/trash/"+trashed.ID+"/purge", nil)
	recPlain := httptest.NewRecorder()
	mux.ServeHTTP(recPlain, reqPlain)
	if recPlain.Code != http.StatusSeeOther {
		t.Errorf("signed-out plain POST status = %d, want 303", recPlain.Code)
	}
	if loc := recPlain.Header().Get("Location"); !strings.HasPrefix(loc, "/login") {
		t.Errorf("signed-out plain POST Location = %q, want /login...", loc)
	}

	// Signed out htmx POST -> 401 with HX-Redirect: /login.
	reqHTMX := httptest.NewRequest(http.MethodPost, "/trash/"+trashed.ID+"/purge", nil)
	reqHTMX.Header.Set("HX-Request", "true")
	recHTMX := httptest.NewRecorder()
	mux.ServeHTTP(recHTMX, reqHTMX)
	if recHTMX.Code != http.StatusUnauthorized {
		t.Errorf("signed-out htmx POST status = %d, want 401", recHTMX.Code)
	}
	if loc := recHTMX.Header().Get("HX-Redirect"); loc != "/login" {
		t.Errorf("signed-out htmx POST HX-Redirect = %q, want /login", loc)
	}

	// Cross-site POST -> 403 CSRF rejection.
	reqCSRF := httptest.NewRequest(http.MethodPost, "/trash/"+trashed.ID+"/purge", nil)
	reqCSRF.Host = "127.0.0.1:8090"
	reqCSRF.Header.Set("Cookie", ui.SessionCookieName+"="+tok)
	reqCSRF.Header.Set("Sec-Fetch-Site", "cross-site")
	recCSRF := httptest.NewRecorder()
	mux.ServeHTTP(recCSRF, reqCSRF)
	if recCSRF.Code != http.StatusForbidden {
		t.Errorf("cross-site POST status = %d, want 403 (body=%q)", recCSRF.Code, recCSRF.Body.String())
	}

	// Entry must still exist in trash.
	if _, err := svc.GetIncludingDeleted(context.Background(), acc, trashed.ID); err != nil {
		t.Errorf("trashed entry vanished after rejected requests: %v", err)
	}
}

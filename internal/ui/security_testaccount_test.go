package ui_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/seed"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

type testAccountEnv struct {
	t   *testing.T
	app *tests.TestApp
	mux http.Handler

	personalAccID string
	testAccID     string
	personalUsrID string
	testUsrID     string
	personalEmail string
	personalPass  string
	testEmail     string
	testPass      string
	personalTok   string
	testTok       string

	personalEntryID string
	testEntryID     string
	personalIDs     []string
	testIDs         []string
	personalMarkers []string
	testMarkers     []string
}

func newTestAccountEnv(t *testing.T) *testAccountEnv {
	t.Helper()

	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp: %v", err)
	}
	t.Cleanup(app.Cleanup)

	cfg := testConfig()
	cfg.TestUserEmail = "test-user-1@nidhi.invalid"
	cfg.TestUserPassword = "test-user-test-password"

	if err := seed.Run(app, cfg, discardLogger()); err != nil {
		t.Fatalf("seed.Run: %v", err)
	}

	loc := ist(t)
	now := secNow(t)
	nowFn := func() time.Time { return now }

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		opts := ui.Options{Location: loc, AIMode: "rules", Now: nowFn}
		if err := ui.RegisterWithOptions(se.Router, opts, discardLogger()); err != nil {
			return err
		}
		return se.Next()
	})

	baseRouter, err := apis.NewRouter(app)
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	var mux http.Handler
	se := &core.ServeEvent{App: app, Router: baseRouter}
	if err := app.OnServe().Trigger(se, func(se *core.ServeEvent) error {
		m, err := se.Router.BuildMux()
		mux = m
		return err
	}); err != nil {
		t.Fatalf("build router: %v", err)
	}

	personalUser, err := app.FindAuthRecordByEmail("users", cfg.UserEmail)
	if err != nil {
		t.Fatalf("find personal user: %v", err)
	}
	testUser, err := app.FindAuthRecordByEmail("users", cfg.TestUserEmail)
	if err != nil {
		t.Fatalf("find test user: %v", err)
	}
	personalTok, err := personalUser.NewAuthToken()
	if err != nil {
		t.Fatalf("personal NewAuthToken: %v", err)
	}
	testTok, err := testUser.NewAuthToken()
	if err != nil {
		t.Fatalf("test NewAuthToken: %v", err)
	}

	env := &testAccountEnv{
		t:             t,
		app:           app,
		mux:           mux,
		personalAccID: personalUser.GetString("account"),
		testAccID:     testUser.GetString("account"),
		personalUsrID: personalUser.Id,
		testUsrID:     testUser.Id,
		personalEmail: cfg.UserEmail,
		personalPass:  cfg.UserPassword,
		testEmail:     cfg.TestUserEmail,
		testPass:      cfg.TestUserPassword,
		personalTok:   personalTok,
		testTok:       testTok,
	}

	led := ledger.New(app, loc).WithNow(nowFn)
	bil := bills.New(app, loc, nowFn)

	env.personalEntryID, env.personalIDs, env.personalMarkers = env.seedAccountMarkers(
		led, bil, env.personalAccID, env.personalUsrID, "ZZTA-P-", "9111.11", "9,111.11", "111.11", "2026-12-05", "2026-12-14",
	)
	env.testEntryID, env.testIDs, env.testMarkers = env.seedAccountMarkers(
		led, bil, env.testAccID, env.testUsrID, "ZZTA-T-", "8222.22", "8,222.22", "222.22", "2026-12-06", "2026-12-15",
	)

	return env
}

func (e *testAccountEnv) seedAccountMarkers(
	led *ledger.Service,
	bil *bills.Service,
	accID, userID, prefix, entryAmt, entryAmtDisplay, billAmt, entryDate, dueDate string,
) (entryID string, ids []string, markers []string) {
	e.t.Helper()
	ctx := context.Background()

	cat, err := led.CreateCategory(ctx, accID, prefix+"Category")
	if err != nil {
		e.t.Fatalf("create category %s: %v", prefix, err)
	}
	proj, err := led.CreateProject(ctx, accID, ledger.ProjectInput{
		Name: prefix + "Project", Start: "2026-12-01", End: "2026-12-31", Budget: "40000",
	})
	if err != nil {
		e.t.Fatalf("create project %s: %v", prefix, err)
	}
	tagName := prefix + "tag"
	en, err := led.Create(ctx, accID, userID, ledger.Input{
		Amount:        entryAmt,
		CategoryID:    cat.ID,
		OccurredOn:    entryDate,
		PaymentMethod: "upi",
		Note:          prefix + "note",
		Tags:          []string{tagName},
		ProjectID:     proj.ID,
	})
	if err != nil {
		e.t.Fatalf("create entry %s: %v", prefix, err)
	}
	tagID := en.Tags[0].ID

	bill, err := bil.Create(ctx, accID, bills.Input{
		Name:       prefix + "Bill",
		Amount:     billAmt,
		CategoryID: cat.ID,
		ProjectID:  proj.ID,
		Cycle:      bills.CycleMonthly,
		DueDate:    dueDate,
		Note:       prefix + "bill-note",
		TagIDs:     []string{tagID},
	})
	if err != nil {
		e.t.Fatalf("create bill %s: %v", prefix, err)
	}

	sf, err := led.CreateSavedFilter(ctx, accID, ledger.SavedFilterInput{
		Name:       prefix + "filter",
		Period:     ledger.PeriodThisMonth,
		CategoryID: cat.ID,
		TagID:      tagID,
		ProjectID:  proj.ID,
		Query:      prefix + "note",
	})
	if err != nil {
		e.t.Fatalf("create saved filter %s: %v", prefix, err)
	}

	ids = []string{accID, userID, cat.ID, proj.ID, en.ID, tagID, bill.ID, sf.ID}
	markers = []string{
		prefix,
		entryAmt,
		entryAmtDisplay,
		billAmt,
	}
	return en.ID, ids, markers
}

func (e *testAccountEnv) login(email, password string) *http.Cookie {
	e.t.Helper()
	form := url.Values{
		"email":    {email},
		"password": {password},
		"next":     {"/"},
	}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	res := rec.Result()
	if res.StatusCode != http.StatusSeeOther {
		b, _ := io.ReadAll(res.Body)
		e.t.Fatalf("POST /login for %s = %d, want 303 (%s)", email, res.StatusCode, string(b))
	}
	for _, c := range res.Cookies() {
		if c.Name == ui.SessionCookieName && c.Value != "" {
			return c
		}
	}
	e.t.Fatalf("POST /login for %s did not set %s cookie", email, ui.SessionCookieName)
	return nil
}

func (e *testAccountEnv) getWithCookie(sess *http.Cookie, path string) secResp {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Cookie", sess.Name+"="+sess.Value+"; lang=en")
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	res := rec.Result()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		e.t.Fatalf("GET %s = %d, want 200", path, res.StatusCode)
	}
	return secResp{status: res.StatusCode, header: res.Header, body: string(raw), raw: raw}
}

func (e *testAccountEnv) restGet(token, path string) secResp {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", token)
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	res := rec.Result()
	raw, _ := io.ReadAll(res.Body)
	return secResp{status: res.StatusCode, header: res.Header, body: string(raw), raw: raw}
}

func TestTestAccountIsolationPagesAndZip(t *testing.T) {
	e := newTestAccountEnv(t)

	personalSess := e.login(e.personalEmail, e.personalPass)
	testSess := e.login(e.testEmail, e.testPass)

	checkIsolation := func(t *testing.T, label string, sess *http.Cookie, ownPrefix, ownEntryAmt, ownDisplayAmt string, otherMarkers, otherIDs []string) {
		t.Helper()

		pages := map[string]string{}
		for _, p := range []string{"/ledger", "/export.csv", "/summary", "/bills", "/projects", "/tags", "/categories"} {
			r := e.getWithCookie(sess, p)
			pages[p] = r.body
			if leaks := secLeaks(r.body, otherMarkers...); len(leaks) > 0 {
				t.Errorf("%s GET %s leaked other account markers %v", label, p, leaks)
			}
			for _, id := range otherIDs {
				if strings.Contains(r.body, id) {
					t.Errorf("%s GET %s leaked other account id %q", label, p, id)
				}
			}
		}

		mustContain(t, pages["/ledger"], ownPrefix+"note", ownDisplayAmt, ownPrefix+"filter")
		mustContain(t, pages["/export.csv"], ownPrefix+"note", ownEntryAmt)
		mustContain(t, pages["/summary"], ownPrefix+"Category", ownPrefix+"Project", ownPrefix+"tag")
		mustContain(t, pages["/bills"], ownPrefix+"Bill")
		mustContain(t, pages["/projects"], ownPrefix+"Project")
		mustContain(t, pages["/tags"], ownPrefix+"tag")
		mustContain(t, pages["/categories"], ownPrefix+"Category")

		zipResp := e.getWithCookie(sess, "/settings/backup.zip")
		files := secZipFiles(t, zipResp.raw)
		for _, wantFile := range []string{
			"ledger_entries.csv", "categories.csv", "tags.csv",
			"recurring_bills.csv", "projects.csv", "saved_filters.csv", "manifest.json",
		} {
			if _, ok := files[wantFile]; !ok {
				t.Errorf("%s backup.zip missing %s", label, wantFile)
			}
		}
		for name, content := range files {
			if leaks := secLeaks(content, otherMarkers...); len(leaks) > 0 {
				t.Errorf("%s backup.zip/%s leaked other account markers %v", label, name, leaks)
			}
			for _, id := range otherIDs {
				if strings.Contains(content, id) {
					t.Errorf("%s backup.zip/%s leaked other account id %q", label, name, id)
				}
			}
		}
		allZip := secAllText(files)
		mustContain(t, allZip,
			ownPrefix+"note", ownEntryAmt, ownPrefix+"Category",
			ownPrefix+"tag", ownPrefix+"Bill", ownPrefix+"Project", ownPrefix+"filter",
		)
	}

	t.Run("Test user sees only Test data", func(t *testing.T) {
		checkIsolation(t, "test-user", testSess, "ZZTA-T-", "8222.22", "8,222.22", e.personalMarkers, e.personalIDs)
	})

	t.Run("Personal user sees only Personal data", func(t *testing.T) {
		checkIsolation(t, "personal-user", personalSess, "ZZTA-P-", "9111.11", "9,111.11", e.testMarkers, e.testIDs)
	})
}

func TestTestAccountRESTScope(t *testing.T) {
	e := newTestAccountEnv(t)

	cases := []struct {
		name         string
		token        string
		wantAccID    string
		wantEntryID  string
		otherMarkers []string
		otherIDs     []string
	}{
		{
			name:         "Test user token lists only Test ledger_entries",
			token:        e.testTok,
			wantAccID:    e.testAccID,
			wantEntryID:  e.testEntryID,
			otherMarkers: e.personalMarkers,
			otherIDs:     e.personalIDs,
		},
		{
			name:         "Personal user token lists only Personal ledger_entries",
			token:        e.personalTok,
			wantAccID:    e.personalAccID,
			wantEntryID:  e.personalEntryID,
			otherMarkers: e.testMarkers,
			otherIDs:     e.testIDs,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := e.restGet(tc.token, restBase+"ledger_entries/records?perPage=200")
			if r.status != http.StatusOK {
				t.Fatalf("REST list ledger_entries = %d, want 200 (%s)", r.status, r.body)
			}
			if leaks := secLeaks(r.body, tc.otherMarkers...); len(leaks) > 0 {
				t.Errorf("REST response leaked other account markers %v", leaks)
			}
			for _, id := range tc.otherIDs {
				if strings.Contains(r.body, id) {
					t.Errorf("REST response leaked other account id %q", id)
				}
			}

			var page struct {
				Items []map[string]any `json:"items"`
			}
			if err := json.Unmarshal([]byte(r.body), &page); err != nil {
				t.Fatalf("unmarshal REST response: %v", err)
			}
			if len(page.Items) != 1 {
				t.Fatalf("REST ledger_entries items = %d, want 1", len(page.Items))
			}
			if page.Items[0]["id"] != tc.wantEntryID {
				t.Errorf("item id = %v, want %s", page.Items[0]["id"], tc.wantEntryID)
			}
			if page.Items[0]["account"] != tc.wantAccID {
				t.Errorf("item account = %v, want %s", page.Items[0]["account"], tc.wantAccID)
			}
		})
	}
}

package ui_test

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/seed"
	"github.com/vteial/nidhi-seermai/internal/server"
	"github.com/vteial/nidhi-seermai/internal/ui"
	"github.com/vteial/nidhi-seermai/internal/web"
)

const (
	phraseFull = "250 lunch #food ^yesterday @cash"
	formEnc    = "application/x-www-form-urlencoded"
)

var autofocusRe = regexp.MustCompile(`\sautofocus[\s>]`)

// fixedNow is Friday 2026-12-04 10:00 Asia/Kolkata.
func fixedNow() time.Time {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		panic(err)
	}
	return time.Date(2026, 12, 4, 10, 0, 0, 0, loc)
}

// newQuickAddApp builds a seeded test app whose UI uses the given AI mode and a fixed clock.
func newQuickAddApp(t testing.TB, mode string, logger *slog.Logger) (*tests.TestApp, *core.Record, string) {
	t.Helper()
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	cfg := testConfig()
	if err := seed.Run(app, cfg, discardLogger()); err != nil {
		t.Fatalf("seed.Run failed: %v", err)
	}
	loc := fixedNow().Location()
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		opts := ui.Options{Location: loc, AIMode: mode, Now: fixedNow}
		if err := ui.RegisterWithOptions(se.Router, opts, logger); err != nil {
			return err
		}
		return se.Next()
	})
	user, err := app.FindAuthRecordByEmail("users", cfg.UserEmail)
	if err != nil {
		t.Fatalf("find seeded user failed: %v", err)
	}
	tok, err := user.NewAuthToken()
	if err != nil {
		t.Fatalf("NewAuthToken failed: %v", err)
	}
	return app, user, tok
}

type call struct {
	method  string
	url     string
	tok     string
	htmx    bool
	form    url.Values
	body    io.Reader // raw body (for example multipart); used with contentType
	ctype   string
	status  int
	want    []string
	notWant []string
	check   func(t testing.TB, app *tests.TestApp, res *http.Response, body string)
}

func run(t *testing.T, app *tests.TestApp, name string, c call) {
	t.Helper()
	headers := map[string]string{}
	if c.tok != "" {
		headers["Cookie"] = ui.SessionCookieName + "=" + c.tok
	}
	var body io.Reader
	if c.form != nil {
		headers["Content-Type"] = formEnc
		body = strings.NewReader(c.form.Encode())
	}
	if c.body != nil {
		headers["Content-Type"] = c.ctype
		body = c.body
	}
	if c.htmx {
		headers["HX-Request"] = "true"
	}
	if len(c.want) == 0 && len(c.notWant) == 0 && c.status != http.StatusSeeOther {
		// ApiScenario otherwise insists on an empty body.
		c.notWant = []string{"\x00never-present\x00"}
	}
	(&tests.ApiScenario{
		Name:                  name,
		Method:                c.method,
		URL:                   c.url,
		Headers:               headers,
		Body:                  body,
		ExpectedStatus:        c.status,
		ExpectedContent:       c.want,
		NotExpectedContent:    c.notWant,
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			if c.check == nil {
				return
			}
			raw, _ := io.ReadAll(res.Body)
			c.check(t, app, res, string(raw))
		},
	}).Test(t)
}

func parseForm(text string) url.Values { return url.Values{"text": {text}} }

func count(re *regexp.Regexp, s string) int { return len(re.FindAllString(s, -1)) }

func TestParseRequiresSignIn(t *testing.T) {
	app, _, _ := newQuickAddApp(t, "rules", discardLogger())
	run(t, app, "unauth POST /parse", call{
		method: http.MethodPost, url: "/parse", form: parseForm("250 lunch"),
		status: http.StatusSeeOther,
		check: func(t testing.TB, _ *tests.TestApp, res *http.Response, _ string) {
			if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
				t.Errorf("Location = %q, want /login prefix", loc)
			}
		},
	})
}

func TestParseHTMXFragments(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	acc := user.GetString("account")
	foodID := getSeededCategoryID(t, app, acc, "Food & Dining")
	otherID := getSeededCategoryID(t, app, acc, "Other")

	t.Run("full phrase fills everything and highlights nothing", func(t *testing.T) {
		run(t, app, "full", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm(phraseFull),
			status: http.StatusOK,
			want: []string{
				`value="250.00"`,
				`<option value="` + foodID + `" selected>Food &amp; Dining</option>`,
				`value="2026-12-03"`,
				`<option value="cash" selected>`,
				`name="ai_source_text" value="` + phraseFull + `"`,
				`name="ai_confidence" value="100"`,
			},
			notWant: []string{`needs-attention`, `aria-invalid`, `form.check_this`, `Check this`, `<!doctype html>`},
			check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
				if !regexp.MustCompile(`(?s)id="note".*?value="lunch"`).MatchString(body) {
					t.Errorf("note not pre-filled with lunch:\n%s", body)
				}
				if n := count(autofocusRe, body); n != 1 {
					t.Errorf("autofocus count = %d, want 1", n)
				}
				if !regexp.MustCompile(`<button type="submit" autofocus>(?:<svg[^>]*>.*?</svg>)?Save</button>`).MatchString(body) {
					t.Errorf("Save button should hold autofocus when nothing is highlighted")
				}
			},
		})
	})

	t.Run("coffee highlights amount and category", func(t *testing.T) {
		run(t, app, "coffee", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm("coffee"),
			status:  http.StatusOK,
			want:    []string{`id="amount-check"`, `id="category-check"`, `Check this: not sure`, `name="ai_confidence" value="10"`},
			notWant: []string{`id="date-check"`, `id="payment-check"`, `Amount must`},
			check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
				if n := count(regexp.MustCompile(`needs-attention`), body); n != 2 {
					t.Errorf("needs-attention count = %d, want 2", n)
				}
				if n := count(regexp.MustCompile(`aria-invalid="true"`), body); n != 2 {
					t.Errorf("aria-invalid count = %d, want 2", n)
				}
				// Focus lands on the first highlighted field (amount), not the Save button.
				if !regexp.MustCompile(`(?s)id="amount".*?autofocus`).MatchString(body) {
					t.Errorf("autofocus should be on the amount field:\n%s", body)
				}
				if n := count(autofocusRe, body); n != 1 {
					t.Errorf("autofocus count = %d, want 1", n)
				}
				if !regexp.MustCompile(`(?s)id="amount".*?value="".*?aria-invalid`).MatchString(body) {
					t.Errorf("amount should be blank and highlighted")
				}
			},
		})
	})

	t.Run("two amounts highlight the amount only", func(t *testing.T) {
		run(t, app, "two amounts", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm("100 200 food lunch"),
			status:  http.StatusOK,
			want:    []string{`value="100.00"`, `id="amount-check"`},
			notWant: []string{`id="date-check"`},
		})
	})

	t.Run("other 75 resolves the Other category and leaves payment blank", func(t *testing.T) {
		run(t, app, "other 75", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm("other 75"),
			status:  http.StatusOK,
			want:    []string{`value="75.00"`, `<option value="` + otherID + `" selected>Other</option>`},
			notWant: []string{`id="category-check"`, `id="payment-check"`, `needs-attention`},
			check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
				pay := body[strings.Index(body, `id="payment_method"`):]
				pay = pay[:strings.Index(pay, `</select>`)]
				if strings.Contains(pay, "selected") {
					t.Errorf("payment must stay blank, got:\n%s", pay)
				}
			},
		})
	})

	t.Run("keyword category and relative date", func(t *testing.T) {
		run(t, app, "taxi", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm("transport 80 last friday"),
			status: http.StatusOK,
			want:   []string{`value="80.00"`, `value="2026-11-27"`},
		})
	})
}

func TestParsePlainPostRendersWholePage(t *testing.T) {
	app, _, tok := newQuickAddApp(t, "rules", discardLogger())
	run(t, app, "plain parse", call{
		method: http.MethodPost, url: "/parse", tok: tok, form: parseForm(phraseFull),
		status: http.StatusOK,
		want: []string{
			`<!doctype html>`,
			`id="quick-text"`,
			`value="` + phraseFull + `"`,
			`value="250.00"`,
			`value="2026-12-03"`,
			`name="ai_source_text"`,
		},
		check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
			if n := count(autofocusRe, body); n != 1 {
				t.Errorf("autofocus count = %d, want exactly 1", n)
			}
		},
	})
}

func TestParseTextTooLong(t *testing.T) {
	app, _, tok := newQuickAddApp(t, "rules", discardLogger())
	long := strings.Repeat("a", 501)

	run(t, app, "htmx too long", call{
		method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm(long),
		status:  http.StatusUnprocessableEntity,
		want:    []string{`hx-swap-oob="true"`, `Please keep it to 500 characters or fewer.`, `aria-invalid="true"`, `role="alert"`, `id="quick-text"`},
		notWant: []string{`id="amount"`, `<!doctype html>`},
		check: func(t testing.TB, _ *tests.TestApp, res *http.Response, _ string) {
			if got := res.Header.Get("HX-Reswap"); got != "none" {
				t.Errorf("HX-Reswap = %q, want none so the form region stays unchanged", got)
			}
		},
	})

	run(t, app, "plain too long", call{
		method: http.MethodPost, url: "/parse", tok: tok, form: parseForm(long),
		status: http.StatusUnprocessableEntity,
		want:   []string{`<!doctype html>`, `Please keep it to 500 characters or fewer.`, `id="amount"`},
		check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
			if n := count(autofocusRe, body); n != 1 {
				t.Errorf("autofocus count = %d, want exactly 1", n)
			}
		},
	})
}

func TestParseUsesOnlyTheCallersCategories(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	accA := user.GetString("account")
	foodA := getSeededCategoryID(t, app, accA, "Food & Dining")

	accB, tokB := createSecondAccountUser(t, app)
	catCol, _ := app.FindCollectionByNameOrId("categories")
	courtB := core.NewRecord(catCol)
	courtB.Set("account", accB)
	courtB.Set("name", "Food Court")
	if err := app.Save(courtB); err != nil {
		t.Fatalf("save account B category failed: %v", err)
	}

	run(t, app, "account B resolves its own category", call{
		method: http.MethodPost, url: "/parse", tok: tokB, htmx: true, form: parseForm("#food 50"),
		status:  http.StatusOK,
		want:    []string{`<option value="` + courtB.Id + `" selected>Food Court</option>`},
		notWant: []string{foodA, `Food &amp; Dining`, `Groceries`},
	})

	// Account A never sees account B's category.
	run(t, app, "account A does not see B", call{
		method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm("#food 50"),
		status:  http.StatusOK,
		want:    []string{`<option value="` + foodA + `" selected>`},
		notWant: []string{courtB.Id, `Food Court`},
	})

	// A second account with no food category leaves it unresolved and highlighted.
	snacks := core.NewRecord(catCol)
	snacks.Set("account", accB)
	snacks.Set("name", "Snacks")
	if err := app.Save(snacks); err != nil {
		t.Fatal(err)
	}
	if err := app.Delete(courtB); err != nil {
		t.Fatal(err)
	}
	run(t, app, "account B unresolved", call{
		method: http.MethodPost, url: "/parse", tok: tokB, htmx: true, form: parseForm("#food 50"),
		status:  http.StatusOK,
		want:    []string{`id="category-check"`},
		notWant: []string{foodA, `Food &amp; Dining`},
	})
}

func TestParseWritesNothing(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	acc := user.GetString("account")
	foodID := getSeededCategoryID(t, app, acc, "Food & Dining")
	svc := ledger.New(app, fixedNow().Location())
	for _, note := range []string{"one", "two"} {
		if _, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
			Amount: "10", CategoryID: foodID, OccurredOn: "2026-12-01", Note: note,
		}); err != nil {
			t.Fatalf("seed entry failed: %v", err)
		}
	}

	phrases := []string{phraseFull, "coffee", "100 200 lunch", "other 75", "", strings.Repeat("a", 501)}
	for _, htmx := range []bool{true, false} {
		for _, p := range phrases {
			before, err := app.CountRecords("ledger_entries")
			if err != nil {
				t.Fatal(err)
			}
			status := http.StatusOK
			if len(p) > 500 {
				status = http.StatusUnprocessableEntity
			}
			run(t, app, "parse "+p[:min(len(p), 12)], call{
				method: http.MethodPost, url: "/parse", tok: tok, htmx: htmx, form: parseForm(p), status: status,
			})
			after, err := app.CountRecords("ledger_entries")
			if err != nil {
				t.Fatal(err)
			}
			if before != after {
				t.Errorf("POST /parse changed ledger_entries rows: before=%d after=%d (htmx=%v, text=%.12q)", before, after, htmx, p)
			}
			t.Logf("ledger_entries rows before=%d after=%d (htmx=%v, text=%.12q)", before, after, htmx, p)
		}
	}
}

func TestQuickAddHiddenWhenParsingDisabled(t *testing.T) {
	for _, mode := range []string{"none", "local", "cloud"} {
		t.Run(mode, func(t *testing.T) {
			var logs bytes.Buffer
			app, _, tok := newQuickAddApp(t, mode, slog.New(slog.NewJSONHandler(&logs, nil)))

			run(t, app, "GET /add "+mode, call{
				method: http.MethodGet, url: "/add", tok: tok, status: http.StatusOK,
				want:    []string{`id="amount"`},
				notWant: []string{`quick-text`, `/static/quickadd.js`, `action="/parse"`},
				check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
					if n := count(autofocusRe, body); n != 1 {
						t.Errorf("autofocus count = %d, want 1 (amount)", n)
					}
					if !regexp.MustCompile(`(?s)id="amount".*?autofocus`).MatchString(body) {
						t.Errorf("amount must keep autofocus when quick-add is off")
					}
				},
			})

			run(t, app, "htmx parse "+mode, call{
				method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm(phraseFull),
				status:  http.StatusOK,
				want:    []string{`id="amount"`, `value=""`},
				notWant: []string{`ai_source_text`, `needs-attention`, `250.00`},
			})

			run(t, app, "plain parse "+mode, call{
				method: http.MethodPost, url: "/parse", tok: tok, form: parseForm(phraseFull),
				status: http.StatusSeeOther,
				check: func(t testing.TB, _ *tests.TestApp, res *http.Response, _ string) {
					if loc := res.Header.Get("Location"); loc != "/add" {
						t.Errorf("Location = %q, want /add", loc)
					}
				},
			})

			warnings := strings.Count(logs.String(), `"level":"WARN"`)
			want := 0
			if mode != "none" {
				want = 1
			}
			// Three scenarios built three routers from one OnServe hook each; count per router.
			if warnings != want*3 {
				t.Errorf("startup warnings = %d, want %d (one per registration): %s", warnings, want*3, logs.String())
			}
		})
	}
}

func TestAIModeFromConfigReachesUI(t *testing.T) {
	for _, mode := range []string{"rules", "none", "local", "cloud"} {
		t.Run(mode, func(t *testing.T) {
			app, err := tests.NewTestApp(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			cfg := testConfig()
			cfg.AIMode = mode
			server.Register(app, cfg, discardLogger())
			if err := seed.Run(app, cfg, discardLogger()); err != nil {
				t.Fatal(err)
			}
			user, _ := app.FindAuthRecordByEmail("users", cfg.UserEmail)
			tok, _ := user.NewAuthToken()
			c := call{method: http.MethodGet, url: "/add", tok: tok, status: http.StatusOK}
			if mode == "rules" {
				c.want = []string{`id="quick-text"`, `/static/quickadd.js`}
			} else {
				c.notWant = []string{`quick-text`}
			}
			run(t, app, "config "+mode, c)
		})
	}
}

func TestAddPageHasExactlyOneAutofocus(t *testing.T) {
	app, _, tok := newQuickAddApp(t, "rules", discardLogger())
	run(t, app, "GET /add", call{
		method: http.MethodGet, url: "/add", tok: tok, status: http.StatusOK,
		want: []string{`id="quick-text"`, `maxlength="500"`, `autocomplete="off"`, `action="/parse"`, `hx-post="/parse"`,
			`hx-target="#expense-form-wrap"`, `placeholder="250 lunch #food ^yesterday @cash"`, `role="combobox"`,
			`aria-controls="quick-suggest"`, `aria-expanded="false"`, `role="listbox"`, `/static/quickadd.js`,
			`Tokens: #category ^date @payment &#43;tag ~project`, `Fill the form`},
		check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
			if n := count(autofocusRe, body); n != 1 {
				t.Errorf("autofocus count = %d, want 1", n)
			}
			if !regexp.MustCompile(`(?s)id="quick-text".*?autofocus`).MatchString(body) {
				t.Errorf("quick-add input must hold the autofocus")
			}
			if regexp.MustCompile(`(?s)id="amount"[^>]*autofocus`).MatchString(body) {
				t.Errorf("amount must not autofocus when quick-add exists")
			}
			if !regexp.MustCompile(`data-categories="\[[^"]*Food &amp; Dining`).MatchString(strings.ReplaceAll(body, "&#34;", `"`)) &&
				!strings.Contains(body, `Food \u0026 Dining`) {
				t.Errorf("data-categories should list the account's categories")
			}
		},
	})
}

func TestNewTemplatesAreCSPSafe(t *testing.T) {
	for _, name := range []string{
		"templates/pages/add.html",
		"templates/partials/quick_add_form.html",
		"templates/partials/expense_form.html",
	} {
		raw, err := fs.ReadFile(web.Templates, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		s := string(raw)
		for _, bad := range []string{"hx-on", "hx-vals", "hx-ext", "javascript:", "style=", "<style", "onclick=", "onchange=", "onsubmit=", "oninput=", "onkeydown="} {
			if strings.Contains(s, bad) {
				t.Errorf("%s contains %q", name, bad)
			}
		}
		if regexp.MustCompile(`<script(?:\s[^>]*)?>`).FindAllString(s, -1) != nil {
			for _, m := range regexp.MustCompile(`<script(?:\s[^>]*)?>`).FindAllString(s, -1) {
				if !strings.Contains(m, `src="/static/`) && !strings.Contains(m, `src="{{ asset "`) {
					t.Errorf("%s has an inline script tag: %s", name, m)
				}
			}
		}
	}

	app, _, tok := newQuickAddApp(t, "rules", discardLogger())
	run(t, app, "rendered add page", call{
		method: http.MethodGet, url: "/add", tok: tok, status: http.StatusOK,
		check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
			if regexp.MustCompile(`\son[a-z]+=`).MatchString(body) || strings.Contains(body, " hx-on") || strings.Contains(body, "style=") {
				t.Errorf("rendered /add has inline handlers or styles")
			}
			if regexp.MustCompile(`<script(?:\s[^>]*)?>`).FindAllString(body, -1) == nil {
				return
			}
			for _, m := range regexp.MustCompile(`<script(?:\s[^>]*)?>`).FindAllString(body, -1) {
				if !strings.Contains(m, `src="/static/`) && !strings.Contains(m, `src="{{ asset "`) {
					t.Errorf("inline script tag: %s", m)
				}
			}
		},
	})
}

// savedEntry returns the single newest ledger entry record.
func newestEntry(t testing.TB, app core.App) *core.Record {
	t.Helper()
	recs, err := app.FindRecordsByFilter("ledger_entries", "id != ''", "-created", 1, 0)
	if err != nil || len(recs) == 0 {
		t.Fatalf("find newest entry failed: %v", err)
	}
	return recs[0]
}

var hiddenRe = regexp.MustCompile(`name="(ai_source_text|ai_confidence)" value="([^"]*)"`)

func TestSaveAfterParseStoresAIFields(t *testing.T) {
	app, _, tok := newQuickAddApp(t, "rules", discardLogger())

	var saveForm url.Values
	run(t, app, "parse", call{
		method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm(phraseFull),
		status: http.StatusOK,
		check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
			saveForm = url.Values{}
			for _, m := range hiddenRe.FindAllStringSubmatch(body, -1) {
				saveForm.Set(m[1], m[2])
			}
			for name, re := range map[string]string{
				"amount":         `(?s)id="amount".*?value="([^"]*)"`,
				"occurred_on":    `id="occurred_on"[^>]*?value="([^"]*)"`,
				"category_id":    `<option value="([^"]+)" selected>Food`,
				"payment_method": `<option value="([^"]+)" selected>Cash`,
			} {
				if m := regexp.MustCompile(re).FindStringSubmatch(body); m != nil {
					saveForm.Set(name, m[1])
				}
			}
			saveForm.Set("note", "lunch")
		},
	})
	if saveForm.Get("ai_source_text") != phraseFull || saveForm.Get("ai_confidence") != "100" {
		t.Fatalf("hidden fields not found in parse response: %v", saveForm)
	}

	run(t, app, "save", call{
		method: http.MethodPost, url: "/expenses", tok: tok, htmx: true, form: saveForm,
		status: http.StatusOK,
		want: []string{
			`id="quick-add"`, `hx-swap-oob="true"`, `id="quick-text"`, `Saved: ₹250`,
		},
		check: func(t testing.TB, app *tests.TestApp, _ *http.Response, body string) {
			rec := newestEntry(t, app)
			if got := rec.GetString("ai_source_text"); got != phraseFull {
				t.Errorf("ai_source_text = %q, want %q", got, phraseFull)
			}
			if got := rec.GetFloat("ai_confidence"); got != 1 {
				t.Errorf("ai_confidence = %v, want 1", got)
			}
			if got := rec.GetString("source"); got != "manual" {
				t.Errorf("source = %q, want manual", got)
			}
			// Focus returns to the quick-add box: the OOB form holds the only autofocus.
			if n := count(autofocusRe, body); n != 1 {
				t.Errorf("autofocus count in save response = %d, want 1", n)
			}
			if !regexp.MustCompile(`(?s)id="quick-text".*?autofocus`).MatchString(body) {
				t.Errorf("quick-add input should hold the autofocus after save")
			}
			if strings.Contains(body, "ai_source_text") {
				t.Errorf("fresh form after save must not carry the hidden ai inputs")
			}
		},
	})
}

func TestManualSaveLeavesAIFieldsEmpty(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	foodID := getSeededCategoryID(t, app, user.GetString("account"), "Food & Dining")
	run(t, app, "manual save", call{
		method: http.MethodPost, url: "/expenses", tok: tok, htmx: true,
		form:   url.Values{"amount": {"99"}, "category_id": {foodID}, "occurred_on": {"2026-12-04"}},
		status: http.StatusOK,
		check: func(t testing.TB, app *tests.TestApp, _ *http.Response, _ string) {
			rec := newestEntry(t, app)
			if rec.GetString("ai_source_text") != "" || rec.GetFloat("ai_confidence") != 0 {
				t.Errorf("manual save stored ai fields: %q %v", rec.GetString("ai_source_text"), rec.GetFloat("ai_confidence"))
			}
		},
	})
}

func TestUntrustedAIMetadataIsHandledQuietly(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	foodID := getSeededCategoryID(t, app, user.GetString("account"), "Food & Dining")

	cases := []struct {
		name     string
		text     string
		conf     string
		wantText string
		wantConf float64
	}{
		{"conf -5 ignored", "250 lunch", "-5", "250 lunch", 0},
		{"conf 101 ignored", "250 lunch", "101", "250 lunch", 0},
		{"conf abc ignored", "250 lunch", "abc", "250 lunch", 0},
		{"conf empty ignored", "250 lunch", "", "250 lunch", 0},
		{"conf 100 valid", "250 lunch", "100", "250 lunch", 1},
		{"501 rune text ignored", strings.Repeat("é", 501), "80", "", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run(t, app, tc.name, call{
				method: http.MethodPost, url: "/expenses", tok: tok, htmx: true,
				form: url.Values{
					"amount": {"10"}, "category_id": {foodID}, "occurred_on": {"2026-12-04"},
					"ai_source_text": {tc.text}, "ai_confidence": {tc.conf},
				},
				status: http.StatusOK,
				check: func(t testing.TB, app *tests.TestApp, _ *http.Response, _ string) {
					rec := newestEntry(t, app)
					if got := rec.GetString("ai_source_text"); got != tc.wantText {
						t.Errorf("ai_source_text = %q, want %q", got, tc.wantText)
					}
					if got := rec.GetFloat("ai_confidence"); got != tc.wantConf {
						t.Errorf("ai_confidence = %v, want %v", got, tc.wantConf)
					}
				},
			})
		})
	}
}

func TestEditDoesNotChangeAIFields(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	acc := user.GetString("account")
	foodID := getSeededCategoryID(t, app, acc, "Food & Dining")
	e, err := ledger.New(app, fixedNow().Location()).Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "250", CategoryID: foodID, OccurredOn: "2026-12-03",
		AISourceText: "250 lunch", AIConfidencePct: 80,
	})
	if err != nil {
		t.Fatal(err)
	}
	run(t, app, "edit", call{
		method: http.MethodPut, url: "/expenses/" + e.ID, tok: tok, htmx: true,
		form: url.Values{
			"amount": {"300"}, "category_id": {foodID}, "occurred_on": {"2026-12-03"},
			"ai_source_text": {"hijacked"}, "ai_confidence": {"5"},
		},
		status: http.StatusOK,
		check: func(t testing.TB, app *tests.TestApp, _ *http.Response, _ string) {
			rec, err := app.FindRecordById("ledger_entries", e.ID)
			if err != nil {
				t.Fatal(err)
			}
			if rec.GetInt("amount_minor") != 30000 {
				t.Errorf("amount not updated: %d", rec.GetInt("amount_minor"))
			}
			if rec.GetString("ai_source_text") != "250 lunch" || rec.GetFloat("ai_confidence") != 0.8 {
				t.Errorf("edit changed ai fields: %q %v", rec.GetString("ai_source_text"), rec.GetFloat("ai_confidence"))
			}
		},
	})
}

func TestValidationFailureKeepsHiddenAIInputs(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	foodID := getSeededCategoryID(t, app, user.GetString("account"), "Food & Dining")
	form := url.Values{
		"amount": {"12.345"}, "category_id": {foodID}, "occurred_on": {"2026-12-04"},
		"ai_source_text": {phraseFull}, "ai_confidence": {"100"},
	}

	run(t, app, "htmx 422", call{
		method: http.MethodPost, url: "/expenses", tok: tok, htmx: true, form: form,
		status: http.StatusUnprocessableEntity,
		want: []string{
			`name="ai_source_text" value="` + phraseFull + `"`, `name="ai_confidence" value="100"`,
			`Use at most 2 decimal places.`,
		},
		check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
			if n := count(autofocusRe, body); n != 1 {
				t.Errorf("autofocus count = %d, want 1", n)
			}
		},
	})

	run(t, app, "plain 422", call{
		method: http.MethodPost, url: "/expenses", tok: tok, form: form,
		status: http.StatusUnprocessableEntity,
		want: []string{
			`<!doctype html>`, `name="ai_source_text" value="` + phraseFull + `"`, `name="ai_confidence" value="100"`,
		},
		check: func(t testing.TB, app *tests.TestApp, _ *http.Response, body string) {
			if n := count(autofocusRe, body); n != 1 {
				t.Errorf("autofocus count = %d, want exactly 1 on the full page", n)
			}
			if n, _ := app.CountRecords("ledger_entries"); n != 0 {
				t.Errorf("failed save wrote %d rows", n)
			}
		},
	})
}

func TestSaveWithQuickAddDisabledIsUnchanged(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "none", discardLogger())
	foodID := getSeededCategoryID(t, app, user.GetString("account"), "Food & Dining")
	run(t, app, "save in none mode", call{
		method: http.MethodPost, url: "/expenses", tok: tok, htmx: true,
		form:    url.Values{"amount": {"99"}, "category_id": {foodID}, "occurred_on": {"2026-12-04"}},
		status:  http.StatusOK,
		notWant: []string{`quick-text`, `id="quick-add"`},
		check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
			if n := count(autofocusRe, body); n != 1 || !regexp.MustCompile(`(?s)id="amount".*?autofocus`).MatchString(body) {
				t.Errorf("amount should keep the single autofocus when quick-add is disabled")
			}
		},
	})
}

func TestParseTagTokens(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	accA := user.GetString("account")
	svc := ledger.New(app, fixedNow().Location())

	// Create one existing tag "Office" in account A and a different-cased tag "personal" in account B.
	if _, err := svc.CreateTag(context.Background(), accA, "Office"); err != nil {
		t.Fatalf("CreateTag Office: %v", err)
	}
	accB, _ := createSecondAccountUser(t, app)
	if _, err := svc.CreateTag(context.Background(), accB, "Personal"); err != nil {
		t.Fatalf("CreateTag Personal in account B: %v", err)
	}

	tagsBefore, err := app.CountRecords("tags")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("htmx parse pre-fills Tags field and writes nothing before Save", func(t *testing.T) {
		var saveForm url.Values
		run(t, app, "parse +tags", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true,
			form:   parseForm("250 taxi #transport +office +trip +personal"),
			status: http.StatusOK,
			want: []string{
				`value="250.00"`,
				`value="Office, trip, personal"`,
			},
			notWant: []string{`Personal`, `needs-attention`},
			check: func(t testing.TB, app *tests.TestApp, _ *http.Response, body string) {
				if n, _ := app.CountRecords("tags"); n != tagsBefore {
					t.Errorf("POST /parse created tags before Save: got %d, want %d", n, tagsBefore)
				}
				if n, _ := app.CountRecords("ledger_entries"); n != 0 {
					t.Errorf("POST /parse created ledger_entries: got %d, want 0", n)
				}
				if !regexp.MustCompile(`(?s)id="note".*?value="taxi"`).MatchString(body) {
					t.Errorf("note should be stripped of +tags, got:\n%s", body)
				}
				if !regexp.MustCompile(`(?s)id="tags".*?value="Office, trip, personal"`).MatchString(body) {
					t.Errorf("tags input not pre-filled:\n%s", body)
				}
				saveForm = url.Values{}
				for _, m := range hiddenRe.FindAllStringSubmatch(body, -1) {
					saveForm.Set(m[1], m[2])
				}
				for name, re := range map[string]string{
					"amount":      `(?s)id="amount".*?value="([^"]*)"`,
					"occurred_on": `id="occurred_on"[^>]*?value="([^"]*)"`,
					"category_id": `<option value="([^"]+)" selected>Transport`,
					"tags":        `(?s)id="tags".*?value="([^"]*)"`,
				} {
					if m := regexp.MustCompile(re).FindStringSubmatch(body); m != nil {
						saveForm.Set(name, m[1])
					}
				}
				saveForm.Set("note", "taxi")
			},
		})

		// Confirming with Save creates the unknown tags in the entry's transaction.
		run(t, app, "save pre-filled tags", call{
			method: http.MethodPost, url: "/expenses", tok: tok, htmx: true, form: saveForm,
			status: http.StatusOK,
			want:   []string{`Office`, `trip`, `personal`},
			check: func(t testing.TB, app *tests.TestApp, _ *http.Response, _ string) {
				rec := newestEntry(t, app)
				gotTags := rec.GetStringSlice("tags")
				if len(gotTags) != 3 {
					t.Fatalf("saved entry tags = %v, want 3 tags", gotTags)
				}
				if n, _ := app.CountRecords("tags"); n != tagsBefore+2 {
					t.Errorf("tags count after Save = %d, want %d (Office reused, trip & personal created)", n, tagsBefore+2)
				}
			},
		})
	})

	t.Run("plain POST /parse pre-fills Tags and writes nothing", func(t *testing.T) {
		beforeTags, _ := app.CountRecords("tags")
		beforeEntries, _ := app.CountRecords("ledger_entries")
		run(t, app, "plain parse +tags", call{
			method: http.MethodPost, url: "/parse", tok: tok,
			form:   parseForm("120 +500 +newone +a +b +c +d +sixth"),
			status: http.StatusOK,
			want: []string{
				`<!doctype html>`,
				`value="120.00"`,
				`value="newone, a, b, c, d"`,
			},
			check: func(t testing.TB, app *tests.TestApp, _ *http.Response, body string) {
				if n, _ := app.CountRecords("tags"); n != beforeTags {
					t.Errorf("plain POST /parse created tags: got %d, want %d", n, beforeTags)
				}
				if n, _ := app.CountRecords("ledger_entries"); n != beforeEntries {
					t.Errorf("plain POST /parse created entries: got %d, want %d", n, beforeEntries)
				}
				if !regexp.MustCompile(`(?s)id="note".*?value="&#43;500 &#43;sixth"`).MatchString(body) {
					t.Errorf("note should retain +500 and +sixth:\n%s", body)
				}
			},
		})
	})

	t.Run("Tamil quick-add hint shows +tag and ~project", func(t *testing.T) {
		(&tests.ApiScenario{
			Name:   "GET /add in Tamil",
			Method: http.MethodGet,
			URL:    "/add",
			Headers: map[string]string{
				"Cookie": ui.SessionCookieName + "=" + tok + "; lang=ta",
			},
			ExpectedStatus: http.StatusOK,
			ExpectedContent: []string{
				`குறியீடுகள்: #category ^date @payment &#43;tag ~project`,
			},
			DisableTestAppCleanup: true,
			TestAppFactory:        func(testing.TB) *tests.TestApp { return app },
		}).Test(t)
	})

	t.Run("AI_MODE=none ignores +tag tokens and writes nothing", func(t *testing.T) {
		noneApp, _, noneTok := newQuickAddApp(t, "none", discardLogger())
		run(t, noneApp, "none mode parse +tags", call{
			method: http.MethodPost, url: "/parse", tok: noneTok, htmx: true,
			form:    parseForm("250 taxi +alpha +beta"),
			status:  http.StatusOK,
			want:    []string{`id="tags"`, `value=""`},
			notWant: []string{`alpha`, `beta`, `250.00`},
			check: func(t testing.TB, app *tests.TestApp, _ *http.Response, body string) {
				if n, _ := app.CountRecords("tags"); n != 0 {
					t.Errorf("none mode created tags: %d", n)
				}
				if !regexp.MustCompile(`(?s)id="tags".*?value=""`).MatchString(body) {
					t.Errorf("tags input should remain empty in none mode:\n%s", body)
				}
			},
		})
	})
}

package ui_test

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

// settled is a phrase that resolves everything except the project, so a
// project doubt is the only doubt on the form.
const settledPhrase = "250 lunch #food ^yesterday @cash"

var (
	projectSelectAutofocusRe = regexp.MustCompile(`(?s)<select\s+id="project_id"[^>]*?autofocus`)
	projectCheckRe           = regexp.MustCompile(`id="project-check"`)
	projectSelectBlockRe     = regexp.MustCompile(`(?s)<select\s+id="project_id".*?</select>`)
)

func selectedProject(id, name string) string {
	return `<option value="` + id + `" selected>` + name + `</option>`
}

func mustCreateProject(t testing.TB, svc *ledger.Service, accountID, name string) ledger.Project {
	t.Helper()
	p, err := svc.CreateProject(context.Background(), accountID, ledger.ProjectInput{Name: name})
	if err != nil {
		t.Fatalf("CreateProject %q: %v", name, err)
	}
	return p
}

func TestParseProjectToken(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	acc := user.GetString("account")
	svc := ledger.New(app, fixedNow().Location())

	kitchen := mustCreateProject(t, svc, acc, "Kitchen refresh")
	goaTrip := mustCreateProject(t, svc, acc, "Goa trip")
	goaWedding := mustCreateProject(t, svc, acc, "Goa wedding")
	momBirthday := mustCreateProject(t, svc, acc, "Mom's birthday")
	oldRoof := mustCreateProject(t, svc, acc, "Old roof")
	if _, err := svc.CloseProject(context.Background(), acc, oldRoof.ID); err != nil {
		t.Fatalf("CloseProject: %v", err)
	}

	// An account B project with the same name as one of A's must never be proposed to A.
	accB, tokB := createSecondAccountUser(t, app)
	kitchenB := mustCreateProject(t, svc, accB, "Kitchen refresh")
	bOnly := mustCreateProject(t, svc, accB, "Garage")

	noteIs := func(note string) *regexp.Regexp {
		return regexp.MustCompile(`(?s)id="note".*?value="` + regexp.QuoteMeta(note) + `"`)
	}

	t.Run("prefix match pre-selects the project and consumes the token", func(t *testing.T) {
		run(t, app, "~kitchen", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm("250 tiles ~kitchen"),
			status:  http.StatusOK,
			want:    []string{selectedProject(kitchen.ID, "Kitchen refresh")},
			notWant: []string{`id="project-check"`, kitchenB.ID},
			check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
				if !noteIs("tiles").MatchString(body) {
					t.Errorf("token should be removed from the note:\n%s", body)
				}
			},
		})
	})

	t.Run("exact name with dashes and underscores", func(t *testing.T) {
		for _, tk := range []string{"~Kitchen_refresh", "~kitchen-refresh"} {
			run(t, app, tk, call{
				method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm("250 tiles " + tk),
				status:  http.StatusOK,
				want:    []string{selectedProject(kitchen.ID, "Kitchen refresh")},
				notWant: []string{`id="project-check"`},
			})
		}
	})

	t.Run("name with an apostrophe is reachable", func(t *testing.T) {
		for _, tk := range []string{"~mom", "~mom-s-birthday"} {
			run(t, app, tk, call{
				method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm("250 gift " + tk),
				status:  http.StatusOK,
				want:    []string{`<option value="` + momBirthday.ID + `" selected>Mom&#39;s birthday</option>`},
				notWant: []string{`id="project-check"`},
			})
		}
		run(t, app, "~moms", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm(settledPhrase + " ~moms"),
			status: http.StatusOK,
			want:   []string{`id="project-check"`},
		})
	})

	t.Run("no match leaves None and focuses the project select", func(t *testing.T) {
		run(t, app, "~kit", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm(settledPhrase + " ~kit"),
			status: http.StatusOK,
			want: []string{`id="project-check"`, `aria-describedby="project-check"`, `Check this: not sure`,
				`<option value="">None</option>`},
			check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
				if strings.Contains(projectSelectBlockRe.FindString(body), " selected>") {
					t.Errorf("project select should stay on None:\n%s", body)
				}
				if !projectSelectAutofocusRe.MatchString(body) {
					t.Errorf("project select should hold the autofocus:\n%s", body)
				}
				if n := count(autofocusRe, body); n != 1 {
					t.Errorf("autofocus count = %d, want 1", n)
				}
				if n := count(projectCheckRe, body); n != 1 {
					t.Errorf("project-check ids = %d, want 1", n)
				}
			},
		})
	})

	t.Run("marker beats save but not an earlier doubt", func(t *testing.T) {
		run(t, app, "category doubt first", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm("250 tiles ~kit"),
			status: http.StatusOK,
			want:   []string{`id="category-check"`, `id="project-check"`},
			check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
				if projectSelectAutofocusRe.MatchString(body) {
					t.Errorf("category is in doubt first; project must not take the autofocus")
				}
				if n := count(autofocusRe, body); n != 1 {
					t.Errorf("autofocus count = %d, want 1", n)
				}
			},
		})
	})

	t.Run("a resolved project leaves the autofocus on Save", func(t *testing.T) {
		run(t, app, "settled", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm(settledPhrase + " ~kitchen"),
			status: http.StatusOK,
			want:   []string{selectedProject(kitchen.ID, "Kitchen refresh")},
			check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
				if n := count(autofocusRe, body); n != 1 {
					t.Errorf("autofocus count = %d, want 1", n)
				}
				if projectSelectAutofocusRe.MatchString(body) {
					t.Errorf("project select must not autofocus when resolved")
				}
			},
		})
	})

	t.Run("ambiguous prefix", func(t *testing.T) {
		run(t, app, "~goa", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm(settledPhrase + " ~goa"),
			status:  http.StatusOK,
			want:    []string{`id="project-check"`, `Goa trip`, `Goa wedding`},
			notWant: []string{selectedProject(goaTrip.ID, "Goa trip"), selectedProject(goaWedding.ID, "Goa wedding")},
		})
	})

	t.Run("closed project is never proposed", func(t *testing.T) {
		run(t, app, "~old-roof", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm(settledPhrase + " ~old-roof"),
			status:  http.StatusOK,
			want:    []string{`id="project-check"`},
			notWant: []string{oldRoof.ID, `Old roof`},
		})
	})

	t.Run("another account's project is never proposed", func(t *testing.T) {
		run(t, app, "A asks for B's Garage", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm(settledPhrase + " ~garage"),
			status:  http.StatusOK,
			want:    []string{`id="project-check"`},
			notWant: []string{bOnly.ID, `Garage`, kitchenB.ID},
		})
		run(t, app, "B resolves its own", call{
			method: http.MethodPost, url: "/parse", tok: tokB, htmx: true, form: parseForm("250 tiles ~kitchen"),
			status:  http.StatusOK,
			want:    []string{selectedProject(kitchenB.ID, "Kitchen refresh")},
			notWant: []string{kitchen.ID, `Goa`},
		})
	})

	t.Run("a second token stays in the note", func(t *testing.T) {
		run(t, app, "~kitchen ~goa", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm("250 tiles ~kitchen ~goa"),
			status: http.StatusOK,
			want:   []string{selectedProject(kitchen.ID, "Kitchen refresh")},
			check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
				if !noteIs("tiles ~goa").MatchString(body) {
					t.Errorf("second token should stay in the note:\n%s", body)
				}
			},
		})
	})

	t.Run("~250 and a lone ~ are ordinary text", func(t *testing.T) {
		run(t, app, "~250", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm("tiles ~250 ~"),
			status:  http.StatusOK,
			notWant: []string{`id="project-check"`},
			check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
				if !noteIs("tiles ~").MatchString(body) {
					t.Errorf("note should keep the lone ~ (and the ~250 is read as the amount, as before):\n%s", body)
				}
			},
		})
		run(t, app, "lone ~", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm("250 tiles ~"),
			status:  http.StatusOK,
			want:    []string{`value="250.00"`},
			notWant: []string{`id="project-check"`},
			check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
				if !noteIs("tiles ~").MatchString(body) {
					t.Errorf("note should read %q:\n%s", "tiles ~", body)
				}
			},
		})
	})

	t.Run("no-JS full page pre-selects too", func(t *testing.T) {
		run(t, app, "plain ~kitchen", call{
			method: http.MethodPost, url: "/parse", tok: tok, form: parseForm("250 tiles ~kitchen"),
			status: http.StatusOK,
			want:   []string{`<!doctype html>`, selectedProject(kitchen.ID, "Kitchen refresh")},
		})
		run(t, app, "plain ~kit", call{
			method: http.MethodPost, url: "/parse", tok: tok, form: parseForm(settledPhrase + " ~kit"),
			status: http.StatusOK,
			want:   []string{`<!doctype html>`, `id="project-check"`},
			check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
				if n := count(autofocusRe, body); n != 1 {
					t.Errorf("autofocus count = %d, want 1", n)
				}
				if !projectSelectAutofocusRe.MatchString(body) {
					t.Errorf("project select should hold the autofocus on the full page")
				}
			},
		})
	})

	t.Run("parse writes nothing", func(t *testing.T) {
		projBefore, _ := app.CountRecords("projects")
		entriesBefore, _ := app.CountRecords("ledger_entries")
		for _, htmx := range []bool{true, false} {
			for _, p := range []string{"250 tiles ~kitchen", "250 tiles ~brandnew", "250 tiles ~goa", "~"} {
				run(t, app, "write check "+p, call{
					method: http.MethodPost, url: "/parse", tok: tok, htmx: htmx, form: parseForm(p), status: http.StatusOK,
				})
			}
		}
		if n, _ := app.CountRecords("projects"); n != projBefore {
			t.Errorf("projects: before=%d after=%d", projBefore, n)
		}
		if n, _ := app.CountRecords("ledger_entries"); n != entriesBefore {
			t.Errorf("ledger_entries: before=%d after=%d", entriesBefore, n)
		}
	})

	t.Run("Save after a proposal stores the project", func(t *testing.T) {
		var saveForm url.Values
		run(t, app, "parse", call{
			method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm(settledPhrase + " ~kitchen"),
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
					"project_id":     `<option value="([^"]+)" selected>Kitchen refresh`,
				} {
					if m := regexp.MustCompile(re).FindStringSubmatch(body); m != nil {
						saveForm.Set(name, m[1])
					}
				}
				saveForm.Set("note", "lunch")
			},
		})
		if saveForm.Get("project_id") != kitchen.ID {
			t.Fatalf("project_id in the proposed form = %q, want %q", saveForm.Get("project_id"), kitchen.ID)
		}
		run(t, app, "save", call{
			method: http.MethodPost, url: "/expenses", tok: tok, htmx: true, form: saveForm,
			status: http.StatusOK,
			check: func(t testing.TB, app *tests.TestApp, _ *http.Response, _ string) {
				if got := newestEntry(t, app).GetString("project"); got != kitchen.ID {
					t.Errorf("saved entry project = %q, want %q", got, kitchen.ID)
				}
			},
		})
	})
}

func TestParseProjectTokenNoOpenProjects(t *testing.T) {
	app, _, tok := newQuickAddApp(t, "rules", discardLogger())
	run(t, app, "no projects", call{
		method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm(settledPhrase + " ~kitchen"),
		status: http.StatusOK,
		want:   []string{`id="project-check"`, `<option value="">None</option>`},
		check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
			if !projectSelectAutofocusRe.MatchString(body) {
				t.Errorf("project select should hold the autofocus")
			}
		},
	})
}

func TestParseProjectTokenTamil(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	svc := ledger.New(app, fixedNow().Location())
	p := mustCreateProject(t, svc, user.GetString("account"), "சமையலறை புதுப்பிப்பு")

	scenario := func(name, path, text string, want, notWant []string) {
		t.Helper()
		(&tests.ApiScenario{
			Name:   name,
			Method: http.MethodPost,
			URL:    path,
			Headers: map[string]string{
				"Cookie":       ui.SessionCookieName + "=" + tok + "; lang=ta",
				"Content-Type": formEnc,
				"HX-Request":   "true",
			},
			Body:                  strings.NewReader(parseForm(text).Encode()),
			ExpectedStatus:        http.StatusOK,
			ExpectedContent:       want,
			NotExpectedContent:    notWant,
			DisableTestAppCleanup: true,
			TestAppFactory:        func(testing.TB) *tests.TestApp { return app },
		}).Test(t)
	}
	scenario("tamil name matches its own full text", "/parse", "250 ~சமையலறை_புதுப்பிப்பு",
		[]string{selectedProject(p.ID, "சமையலறை புதுப்பிப்பு")}, []string{`id="project-check"`})
	scenario("tamil unresolved shows the Tamil marker", "/parse", settledPhrase+" ~kit",
		[]string{`id="project-check"`, `இதைச் சரிபார்க்கவும்: உறுதியாகத் தெரியவில்லை`}, nil)
}

func TestAddPageHintEnglishAndTamil(t *testing.T) {
	app, _, tok := newQuickAddApp(t, "rules", discardLogger())
	run(t, app, "english hint", call{
		method: http.MethodGet, url: "/add", tok: tok, status: http.StatusOK,
		want: []string{`Enter fills the form below. Tokens: #category ^date @payment &#43;tag ~project`},
	})
	(&tests.ApiScenario{
		Name:   "tamil hint",
		Method: http.MethodGet,
		URL:    "/add",
		Headers: map[string]string{
			"Cookie": ui.SessionCookieName + "=" + tok + "; lang=ta",
		},
		ExpectedStatus: http.StatusOK,
		ExpectedContent: []string{
			`Enter விசையை அழுத்தினால் கீழே உள்ள படிவம் நிரம்பும். குறியீடுகள்: #category ^date @payment &#43;tag ~project`,
		},
		NotExpectedContent:    []string{`Enter fills the form below`},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(testing.TB) *tests.TestApp { return app },
	}).Test(t)
}

func TestParseProjectTokenAIModeNone(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "none", discardLogger())
	svc := ledger.New(app, fixedNow().Location())
	p := mustCreateProject(t, svc, user.GetString("account"), "Kitchen refresh")
	run(t, app, "add page has no quick-add", call{
		method: http.MethodGet, url: "/add", tok: tok, status: http.StatusOK,
		notWant: []string{`quick-text`, `~project`},
	})
	run(t, app, "none mode parse ~kitchen", call{
		method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm("250 tiles ~kitchen"),
		status:  http.StatusOK,
		notWant: []string{selectedProject(p.ID, "Kitchen refresh"), `id="project-check"`, `250.00`},
		check: func(t testing.TB, app *tests.TestApp, _ *http.Response, _ string) {
			if n, _ := app.CountRecords("ledger_entries"); n != 0 {
				t.Errorf("ledger_entries = %d, want 0", n)
			}
		},
	})
}

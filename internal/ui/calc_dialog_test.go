package ui_test

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

var (
	calcOpenBtnRE  = regexp.MustCompile(`<button\b[^>]*\bdata-calc-open\b[^>]*>`)
	calcWrapRE     = regexp.MustCompile(`(?s)<div class="amount-input"[^>]*\bdata-calc\b[^>]*>.*?</div>`)
	calcAnnounceRE = regexp.MustCompile(`(?s)<div\b([^>]*\bid="calc-announce"[^>]*)>(.*?)</div>`)
)

func assertCalcAnnounceOutsideDialog(t testing.TB, body string) {
	t.Helper()
	if got := strings.Count(body, `id="calc-announce"`); got != 1 {
		t.Fatalf(`count of id="calc-announce" = %d, want 1`, got)
	}
	m := calcAnnounceRE.FindStringSubmatch(body)
	if m == nil {
		t.Fatal(`calc-announce <div> element not found`)
	}
	attrs, inner := m[1], m[2]
	if inner != "" {
		t.Errorf("calc-announce must be empty on load, got %q", inner)
	}
	for _, attr := range []string{
		`class="visually-hidden"`,
		`role="status"`,
		`aria-live="polite"`,
		`aria-atomic="true"`,
	} {
		if !strings.Contains(attrs, attr) {
			t.Errorf("calc-announce missing %s: %s", attr, attrs)
		}
	}
	announceIdx := strings.Index(body, `id="calc-announce"`)
	dialogIdx := strings.Index(body, `<dialog id="calc-dialog"`)
	if dialogIdx < 0 {
		t.Fatal(`<dialog id="calc-dialog" not found on signed-in page`)
	}
	if announceIdx >= dialogIdx {
		t.Errorf("calc-announce (index %d) must appear before <dialog id=\"calc-dialog\" (index %d)", announceIdx, dialogIdx)
	}
}

func assertOneCalcButtonInWrapper(t testing.TB, body, wantLabel string) {
	t.Helper()
	wraps := calcWrapRE.FindAllString(body, -1)
	if len(wraps) != 1 {
		t.Fatalf("found %d amount-input[data-calc] wrappers, want 1", len(wraps))
	}
	btns := calcOpenBtnRE.FindAllString(wraps[0], -1)
	if len(btns) != 1 {
		t.Fatalf("found %d data-calc-open buttons inside wrapper, want 1\nwrapper:\n%s", len(btns), wraps[0])
	}
	wantAria := fmt.Sprintf(`aria-label="%s"`, esc(wantLabel))
	if !strings.Contains(btns[0], wantAria) {
		t.Errorf("calc-open button missing %s: %s", wantAria, btns[0])
	}
	if !strings.Contains(btns[0], `class="calc-open"`) {
		t.Errorf("calc-open button missing class calc-open: %s", btns[0])
	}
	if !strings.Contains(btns[0], `aria-haspopup="dialog"`) {
		t.Errorf("calc-open button missing aria-haspopup=dialog: %s", btns[0])
	}
	if total := len(calcOpenBtnRE.FindAllString(body, -1)); total != 1 {
		t.Errorf("found %d total calc-open buttons on page/fragment, want 1", total)
	}
}

func assertNoCalcButton(t testing.TB, body, where string) {
	t.Helper()
	if n := len(calcOpenBtnRE.FindAllString(body, -1)); n != 0 {
		t.Errorf("%s must have no calc-open button, found %d", where, n)
	}
}

func TestCalcDialogAndButtons(t *testing.T) {
	e := newProjEnv(t)
	exp := e.addExpense("150.00", "")
	proj := e.createProject(ledger.ProjectInput{Name: "Trip", Budget: "5000.00"})
	bill, err := e.bsvc.Create(t.Context(), e.acc, bills.Input{
		Name:       "Internet",
		Amount:     "999.00",
		CategoryID: e.foodID(),
		Cycle:      bills.CycleMonthly,
		DueDate:    "2026-12-25",
	})
	if err != nil {
		t.Fatal(err)
	}

	calcKeys := []string{
		"calc.title",
		"calc.input_label",
		"calc.equals",
		"calc.use",
		"calc.add_working",
		"calc.close",
		"calc.clear",
		"calc.tape_label",
		"calc.hint",
		"error.note.too_long",
	}

	for _, lang := range []string{"en", "ta"} {
		t.Run(lang, func(t *testing.T) {
			tr := e.bundle.Translator(lang)
			cookie := calcCookie(e.tok, lang)

			// Presence on the five forms (Add, Edit page, inline edit, Add bill, Edit bill, Mark paid).
			presence := []struct {
				name    string
				path    string
				headers map[string]string
			}{
				{name: "Add", path: "/add"},
				{name: "Edit page", path: "/expenses/" + exp.ID + "/edit"},
				{name: "Inline edit", path: "/expenses/" + exp.ID + "/edit", headers: map[string]string{"HX-Request": "true"}},
				{name: "Add bill", path: "/bills"},
				{name: "Edit bill", path: "/bills/" + bill.ID + "/edit", headers: map[string]string{"HX-Request": "true"}},
				{name: "Mark paid", path: "/bills/" + bill.ID + "/pay", headers: map[string]string{"HX-Request": "true"}},
			}
			for _, tc := range presence {
				t.Run("present/"+tc.name, func(t *testing.T) {
					runLang(t, e.app, tc.name, langCall{
						method: http.MethodGet, url: tc.path, cookie: cookie, headers: tc.headers, status: http.StatusOK,
						check: func(t testing.TB, _ *http.Response, body string) {
							assertOneCalcButtonInWrapper(t, body, tr.T("calc.open"))
							if len(tc.headers) == 0 {
								assertCalcAnnounceOutsideDialog(t, body)
							}
						},
					})
				})
			}

			// Dialog present once on signed-in page with all calc strings and error.note.too_long.
			t.Run("dialog on signed-in page", func(t *testing.T) {
				runLang(t, e.app, "dialog on /add", langCall{
					method: http.MethodGet, url: "/add", cookie: cookie, status: http.StatusOK,
					check: func(t testing.TB, _ *http.Response, body string) {
						if got := strings.Count(body, `id="calc-dialog"`); got != 1 {
							t.Fatalf(`count of id="calc-dialog" = %d, want 1`, got)
						}
						assertCalcAnnounceOutsideDialog(t, body)
						idx := strings.Index(body, `<dialog id="calc-dialog"`)
						end := strings.Index(body[idx:], `</dialog>`)
						if end < 0 {
							t.Fatal("unclosed #calc-dialog")
						}
						dlg := body[idx : idx+end+len("</dialog>")]
						for _, k := range calcKeys {
							want := esc(tr.T(k))
							if !strings.Contains(dlg, want) {
								t.Errorf("dialog missing %s (%q)", k, want)
							}
						}
					},
				})
			})

			// Absence on Ledger filter, Categories, Projects, Project detail, and quick-add box.
			t.Run("absent on excluded areas", func(t *testing.T) {
				runLang(t, e.app, "Ledger filter", langCall{
					method: http.MethodGet, url: "/ledger", cookie: cookie, status: http.StatusOK,
					check: func(t testing.TB, _ *http.Response, body string) {
						assertNoCalcButton(t, body, "Ledger page")
						assertCalcAnnounceOutsideDialog(t, body)
					},
				})
				runLang(t, e.app, "Categories", langCall{
					method: http.MethodGet, url: "/categories", cookie: cookie, status: http.StatusOK,
					check: func(t testing.TB, _ *http.Response, body string) {
						assertNoCalcButton(t, body, "Categories page")
						assertCalcAnnounceOutsideDialog(t, body)
					},
				})
				runLang(t, e.app, "Projects", langCall{
					method: http.MethodGet, url: "/projects", cookie: cookie, status: http.StatusOK,
					check: func(t testing.TB, _ *http.Response, body string) {
						assertNoCalcButton(t, body, "Projects page")
						assertCalcAnnounceOutsideDialog(t, body)
					},
				})
				runLang(t, e.app, "Project detail", langCall{
					method: http.MethodGet, url: "/projects/" + proj.ID, cookie: cookie, status: http.StatusOK,
					check: func(t testing.TB, _ *http.Response, body string) {
						assertNoCalcButton(t, body, "Project detail page")
						assertCalcAnnounceOutsideDialog(t, body)
					},
				})
				runLang(t, e.app, "Quick-add box", langCall{
					method: http.MethodGet, url: "/add", cookie: cookie, status: http.StatusOK,
					check: func(t testing.TB, _ *http.Response, body string) {
						re := regexp.MustCompile(`(?s)<form[^>]*action="/parse"[^>]*>.*?</form>`)
						qa := re.FindString(body)
						if qa == "" {
							t.Fatal("quick-add form not found on /add")
						}
						assertNoCalcButton(t, qa, "quick-add form")
						assertCalcAnnounceOutsideDialog(t, body)
					},
				})
			})
		})
	}

	// Signed-out login page must not render #calc-dialog or any calc-open button.
	t.Run("signed-out login page", func(t *testing.T) {
		runLang(t, e.app, "GET /login", langCall{
			method: http.MethodGet, url: "/login", status: http.StatusOK,
			check: func(t testing.TB, _ *http.Response, body string) {
				mustNotContain(t, body, `id="calc-dialog"`, `id="calc-announce"`, "data-calc-open", "calc-open")
			},
		})
	})
}

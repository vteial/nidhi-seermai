package ui_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
	"github.com/vteial/nidhi-seermai/internal/seed"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

// dupEnv is a seeded app with a fixed clock (2026-12-10, IST) and a chosen AI mode.
type dupEnv struct {
	t      *testing.T
	app    *tests.TestApp
	lsvc   *ledger.Service
	bsvc   *bills.Service
	acc    string
	user   string
	tok    string
	food   string
	bundle *i18n.Bundle
}

func newDupEnv(t *testing.T, aiMode string) *dupEnv {
	t.Helper()
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := testConfig()
	if err := seed.Run(app, cfg, discardLogger()); err != nil {
		t.Fatal(err)
	}
	loc := ist(t)
	now := time.Date(2026, time.December, 10, 10, 0, 0, 0, loc)
	nowFn := func() time.Time { return now }
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		if err := ui.RegisterWithOptions(se.Router, ui.Options{Location: loc, AIMode: aiMode, Now: nowFn}, discardLogger()); err != nil {
			return err
		}
		return se.Next()
	})
	user, err := app.FindAuthRecordByEmail("users", cfg.UserEmail)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := user.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	acc := user.GetString("account")
	return &dupEnv{
		t: t, app: app, acc: acc, user: user.Id, tok: tok, bundle: bundle,
		lsvc: ledger.New(app, loc).WithNow(nowFn),
		bsvc: bills.New(app, loc, nowFn),
		food: getSeededCategoryID(t, app, acc, "Food & Dining"),
	}
}

func (d *dupEnv) tr(lang string) *i18n.Translator { return d.bundle.Translator(lang) }

func (d *dupEnv) get(lang, path string, headers map[string]string, status int, check func(t testing.TB, body string)) {
	d.t.Helper()
	d.do(lang, http.MethodGet, path, nil, headers, status, check)
}

func (d *dupEnv) do(lang, method, path string, form url.Values, headers map[string]string, status int, check func(t testing.TB, body string)) {
	d.t.Helper()
	c := langCall{method: method, url: path, status: status, cookie: ui.SessionCookieName + "=" + d.tok + "; lang=" + lang, form: form, headers: headers}
	if check != nil {
		c.check = func(t testing.TB, _ *http.Response, body string) { check(t, body) }
	}
	runLang(d.t, d.app, lang+" "+method+" "+path, c)
}

func (d *dupEnv) entry(in ledger.Input) ledger.Entry {
	d.t.Helper()
	if in.CategoryID == "" {
		in.CategoryID = d.food
	}
	e, err := d.lsvc.Create(d.t.Context(), d.acc, d.user, in)
	if err != nil {
		d.t.Fatalf("create entry: %v", err)
	}
	return e
}

func (d *dupEnv) counts() [3]int {
	d.t.Helper()
	var out [3]int
	for i, col := range []string{"ledger_entries", "tags", "projects"} {
		n, err := d.app.CountRecords(col)
		if err != nil {
			d.t.Fatal(err)
		}
		out[i] = int(n)
	}
	return out
}

// recordJSON returns the full stored record, including its updated timestamp.
func (d *dupEnv) recordJSON(id string) string {
	d.t.Helper()
	rec, err := d.app.FindRecordById("ledger_entries", id)
	if err != nil {
		d.t.Fatal(err)
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		d.t.Fatal(err)
	}
	return string(raw)
}

var dupAutofocusRe = regexp.MustCompile(`\sautofocus[\s>]`)

func inputTag(t testing.TB, body, id string) string {
	t.Helper()
	re := regexp.MustCompile(`(?s)<input\s[^>]*?id="` + regexp.QuoteMeta(id) + `"[^>]*>`)
	m := re.FindString(body)
	if m == "" {
		t.Fatalf("input #%s not found", id)
	}
	return m
}

func countAutofocus(body string) int { return len(dupAutofocusRe.FindAllString(body, -1)) }

func formWrap(t testing.TB, body string) string {
	t.Helper()
	i := strings.Index(body, `id="expense-form-wrap"`)
	j := strings.Index(body, `class="recent-section"`)
	if i < 0 || j < i {
		t.Fatalf("expense form wrap not found")
	}
	return body[i:j]
}

var dupInputTagRe = regexp.MustCompile(`(?s)<input\b[^>]*>`)

func amountInputIsEmpty(body string) error {
	for _, tag := range dupInputTagRe.FindAllString(body, -1) {
		if regexp.MustCompile(`\bid="amount"`).MatchString(tag) {
			value := regexp.MustCompile(`\bvalue="([^"]*)"`).FindStringSubmatch(tag)
			if value == nil {
				return fmt.Errorf("amount input has no value attribute: %s", tag)
			}
			if value[1] != "" {
				return fmt.Errorf("amount input value = %q, want empty", value[1])
			}
			return nil
		}
	}
	return fmt.Errorf("amount input not found")
}

func TestAmountInputIsEmpty(t *testing.T) {
	t.Run("ids ignored", func(t *testing.T) {
		html := `<form id="draft-555-777"><input id="draft-555" value="555"><input id="amount" name="amount" type="text" value=""></form>`
		if err := amountInputIsEmpty(html); err != nil {
			t.Fatalf("ids containing 555 and 777 should not affect amount check: %v", err)
		}
	})
	t.Run("555 leaked", func(t *testing.T) {
		html := `<form><input id="amount" name="amount" type="text" value="555.00"></form>`
		if err := amountInputIsEmpty(html); err == nil {
			t.Errorf("amountInputIsEmpty(%q) = nil, want failure", html)
		}
	})
	t.Run("777 leaked", func(t *testing.T) {
		html := `<form><input id="amount" name="amount" type="text" value="777.00"></form>`
		if err := amountInputIsEmpty(html); err == nil {
			t.Errorf("amountInputIsEmpty(%q) = nil, want failure", html)
		}
	})
	t.Run("amount missing", func(t *testing.T) {
		if err := amountInputIsEmpty(`<form><input id="note" value=""></form>`); err == nil {
			t.Error("amountInputIsEmpty without amount input = nil, want failure")
		}
	})
}

func assertBlankAdd(t testing.TB, d *dupEnv, body, echoed string) {
	t.Helper()
	en := d.tr("en")
	mustNotContain(t, body, esc(en.T("add.duplicate_hint")), "data-select-on-load", "Check this")
	if echoed != "" {
		mustNotContain(t, body, echoed)
	}
	form := formWrap(t, body)
	mustContain(t, form, `id="amount"`, `value="2026-12-10"`)
	if tag := inputTag(t, form, "amount"); !strings.Contains(tag, `value=""`) {
		t.Errorf("amount not blank: %s", tag)
	}
	mustNotContain(t, form, `selected`)
}

func TestDuplicatePrefillsFromEntry(t *testing.T) {
	d := newDupEnv(t, "rules")
	proj, err := d.lsvc.CreateProject(t.Context(), d.acc, ledger.ProjectInput{Name: "Garden"})
	if err != nil {
		t.Fatal(err)
	}
	src := d.entry(ledger.Input{
		Amount: "1234.50", OccurredOn: "2026-12-03", Note: "EB bill & more", PaymentMethod: "upi",
		Tags: []string{"Travel", "work"}, ProjectID: proj.ID,
	})
	for _, lang := range []string{"en", "ta"} {
		tr := d.tr(lang)
		d.get(lang, "/add?from="+src.ID, nil, http.StatusOK, func(t testing.TB, body string) {
			form := formWrap(t, body)
			mustContain(t, form,
				`value="1234.50"`,
				`value="EB bill &amp; more"`,
				`<option value="`+d.food+`" selected>`,
				`<option value="upi" selected>`,
				`value="Travel, work"`,
				`<option value="`+proj.ID+`" selected>Garden</option>`,
				`value="2026-12-10"`,
				esc(tr.T("add.duplicate_hint")),
			)
			mustNotContain(t, form, `value="2026-12-03"`, "Check this", esc(tr.T("form.check_this")), "aria-invalid")
			// The receipt field stays empty.
			if tag := inputTag(t, form, "receipt"); strings.Contains(tag, "value=") {
				t.Errorf("receipt input carries a value: %s", tag)
			}
			// The amount takes the one autofocus and is selected on load.
			if got := countAutofocus(body); got != 1 {
				t.Errorf("autofocus count = %d, want 1", got)
			}
			if tag := inputTag(t, form, "amount"); !strings.Contains(tag, "autofocus") || !strings.Contains(tag, "data-select-on-load") {
				t.Errorf("amount lacks autofocus or data-select-on-load: %s", tag)
			}
			if strings.Count(body, "data-select-on-load") != 1 {
				t.Errorf("data-select-on-load count = %d, want 1", strings.Count(body, "data-select-on-load"))
			}
			// The quick-add box is present, empty and not focused.
			if tag := inputTag(t, body, "quick-text"); strings.Contains(tag, "autofocus") || !strings.Contains(tag, `value=""`) {
				t.Errorf("quick-text should be empty and unfocused: %s", tag)
			}
			// The hint sits above the fields, inside the form wrap.
			if strings.Index(form, esc(tr.T("add.duplicate_hint"))) > strings.Index(form, `id="amount"`) {
				t.Error("hint should come before the amount field")
			}
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}
}

func TestDuplicateParserOffWorksTheSame(t *testing.T) {
	d := newDupEnv(t, "none")
	src := d.entry(ledger.Input{Amount: "80", OccurredOn: "2026-12-03", Note: "tea"})
	d.get("en", "/add?from="+src.ID, nil, http.StatusOK, func(t testing.TB, body string) {
		mustContain(t, formWrap(t, body), `value="80.00"`, `value="tea"`, `value="2026-12-10"`, "data-select-on-load")
		mustNotContain(t, body, `id="quick-text"`)
		if got := countAutofocus(body); got != 1 {
			t.Errorf("autofocus count = %d, want 1", got)
		}
	})
}

func TestDuplicateHintAndSelectOnlyWhenDuplicating(t *testing.T) {
	for _, mode := range []string{"rules", "none"} {
		d := newDupEnv(t, mode)
		src := d.entry(ledger.Input{Amount: "80", OccurredOn: "2026-12-03"})
		hint := esc(d.tr("en").T("add.duplicate_hint"))
		for _, path := range []string{"/add", "/add?from=", "/add?from=%20", "/add?from=" + src.ID + "x"} {
			d.get("en", path, nil, http.StatusOK, func(t testing.TB, body string) {
				mustNotContain(t, body, hint, "data-select-on-load")
				want := 1
				if got := countAutofocus(body); got != want {
					t.Errorf("%s mode %s: autofocus = %d, want %d", path, mode, got, want)
				}
			})
		}
		// A failed Save re-renders the form without the hint and keeps the typed values.
		form := url.Values{"amount": {"12.345"}, "category_id": {d.food}, "occurred_on": {"2026-12-10"}, "note": {"keep me"}}
		d.do("en", http.MethodPost, "/expenses", form, map[string]string{"HX-Request": "true"}, http.StatusUnprocessableEntity, func(t testing.TB, body string) {
			mustContain(t, body, `value="12.345"`, `value="keep me"`)
			mustNotContain(t, body, hint, "data-select-on-load")
			if got := countAutofocus(body); got != 1 {
				t.Errorf("failed save: autofocus = %d, want 1", got)
			}
		})
		// A saved htmx response swaps in a fresh form with no hint.
		form.Set("amount", "12.50")
		d.do("en", http.MethodPost, "/expenses", form, map[string]string{"HX-Request": "true"}, http.StatusOK, func(t testing.TB, body string) {
			mustNotContain(t, body, hint, "data-select-on-load")
		})
	}
}

func TestDuplicateInvalidSourcesGiveBlankForm(t *testing.T) {
	d := newDupEnv(t, "rules")
	foreignAcc, _ := createSecondAccountUser(t, d.app)
	flsvc := ledger.New(d.app, ist(t))
	fcatRec, err := flsvc.CreateCategory(t.Context(), foreignAcc, "Foreign Food")
	if err != nil {
		t.Fatal(err)
	}
	fcat := fcatRec.ID
	foreignProj, err := flsvc.CreateProject(t.Context(), foreignAcc, ledger.ProjectInput{Name: "Foreign Secret Project"})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := flsvc.Create(t.Context(), foreignAcc, "", ledger.Input{
		Amount: "777", CategoryID: fcat, OccurredOn: "2026-12-02", Note: "foreign secret note",
		Tags: []string{"ForeignSecretTag"}, ProjectID: foreignProj.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	trashed := d.entry(ledger.Input{Amount: "555", OccurredOn: "2026-12-01", Note: "trashed note"})
	if _, err := d.lsvc.SoftDelete(t.Context(), d.acc, trashed.ID); err != nil {
		t.Fatal(err)
	}

	before := d.counts()
	cases := []struct{ name, from, echo string }{
		{"empty", "", ""},
		{"missing", "abcdefghij12345", "abcdefghij12345"},
		{"foreign account", foreign.ID, foreign.ID},
		{"trash", trashed.ID, trashed.ID},
		{"garbage", "%27%20OR%201%3D1%20--", "OR 1=1"},
		{"markup", "%3Cscript%3Ealert(1)%3C%2Fscript%3E", "alert(1)"},
		{"very long", strings.Repeat("a", 5000), strings.Repeat("a", 100)},
		{"unicode", "%E0%AE%A4%E0%AE%AE%E0%AE%BF%E0%AE%B4%E0%AF%8D", "தமிழ்"},
	}
	for _, tc := range cases {
		for _, lang := range []string{"en", "ta"} {
			d.get(lang, "/add?from="+tc.from, nil, http.StatusOK, func(t testing.TB, body string) {
				mustNotContain(t, body, "foreign secret note", "Foreign Secret Project", "ForeignSecretTag", "trashed note",
					esc(d.tr(lang).T("add.duplicate_hint")), "data-select-on-load")
				if tc.echo != "" {
					mustNotContain(t, body, tc.echo)
				}
				form := formWrap(t, body)
				mustContain(t, form, `value="2026-12-10"`)
				mustNotContain(t, form, "selected")
				if err := amountInputIsEmpty(form); err != nil {
					t.Errorf("%s %s: amount input check: %v", tc.name, lang, err)
				}
				t.Logf("%s %s: amount input check: empty", tc.name, lang)
				if got := countAutofocus(body); got != 1 {
					t.Errorf("%s: autofocus = %d, want 1", tc.name, got)
				}
			})
		}
	}
	if after := d.counts(); after != before {
		t.Errorf("counts changed %v -> %v", before, after)
	}
	// A foreign project id hand-set on the signed-in account's own entry is not selected.
	own := d.entry(ledger.Input{Amount: "40", OccurredOn: "2026-12-03"})
	rec, err := d.app.FindRecordById("ledger_entries", own.ID)
	if err != nil {
		t.Fatal(err)
	}
	rec.Set("project", foreignProj.ID)
	if err := d.app.Save(rec); err != nil {
		t.Fatal(err)
	}
	d.get("en", "/add?from="+own.ID, nil, http.StatusOK, func(t testing.TB, body string) {
		mustContain(t, body, `value="40.00"`)
		mustNotContain(t, body, "Foreign Secret Project", foreignProj.ID)
	})
	// Same for a foreign tag id hand-set in the entry's tag list.
	ftags, err := flsvc.ListTags(t.Context(), foreignAcc)
	if err != nil || len(ftags) != 1 {
		t.Fatalf("foreign tags = %v, %v", ftags, err)
	}
	ftag := ftags[0]
	rec, err = d.app.FindRecordById("ledger_entries", own.ID)
	if err != nil {
		t.Fatal(err)
	}
	rec.Set("tags", []string{ftag.ID})
	if err := d.app.Save(rec); err != nil {
		t.Fatal(err)
	}
	if stored, err := d.app.FindRecordById("ledger_entries", own.ID); err != nil || !slices.Contains(stored.GetStringSlice("tags"), ftag.ID) {
		t.Fatalf("hand-crafted tag not stored: %v %v", stored, err)
	}
	d.get("en", "/add?from="+own.ID, nil, http.StatusOK, func(t testing.TB, body string) {
		mustContain(t, body, `value="40.00"`)
		mustNotContain(t, body, "ForeignSecretTag")
	})
}

func TestDuplicateArchivedCategoryAndClosedProjectNotSelected(t *testing.T) {
	d := newDupEnv(t, "rules")
	cat, err := d.lsvc.CreateCategory(t.Context(), d.acc, "Old Hobby")
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.lsvc.CreateProject(t.Context(), d.acc, ledger.ProjectInput{Name: "Wedding"})
	if err != nil {
		t.Fatal(err)
	}
	src := d.entry(ledger.Input{Amount: "300", OccurredOn: "2026-12-03", CategoryID: cat.ID, ProjectID: proj.ID, PaymentMethod: "cash"})
	if _, err := d.lsvc.ArchiveCategory(t.Context(), d.acc, cat.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.lsvc.CloseProject(t.Context(), d.acc, proj.ID); err != nil {
		t.Fatal(err)
	}
	d.get("en", "/add?from="+src.ID, nil, http.StatusOK, func(t testing.TB, body string) {
		form := formWrap(t, body)
		mustContain(t, form, `value="300.00"`, `<option value="cash" selected>`, esc(d.tr("en").T("add.duplicate_hint")))
		mustNotContain(t, selectChunk(t, form, "category_id"), "selected")
		mustNotContain(t, selectChunk(t, form, "project_id"), "selected", "Wedding")
		mustNotContain(t, form, "Check this", "(closed)")
	})
}

func TestDuplicateOpenWritesNothingAndSaveCreatesIndependentEntry(t *testing.T) {
	d := newDupEnv(t, "rules")
	proj, err := d.lsvc.CreateProject(t.Context(), d.acc, ledger.ProjectInput{Name: "Garden"})
	if err != nil {
		t.Fatal(err)
	}
	src := d.entry(ledger.Input{Amount: "900", OccurredOn: "2026-12-03", Note: "electricity", Tags: []string{"Home"}, ProjectID: proj.ID, PaymentMethod: "card"})
	beforeCounts, beforeJSON := d.counts(), d.recordJSON(src.ID)

	d.get("en", "/add?from="+src.ID, nil, http.StatusOK, nil)
	if d.counts() != beforeCounts || d.recordJSON(src.ID) != beforeJSON {
		t.Fatal("opening the Duplicate form changed the database")
	}

	// Save the pre-filled form with a new amount (what the browser would post).
	form := url.Values{
		"amount": {"950"}, "category_id": {d.food}, "occurred_on": {"2026-12-10"}, "payment_method": {"card"},
		"note": {"electricity"}, "tags": {"Home"}, "project_id": {proj.ID},
	}
	d.do("en", http.MethodPost, "/expenses", form, map[string]string{"HX-Request": "true"}, http.StatusOK, nil)

	after := d.counts()
	if after[0] != beforeCounts[0]+1 || after[1] != beforeCounts[1] || after[2] != beforeCounts[2] {
		t.Errorf("counts %v -> %v, want exactly one new entry", beforeCounts, after)
	}
	if d.recordJSON(src.ID) != beforeJSON {
		t.Error("source entry changed after saving the duplicate")
	}
	res, err := d.lsvc.List(t.Context(), d.acc, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(res.Entries))
	}
	for _, e := range res.Entries {
		if e.ID == src.ID {
			continue
		}
		if e.AmountMinor != 95000 || e.OccurredOn != "2026-12-10" || e.Note != "electricity" || e.ProjectID != proj.ID || len(e.Tags) != 1 {
			t.Errorf("new entry = %+v", e)
		}
		if e.BillID != "" || e.PaidDue != "" || e.ReceiptName != "" {
			t.Errorf("new entry carries links: bill=%q paid_due=%q receipt=%q", e.BillID, e.PaidDue, e.ReceiptName)
		}
	}
}

func TestDuplicateNeverCopiesReceipt(t *testing.T) {
	d := newDupEnv(t, "rules")
	f, err := filesystem.NewFileFromBytes(testPNG, "client-name.png")
	if err != nil {
		t.Fatal(err)
	}
	src := d.entry(ledger.Input{Amount: "99", OccurredOn: "2026-12-03", Note: "with receipt", Receipt: f})
	if src.ReceiptName == "" {
		t.Fatal("source has no receipt")
	}
	d.get("en", "/add?from="+src.ID, nil, http.StatusOK, func(t testing.TB, body string) {
		form := formWrap(t, body)
		mustContain(t, form, `value="99.00"`)
		mustNotContain(t, form, src.ReceiptName, "/receipt", `name="remove_receipt"`)
		if tag := inputTag(t, form, "receipt"); strings.Contains(tag, "value=") {
			t.Errorf("receipt input has a value: %s", tag)
		}
	})
	d.do("en", http.MethodPost, "/expenses", url.Values{
		"amount": {"99"}, "category_id": {d.food}, "occurred_on": {"2026-12-10"}, "note": {"with receipt"},
	}, map[string]string{"HX-Request": "true"}, http.StatusOK, nil)
	res, err := d.lsvc.List(t.Context(), d.acc, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil {
		t.Fatal(err)
	}
	var withReceipt int
	for _, e := range res.Entries {
		if e.ReceiptName != "" {
			withReceipt++
			if e.ID != src.ID {
				t.Errorf("duplicate has receipt %q", e.ReceiptName)
			}
		}
	}
	if len(res.Entries) != 2 || withReceipt != 1 {
		t.Errorf("entries=%d withReceipt=%d, want 2 and 1", len(res.Entries), withReceipt)
	}
}

func TestDuplicateOfMarkPaidPaymentHasNoBillLink(t *testing.T) {
	d := newDupEnv(t, "rules")
	bill, err := d.bsvc.Create(t.Context(), d.acc, bills.Input{
		Name: "Phone", Amount: "499", Cycle: bills.CycleMonthly, DueDate: "2026-12-12", CategoryID: d.food,
	})
	if err != nil {
		t.Fatal(err)
	}
	d.do("en", http.MethodPost, "/bills/"+bill.ID+"/pay", url.Values{
		"amount": {"499"}, "category_id": {d.food}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-12"},
	}, map[string]string{"HX-Request": "true"}, http.StatusOK, nil)

	res, err := d.lsvc.List(t.Context(), d.acc, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil || len(res.Entries) != 1 {
		t.Fatalf("list = %v, %v", res.Entries, err)
	}
	pay := res.Entries[0]
	if pay.BillID != bill.ID || pay.PaidDue != "2026-12-12" {
		t.Fatalf("payment not linked: bill=%q paid_due=%q", pay.BillID, pay.PaidDue)
	}
	histBefore := d.recordJSON(pay.ID)

	d.get("en", "/add?from="+pay.ID, nil, http.StatusOK, func(t testing.TB, body string) {
		form := formWrap(t, body)
		mustContain(t, form, `value="499.00"`)
		mustNotContain(t, form, bill.ID, `name="bill`, `name="due"`, "paid_due")
	})
	d.do("en", http.MethodPost, "/expenses", url.Values{
		"amount": {"520"}, "category_id": {d.food}, "occurred_on": {"2026-12-10"},
	}, map[string]string{"HX-Request": "true"}, http.StatusOK, nil)

	res, err = d.lsvc.List(t.Context(), d.acc, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil || len(res.Entries) != 2 {
		t.Fatalf("list = %v, %v", res.Entries, err)
	}
	for _, e := range res.Entries {
		if e.ID != pay.ID && (e.BillID != "" || e.PaidDue != "") {
			t.Errorf("duplicate linked: bill=%q paid_due=%q", e.BillID, e.PaidDue)
		}
	}
	if d.recordJSON(pay.ID) != histBefore {
		t.Error("the Mark paid payment changed")
	}
	if got, err := d.bsvc.Get(t.Context(), d.acc, bill.ID); err != nil || got.DueDateString() != "2027-01-12" {
		t.Errorf("bill due = %q (err %v), want 2027-01-12 unchanged by the duplicate", got.DueDateString(), err)
	}
}

func TestDuplicateRowActionOnLedgerAndAddRecent(t *testing.T) {
	d := newDupEnv(t, "rules")
	e1 := d.entry(ledger.Input{Amount: "250", OccurredOn: "2026-12-04", Note: "one"})
	gone := d.entry(ledger.Input{Amount: "60", OccurredOn: "2026-12-05", Note: "to trash"})
	proj, err := d.lsvc.CreateProject(t.Context(), d.acc, ledger.ProjectInput{Name: "Garden"})
	if err != nil {
		t.Fatal(err)
	}
	eProj := d.entry(ledger.Input{Amount: "70", OccurredOn: "2026-12-06", ProjectID: proj.ID})
	ledgerHX := map[string]string{"HX-Request": "true", "HX-Current-URL": "http://localhost/ledger?month=2026-12"}
	addHX := map[string]string{"HX-Request": "true", "HX-Current-URL": "http://localhost/add"}
	dashHX := map[string]string{"HX-Request": "true", "HX-Current-URL": "http://localhost/"}
	keys := enKeys(t)

	link := func(id string) string { return `href="/add?from=` + id + `"` }
	assertRowDup := func(t testing.TB, tr *i18n.Translator, container string, e ledger.Entry) {
		t.Helper()
		row := dupRowHTML(t, container, e.ID)
		amt := money.Format(e.AmountMinor, money.List)
		aria := `aria-label="` + esc(tr.T("expense.duplicate_aria", "amount", amt, "category", "Food & Dining", "date", formatDateLongTest(tr, e.OccurredOn))) + `"`
		mustContain(t, row, link(e.ID), aria, ">"+tr.T("expense.duplicate")+"</a>", `class="secondary outline btn-compact"`)
		// Order: Delete, Edit, Duplicate.
		iX, iE, iD := strings.Index(row, "hx-delete"), strings.Index(row, `href="/expenses/`+e.ID+`/edit"`), strings.Index(row, link(e.ID))
		if !(iX >= 0 && iX < iE && iE < iD) {
			t.Errorf("action order wrong for %s: delete=%d edit=%d duplicate=%d", e.ID, iX, iE, iD)
		}
	}
	recentChunk := func(t testing.TB, body string) string {
		t.Helper()
		i := strings.Index(body, `id="recent-list"`)
		if i < 0 {
			t.Fatalf("recent-list not found")
		}
		return body[i:]
	}

	for _, lang := range []string{"en", "ta"} {
		tr := d.tr(lang)

		// Ledger: initial render, Edit Save, Cancel, Delete (no Duplicate on Undo), Undo, Load more.
		d.get(lang, "/ledger", nil, http.StatusOK, func(t testing.TB, body string) {
			assertRowDup(t, tr, body, e1)
			if lang == "ta" {
				assertLocalized(t, keys, body, true)
			}
		})
		d.do(lang, http.MethodPut, "/expenses/"+e1.ID, url.Values{
			"amount": {"250"}, "category_id": {d.food}, "occurred_on": {"2026-12-04"}, "note": {"one"},
		}, ledgerHX, http.StatusOK, func(t testing.TB, body string) {
			assertRowDup(t, tr, body, e1)
			if lang == "ta" {
				assertLocalized(t, keys, body, false)
			}
		})
		d.get(lang, "/expenses/"+e1.ID, ledgerHX, http.StatusOK, func(t testing.TB, body string) {
			assertRowDup(t, tr, body, e1)
			if lang == "ta" {
				assertLocalized(t, keys, body, false)
			}
		})
		d.do(lang, http.MethodDelete, "/expenses/"+gone.ID, nil, ledgerHX, http.StatusOK, func(t testing.TB, body string) {
			mustNotContain(t, body, "/add?from=")
		})
		d.do(lang, http.MethodPost, "/expenses/"+gone.ID+"/restore", nil, ledgerHX, http.StatusOK, func(t testing.TB, body string) {
			assertRowDup(t, tr, body, gone)
			if lang == "ta" {
				assertLocalized(t, keys, body, false)
			}
		})
		d.get(lang, "/ledger?month=2026-12&limit=1", ledgerHX, http.StatusOK, nil)

		// Add Recent: GET /add and GET /add?from=<id> (Duplicate page itself).
		for _, path := range []string{"/add", "/add?from=" + e1.ID} {
			d.get(lang, path, nil, http.StatusOK, func(t testing.TB, body string) {
				recent := recentChunk(t, body)
				for _, e := range []ledger.Entry{e1, gone, eProj} {
					assertRowDup(t, tr, recent, e)
				}
				if lang == "ta" {
					assertLocalized(t, keys, body, true)
				}
			})
		}

		// POST /expenses from /add: OOB Recent list rows carry Duplicate; "Saved:" banner does not.
		var createdID string
		d.do(lang, http.MethodPost, "/expenses", url.Values{
			"amount": {"110"}, "category_id": {d.food}, "occurred_on": {"2026-12-08"}, "note": {"added-on-add"},
		}, addHX, http.StatusOK, func(t testing.TB, body string) {
			iStatus := strings.Index(body, `id="add-status"`)
			iRecent := strings.Index(body, `id="recent-list"`)
			if iStatus < 0 || iRecent <= iStatus {
				t.Fatalf("missing add-status or recent-list in create response")
			}
			savedBanner := body[iStatus:iRecent]
			mustContain(t, savedBanner, esc(tr.T("add.saved_status", "amount", "₹110", "category", "Food & Dining", "date", formatDateShort(tr, "2026-12-08"))))
			mustNotContain(t, savedBanner, "/add?from=")

			recent := recentChunk(t, body)
			res, err := d.lsvc.List(t.Context(), d.acc, ledger.ListFilter{Month: "2026-12"}, "", 25)
			if err != nil {
				t.Fatal(err)
			}
			var created ledger.Entry
			for _, e := range res.Entries {
				if e.Note == "added-on-add" {
					created = e
					createdID = e.ID
					break
				}
			}
			if created.ID == "" {
				t.Fatal("created entry not found")
			}
			assertRowDup(t, tr, recent, created)
			assertRowDup(t, tr, recent, e1)
			if lang == "ta" {
				assertLocalized(t, keys, body, false)
			}
		})

		// Undo from the "Saved:" banner deletes via ?from=add and keeps Duplicate on OOB Recent rows.
		d.do(lang, http.MethodDelete, "/expenses/"+createdID+"?from=add", nil, addHX, http.StatusOK, func(t testing.TB, body string) {
			iRecent := strings.Index(body, `id="recent-list"`)
			if iRecent < 0 {
				t.Fatalf("missing recent-list in add_undone_response")
			}
			mustNotContain(t, body[:iRecent], "/add?from=")
			assertRowDup(t, tr, body[iRecent:], e1)
			if lang == "ta" {
				assertLocalized(t, keys, body, false)
			}
		})

		// Edit Save, Cancel, and Delete-then-Undo issued from /add.
		d.do(lang, http.MethodPut, "/expenses/"+e1.ID, url.Values{
			"amount": {"250"}, "category_id": {d.food}, "occurred_on": {"2026-12-04"}, "note": {"one"},
		}, addHX, http.StatusOK, func(t testing.TB, body string) {
			assertRowDup(t, tr, body, e1)
			if lang == "ta" {
				assertLocalized(t, keys, body, false)
			}
		})
		d.get(lang, "/expenses/"+e1.ID, addHX, http.StatusOK, func(t testing.TB, body string) {
			assertRowDup(t, tr, body, e1)
			if lang == "ta" {
				assertLocalized(t, keys, body, false)
			}
		})
		d.do(lang, http.MethodDelete, "/expenses/"+gone.ID, nil, addHX, http.StatusOK, func(t testing.TB, body string) {
			mustNotContain(t, body, "/add?from=")
		})
		d.do(lang, http.MethodPost, "/expenses/"+gone.ID+"/restore", nil, addHX, http.StatusOK, func(t testing.TB, body string) {
			assertRowDup(t, tr, body, gone)
			if lang == "ta" {
				assertLocalized(t, keys, body, false)
			}
		})

		// Quick-add parse from /add: Recent list in the response keeps Duplicate.
		d.do(lang, http.MethodPost, "/parse", url.Values{"text": {"250 lunch"}}, map[string]string{"Referer": "http://localhost/add"}, http.StatusOK, func(t testing.TB, body string) {
			recent := recentChunk(t, body)
			for _, e := range []ledger.Entry{e1, gone, eProj} {
				assertRowDup(t, tr, recent, e)
			}
			if lang == "ta" {
				assertLocalized(t, keys, body, true)
			}
		})
	}

	// Absent on Dashboard (GET / and htmx edit from /), Trash, Project detail, and Bill history.
	for _, lang := range []string{"en", "ta"} {
		d.get(lang, "/", nil, http.StatusOK, func(t testing.TB, body string) { mustNotContain(t, body, "/add?from=") })
		d.do(lang, http.MethodPut, "/expenses/"+e1.ID, url.Values{
			"amount": {"250"}, "category_id": {d.food}, "occurred_on": {"2026-12-04"},
		}, dashHX, http.StatusOK, func(t testing.TB, body string) { mustNotContain(t, body, "/add?from=") })
	}
	if _, err := d.lsvc.SoftDelete(t.Context(), d.acc, gone.ID); err != nil {
		t.Fatal(err)
	}
	d.get("en", "/trash", nil, http.StatusOK, func(t testing.TB, body string) {
		mustContain(t, body, "to trash")
		mustNotContain(t, body, "/add?from=")
	})
	d.get("en", "/projects/"+proj.ID, nil, http.StatusOK, func(t testing.TB, body string) {
		mustNotContain(t, body, "/add?from=")
	})
	bill, err := d.bsvc.Create(t.Context(), d.acc, bills.Input{Name: "Phone", Amount: "499", Cycle: bills.CycleMonthly, DueDate: "2026-12-12", CategoryID: d.food})
	if err != nil {
		t.Fatal(err)
	}
	d.do("en", http.MethodPost, "/bills/"+bill.ID+"/pay", url.Values{
		"amount": {"499"}, "category_id": {d.food}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-12"},
	}, map[string]string{"HX-Request": "true"}, http.StatusOK, nil)
	d.get("en", "/bills/"+bill.ID, nil, http.StatusOK, func(t testing.TB, body string) {
		mustContain(t, body, "499")
		mustNotContain(t, body, "/add?from=")
	})
}

func dupRowHTML(t testing.TB, body, id string) string {
	t.Helper()
	re := regexp.MustCompile(`(?s)<article id="expense-row-` + regexp.QuoteMeta(id) + `".*?</article>`)
	m := re.FindString(body)
	if m == "" {
		t.Fatalf("expense row %s not found", id)
	}
	return m
}

func TestDuplicateLedgerLoadMoreKeepsAction(t *testing.T) {
	d := newDupEnv(t, "rules")
	for i := 0; i < 30; i++ {
		d.entry(ledger.Input{Amount: "10", OccurredOn: "2026-12-0" + string(rune('1'+i%9))})
	}
	var next string
	d.get("en", "/ledger?month=2026-12", nil, http.StatusOK, func(t testing.TB, body string) {
		m := regexp.MustCompile(`hx-get="([^"]+)"[^>]*>Load more`).FindStringSubmatch(body)
		if m == nil {
			t.Fatal("no Load more link")
		}
		next = strings.ReplaceAll(m[1], "&amp;", "&")
	})
	d.get("en", next, map[string]string{"HX-Request": "true"}, http.StatusOK, func(t testing.TB, body string) {
		if n := strings.Count(body, `href="/add?from=`); n == 0 {
			t.Errorf("Load more fragment has no Duplicate links:\n%s", body)
		}
	})
}

func TestDuplicateStringsRenderInBothLanguages(t *testing.T) {
	b, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][3]string{
		"en": {"Duplicate", "Duplicate ₹1 Food, 4 Dec 2026", "Copied from an earlier expense. Check the amount and the date, then save."},
		"ta": {"நகலெடு", "₹1 Food, 4 Dec 2026 செலவை நகலெடு", "முந்தைய செலவிலிருந்து நகலெடுக்கப்பட்டது. தொகையையும் தேதியையும் சரிபார்த்துச் சேமிக்கவும்."},
	}
	for lang, w := range want {
		tr := b.Translator(lang)
		got := [3]string{
			tr.T("expense.duplicate"),
			tr.T("expense.duplicate_aria", "amount", "₹1", "category", "Food", "date", "4 Dec 2026"),
			tr.T("add.duplicate_hint"),
		}
		if got != w {
			t.Errorf("%s: got %q, want %q", lang, got, w)
		}
	}
}

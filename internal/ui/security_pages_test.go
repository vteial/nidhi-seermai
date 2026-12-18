package ui_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

// secScan reports A's text markers and ids found in body. Values the request
// itself carried (a typed query, an id in the URL) are echoed by the page and
// are removed first via echoed; everything else must be absent.
func (e *secEnv) secScan(t testing.TB, body string, echoed ...string) {
	t.Helper()
	for _, s := range echoed {
		if s == "" {
			continue
		}
		body = strings.ReplaceAll(body, s, "")
		body = strings.ReplaceAll(body, strings.ReplaceAll(s, "+", "&#43;"), "")
	}
	if l := secLeaks(body); len(l) > 0 {
		t.Errorf("body shows A markers %v", l)
	}
	for _, id := range e.aIDs() {
		if strings.Contains(body, id) {
			t.Errorf("body shows A's id %q", id)
		}
	}
}

// D3: list, aggregate and export pages as B. A has data in two months; every
// page must show B's own data and none of A's.
func TestCrossAccountPages(t *testing.T) {
	e := newSecEnv(t)
	before := e.snapshot()

	t.Run("every list page for B", func(t *testing.T) {
		pages := e.userPages("B", e.accB)
		months, _ := e.led.Months(t.Context(), e.accA)
		if len(months) < 2 {
			t.Fatalf("A has data in %v months, want at least 2", months)
		}
		for p, body := range pages {
			if p == "/settings/backup.zip" {
				continue // scanned file by file below
			}
			t.Run("GET "+p, func(t *testing.T) { e.secScan(t, body) })
		}
		// B's own markers reach the pages that list its data.
		mustContain(t, pages["/ledger?month=2026-12"], "ZZSEC-B-note", "123.45")
		mustContain(t, pages["/tags"], "ZZSEC-B-tag")
		mustContain(t, pages["/projects"], "ZZSEC-B-Project")
		mustContain(t, pages["/categories"], "ZZSEC-B-Category")
		mustContain(t, pages["/bills"], "ZZSEC-B-Bill")
		mustContain(t, pages["/export.csv"], "ZZSEC-B-note", "123.45")
		// A's second month shows nothing of A's for B.
		mustNotContain(t, pages["/ledger?month=2026-11"], "ZZSEC-A-nov-note")
	})

	t.Run("v1.9.0 reads for B while A has budgets and projects", func(t *testing.T) {
		sum := e.do("B", http.MethodGet, "/summary?month=2026-12", nil, nil).body
		// Budget lines and the By project card show B's rows only.
		mustContain(t, sum, "ZZSEC-B-Overspent", "ZZSEC-B-Category", "ZZSEC-B-Project", "ZZSEC-B-tag")
		mustNotContain(t, sum, secCatBudgeted, secProject, secTag1, "8,765.43", "7,654.32")
		dash := e.do("B", http.MethodGet, "/", nil, nil).body
		// Near or over budget block and Open projects card.
		mustContain(t, dash, "ZZSEC-B-Overspent", "ZZSEC-B-Project")
		mustNotContain(t, dash, secCatBudgeted, secProject, "7,654.32")
		cats := e.do("B", http.MethodGet, "/categories", nil, nil).body
		// The budget column shows B's own budgets (₹500 and ₹100).
		mustContain(t, cats, "ZZSEC-B-Category", "500")
		mustNotContain(t, cats, secCatBudgeted, "8,765.43", secCatArchived, "ZZSEC-A-Plain")
		bl := e.do("B", http.MethodGet, "/bills", nil, nil).body
		mustContain(t, bl, "ZZSEC-B-Bill", "ZZSEC-B-tag")
		mustNotContain(t, bl, secBill, secTag1, "3,210.98")
		// B's own detail pages (own ids) also stay clean.
		for _, p := range []string{"/bills/" + e.billB, "/bills/" + e.billB + "/edit", "/projects/" + e.projB, "/projects/" + e.projB + "/edit", "/tags/" + e.tagB + "/rename", "/categories/" + e.catB + "/rename"} {
			r := e.do("B", http.MethodGet, p, nil, nil)
			if r.status != http.StatusOK {
				t.Errorf("GET %s = %d", p, r.status)
			}
			e.secScan(t, r.body)
		}
		// The forms B uses to create things list B's categories, tags and projects only.
		for _, p := range []string{"/add", "/bills", "/projects"} {
			e.secScan(t, e.do("B", http.MethodGet, p, nil, nil).body)
		}
	})

	t.Run("ledger and export filters carrying A's ids and text", func(t *testing.T) {
		q := func(kv ...string) string {
			v := url.Values{}
			for i := 0; i < len(kv); i += 2 {
				v.Set(kv[i], kv[i+1])
			}
			return v.Encode()
		}
		cases := []struct {
			name   string
			query  string
			echoed []string
		}{
			{"category=A", q("category", e.catBudgetedA), []string{e.catBudgetedA}},
			{"category=A archived", q("category", e.catArchivedA, "month", "2026-11"), []string{e.catArchivedA}},
			{"tag=A", q("tag", e.tag1A), []string{e.tag1A}},
			{"project=A", q("project", e.projA), []string{e.projA}},
			{"project=A closed", q("project", e.projClosedA, "month", "2026-11"), []string{e.projClosedA}},
			{"month=A's November", q("month", "2026-11"), nil},
			{"month=A's December", q("month", "2026-12"), nil},
			{"q=A's note prefix", q("q", "ZZSEC-A-no"), []string{"ZZSEC-A-no"}},
			{"q=A's amount", q("q", "7654.32"), []string{"7654.32"}},
			{"q=A's tag", q("q", secTag1), []string{secTag1}},
			{"all A filters", q("category", e.catBudgetedA, "tag", e.tag1A, "project", e.projA, "month", "2026-12", "q", "ZZSEC-A-no"),
				[]string{e.catBudgetedA, e.tag1A, e.projA, "ZZSEC-A-no"}},
			{"oldest first over A's months", q("sort", "asc", "from", "2026-11-01", "to", "2026-12-31"), nil},
		}
		for _, c := range cases {
			for _, path := range []string{"/ledger?" + c.query, "/export.csv?" + c.query} {
				t.Run("GET "+e.label(path)+" ("+c.name+")", func(t *testing.T) {
					r := e.do("B", http.MethodGet, path, nil, nil)
					if r.status != http.StatusOK {
						t.Fatalf("status = %d, want 200", r.status)
					}
					e.secScan(t, r.body, c.echoed...)
				})
			}
		}
		// A category filter of A's id and a search for A's note match nothing of B's.
		r := e.do("B", http.MethodGet, "/ledger?"+q("category", e.catBudgetedA), nil, nil)
		mustContain(t, r.body, "0 expenses")
		r = e.do("B", http.MethodGet, "/ledger?"+q("q", "ZZSEC-A-no"), nil, nil)
		mustContain(t, r.body, "0 expenses")
		r = e.do("B", http.MethodGet, "/export.csv?"+q("category", e.catBudgetedA), nil, nil)
		if strings.Count(strings.TrimSpace(r.body), "\n") != 0 {
			t.Errorf("export filtered by A's category has data rows: %q", r.body)
		}
	})

	t.Run("backup.zip holds only B's data", func(t *testing.T) {
		z := e.do("B", http.MethodGet, "/settings/backup.zip", nil, nil)
		if z.status != http.StatusOK {
			t.Fatalf("status = %d", z.status)
		}
		files := secZipFiles(t, z.raw)
		for _, want := range []string{
			"ledger_entries.csv", "categories.csv", "tags.csv", "recurring_bills.csv",
			"projects.csv", "saved_filters.csv", "manifest.json",
		} {
			if _, ok := files[want]; !ok {
				t.Errorf("zip lacks %s", want)
			}
		}
		for name, content := range files {
			if strings.HasPrefix(name, "receipts/") {
				t.Errorf("B's zip holds a receipt file %q", name)
			}
			e.secScan(t, content)
			if l := secLeaks(name); len(l) > 0 {
				t.Errorf("file name %q shows A markers", name)
			}
		}
		// New v1.9.0 columns: category budgets and bill default tags.
		mustContain(t, files["categories.csv"], "monthly_budget_minor", "ZZSEC-B-Category,false", ",50000")
		mustContain(t, files["recurring_bills.csv"], "ZZSEC-B-Bill", "ZZSEC-B-tag")
		mustContain(t, files["projects.csv"], "ZZSEC-B-Project", "99900")
		mustContain(t, files["saved_filters.csv"], "ZZSEC-B-filter")
		mustContain(t, files["tags.csv"], "ZZSEC-B-tag")
		mustContain(t, files["ledger_entries.csv"], "ZZSEC-B-note", "123.45")
		var mf struct {
			Counts map[string]int `json:"counts"`
			Files  []struct {
				Path string `json:"path"`
			} `json:"files"`
		}
		if err := json.Unmarshal([]byte(files["manifest.json"]), &mf); err != nil {
			t.Fatal(err)
		}
		want := map[string]int{
			"entries": 2, "entries_in_trash": 0, "categories": 2, "tags": 1,
			"receipts": 0, "bills": 1, "projects": 1, "saved_filters": 1,
		}
		for k, v := range want {
			if mf.Counts[k] != v {
				t.Errorf("manifest counts[%s] = %d, want %d (B's own)", k, mf.Counts[k], v)
			}
		}
		for _, f := range mf.Files {
			if _, ok := files[f.Path]; !ok {
				t.Errorf("manifest lists %s but the zip lacks it", f.Path)
			}
		}
	})

	t.Run("nothing was written", func(t *testing.T) { e.assertUnchanged(t, before) })
}

// GET /add?from=<A's entry> gives the plain blank form: 200, no A data, id not
// echoed, and the same page as /add.
func TestCrossAccountDuplicateFrom(t *testing.T) {
	e := newSecEnv(t)
	plain := e.do("B", http.MethodGet, "/add", nil, nil)
	for name, id := range map[string]string{"entry": e.entryA, "trashed": e.entryTrashA, "payment": e.payEntryA} {
		t.Run("GET /add?from={"+name+"}", func(t *testing.T) {
			r := e.do("B", http.MethodGet, "/add?from="+id, nil, nil)
			if r.status != http.StatusOK {
				t.Fatalf("status = %d, want 200", r.status)
			}
			e.secScan(t, r.body)
			if r.body != plain.body {
				t.Errorf("/add?from=A's %s differs from the plain blank /add form", name)
			}
		})
	}
}

// D3 import: B imports a CSV whose category, tag and project names equal A's.
// A's records are untouched and everything B creates belongs to B.
func TestCrossAccountImport(t *testing.T) {
	e := newSecEnv(t)
	csv := "date,amount,category,payment_method,note,tags,project\r\n" +
		// A's category name: B has no such category, so the row is refused.
		"2026-12-07,10.00,ZZSEC-A-Category,cash,ZZSEC-B-imp1,ZZSEC-A-tag,ZZSEC-A-Project\r\n" +
		// B's own category with A's tag and project names: new B tag and project.
		"2026-12-07,11.00,ZZSEC-B-Category,cash,ZZSEC-B-imp2,ZZSEC-A-tag;ZZSEC-A-tag2,ZZSEC-A-Project\r\n" +
		"2026-12-08,12.00,ZZSEC-B-Category,cash,ZZSEC-B-imp3,,ZZSEC-A-ClosedProject\r\n"

	multi := func(path string, fields map[string]string, file string) secResp {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		if file != "" {
			fw, _ := mw.CreateFormFile("file", "import.csv")
			_, _ = fw.Write([]byte(file))
		}
		for k, v := range fields {
			_ = mw.WriteField(k, v)
		}
		_ = mw.Close()
		return e.send("B", http.MethodPost, path, &buf, mw.FormDataContentType(), nil)
	}

	before := e.snapshot()
	prev := multi("/import", nil, csv)
	if prev.status != http.StatusOK {
		t.Fatalf("POST /import = %d", prev.status)
	}
	e.assertUnchanged(t, before) // a preview writes nothing
	mustContain(t, prev.body, "No active category has this name")

	res := multi("/import/confirm", map[string]string{"csv_text": csv}, "")
	if res.status != http.StatusOK {
		t.Fatalf("POST /import/confirm = %d: %.200s", res.status, res.body)
	}
	e.secScan(t, res.body, "ZZSEC-A-tag", "ZZSEC-A-tag2", "ZZSEC-A-Project", "ZZSEC-A-ClosedProject", "ZZSEC-A-Category")

	after := e.snapshot()
	for coll, recs := range before {
		for id, js := range recs {
			if after[coll][id] != js {
				t.Errorf("%s/%s changed by B's import", coll, id)
			}
		}
	}
	// Every record the import added belongs to B.
	added := 0
	for _, coll := range []string{"categories", "ledger_entries", "tags", "projects", "recurring_bills", "saved_filters"} {
		for id := range after[coll] {
			if _, ok := before[coll][id]; ok {
				continue
			}
			added++
			rec, err := e.app.FindRecordById(coll, id)
			if err != nil {
				t.Fatal(err)
			}
			if rec.GetString("account") != e.accB {
				t.Errorf("import created %s/%s in account %q, want B", coll, id, rec.GetString("account"))
			}
			switch coll {
			case "ledger_entries":
				assertOwn(t, e, "categories", rec.GetString("category"))
				assertOwn(t, e, "projects", rec.GetString("project"))
				for _, tg := range rec.GetStringSlice("tags") {
					assertOwn(t, e, "tags", tg)
				}
			}
		}
	}
	if added == 0 {
		t.Error("import created nothing for B; the check is vacuous")
	}
	// A's entries stay in A; none of B's entries reference A's tags or projects.
	for _, id := range []string{e.entryA, e.entryNovA, e.entryTrashA, e.payEntryA} {
		rec, err := e.app.FindRecordById("ledger_entries", id)
		if err != nil || rec.GetString("account") != e.accA {
			t.Errorf("A's entry %s moved or vanished: %v", id, err)
		}
	}
	bEntries, err := e.app.FindAllRecords("ledger_entries")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range bEntries {
		if r.GetString("account") != e.accB {
			continue
		}
		for _, tg := range r.GetStringSlice("tags") {
			if tg == e.tag1A || tg == e.tag2A {
				t.Errorf("B's entry %s references A's tag %s", r.Id, tg)
			}
		}
		if p := r.GetString("project"); p == e.projA || p == e.projClosedA {
			t.Errorf("B's entry %s references A's project %s", r.Id, p)
		}
	}
	// A's own pages are unchanged by B's import (project A still has its one entry).
	pa := e.do("A", http.MethodGet, "/projects/"+e.projA, nil, nil)
	mustNotContain(t, pa.body, "ZZSEC-B-")
}

func assertOwn(t testing.TB, e *secEnv, coll, id string) {
	t.Helper()
	if id == "" {
		return
	}
	rec, err := e.app.FindRecordById(coll, id)
	if err != nil {
		t.Errorf("%s/%s: %v", coll, id, err)
		return
	}
	if rec.GetString("account") != e.accB {
		t.Errorf("%s/%s belongs to account %q, want B", coll, id, rec.GetString("account"))
	}
}

var optionRe = regexp.MustCompile(`(?s)<option\b[^>]*>.*?</option>`)

// D3 parse: quick-add text naming A's #category, +tag and ~project. The
// proposal never contains A's ids and no select lists A's records. Text the
// user typed is echoed back (it is the user's own input).
func TestCrossAccountParse(t *testing.T) {
	e := newSecEnv(t)
	before := e.snapshot()
	text := "coffee 50 #" + secCatBudgeted + " +" + secTag1 + " ~" + secProject
	for _, mode := range []string{"plain", "htmx"} {
		t.Run("POST /parse "+mode, func(t *testing.T) {
			var h map[string]string
			if mode == "htmx" {
				h = map[string]string{"HX-Request": "true"}
			}
			r := e.do("B", http.MethodPost, "/parse", url.Values{"text": {text}}, h)
			if r.status != http.StatusOK {
				t.Fatalf("status = %d, want 200", r.status)
			}
			for _, id := range e.aIDs() {
				if strings.Contains(r.body, id) {
					t.Errorf("proposal holds A's id %q", id)
				}
			}
			opts := optionRe.FindAllString(r.body, -1)
			if len(opts) == 0 {
				t.Fatal("no <option> found; the select check is vacuous")
			}
			for _, o := range opts {
				if strings.Contains(o, "ZZSEC-A-") {
					t.Errorf("a select lists A's record: %s", o)
				}
				if strings.Contains(o, "selected") && !strings.Contains(o, "ZZSEC-B-") && !strings.Contains(o, `value=""`) {
					// Only blank or B's own records may be preselected.
					t.Logf("preselected option: %s", o)
				}
			}
			// Apart from the user's own typed text, nothing of A's appears.
			stripped := strings.NewReplacer(
				secCatBudgeted, "", secTag1, "", secProject, "",
			).Replace(r.body)
			if l := secLeaks(stripped); len(l) > 0 {
				t.Errorf("proposal shows A markers %v beyond the typed text", l)
			}
		})
	}
	e.assertUnchanged(t, before) // the parser only proposes
}

// B's writes that REFERENCE A's records are refused through the handlers and
// create nothing.
func TestCrossAccountForeignReferencesViaHandlers(t *testing.T) {
	e := newSecEnv(t)
	type c struct {
		name, method, path string
		form               url.Values
		want               int
	}
	pay := func(due string, extra url.Values) url.Values {
		v := url.Values{"amount": {"1"}, "category_id": {e.catB}, "occurred_on": {"2026-12-09"}, "due": {due}}
		for k, vs := range extra {
			v[k] = vs
		}
		return v
	}
	exp := func(extra url.Values) url.Values {
		v := url.Values{"amount": {"1"}, "category_id": {e.catB}, "occurred_on": {"2026-12-09"}}
		for k, vs := range extra {
			v[k] = vs
		}
		return v
	}
	bill := func(extra url.Values) url.Values {
		v := url.Values{"name": {"ZZSEC-B-new"}, "amount": {"1"}, "category_id": {e.catB}, "cycle": {"monthly"}, "due_date": {"2026-12-20"}}
		for k, vs := range extra {
			v[k] = vs
		}
		return v
	}
	cases := []c{
		{"create expense, A's category", "POST", "/expenses", exp(url.Values{"category_id": {e.catBudgetedA}}), 422},
		{"create expense, A's archived category", "POST", "/expenses", exp(url.Values{"category_id": {e.catArchivedA}}), 422},
		{"create expense, A's project", "POST", "/expenses", exp(url.Values{"project_id": {e.projA}}), 422},
		{"update own expense, A's category", "POST", "/expenses/" + e.entryB, exp(url.Values{"category_id": {e.catBudgetedA}}), 422},
		{"update own expense, A's project", "POST", "/expenses/" + e.entryB, exp(url.Values{"project_id": {e.projA}}), 422},
		{"create bill, A's category", "POST", "/bills", bill(url.Values{"category_id": {e.catBudgetedA}}), 422},
		{"create bill, A's project", "POST", "/bills", bill(url.Values{"project_id": {e.projA}}), 422},
		{"update own bill, A's category", "POST", "/bills/" + e.billB, bill(url.Values{"category_id": {e.catBudgetedA}}), 422},
		{"update own bill, A's project", "POST", "/bills/" + e.billB, bill(url.Values{"project_id": {e.projA}}), 422},
		{"pay own bill, A's category", "POST", "/bills/" + e.billB + "/pay", pay("2026-12-14", url.Values{"category_id": {e.catBudgetedA}}), 422},
		{"pay own bill, A's project", "POST", "/bills/" + e.billB + "/pay", pay("2026-12-14", url.Values{"project_id": {e.projA}}), 422},
		{"undo A's payment through own bill", "POST", "/bills/" + e.billB + "/payments/" + e.payEntryA + "/undo", nil, 404},
		{"undo own bill with a made-up payment", "POST", "/bills/" + e.billB + "/payments/" + e.entryB + "/undo", nil, -1},
	}
	for _, c := range cases {
		t.Run(c.method+" "+e.label(c.path)+" ("+c.name+")", func(t *testing.T) {
			before := e.snapshot()
			r := e.do("B", c.method, c.path, c.form, nil)
			if c.want > 0 && r.status != c.want {
				t.Errorf("status = %d, want %d", r.status, c.want)
			}
			if r.status < 400 {
				t.Errorf("status = %d: a foreign reference was accepted", r.status)
			}
			e.secScan(t, r.body)
			e.assertUnchanged(t, before)
		})
	}

	// Saved filter with A's ids: the handler accepts the request but stores a
	// filter WITHOUT the foreign ids (they are dropped), so nothing of A's is
	// referenced.
	t.Run("POST /filters with A's category, tag and project", func(t *testing.T) {
		for name, form := range map[string]url.Values{
			"category": {"name": {"zz-b-f1"}, "period": {"this_month"}, "category": {e.catBudgetedA}},
			"tag":      {"name": {"zz-b-f2"}, "period": {"this_month"}, "tag": {e.tag1A}},
			"project":  {"name": {"zz-b-f3"}, "period": {"this_month"}, "project": {e.projA}},
		} {
			r := e.do("B", http.MethodPost, "/filters", form, nil)
			if r.status != http.StatusSeeOther {
				t.Errorf("%s: status = %d, want 303 (existing behaviour)", name, r.status)
			}
		}
		recs, err := e.app.FindAllRecords("saved_filters")
		if err != nil {
			t.Fatal(err)
		}
		made := 0
		for _, r := range recs {
			if !strings.HasPrefix(r.GetString("name"), "zz-b-f") {
				continue
			}
			made++
			if r.GetString("account") != e.accB {
				t.Errorf("filter %s is in account %q", r.Id, r.GetString("account"))
			}
			for _, f := range []string{"category", "tag", "project"} {
				if v := r.GetString(f); v != "" {
					t.Errorf("filter %s stored %s=%q; the foreign id should be dropped", r.GetString("name"), f, v)
				}
			}
		}
		if made != 3 {
			t.Errorf("created %d filters, want 3", made)
		}
		e.secScan(t, e.do("B", http.MethodGet, "/ledger", nil, nil).body)
	})
}

func TestCrossAccountSettingsName(t *testing.T) {
	e := newSecEnv(t)
	userA, err := e.app.FindRecordById("users", e.userA)
	if err != nil {
		t.Fatal(err)
	}
	userA.Set("name", "ZZSEC-A-UserName")
	secSave(t, e.app, userA)

	userB, err := e.app.FindRecordById("users", e.userB)
	if err != nil {
		t.Fatal(err)
	}
	origEmailB := userB.Email()
	origHashB := userB.GetString("password")
	origTokenKeyB := userB.TokenKey()

	before := e.snapshot()
	resp := e.do("B", http.MethodPost, "/settings/name", url.Values{
		"name":    {"ZZSEC-B-UserName"},
		"id":      {e.userA},
		"email":   {"tamper-a@example.invalid"},
		"account": {e.accA},
	}, nil)
	if resp.status != http.StatusSeeOther || resp.header.Get("Location") != "/settings?saved=name" {
		t.Fatalf("B POST /settings/name = %d loc=%q", resp.status, resp.header.Get("Location"))
	}

	// Only user B's record may change, and only its name field.
	after := e.snapshot()
	for coll, recs := range before {
		for id, js := range recs {
			if coll == "users" && id == e.userB {
				continue
			}
			if after[coll][id] != js {
				t.Errorf("%s/%s changed by B's POST /settings/name", coll, id)
			}
		}
	}

	gotB, err := e.app.FindRecordById("users", e.userB)
	if err != nil {
		t.Fatal(err)
	}
	if gotB.GetString("name") != "ZZSEC-B-UserName" || gotB.Email() != origEmailB || gotB.GetString("password") != origHashB || gotB.GetString("account") != e.accB || gotB.TokenKey() != origTokenKeyB {
		t.Fatalf("user B fields unexpected: name=%q email=%q account=%q", gotB.GetString("name"), gotB.Email(), gotB.GetString("account"))
	}

	// Neither user sees the other's name on Settings or Dashboard.
	for _, p := range []string{"/", "/settings"} {
		bodyA := e.do("A", http.MethodGet, p, nil, nil).body
		mustContain(t, bodyA, "ZZSEC-A-UserName")
		mustNotContain(t, bodyA, "ZZSEC-B-UserName")

		bodyB := e.do("B", http.MethodGet, p, nil, nil).body
		mustContain(t, bodyB, "ZZSEC-B-UserName")
		mustNotContain(t, bodyB, "ZZSEC-A-UserName")
	}
}

func TestCrossAccountTrashPurge(t *testing.T) {
	e := newSecEnv(t)
	ctx := context.Background()

	// Create and soft-delete an entry in A with an attached receipt file.
	trashedReceiptA, err := e.led.Create(ctx, e.accA, e.userA, ledger.Input{
		Amount: "6543.21", CategoryID: e.catPlainA, OccurredOn: "2026-12-06",
		Note: "ZZSEC-A-trashed-receipt",
	})
	e.must(err, "create trashed receipt entry A")
	rec, err := e.app.FindRecordById("ledger_entries", trashedReceiptA.ID)
	e.must(err, "find trashedReceiptA")
	f, err := filesystem.NewFileFromBytes(append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, []byte(secReceipt)...), secReceiptName+"-trash.jpg")
	e.must(err, "receipt file")
	rec.Set("receipt", f)
	secSave(t, e.app, rec)
	_, err = e.led.SoftDelete(ctx, e.accA, trashedReceiptA.ID)
	e.must(err, "soft-delete trashed receipt entry A")

	rec, err = e.app.FindRecordById("ledger_entries", trashedReceiptA.ID)
	e.must(err, "reload trashedReceiptA")
	receiptKey := rec.BaseFilesPath() + "/" + rec.GetString("receipt")

	before := e.snapshot()

	// B cannot purge A's trashed entry (with receipt) -> 404, row and receipt remain.
	for _, hdrs := range []map[string]string{nil, {"HX-Request": "true"}} {
		r := e.do("B", http.MethodPost, "/trash/"+trashedReceiptA.ID+"/purge", nil, hdrs)
		if r.status != http.StatusNotFound {
			t.Errorf("B purge A's trashed receipt entry = %d, want 404", r.status)
		}
		e.secScan(t, r.body)
	}
	e.assertUnchanged(t, before)

	fsys, err := e.app.NewFilesystem()
	e.must(err, "NewFilesystem")
	exists, err := fsys.Exists(receiptKey)
	_ = fsys.Close()
	if err != nil || !exists {
		t.Errorf("A's trashed receipt %q missing after B's purge attempt (exists=%v, err=%v)", receiptKey, exists, err)
	}

	// B cannot purge B's own active (non-trashed) entry -> 404, nothing changes.
	rOwn := e.do("B", http.MethodPost, "/trash/"+e.entryB+"/purge", nil, map[string]string{"HX-Request": "true"})
	if rOwn.status != http.StatusNotFound {
		t.Errorf("B purge own non-trashed entry = %d, want 404", rOwn.status)
	}
	e.assertUnchanged(t, before)

	// REST API delete on trashed entry stays 403.
	if d := e.rest(e.tokB, http.MethodDelete, restBase+"ledger_entries/records/"+trashedReceiptA.ID, nil); d.status != http.StatusForbidden {
		t.Errorf("REST delete A's trashed entry = %d, want 403", d.status)
	}
	e.assertUnchanged(t, before)
}

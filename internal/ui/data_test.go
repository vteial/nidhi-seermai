package ui_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"

	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/ui"
	"github.com/vteial/nidhi-seermai/internal/web"
)

const csvBOM = "\xEF\xBB\xBF"
const csvHeader = "date,amount,category,payment_method,note"
const csvExportHeader = "date,amount,category,payment_method,note,tags,project"

func ist(t testing.TB) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func addEntry(t testing.TB, app core.App, acc, user string, in ledger.Input) {
	t.Helper()
	if _, err := ledger.New(app, ist(t)).Create(context.Background(), acc, user, in); err != nil {
		t.Fatalf("create entry %+v: %v", in, err)
	}
}

func entryCount(t testing.TB, app core.App) int {
	t.Helper()
	n, err := app.CountRecords("ledger_entries")
	if err != nil {
		t.Fatal(err)
	}
	return int(n)
}

// uploadBody builds a multipart body with an optional CSV file part and extra text fields.
func uploadBody(t testing.TB, fields map[string]string, fileField, fileName string, data []byte) (io.Reader, string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if fileField != "" {
		part, err := w.CreateFormFile(fileField, fileName)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, w.FormDataContentType()
}

func TestDataRoutesRequireSignIn(t *testing.T) {
	app, _, _ := newSeededApp(t)
	for _, r := range []struct{ method, path string }{
		{http.MethodGet, "/data"},
		{http.MethodGet, "/export.csv"},
		{http.MethodGet, "/export.csv?month=all"},
		{http.MethodGet, "/import-sample.csv"},
		{http.MethodPost, "/import"},
		{http.MethodPost, "/import/confirm"},
	} {
		run(t, app, "unauth "+r.method+" "+r.path, call{
			method: r.method, url: r.path, status: http.StatusSeeOther,
			check: func(t testing.TB, _ *tests.TestApp, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
					t.Errorf("%s %s Location = %q, want /login prefix", r.method, r.path, loc)
				}
			},
		})
	}
}

func TestExportCSVHandler(t *testing.T) {
	app, user, tok := newSeededApp(t)
	acc := user.GetString("account")
	food := getSeededCategoryID(t, app, acc, "Food & Dining")
	transport := getSeededCategoryID(t, app, acc, "Transport")
	addEntry(t, app, acc, user.Id, ledger.Input{Amount: "250", CategoryID: food, OccurredOn: "2020-12-04", PaymentMethod: "upi", Note: "dosai"})
	addEntry(t, app, acc, user.Id, ledger.Input{Amount: "40", CategoryID: transport, OccurredOn: "2020-12-05", Note: "bus, \"express\""})
	addEntry(t, app, acc, user.Id, ledger.Input{Amount: "99", CategoryID: food, OccurredOn: "2020-11-30", Note: "=SUM(A1)"})
	today := time.Now().In(ist(t))
	addEntry(t, app, acc, user.Id, ledger.Input{Amount: "12", CategoryID: food, OccurredOn: today.Format("2006-01-02"), Note: "today row"})

	parse := func(t testing.TB, body string) [][]string {
		t.Helper()
		if !strings.HasPrefix(body, csvBOM+csvExportHeader+"\r\n") {
			t.Fatalf("body does not start with BOM+header: %q", body[:min(60, len(body))])
		}
		recs, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, csvBOM))).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return recs[1:]
	}
	checkHeaders := func(t testing.TB, res *http.Response, wantName *regexp.Regexp) {
		t.Helper()
		if got := res.Header.Get("Content-Type"); got != "text/csv; charset=utf-8" {
			t.Errorf("Content-Type = %q", got)
		}
		if got := res.Header.Get("Content-Disposition"); !wantName.MatchString(got) {
			t.Errorf("Content-Disposition = %q, want match %s", got, wantName)
		}
		if got := res.Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("Cache-Control = %q", got)
		}
		if got := res.Header.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q", got)
		}
	}
	datePart := `\d{4}-\d{2}-\d{2}`

	run(t, app, "month and category", call{
		method: http.MethodGet, tok: tok, status: http.StatusOK,
		url: "/export.csv?month=2020-12&category=" + food,
		check: func(t testing.TB, _ *tests.TestApp, res *http.Response, body string) {
			checkHeaders(t, res, regexp.MustCompile(`^attachment; filename="nidhi-seermai-2020-12-`+datePart+`\.csv"$`))
			rows := parse(t, body)
			if len(rows) != 1 || strings.Join(rows[0], "|") != "2020-12-04|250.00|Food & Dining|upi|dosai||" {
				t.Errorf("rows = %q", rows)
			}
		},
	})
	run(t, app, "month only with quoting", call{
		method: http.MethodGet, tok: tok, status: http.StatusOK, url: "/export.csv?month=2020-12",
		check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
			rows := parse(t, body)
			if len(rows) != 2 || rows[0][0] != "2020-12-05" || rows[0][4] != `bus, "express"` {
				t.Errorf("rows = %q", rows)
			}
			if !strings.Contains(body, `"bus, ""express"""`) {
				t.Errorf("note not CSV-quoted: %q", body)
			}
		},
	})
	run(t, app, "search", call{
		method: http.MethodGet, tok: tok, status: http.StatusOK, url: "/export.csv?month=2020-12&q=DOS",
		check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
			if rows := parse(t, body); len(rows) != 1 || rows[0][4] != "dosai" {
				t.Errorf("rows = %q", rows)
			}
		},
	})
	run(t, app, "month all", call{
		method: http.MethodGet, tok: tok, status: http.StatusOK, url: "/export.csv?month=all",
		check: func(t testing.TB, _ *tests.TestApp, res *http.Response, body string) {
			checkHeaders(t, res, regexp.MustCompile(`^attachment; filename="nidhi-seermai-all-`+datePart+`\.csv"$`))
			rows := parse(t, body)
			if len(rows) != 4 {
				t.Fatalf("rows = %q, want 4", rows)
			}
			if !strings.Contains(body, "'=SUM(A1)") {
				t.Errorf("formula note not prefixed: %q", body)
			}
		},
	})
	cur := today.Format("2006-01")
	for _, u := range []string{"/export.csv?month=2026-13", "/export.csv?month=garbage", "/export.csv"} {
		run(t, app, "fallback "+u, call{
			method: http.MethodGet, tok: tok, status: http.StatusOK, url: u,
			check: func(t testing.TB, _ *tests.TestApp, res *http.Response, body string) {
				checkHeaders(t, res, regexp.MustCompile(`filename="nidhi-seermai-`+cur+`-`+datePart+`\.csv"`))
				rows := parse(t, body)
				if len(rows) != 1 || rows[0][4] != "today row" {
					t.Errorf("rows = %q, want only the current month's row", rows)
				}
			},
		})
	}
}

func TestExportOnlyOwnAccount(t *testing.T) {
	app, user, _ := newSeededApp(t)
	acc := user.GetString("account")
	food := getSeededCategoryID(t, app, acc, "Food & Dining")
	addEntry(t, app, acc, user.Id, ledger.Input{Amount: "250", CategoryID: food, OccurredOn: "2026-12-04", Note: "mine"})
	_, tokB := createSecondAccountUser(t, app)
	run(t, app, "other account export", call{
		method: http.MethodGet, tok: tokB, status: http.StatusOK, url: "/export.csv?month=all&category=" + food,
		check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
			if body != csvBOM+csvExportHeader+"\r\n" {
				t.Errorf("another account's export = %q, want header only", body)
			}
		},
	})
}

func TestImportSampleHandler(t *testing.T) {
	app, _, tok := newSeededApp(t)
	run(t, app, "sample", call{
		method: http.MethodGet, tok: tok, status: http.StatusOK, url: "/import-sample.csv",
		check: func(t testing.TB, _ *tests.TestApp, res *http.Response, body string) {
			if got := res.Header.Get("Content-Type"); got != "text/csv; charset=utf-8" {
				t.Errorf("Content-Type = %q", got)
			}
			if !strings.HasPrefix(body, csvBOM+csvHeader+",tags"+"\r\n") || strings.Count(body, "\r\n") != 4 {
				t.Errorf("sample = %q", body)
			}
		},
	})
}

func TestDataPageAndNav(t *testing.T) {
	app, _, tok := newSeededApp(t)
	run(t, app, "data page", call{
		method: http.MethodGet, tok: tok, status: http.StatusOK, url: "/data",
		want: []string{
			">Import / Export</h1>",
			`href="/export.csv?month=all"`,
			`href="/import-sample.csv"`,
			`accept=".csv,text/csv"`,
			`enctype="multipart/form-data"`,
			`action="/import"`,
			"date, amount, category, payment_method, note, tags",
			"Tags (optional column)",
			"never changes or deletes existing ones",
			`href="/data" aria-current="page"`,
		},
		notWant: []string{"Confirm import"},
	})
	// The Ledger reaches Import / Export through the sidebar only (OOR-039); its Export CSV link sits in the result header (NS-082).
	run(t, app, "sidebar link on the ledger", call{
		method: http.MethodGet, tok: tok, status: http.StatusOK, url: "/ledger",
		want:    []string{`<a href="/data" title="Import / Export">`, `class="result-tools"`},
		notWant: []string{`<a href="/data">Import / Export</a>`, `class="ledger-actions"`, `class="page-actions"`},
	})
}

func TestImportPreviewWritesNothing(t *testing.T) {
	app, user, tok := newSeededApp(t)
	acc := user.GetString("account")
	food := getSeededCategoryID(t, app, acc, "Food & Dining")
	addEntry(t, app, acc, user.Id, ledger.Input{Amount: "250", CategoryID: food, OccurredOn: "2026-12-04", PaymentMethod: "upi", Note: "exists"})
	before := entryCount(t, app)

	data := csvBOM + csvHeader + "\r\n" +
		"2026-12-04,250.00,Food & Dining,upi,exists\r\n" + // duplicate
		"2026-12-05,10,Nope Category,,\r\n" + // error
		"2026-12-06,45.50,Transport,cash,<b>note</b>\r\n" // ok, with markup to check escaping
	body, ct := uploadBody(t, nil, "file", "x.csv", []byte(data))
	run(t, app, "preview", call{
		method: http.MethodPost, url: "/import", tok: tok, body: body, ctype: ct, status: http.StatusOK,
		want: []string{
			"New: 1", "Duplicates: 1", "Errors: 1",
			">Duplicate<", ">Error<", ">New<",
			"Rows with errors", "Line 3", "No active category has this name",
			"₹45.50", "2026-12-06",
			`name="include_duplicates"`, "Also import the rows marked as duplicates",
			`action="/import/confirm"`, `name="csv_text"`, "Confirm import",
			"Nothing has been saved yet",
			"&lt;b&gt;note&lt;/b&gt;",
		},
		notWant: []string{"<b>note</b>", "import.row_error", "import.status", "import.count"},
	})
	if got := entryCount(t, app); got != before {
		t.Fatalf("preview changed ledger_entries: %d -> %d", before, got)
	}
}

func TestImportPreviewShowsFirst100Rows(t *testing.T) {
	app, _, tok := newSeededApp(t)
	var b strings.Builder
	b.WriteString(csvHeader + "\n")
	for i := 0; i < 150; i++ {
		fmt.Fprintf(&b, "2026-12-04,%d,Other,,row%03d\n", i+1, i)
	}
	body, ct := uploadBody(t, nil, "file", "x.csv", []byte(b.String()))
	run(t, app, "preview 150", call{
		method: http.MethodPost, url: "/import", tok: tok, body: body, ctype: ct, status: http.StatusOK,
		want:    []string{"New: 150", "Showing the first 100 of 150 rows", "<td>row099</td>"},
		notWant: []string{"<td>row100</td>"},
	})
}

func TestImportFileLevelErrors(t *testing.T) {
	app, _, tok := newSeededApp(t)
	before := entryCount(t, app)

	rows := func(n int) []byte {
		var b strings.Builder
		b.WriteString(csvHeader + "\n")
		for i := 0; i < n; i++ {
			fmt.Fprintf(&b, "2026-12-04,%d,Other,,\n", i+1)
		}
		return []byte(b.String())
	}
	over := []byte(csvHeader + "\n")
	over = append(over, bytes.Repeat([]byte("a"), ledger.MaxCSVBytes+1-len(over))...)
	cases := []struct {
		name string
		data []byte
		file bool
		want string
	}{
		{"1 MiB plus one byte", over, true, "That file is over 1 MB"},
		{"far over the body cap", bytes.Repeat([]byte("a"), 2<<20), true, "That file is over 1 MB"},
		{"2001 rows", rows(2001), true, "more than 2000 rows"},
		{"missing column", []byte("date,category\n2026-12-04,Other\n"), true, "missing required columns: amount"},
		{"empty file", nil, true, "empty or has no header row"},
		{"not UTF-8", []byte("date,amount,category,note\n2026-12-04,10,Other,caf\xe9\n"), true, "not valid UTF-8"},
		{"malformed CSV", []byte("date,amount,category\n2026-12-04,10,\"Oth\"er\n"), true, "problem near line 2"},
		{"no file part", nil, false, "Choose a CSV file first."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			field := ""
			if tc.file {
				field = "file"
			}
			body, ct := uploadBody(t, nil, field, "x.csv", tc.data)
			run(t, app, tc.name, call{
				method: http.MethodPost, url: "/import", tok: tok, body: body, ctype: ct,
				status:  http.StatusUnprocessableEntity,
				want:    []string{tc.want, `role="alert"`, `action="/import"`},
				notWant: []string{"import.file_error", "Confirm import"},
			})
		})
	}
	if got := entryCount(t, app); got != before {
		t.Fatalf("file-level errors created rows: %d -> %d", before, got)
	}
}

func TestImportConfirmCreatesRows(t *testing.T) {
	app, user, tok := newSeededApp(t)
	acc := user.GetString("account")
	food := getSeededCategoryID(t, app, acc, "Food & Dining")
	addEntry(t, app, acc, user.Id, ledger.Input{Amount: "250", CategoryID: food, OccurredOn: "2026-12-04", PaymentMethod: "upi", Note: "exists"})
	before := entryCount(t, app)

	text := csvBOM + csvHeader + "\r\n" +
		"2026-12-04,250.00,Food & Dining,upi,exists\r\n" +
		"2026-11-05,10,Nope,,\r\n" +
		"2026-11-06,45.50,Transport,cash,new one\r\n" +
		"2026-12-07,5,Other,,later\r\n"

	post := func(name string, fields map[string]string, want []string, notWant ...string) {
		body, ct := uploadBody(t, fields, "", "", nil)
		run(t, app, name, call{
			method: http.MethodPost, url: "/import/confirm", tok: tok, body: body, ctype: ct,
			status: http.StatusOK, want: want, notWant: notWant,
		})
	}
	post("confirm without duplicates", map[string]string{"csv_text": text},
		[]string{"Import finished", "Created: 2", "Tags created: 0", "Skipped duplicates: 1", "Skipped rows with errors: 1",
			`href="/ledger?month=2026-11"`, "View Nov 2026 in the Ledger", `href="/data"`, "skips rows that already exist"},
		"import.result")
	if got := entryCount(t, app); got != before+2 {
		t.Fatalf("rows = %d, want %d", got, before+2)
	}
	// Second POST of the same form: duplicates are skipped again.
	post("confirm again", map[string]string{"csv_text": text},
		[]string{"Created: 0", "Skipped duplicates: 3"}, "View ")
	if got := entryCount(t, app); got != before+2 {
		t.Fatalf("second confirm created rows: %d", got)
	}
	// With the duplicates box ticked they are created.
	post("confirm with duplicates", map[string]string{"csv_text": text, "include_duplicates": "1"},
		[]string{"Created: 3", "Skipped duplicates: 0", "Skipped rows with errors: 1"})
	if got := entryCount(t, app); got != before+5 {
		t.Fatalf("rows = %d, want %d", got, before+5)
	}
	rec, err := app.FindFirstRecordByFilter("ledger_entries", "note = 'new one'")
	if err != nil || rec.GetString("created_by") != user.Id || rec.GetString("account") != acc || rec.GetInt("amount_minor") != 4550 {
		t.Fatalf("imported record = %v, err %v", rec, err)
	}
}

func TestImportConfirmNothingToImport(t *testing.T) {
	app, _, tok := newSeededApp(t)
	data := csvHeader + "\n2026-12-04,10,Nope,,\n"
	body, ct := uploadBody(t, nil, "file", "x.csv", []byte(data))
	run(t, app, "all errors", call{
		method: http.MethodPost, url: "/import", tok: tok, body: body, ctype: ct, status: http.StatusOK,
		want:    []string{"Nothing to import", "Errors: 1", "Choose another file"},
		notWant: []string{"Confirm import", `name="csv_text"`},
	})
}

func TestImportConfirmRevalidatesTamperedInput(t *testing.T) {
	app, user, tok := newSeededApp(t)
	acc := user.GetString("account")
	_, _ = acc, user
	accB, _ := createSecondAccountUser(t, app)
	catCol, _ := app.FindCollectionByNameOrId("categories")
	zeta := core.NewRecord(catCol)
	zeta.Set("account", accB)
	zeta.Set("name", "Zeta Only In B")
	if err := app.Save(zeta); err != nil {
		t.Fatal(err)
	}
	before := entryCount(t, app)

	confirm := func(name, text string, status int, want ...string) {
		body, ct := uploadBody(t, map[string]string{"csv_text": text, "include_duplicates": "1"}, "", "", nil)
		run(t, app, name, call{method: http.MethodPost, url: "/import/confirm", tok: tok, body: body, ctype: ct, status: status, want: want})
	}
	confirm("unknown category", csvHeader+"\n2026-12-04,10,Hacked,,\n", http.StatusOK, "Created: 0", "Skipped rows with errors: 1")
	confirm("another account's category", csvHeader+"\n2026-12-04,10,Zeta Only In B,,\n", http.StatusOK, "Created: 0", "Skipped rows with errors: 1")
	confirm("bad amount and date", csvHeader+"\n31/02/2026,-5,Other,,\n2026-12-04,12.345,Other,,\n", http.StatusOK, "Created: 0", "Skipped rows with errors: 2")
	confirm("oversized note", csvHeader+"\n2026-12-04,10,Other,,"+strings.Repeat("n", 501)+"\n", http.StatusOK, "Created: 0")
	confirm("huge field", csvHeader+"\n2026-12-04,10,Other,,"+strings.Repeat("n", 2<<20)+"\n", http.StatusUnprocessableEntity, "That file is over 1 MB")
	confirm("missing column", "date,category\n2026-12-04,Other\n", http.StatusUnprocessableEntity, "missing required columns: amount")
	confirm("no csv_text", "", http.StatusUnprocessableEntity, "empty or has no header row")
	if got := entryCount(t, app); got != before {
		t.Fatalf("tampered confirms created rows: %d -> %d", before, got)
	}
}

func TestImportDoesNotMatchOtherAccountCategories(t *testing.T) {
	app, _, tok := newSeededApp(t)
	accB, _ := createSecondAccountUser(t, app)
	catCol, _ := app.FindCollectionByNameOrId("categories")
	zeta := core.NewRecord(catCol)
	zeta.Set("account", accB)
	zeta.Set("name", "Zeta Only In B")
	if err := app.Save(zeta); err != nil {
		t.Fatal(err)
	}
	body, ct := uploadBody(t, nil, "file", "x.csv", []byte(csvHeader+"\n2026-12-04,10,Zeta Only In B,,\n"))
	run(t, app, "preview", call{
		method: http.MethodPost, url: "/import", tok: tok, body: body, ctype: ct, status: http.StatusOK,
		want: []string{"Errors: 1", "No active category has this name"},
	})
}

func TestLedgerExportLinkCarriesFilter(t *testing.T) {
	app, user, tok := newSeededApp(t)
	acc := user.GetString("account")
	food := getSeededCategoryID(t, app, acc, "Food & Dining")
	addEntry(t, app, acc, user.Id, ledger.Input{Amount: "250", CategoryID: food, OccurredOn: "2026-12-04", Note: "dosai"})
	wantLink := `href="/export.csv?category=` + food + `&amp;from=2026-12-01&amp;q=dos&amp;to=2026-12-31"`
	q := url.Values{"month": {"2026-12"}, "category": {food}, "q": {"dos"}}.Encode()
	// With no filter the link carries the whole current month as From and To.
	first := time.Now().In(ist(t))
	first = time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, time.UTC)
	curFrom, curTo := first.Format("2006-01-02"), first.AddDate(0, 1, -1).Format("2006-01-02")
	defaultLink := `href="/export.csv?from=` + curFrom + `&amp;to=` + curTo + `"`
	// A month with no entries: the link stays and exports a header-only file.
	emptyLink := `href="/export.csv?from=2020-01-01&amp;to=2020-01-31"`
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"en", "ta"} {
		label := bundle.Translator(lang).T("ledger.export_csv")
		cookie := ui.SessionCookieName + "=" + tok + "; lang=" + lang
		for name, c := range map[string]struct{ url, link string }{
			"filtered":     {"/ledger?" + q, wantLink},
			"default":      {"/ledger", defaultLink},
			"zero results": {"/ledger?month=2020-01", emptyLink},
		} {
			runLang(t, app, lang+" "+name, langCall{
				method: http.MethodGet, url: c.url, cookie: cookie, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, c.link, label)
					assertExportInResultHeader(t, body, c.link)
				},
			})
		}
	}
}

// assertExportInResultHeader checks EX-1: exactly one Export link on the Ledger page, inside
// #ledger-results and .result-header, after the filter form, and not in a page header.
func assertExportInResultHeader(t testing.TB, body, wantLink string) {
	t.Helper()
	if got := strings.Count(body, `href="/export.csv`); got != 1 {
		t.Errorf("href=\"/export.csv occurs %d times on /ledger, want exactly 1", got)
	}
	link := strings.Index(body, wantLink)
	results := strings.Index(body, `id="ledger-results"`)
	header := strings.Index(body, `class="result-header"`)
	form := strings.Index(body, `id="ledger-filter-form"`)
	if link < 0 || results < 0 || header < 0 || form < 0 {
		t.Fatalf("missing marker: link=%d results=%d header=%d form=%d", link, results, header, form)
	}
	if !(form < results && results < header && header < link) {
		t.Errorf("export link not inside the result header: form=%d results=%d header=%d link=%d", form, results, header, link)
	}
	if strings.Contains(body, `class="page-header"`) || strings.Contains(body, `class="page-actions"`) || strings.Contains(body, `class="ledger-actions"`) {
		t.Errorf("/ledger still renders a page header or ledger-actions block")
	}
	// The sticky block still holds the result line and the sort link, with Export beside them.
	sticky := strings.Index(body, `class="ledger-sticky"`)
	sort := strings.Index(body, `class="sort-control"`)
	if sticky < 0 || sort < 0 || !(sticky < link && link < sort) {
		t.Errorf("sticky block order wrong: sticky=%d link=%d sort=%d", sticky, link, sort)
	}
}

// Load more returns only the rows; it must not carry an Export link or the result header.
func TestLedgerLoadMoreFragmentHasNoExportLink(t *testing.T) {
	app, user, tok := newSeededApp(t)
	acc := user.GetString("account")
	food := getSeededCategoryID(t, app, acc, "Food & Dining")
	for i := 0; i < 30; i++ {
		addEntry(t, app, acc, user.Id, ledger.Input{Amount: "10", CategoryID: food, OccurredOn: "2026-12-04", Note: fmt.Sprintf("bulk-%02d", i)})
	}
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	loadMoreRe := regexp.MustCompile(`hx-get="([^"]+)"`)
	for _, lang := range []string{"en", "ta"} {
		cookie := ui.SessionCookieName + "=" + tok + "; lang=" + lang
		label := bundle.Translator(lang).T("ledger.export_csv")
		var more string
		runLang(t, app, lang+" page 1", langCall{
			method: http.MethodGet, url: "/ledger?month=2026-12", cookie: cookie, status: http.StatusOK,
			check: func(t testing.TB, _ *http.Response, body string) {
				idx := strings.Index(body, `id="load-more-wrap"`)
				if idx < 0 {
					t.Fatal("missing load-more-wrap")
				}
				m := loadMoreRe.FindStringSubmatch(body[idx:])
				if len(m) < 2 {
					t.Fatal("missing hx-get in load-more-wrap")
				}
				more = strings.ReplaceAll(m[1], "&amp;", "&")
			},
		})
		runLang(t, app, lang+" load more", langCall{
			method: http.MethodGet, url: more, cookie: cookie, headers: map[string]string{"HX-Request": "true"}, status: http.StatusOK,
			check: func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, `class="expense-row"`)
				mustNotContain(t, body, `/export.csv`, `result-header`, `result-tools`, label)
			},
		})
	}
}
func cookieFor(tok string) string { return "nidhi_seermai_session=" + tok }

func TestNewTemplatesAreStaticAndKeysExist(t *testing.T) {
	banned := regexp.MustCompile(`(?i)hx-on|\son[a-z]+\s*=|<script|style\s*=|javascript:`)
	for _, name := range []string{
		"templates/pages/data.html",
		"templates/partials/import_preview.html",
		"templates/partials/import_result.html",
	} {
		raw, err := fs.ReadFile(web.Templates, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if m := banned.FindString(string(raw)); m != "" {
			t.Errorf("%s contains %q (no inline scripts, styles or handlers allowed)", name, m)
		}
	}
}

// Keys written in data.go (reason and status mappings) must exist in en.json.
func TestDataHandlerKeysExistInEn(t *testing.T) {
	src, err := os.ReadFile("data.go")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../i18n/messages/en.json")
	if err != nil {
		t.Fatal(err)
	}
	var en map[string]string
	if err := json.Unmarshal(raw, &en); err != nil {
		t.Fatal(err)
	}
	keys := regexp.MustCompile(`"((?:import|data|ledger)\.[a-z_.]*[a-z_])"`).FindAllStringSubmatch(string(src), -1)
	if len(keys) < 15 {
		t.Fatalf("found only %d keys in data.go", len(keys))
	}
	for _, k := range keys {
		if _, ok := en[k[1]]; !ok {
			t.Errorf("key %q used in data.go is missing from en.json", k[1])
		}
	}
	// Dynamic keys built from a status or field name.
	for _, k := range []string{"import.status.ok", "import.status.duplicate", "import.status.error",
		"import.field.date", "import.field.amount", "import.field.category", "import.field.payment_method", "import.field.note", "import.field.tags", "import.field.project"} {
		if _, ok := en[k]; !ok {
			t.Errorf("key %q missing from en.json", k)
		}
	}
}

func TestImportPreviewExplainsEveryRowReason(t *testing.T) {
	app, user, tok := newSeededApp(t)
	catCol, _ := app.FindCollectionByNameOrId("categories")
	arch := core.NewRecord(catCol)
	arch.Set("account", user.GetString("account"))
	arch.Set("name", "Old Archived")
	arch.Set("archived", true)
	if err := app.Save(arch); err != nil {
		t.Fatal(err)
	}
	data := csvHeader + "\n" +
		",10,Other,,\n" + // date missing
		"31/02/2026,10,Other,,\n" + // date invalid
		"2026-12-04,abc,Other,,\n" + // amount invalid char
		"2026-12-04,0,Other,,\n" + // amount zero
		"2026-12-04,10,,,\n" + // category missing
		"2026-12-04,10,Nope,,\n" + // category unknown
		"2026-12-04,10,Old Archived,,\n" + // category archived
		"2026-12-04,10,Other,paypal,\n" + // payment method
		"2026-12-04,10,Other,," + strings.Repeat("n", 501) + "\n" // note
	body, ct := uploadBody(t, nil, "file", "x.csv", []byte(data))
	run(t, app, "reasons", call{
		method: http.MethodPost, url: "/import", tok: tok, body: body, ctype: ct, status: http.StatusOK,
		want: []string{
			"Errors: 9", "The date is missing.", "The date is not valid.", "Enter digits only",
			"Amount must be greater than zero.", "The category is missing.", "No active category has this name.",
			"This category is archived.", "The payment method must be blank", "The note is longer than 500 characters.",
		},
		notWant: []string{"import.row_error", "import.field", "error.amount"},
	})
}

func TestImportTagsPreviewAndConfirmUI(t *testing.T) {
	app, user, tok := newSeededApp(t)
	acc := user.GetString("account")
	svc := ledger.New(app, ist(t))
	if _, err := svc.CreateTag(context.Background(), acc, "Office"); err != nil {
		t.Fatal(err)
	}
	beforeEntries := entryCount(t, app)

	csvBody := csvBOM + csvHeader + ",tags" + "\r\n" +
		"2026-12-04,250,Food & Dining,upi,team lunch,office; trip\r\n" +
		"2026-12-05,10,Other,,too many,a; b; c; d; e; f\r\n" +
		"2026-12-05,10,Other,,too long," + strings.Repeat("t", 31) + "\r\n" +
		"2026-12-05,10,Other,,comma tag,\"x, y\"\r\n"

	// Preview shows Tags column, New tags count (1: trip), and the three tag errors; writes nothing.
	body, ct := uploadBody(t, nil, "file", "tags.csv", []byte(csvBody))
	run(t, app, "preview with tags", call{
		method: http.MethodPost, url: "/import", tok: tok, body: body, ctype: ct, status: http.StatusOK,
		want: []string{
			`<th scope="col">Tags</th>`,
			"<td>Office, trip</td>",
			"New tags this import will create: 1",
			"Tags: A row can have at most 5 tags.",
			"Tags: A tag name is longer than 30 characters.",
			"Tags: A tag name has a character that is not allowed, such as a comma.",
		},
		notWant: []string{"import.col.tags", "import.preview.new_tags", "import.row_error"},
	})
	if tags, _ := svc.ListTags(context.Background(), acc); len(tags) != 1 {
		t.Fatalf("preview created tags: %+v", tags)
	}
	if got := entryCount(t, app); got != beforeEntries {
		t.Fatalf("preview created entries: %d -> %d", beforeEntries, got)
	}

	// Confirm creates the entry and the 1 new tag; result page shows Tags created: 1.
	confirmBody, confirmCT := uploadBody(t, map[string]string{"csv_text": csvBody}, "", "", nil)
	run(t, app, "confirm with tags", call{
		method: http.MethodPost, url: "/import/confirm", tok: tok, body: confirmBody, ctype: confirmCT, status: http.StatusOK,
		want: []string{
			"Created: 1",
			"Tags created: 1",
			"Skipped rows with errors: 3",
		},
		notWant: []string{"import.result.tags_created"},
	})
	if tags, _ := svc.ListTags(context.Background(), acc); len(tags) != 2 {
		t.Fatalf("confirm tags = %+v, want 2", tags)
	}

	// Five-column preview hides the New tags line when NewTags == 0.
	fiveBody, fiveCT := uploadBody(t, nil, "file", "five.csv", []byte(csvHeader+"\n2026-12-06,25,Other,,plain\n"))
	run(t, app, "five col preview no new tags line", call{
		method: http.MethodPost, url: "/import", tok: tok, body: fiveBody, ctype: fiveCT, status: http.StatusOK,
		want:    []string{"New: 1", `<th scope="col">Tags</th>`},
		notWant: []string{"New tags this import will create"},
	})
}

// taText reads a Tamil string from ta.json (never retyped here) and fills {n}.
func taFilled(t testing.TB, key string, n int) string {
	t.Helper()
	raw, err := os.ReadFile("../i18n/messages/ta.json")
	if err != nil {
		t.Fatal(err)
	}
	var ta map[string]string
	if err := json.Unmarshal(raw, &ta); err != nil {
		t.Fatal(err)
	}
	v, ok := ta[key]
	if !ok {
		t.Fatalf("ta.json lacks %q", key)
	}
	return strings.ReplaceAll(v, "{n}", fmt.Sprint(n))
}

func enText(t testing.TB, key string) string {
	t.Helper()
	raw, err := os.ReadFile("../i18n/messages/en.json")
	if err != nil {
		t.Fatal(err)
	}
	var en map[string]string
	if err := json.Unmarshal(raw, &en); err != nil {
		t.Fatal(err)
	}
	return en[key]
}

// NS-060: a seven-column file with a new, an open and a closed project.
func TestImportProjectColumnPreviewAndConfirmUI(t *testing.T) {
	app, user, tok := newSeededApp(t)
	acc := user.GetString("account")
	svc := ledger.New(app, ist(t))
	ctx := context.Background()
	open, err := svc.CreateProject(ctx, acc, ledger.ProjectInput{Name: "Kitchen Reno"})
	if err != nil {
		t.Fatal(err)
	}
	closed, err := svc.CreateProject(ctx, acc, ledger.ProjectInput{Name: "Old Trip"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CloseProject(ctx, acc, closed.ID); err != nil {
		t.Fatal(err)
	}
	beforeEntries := entryCount(t, app)
	csvBody := csvBOM + csvExportHeader + "\r\n" +
		"2026-12-04,250,Food & Dining,upi,paint,,kitchen reno\r\n" + // open (other capitals)
		"2026-12-05,100,Other,,shed roof,,Garden Shed\r\n" + // new
		"2026-12-06,60,Other,,old trip bus,,Old Trip\r\n" + // closed
		"2026-12-07,20,Other,,no project,,\r\n" + // blank
		"2026-12-08,30,Other,,long name,," + strings.Repeat("p", 61) + "\r\n"

	// English preview.
	body, ct := uploadBody(t, nil, "file", "projects.csv", []byte(csvBody))
	run(t, app, "preview en", call{
		method: http.MethodPost, url: "/import", tok: tok, body: body, ctype: ct, status: http.StatusOK,
		want: []string{
			`<th scope="col">Project</th>`,
			"<td>Kitchen Reno</td>", "<td>Garden Shed</td>",
			"New projects this import will create: 1",
			"Project: This project is closed.",
			"Project: A project name is longer than 60 characters.",
			"New: 3",
		},
		notWant: []string{"import.col.project", "import.preview.new_projects", "import.row_error", "import.field.project"},
	})
	if n, _ := app.CountRecords("projects"); n != 2 {
		t.Fatalf("preview created a project: count = %d", n)
	}
	if got := entryCount(t, app); got != beforeEntries {
		t.Fatalf("preview created entries")
	}

	// Tamil preview: text comes from ta.json.
	taBody, taCT := uploadBody(t, nil, "file", "projects.csv", []byte(csvBody))
	run(t, app, "preview ta", call{
		method: http.MethodPost, url: "/import", tok: tok + "; lang=ta", body: taBody, ctype: taCT, status: http.StatusOK,
		want: []string{
			`<th scope="col">` + taFilled(t, "import.col.project", 0) + `</th>`,
			taFilled(t, "import.preview.new_projects", 1),
			taFilled(t, "import.field.project", 0) + ": " + taFilled(t, "import.row_error.project_closed", 0),
			taFilled(t, "import.field.project", 0) + ": " + taFilled(t, "import.row_error.project_too_long", 0),
		},
		notWant: []string{"import.col.project", "import.preview.new_projects", "import.row_error.project", "import.field.project", "This project is closed."},
	})

	// Confirm: result, the new project on /projects, and the links.
	confirmBody, confirmCT := uploadBody(t, map[string]string{"csv_text": csvBody}, "", "", nil)
	run(t, app, "confirm", call{
		method: http.MethodPost, url: "/import/confirm", tok: tok, body: confirmBody, ctype: confirmCT, status: http.StatusOK,
		want:    []string{"Created: 3", "Projects created: 1", "Skipped rows with errors: 2"},
		notWant: []string{"import.result.projects_created"},
	})
	run(t, app, "projects page", call{
		method: http.MethodGet, url: "/projects", tok: tok, status: http.StatusOK,
		want: []string{"Garden Shed", "Kitchen Reno", "Old Trip"},
	})
	projs, err := svc.ListProjects(ctx, acc)
	if err != nil || len(projs) != 3 {
		t.Fatalf("projects = %+v, %v", projs, err)
	}
	for _, p := range projs {
		switch p.Name {
		case "Garden Shed":
			if p.Status != ledger.ProjectStatusOpen || p.Start != "" || p.End != "" || p.BudgetMinor != 0 || p.EntryCount != 1 {
				t.Errorf("Garden Shed = %+v", p)
			}
		case "Kitchen Reno":
			if p.ID != open.ID || p.EntryCount != 1 {
				t.Errorf("Kitchen Reno = %+v", p)
			}
		case "Old Trip":
			if p.Status != ledger.ProjectStatusClosed || p.EntryCount != 0 {
				t.Errorf("Old Trip = %+v", p)
			}
		}
	}
	// Tamil result line.
	taConfirmBody, taConfirmCT := uploadBody(t, map[string]string{"csv_text": csvBody}, "", "", nil)
	run(t, app, "confirm ta", call{
		method: http.MethodPost, url: "/import/confirm", tok: tok + "; lang=ta", body: taConfirmBody, ctype: taConfirmCT, status: http.StatusOK,
		want: []string{taFilled(t, "import.result.projects_created", 0)},
	})
}

func TestImportHintsMentionProjectColumn(t *testing.T) {
	app, _, tok := newSeededApp(t)
	run(t, app, "data page en", call{
		method: http.MethodGet, url: "/data", tok: tok, status: http.StatusOK,
		want:    []string{"tags, project. The first three are required.", enText(t, "data.import.hint_project")},
		notWant: []string{"data.import.hint_project"},
	})
	run(t, app, "data page ta", call{
		method: http.MethodGet, url: "/data", tok: tok + "; lang=ta", status: http.StatusOK,
		want:    []string{taFilled(t, "data.import.hint_project", 0), taFilled(t, "data.import.hint_columns", 0)},
		notWant: []string{"data.import.hint_project"},
	})
}

func TestSettingsShowsProjectsCount(t *testing.T) {
	app, user, tok := newSeededApp(t)
	acc := user.GetString("account")
	svc := ledger.New(app, ist(t))
	for _, n := range []string{"Kitchen Reno", "Garden Shed"} {
		if _, err := svc.CreateProject(context.Background(), acc, ledger.ProjectInput{Name: n}); err != nil {
			t.Fatal(err)
		}
	}
	run(t, app, "settings en", call{
		method: http.MethodGet, url: "/settings", tok: tok, status: http.StatusOK,
		want: []string{"Projects: 2"}, notWant: []string{"settings.backup.count_projects"},
	})
	run(t, app, "settings ta", call{
		method: http.MethodGet, url: "/settings", tok: tok + "; lang=ta", status: http.StatusOK,
		want: []string{taFilled(t, "settings.backup.count_projects", 2)}, notWant: []string{"settings.backup.count_projects", "Projects: 2"},
	})
}

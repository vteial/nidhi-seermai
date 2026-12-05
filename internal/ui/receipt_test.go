package ui_test

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/vteial/oorangadi/internal/ledger"
	"github.com/vteial/oorangadi/internal/web"
)

// Generated test bytes only: enough of each header for content sniffing.
var (
	testPNG = append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), make([]byte, 40)...)
	testPDF = append([]byte("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n"), make([]byte, 40)...)
	testJPG = append([]byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00"), make([]byte, 40)...)
)

type filePart struct {
	name string
	data []byte
}

// multipartForm builds a browser-like body: text fields first, the file input last.
// A nil file sends the empty file part a browser sends when nothing was chosen.
func multipartForm(t testing.TB, fields url.Values, file *filePart) (io.Reader, string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, k := range []string{"amount", "category_id", "occurred_on", "payment_method", "note", "ai_source_text", "ai_confidence", "remove_receipt"} {
		for _, v := range fields[k] {
			if err := w.WriteField(k, v); err != nil {
				t.Fatal(err)
			}
		}
	}
	if file == nil {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="receipt"; filename=""`)
		h.Set("Content-Type", "application/octet-stream")
		if _, err := w.CreatePart(h); err != nil {
			t.Fatal(err)
		}
	} else {
		part, err := w.CreateFormFile("receipt", file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, w.FormDataContentType()
}

func expenseFields(catID string) url.Values {
	return url.Values{
		"amount": {"12.50"}, "category_id": {catID}, "occurred_on": {"2026-12-03"},
		"payment_method": {"upi"}, "note": {"typed note"},
	}
}

func receiptKeyOf(t testing.TB, app core.App, id string) string {
	t.Helper()
	rec, err := app.FindRecordById("ledger_entries", id)
	if err != nil {
		t.Fatalf("reload %s: %v", id, err)
	}
	if rec.GetString("receipt") == "" {
		return ""
	}
	return rec.BaseFilesPath() + "/" + rec.GetString("receipt")
}

func storageHas(t testing.TB, app core.App, key string) bool {
	t.Helper()
	fsys, err := app.NewFilesystem()
	if err != nil {
		t.Fatal(err)
	}
	defer fsys.Close()
	ok, err := fsys.Exists(key)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func storageGone(t testing.TB, app core.App, key string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !storageHas(t, app, key) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("file %q still in storage", key)
}

func storageCount(t testing.TB, app core.App) int {
	t.Helper()
	fsys, err := app.NewFilesystem()
	if err != nil {
		t.Fatal(err)
	}
	defer fsys.Close()
	objs, err := fsys.List("")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, o := range objs {
		if !strings.Contains(o.Key, "thumbs_") {
			n++
		}
	}
	return n
}

// seedEntryWithReceipt creates an entry through the service so it owns a stored file.
func seedEntryWithReceipt(t testing.TB, app core.App, accountID, userID, catID string, data []byte) ledger.Entry {
	t.Helper()
	f, err := filesystem.NewFileFromBytes(data, "client-name.png")
	if err != nil {
		t.Fatal(err)
	}
	e, err := ledger.New(app, fixedNow().Location()).Create(context.Background(), accountID, userID, ledger.Input{
		Amount: "99", CategoryID: catID, OccurredOn: "2026-12-03", Note: "with receipt", Receipt: f,
	})
	if err != nil {
		t.Fatalf("seed entry failed: %v", err)
	}
	return e
}

func TestReceiptMultipartCreate(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	catID := getSeededCategoryID(t, app, user.GetString("account"), "Food & Dining")

	body, ct := multipartForm(t, expenseFields(catID), &filePart{"holiday photo (1).png", testPNG})
	run(t, app, "multipart create", call{
		method: http.MethodPost, url: "/expenses", tok: tok, htmx: true, body: body, ctype: ct,
		status: http.StatusOK,
		want: []string{
			`Saved: ₹12.50 Food &amp; Dining`,
			`>Receipt</a>`, `target="_blank"`, `rel="noopener noreferrer"`,
		},
		check: func(t testing.TB, app *tests.TestApp, _ *http.Response, resp string) {
			rec := newestEntry(t, app)
			name := rec.GetString("receipt")
			if !regexp.MustCompile(`^receipt_[a-z0-9]{16}\.png$`).MatchString(name) {
				t.Errorf("stored name = %q, want receipt_<random>.png (never the client name)", name)
			}
			if !strings.Contains(resp, "/expenses/"+rec.Id+"/receipt") {
				t.Errorf("response does not link /expenses/%s/receipt", rec.Id)
			}
			if !storageHas(t, app, receiptKeyOf(t, app, rec.Id)) {
				t.Errorf("file not in storage")
			}
			if strings.Contains(resp, "/api/files") {
				t.Errorf("response must never link /api/files")
			}
		},
	})
}

func TestReceiptCreateWithoutFile(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	catID := getSeededCategoryID(t, app, user.GetString("account"), "Food & Dining")

	t.Run("multipart with the empty file part a browser sends", func(t *testing.T) {
		body, ct := multipartForm(t, expenseFields(catID), nil)
		run(t, app, "multipart no file", call{
			method: http.MethodPost, url: "/expenses", tok: tok, htmx: true, body: body, ctype: ct,
			status: http.StatusOK, notWant: []string{`>Receipt</a>`},
			check: func(t testing.TB, app *tests.TestApp, _ *http.Response, _ string) {
				if rec := newestEntry(t, app); rec.GetString("receipt") != "" || rec.GetString("note") != "typed note" {
					t.Errorf("unexpected record: receipt=%q note=%q", rec.GetString("receipt"), rec.GetString("note"))
				}
			},
		})
	})

	t.Run("urlencoded post still works", func(t *testing.T) {
		run(t, app, "urlencoded", call{
			method: http.MethodPost, url: "/expenses", tok: tok, htmx: true, form: expenseFields(catID),
			status: http.StatusOK, notWant: []string{`>Receipt</a>`},
		})
	})

	t.Run("plain multipart redirects to /add", func(t *testing.T) {
		body, ct := multipartForm(t, expenseFields(catID), &filePart{"r.pdf", testPDF})
		run(t, app, "plain multipart", call{
			method: http.MethodPost, url: "/expenses", tok: tok, body: body, ctype: ct,
			status: http.StatusSeeOther,
			check: func(t testing.TB, app *tests.TestApp, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); loc != "/add" {
					t.Errorf("Location = %q, want /add", loc)
				}
				if !strings.HasSuffix(newestEntry(t, app).GetString("receipt"), ".pdf") {
					t.Errorf("pdf not stored")
				}
			},
		})
	})
}

func TestReceiptErrorsKeepTypedValues(t *testing.T) {
	cases := []struct {
		name string
		file *filePart
		want string
	}{
		{"svg", &filePart{"logo.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)}, "Use a photo (JPEG, PNG, WebP, GIF, HEIC, AVIF) or a PDF. Choose the file again."},
		{"text renamed png", &filePart{"x.png", []byte("plain text, not a picture")}, "Use a photo (JPEG, PNG, WebP, GIF, HEIC, AVIF) or a PDF."},
		{"empty named file", &filePart{"empty.png", nil}, "That file is empty. Choose the file again."},
		{"5 MiB plus 1", &filePart{"big.png", append(append([]byte{}, testPNG...), make([]byte, 5*1024*1024+1-len(testPNG))...)}, "That file is over 5 MB. Choose a smaller file."},
		{"body over the 6 MiB cap", &filePart{"huge.png", append(append([]byte{}, testPNG...), make([]byte, 7*1024*1024)...)}, "That file is over 5 MB. Choose a smaller file."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, user, tok := newQuickAddApp(t, "rules", discardLogger())
			catID := getSeededCategoryID(t, app, user.GetString("account"), "Food & Dining")
			fields := expenseFields(catID)
			fields.Set("ai_source_text", "12.5 typed")
			fields.Set("ai_confidence", "70")

			for _, htmx := range []bool{true, false} {
				body, ct := multipartForm(t, fields, tc.file)
				run(t, app, tc.name, call{
					method: http.MethodPost, url: "/expenses", tok: tok, htmx: htmx, body: body, ctype: ct,
					status: http.StatusUnprocessableEntity,
					want: []string{
						tc.want, `aria-invalid="true"`, `role="alert"`, `id="receipt-error"`,
						`value="12.50"`, `value="2026-12-03"`, `value="typed note"`,
						`<option value="` + catID + `" selected>`, `<option value="upi" selected>`,
						`name="ai_source_text" value="12.5 typed"`,
					},
					check: func(t testing.TB, app *tests.TestApp, _ *http.Response, resp string) {
						if n, _ := app.CountRecords("ledger_entries"); n != 0 {
							t.Errorf("a failed save wrote %d rows", n)
						}
						if n := storageCount(t, app); n != 0 {
							t.Errorf("%d file(s) stored after a failed save", n)
						}
						if htmx == (strings.Contains(resp, "<!doctype html>")) {
							t.Errorf("htmx=%v but whole-page=%v", htmx, strings.Contains(resp, "<!doctype html>"))
						}
					},
				})
			}
		})
	}
}

func TestReceiptOtherFieldErrorAsksToChooseTheFileAgain(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	catID := getSeededCategoryID(t, app, user.GetString("account"), "Food & Dining")
	fields := expenseFields(catID)
	fields.Set("amount", "12.345")

	body, ct := multipartForm(t, fields, &filePart{"ok.png", testPNG})
	run(t, app, "other error with file", call{
		method: http.MethodPost, url: "/expenses", tok: tok, htmx: true, body: body, ctype: ct,
		status:  http.StatusUnprocessableEntity,
		want:    []string{`Use at most 2 decimal places.`, `Your receipt file was not kept. Choose the file again.`, `value="12.345"`, `value="typed note"`},
		notWant: []string{`id="receipt-error"`},
		check: func(t testing.TB, app *tests.TestApp, _ *http.Response, _ string) {
			if n := storageCount(t, app); n != 0 {
				t.Errorf("%d file(s) stored after a failed save", n)
			}
		},
	})
}

func TestReceiptRouteServesThroughTheSession(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	acc := user.GetString("account")
	catID := getSeededCategoryID(t, app, acc, "Food & Dining")
	e := seedEntryWithReceipt(t, app, acc, user.Id, catID, testPNG)
	path := "/expenses/" + e.ID + "/receipt"

	run(t, app, "signed out", call{
		method: http.MethodGet, url: path, status: http.StatusSeeOther,
		check: func(t testing.TB, _ *tests.TestApp, res *http.Response, _ string) {
			if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
				t.Errorf("Location = %q, want /login prefix", loc)
			}
		},
	})

	run(t, app, "inline", call{
		method: http.MethodGet, url: path, tok: tok, status: http.StatusOK,
		check: func(t testing.TB, _ *tests.TestApp, res *http.Response, resp string) {
			if resp != string(testPNG) {
				t.Errorf("body differs: got %d bytes, want %d", len(resp), len(testPNG))
			}
			want := map[string]string{
				"Content-Type":           "image/png",
				"Cache-Control":          "private, no-store",
				"X-Content-Type-Options": "nosniff",
				"Content-Disposition":    `inline; filename="receipt-2026-12-03.png"`,
			}
			for k, v := range want {
				if got := res.Header.Get(k); got != v {
					t.Errorf("%s = %q, want %q", k, got, v)
				}
			}
			if strings.Contains(res.Header.Get("Content-Disposition"), e.ReceiptName) {
				t.Errorf("Content-Disposition leaks the stored name")
			}
		},
	})

	run(t, app, "download", call{
		method: http.MethodGet, url: path + "?download=1", tok: tok, status: http.StatusOK,
		check: func(t testing.TB, _ *tests.TestApp, res *http.Response, _ string) {
			if got := res.Header.Get("Content-Disposition"); got != `attachment; filename="receipt-2026-12-03.png"` {
				t.Errorf("Content-Disposition = %q", got)
			}
		},
	})

	run(t, app, "unknown id", call{method: http.MethodGet, url: "/expenses/doesnotexist1/receipt", tok: tok, status: http.StatusNotFound})

	// An entry without a receipt.
	plain, err := ledger.New(app, fixedNow().Location()).Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "5", CategoryID: catID, OccurredOn: "2026-12-03",
	})
	if err != nil {
		t.Fatal(err)
	}
	run(t, app, "no receipt", call{method: http.MethodGet, url: "/expenses/" + plain.ID + "/receipt", tok: tok, status: http.StatusNotFound})

	// Another account gets 404, never 403.
	_, tokB := createSecondAccountUser(t, app)
	run(t, app, "other account", call{method: http.MethodGet, url: path, tok: tokB, status: http.StatusNotFound})

	// Soft-deleted entries are not served; restore brings the file back.
	run(t, app, "delete", call{method: http.MethodDelete, url: "/expenses/" + e.ID, tok: tok, htmx: true, status: http.StatusOK})
	run(t, app, "deleted entry", call{method: http.MethodGet, url: path, tok: tok, status: http.StatusNotFound})
	run(t, app, "trash shows no receipt link", call{
		method: http.MethodGet, url: "/trash", tok: tok, status: http.StatusOK,
		want: []string{`with receipt`}, notWant: []string{`/receipt`},
	})
	run(t, app, "restore", call{
		method: http.MethodPost, url: "/expenses/" + e.ID + "/restore", tok: tok, htmx: true, status: http.StatusOK,
		want: []string{`href="/expenses/` + e.ID + `/receipt"`},
	})
	run(t, app, "served again after restore", call{method: http.MethodGet, url: path, tok: tok, status: http.StatusOK})
}

func TestReceiptLinkOnLedgerAndAddRows(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	acc := user.GetString("account")
	e := seedEntryWithReceipt(t, app, acc, user.Id, getSeededCategoryID(t, app, acc, "Food & Dining"), testPNG)
	link := `href="/expenses/` + e.ID + `/receipt"`

	run(t, app, "ledger", call{method: http.MethodGet, url: "/ledger?month=2026-12", tok: tok, status: http.StatusOK, want: []string{link, `rel="noopener noreferrer"`}})
	run(t, app, "add recent", call{method: http.MethodGet, url: "/add", tok: tok, status: http.StatusOK, want: []string{link}})
}

func TestReceiptEditReplaceAndRemove(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	acc := user.GetString("account")
	catID := getSeededCategoryID(t, app, acc, "Food & Dining")
	e := seedEntryWithReceipt(t, app, acc, user.Id, catID, testPNG)
	oldKey := receiptKeyOf(t, app, e.ID)
	plain, err := ledger.New(app, fixedNow().Location()).Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "5", CategoryID: catID, OccurredOn: "2026-12-03",
	})
	if err != nil {
		t.Fatal(err)
	}

	run(t, app, "edit form with receipt", call{
		method: http.MethodGet, url: "/expenses/" + e.ID + "/edit", tok: tok, htmx: true, status: http.StatusOK,
		want: []string{
			`View receipt`, `name="remove_receipt"`, `Remove the receipt`, `href="/expenses/` + e.ID + `/receipt"`,
			`target="_blank"`, `rel="noopener noreferrer"`, `enctype="multipart/form-data"`, `hx-encoding="multipart/form-data"`,
			`type="file"`, `accept="image/*,application/pdf"`, `capture="environment"`,
		},
		notWant: []string{`Attach the file after filling the form.`},
	})
	run(t, app, "edit form without receipt", call{
		method: http.MethodGet, url: "/expenses/" + plain.ID + "/edit", tok: tok, htmx: true, status: http.StatusOK,
		want: []string{`type="file"`}, notWant: []string{`View receipt`, `remove_receipt`},
	})

	fields := expenseFields(catID)
	body, ct := multipartForm(t, fields, &filePart{"new.pdf", testPDF})
	run(t, app, "replace", call{
		method: http.MethodPut, url: "/expenses/" + e.ID, tok: tok, htmx: true, body: body, ctype: ct,
		status: http.StatusOK, want: []string{`/expenses/` + e.ID + `/receipt`},
		check: func(t testing.TB, app *tests.TestApp, _ *http.Response, _ string) {
			newKey := receiptKeyOf(t, app, e.ID)
			if newKey == "" || newKey == oldKey || !strings.HasSuffix(newKey, ".pdf") {
				t.Errorf("receipt not replaced: %q -> %q", oldKey, newKey)
			}
			storageGone(t, app, oldKey)
			if !storageHas(t, app, newKey) {
				t.Errorf("replacement missing from storage")
			}
		},
	})

	// Neither a file nor the checkbox: unchanged.
	keptKey := receiptKeyOf(t, app, e.ID)
	body, ct = multipartForm(t, fields, nil)
	run(t, app, "keep", call{
		method: http.MethodPut, url: "/expenses/" + e.ID, tok: tok, htmx: true, body: body, ctype: ct, status: http.StatusOK,
		check: func(t testing.TB, app *tests.TestApp, _ *http.Response, _ string) {
			if receiptKeyOf(t, app, e.ID) != keptKey || !storageHas(t, app, keptKey) {
				t.Errorf("an edit without file or checkbox changed the receipt")
			}
		},
	})

	// A rejected replacement keeps the current file and keeps typed values.
	body, ct = multipartForm(t, fields, &filePart{"bad.png", []byte("not an image")})
	run(t, app, "rejected replacement", call{
		method: http.MethodPut, url: "/expenses/" + e.ID, tok: tok, htmx: true, body: body, ctype: ct,
		status: http.StatusUnprocessableEntity,
		want:   []string{`Use a photo (JPEG`, `value="typed note"`, `View receipt`, `id="edit-receipt-error-` + e.ID + `"`},
		check: func(t testing.TB, app *tests.TestApp, _ *http.Response, _ string) {
			if receiptKeyOf(t, app, e.ID) != keptKey || !storageHas(t, app, keptKey) {
				t.Errorf("a rejected replacement removed the current receipt")
			}
		},
	})

	// Remove with the checkbox.
	rm := expenseFields(catID)
	rm.Set("remove_receipt", "1")
	body, ct = multipartForm(t, rm, nil)
	run(t, app, "remove", call{
		method: http.MethodPut, url: "/expenses/" + e.ID, tok: tok, htmx: true, body: body, ctype: ct,
		status: http.StatusOK, notWant: []string{`/receipt`},
		check: func(t testing.TB, app *tests.TestApp, _ *http.Response, _ string) {
			if receiptKeyOf(t, app, e.ID) != "" {
				t.Errorf("receipt not removed")
			}
			storageGone(t, app, keptKey)
		},
	})
	run(t, app, "receipt route after remove", call{method: http.MethodGet, url: "/expenses/" + e.ID + "/receipt", tok: tok, status: http.StatusNotFound})
}

func TestReceiptFilesAreNotPubliclyReachable(t *testing.T) {
	app, user, _ := newQuickAddApp(t, "rules", discardLogger())
	acc := user.GetString("account")
	e := seedEntryWithReceipt(t, app, acc, user.Id, getSeededCategoryID(t, app, acc, "Food & Dining"), testPNG)

	url := "/api/files/ledger_entries/" + e.ID + "/" + e.ReceiptName
	run(t, app, "/api/files without a token", call{method: http.MethodGet, url: url, status: http.StatusNotFound})

	// Control: with protection switched off the same URL is served, so the 404
	// above comes from the protected field and not from a wrong path.
	col, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatal(err)
	}
	col.Fields.GetByName("receipt").(*core.FileField).Protected = false
	if err := app.Save(col); err != nil {
		t.Fatal(err)
	}
	run(t, app, "/api/files control (unprotected)", call{method: http.MethodGet, url: url, status: http.StatusOK})
}

func TestReceiptFormsAndAddHint(t *testing.T) {
	app, _, tok := newQuickAddApp(t, "rules", discardLogger())
	run(t, app, "add page", call{
		method: http.MethodGet, url: "/add", tok: tok, status: http.StatusOK,
		want: []string{
			`enctype="multipart/form-data"`, `hx-encoding="multipart/form-data"`,
			`id="receipt"`, `name="receipt"`, `type="file"`, `accept="image/*,application/pdf"`, `capture="environment"`,
			`Photo or PDF, up to 5 MB.`, `Attach the file after filling the form.`,
		},
		check: func(t testing.TB, _ *tests.TestApp, _ *http.Response, body string) {
			if n := count(autofocusRe, body); n != 1 {
				t.Errorf("autofocus count = %d, want 1", n)
			}
		},
	})

	// A quick-add parse swaps the form; the hint stays.
	run(t, app, "parsed form", call{
		method: http.MethodPost, url: "/parse", tok: tok, htmx: true, form: parseForm("250 lunch"),
		status: http.StatusOK, want: []string{`enctype="multipart/form-data"`, `Attach the file after filling the form.`},
	})

	// With quick-add off there is no swap, so no hint.
	app2, _, tok2 := newQuickAddApp(t, "none", discardLogger())
	run(t, app2, "add page without quick-add", call{
		method: http.MethodGet, url: "/add", tok: tok2, status: http.StatusOK,
		want: []string{`type="file"`}, notWant: []string{`Attach the file after filling the form.`},
	})
}

func TestReceiptTemplatesAreCSPSafe(t *testing.T) {
	for _, name := range []string{
		"templates/partials/expense_form.html",
		"templates/partials/expense_row.html",
		"templates/pages/add.html",
		"templates/pages/edit.html",
	} {
		raw, err := fs.ReadFile(web.Templates, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		s := string(raw)
		for _, bad := range []string{"hx-on", "hx-vals", "javascript:", "style=", "<style", "onclick=", "onchange=", "onsubmit=", "oninput="} {
			if strings.Contains(s, bad) {
				t.Errorf("%s contains %q", name, bad)
			}
		}
		for _, m := range regexp.MustCompile(`<script(?:\s[^>]*)?>`).FindAllString(s, -1) {
			if !strings.Contains(m, `src="/static/`) {
				t.Errorf("%s has an inline script: %s", name, m)
			}
		}
		if strings.Contains(s, "/api/files") {
			t.Errorf("%s links /api/files", name)
		}
	}
}

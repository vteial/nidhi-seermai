package ui_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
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
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/ui"
	"github.com/vteial/nidhi-seermai/internal/web"
)

func genSolidPNG(w, h int, c color.NRGBA) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func genSolidJPG(w, h int, c color.NRGBA) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func genPNGHeaderOnly(w, h uint32) []byte {
	var ihdr [17]byte
	copy(ihdr[0:4], "IHDR")
	binary.BigEndian.PutUint32(ihdr[4:8], w)
	binary.BigEndian.PutUint32(ihdr[8:12], h)
	ihdr[12] = 8
	ihdr[13] = 2
	crc := crc32.ChecksumIEEE(ihdr[:])
	var out bytes.Buffer
	out.WriteString("\x89PNG\r\n\x1a\n")
	_ = binary.Write(&out, binary.BigEndian, uint32(13))
	out.Write(ihdr[:])
	_ = binary.Write(&out, binary.BigEndian, crc)
	return out.Bytes()
}

// Generated test bytes only: valid PNG/JPEG images plus PDF and HEIC headers.
var (
	testPNG  = genSolidPNG(40, 30, color.NRGBA{R: 25, G: 135, B: 84, A: 255})
	testPDF  = append([]byte("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n"), make([]byte, 40)...)
	testJPG  = genSolidJPG(40, 30, color.NRGBA{R: 25, G: 135, B: 84, A: 255})
	testHEIC = append([]byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic"), make([]byte, 40)...)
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
			`>Receipt</a>`, `hx-target="#receipt-dialog-host"`, `hx-swap="innerHTML"`,
		},
		notWant: []string{`target="_blank"`, `rel="noopener noreferrer"`},
		check: func(t testing.TB, app *tests.TestApp, _ *http.Response, resp string) {
			rec := newestEntry(t, app)
			name := rec.GetString("receipt")
			if !regexp.MustCompile(`^receipt_[a-z0-9]{16}\.jpg$`).MatchString(name) {
				t.Errorf("stored name = %q, want receipt_<random>.jpg (never the client name)", name)
			}
			if !strings.Contains(resp, "/expenses/"+rec.Id+"/receipt") || !strings.Contains(resp, `hx-get="/expenses/`+rec.Id+`/receipt/view"`) {
				t.Errorf("response does not link modal route for /expenses/%s/receipt", rec.Id)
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
	over5PDF := append(append([]byte{}, testPDF...), make([]byte, 5*1024*1024+1-len(testPDF))...)
	over25Photo := append(append([]byte{}, testPNG...), make([]byte, 25*1024*1024+1-len(testPNG))...)
	over26Body := append(append([]byte{}, testPNG...), make([]byte, 26*1024*1024+1024)...)
	corruptPNG := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), []byte("corrupt-png-bytes")...)

	cases := []struct {
		name string
		file *filePart
		want string
	}{
		{"svg", &filePart{"logo.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)}, "Use a photo (JPEG, PNG, WebP, GIF, HEIC, AVIF) or a PDF. Choose the file again."},
		{"text renamed png", &filePart{"x.png", []byte("plain text, not a picture")}, "Use a photo (JPEG, PNG, WebP, GIF, HEIC, AVIF) or a PDF."},
		{"corrupt png", &filePart{"bad.png", corruptPNG}, "Use a photo (JPEG, PNG, WebP, GIF, HEIC, AVIF) or a PDF."},
		{"empty named file", &filePart{"empty.png", nil}, "That file is empty. Choose the file again."},
		{"too many pixels", &filePart{"huge-px.png", genPNGHeaderOnly(8000, 5001)}, "That photo is too large to process. Choose a smaller photo."},
		{"pdf 5 MiB plus 1", &filePart{"big.pdf", over5PDF}, "That file is over 5 MB. Choose a smaller file."},
		{"photo 25 MiB plus 1", &filePart{"big.png", over25Photo}, "That file is over 25 MB. Choose a smaller file."},
		{"body over the 26 MiB cap", &filePart{"huge.png", over26Body}, "That file is over 25 MB. Choose a smaller file."},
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
			img, err := jpeg.Decode(strings.NewReader(resp))
			if err != nil || img.Bounds().Dx() != 40 || img.Bounds().Dy() != 30 {
				t.Errorf("inline receipt not decoded as 40x30 JPEG: bounds=%v err=%v", img, err)
			}
			want := map[string]string{
				"Content-Type":           "image/jpeg",
				"Cache-Control":          "private, no-store",
				"X-Content-Type-Options": "nosniff",
				"Content-Disposition":    `inline; filename="receipt-2026-12-03.jpg"`,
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
			if got := res.Header.Get("Content-Disposition"); got != `attachment; filename="receipt-2026-12-03.jpg"` {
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
	hxView := `hx-get="/expenses/` + e.ID + `/receipt/view"`

	run(t, app, "ledger", call{
		method: http.MethodGet, url: "/ledger?month=2026-12", tok: tok, status: http.StatusOK,
		want:    []string{link, hxView, `hx-target="#receipt-dialog-host"`, `hx-swap="innerHTML"`, `<div id="receipt-dialog-host"></div>`},
		notWant: []string{`target="_blank"`},
	})
	run(t, app, "add recent", call{
		method: http.MethodGet, url: "/add", tok: tok, status: http.StatusOK,
		want:    []string{link, hxView, `hx-target="#receipt-dialog-host"`, `hx-swap="innerHTML"`, `<div id="receipt-dialog-host"></div>`},
		notWant: []string{`target="_blank"`},
	})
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
			`hx-get="/expenses/` + e.ID + `/receipt/view"`, `hx-target="#receipt-dialog-host"`, `hx-swap="innerHTML"`,
			`enctype="multipart/form-data"`, `hx-encoding="multipart/form-data"`,
			`type="file"`, `accept="image/*,application/pdf"`, `capture="environment"`,
		},
		notWant: []string{`target="_blank"`, `rel="noopener noreferrer"`, `Attach the file after filling the form.`},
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
			`Photo up to 25 MB (resized automatically) or PDF up to 5 MB.`, `Attach the file after filling the form.`,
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

func TestReceiptUpdate26MiBCapAndErrors(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	acc := user.GetString("account")
	catID := getSeededCategoryID(t, app, acc, "Food & Dining")
	e := seedEntryWithReceipt(t, app, acc, user.Id, catID, testPNG)
	oldKey := receiptKeyOf(t, app, e.ID)
	fields := expenseFields(catID)

	// Errors keep old receipt and typed values and show the right {max} or pixel message.
	over5PDF := append(append([]byte{}, testPDF...), make([]byte, 5*1024*1024+1-len(testPDF))...)
	over26Body := append(append([]byte{}, testJPG...), make([]byte, 26*1024*1024+1024)...)
	for _, tc := range []struct {
		name string
		file *filePart
		want string
	}{
		{"pdf over 5 MiB", &filePart{"big.pdf", over5PDF}, "That file is over 5 MB. Choose a smaller file."},
		{"body over 26 MiB cap", &filePart{"huge.jpg", over26Body}, "That file is over 25 MB. Choose a smaller file."},
		{"over 40M pixels", &filePart{"bomb.png", genPNGHeaderOnly(8000, 5001)}, "That photo is too large to process. Choose a smaller photo."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, ct := multipartForm(t, fields, tc.file)
			run(t, app, tc.name, call{
				method: http.MethodPut, url: "/expenses/" + e.ID, tok: tok, htmx: true, body: body, ctype: ct,
				status: http.StatusUnprocessableEntity,
				want:   []string{tc.want, `value="typed note"`, `id="edit-receipt-error-` + e.ID + `"`},
				check: func(t testing.TB, app *tests.TestApp, _ *http.Response, _ string) {
					if receiptKeyOf(t, app, e.ID) != oldKey || !storageHas(t, app, oldKey) {
						t.Errorf("failed update dropped old receipt")
					}
				},
			})
		})
	}

	// Valid 25 MiB photo upload succeeds through PUT /expenses/{id}.
	photo25 := make([]byte, ledger.MaxPhotoReceiptBytes)
	copy(photo25, testJPG)
	body, ct := multipartForm(t, fields, &filePart{"phone-25mb.jpg", photo25})
	run(t, app, "25 MiB photo update succeeds", call{
		method: http.MethodPut, url: "/expenses/" + e.ID, tok: tok, htmx: true, body: body, ctype: ct,
		status: http.StatusOK,
		want:   []string{`/expenses/` + e.ID + `/receipt`},
		check: func(t testing.TB, app *tests.TestApp, _ *http.Response, _ string) {
			newKey := receiptKeyOf(t, app, e.ID)
			if newKey == "" || newKey == oldKey || !strings.HasSuffix(newKey, ".jpg") {
				t.Errorf("expected replacement .jpg, got %q (old %q)", newKey, oldKey)
			}
			storageGone(t, app, oldKey)
			if !storageHas(t, app, newKey) {
				t.Errorf("replacement missing from storage")
			}
		},
	})
}

func TestReceiptDownscaleTamilMessages(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	acc := user.GetString("account")
	catID := getSeededCategoryID(t, app, acc, "Food & Dining")
	e := seedEntryWithReceipt(t, app, acc, user.Id, catID, testPNG)
	taTok := tok + "; lang=ta"

	const (
		taHint   = "புகைப்படம் 25 MB வரை (தானாக அளவு குறைக்கப்படும்) அல்லது PDF 5 MB வரை."
		taOver5  = "அந்தக் கோப்பு 5 MB-ஐ விடப் பெரியது. சிறிய கோப்பைத் தேர்ந்தெடுக்கவும்."
		taOver25 = "அந்தக் கோப்பு 25 MB-ஐ விடப் பெரியது. சிறிய கோப்பைத் தேர்ந்தெடுக்கவும்."
		taPixels = "அந்தப் புகைப்படம் செயலாக்க முடியாத அளவுக்குப் பெரியது. சிறிய புகைப்படத்தைத் தேர்ந்தெடுக்கவும்."
	)

	run(t, app, "tamil add hint", call{method: http.MethodGet, url: "/add", tok: taTok, status: http.StatusOK, want: []string{taHint}})
	run(t, app, "tamil edit hint", call{method: http.MethodGet, url: "/expenses/" + e.ID + "/edit", tok: taTok, htmx: true, status: http.StatusOK, want: []string{taHint}})

	fields := expenseFields(catID)
	cases := []struct {
		name string
		file *filePart
		want string
	}{
		{"pdf over 5", &filePart{"big.pdf", append(append([]byte{}, testPDF...), make([]byte, 5*1024*1024+1-len(testPDF))...)}, taOver5},
		{"photo over 25", &filePart{"big.png", append(append([]byte{}, testPNG...), make([]byte, 25*1024*1024+1-len(testPNG))...)}, taOver25},
		{"over 40M pixels", &filePart{"bomb.png", genPNGHeaderOnly(8000, 5001)}, taPixels},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body, ct := multipartForm(t, fields, tc.file)
			run(t, app, tc.name, call{
				method: http.MethodPost, url: "/expenses", tok: taTok, htmx: true, body: body, ctype: ct,
				status: http.StatusUnprocessableEntity,
				want:   []string{tc.want},
			})
		})
	}
}

func TestReceiptTemplatesAreCSPSafe(t *testing.T) {
	for _, name := range []string{
		"templates/layout.html",
		"templates/partials/expense_form.html",
		"templates/partials/expense_row.html",
		"templates/partials/receipt_dialog.html",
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
			if !strings.Contains(m, `src="/static/`) && !strings.Contains(m, `src="{{ asset "`) {
				t.Errorf("%s has an inline script: %s", name, m)
			}
		}
		if strings.Contains(s, "/api/files") {
			t.Errorf("%s links /api/files", name)
		}
	}
}

func TestReceiptViewModalImage(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	acc := user.GetString("account")
	catID := getSeededCategoryID(t, app, acc, "Food & Dining")
	e := seedEntryWithReceipt(t, app, acc, user.Id, catID, testPNG)
	viewPath := "/expenses/" + e.ID + "/receipt/view"
	rcptPath := "/expenses/" + e.ID + "/receipt"

	run(t, app, "image modal fragment english", call{
		method: http.MethodGet, url: viewPath, tok: tok, htmx: true, status: http.StatusOK,
		want: []string{
			`<dialog class="receipt-dialog" aria-labelledby="receipt-dialog-title">`,
			`<h2 id="receipt-dialog-title">Receipt: ₹99 Food &amp; Dining, 3 Dec 2026</h2>`,
			`data-receipt-close>Close</button>`,
			`<img`, `src="` + rcptPath + `"`, `alt="Receipt: ₹99 Food &amp; Dining, 3 Dec 2026"`,
			`href="` + rcptPath + `"`, `target="_blank"`, `rel="noopener noreferrer"`, `>Open in a new tab</a>`,
			`href="` + rcptPath + `?download=1"`, `>Download</a>`,
		},
		notWant: []string{`<!doctype html>`, `<iframe`},
		check: func(t testing.TB, _ *tests.TestApp, res *http.Response, _ string) {
			if got := res.Header.Get("Cache-Control"); got != "private, no-store" {
				t.Errorf("Cache-Control = %q, want private, no-store", got)
			}
			if got := res.Header.Get("Content-Security-Policy"); got != ui.ContentSecurityPolicyForTest {
				t.Errorf("CSP = %q, want %q", got, ui.ContentSecurityPolicyForTest)
			}
		},
	})

	run(t, app, "image modal fragment tamil", call{
		method: http.MethodGet, url: viewPath, tok: tok + "; lang=ta", htmx: true, status: http.StatusOK,
		want: []string{
			`aria-labelledby="receipt-dialog-title"`,
			`ரசீது: ₹99`,
			`>மூடு</button>`,
			`>புதிய தாவலில் திற</a>`,
			`>பதிவிறக்கு</a>`,
		},
		notWant: []string{`<!doctype html>`, `<iframe`},
	})
}

func TestReceiptViewModalPDFAndHEIC(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	acc := user.GetString("account")
	catID := getSeededCategoryID(t, app, acc, "Food & Dining")
	svc := ledger.New(app, fixedNow().Location())

	// Upload a PDF under a misleading .jpg filename: modal type must follow content, not name.
	pdfFile, err := filesystem.NewFileFromBytes(testPDF, "misleading-name.jpg")
	if err != nil {
		t.Fatal(err)
	}
	pdfEntry, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "450", CategoryID: catID, OccurredOn: "2026-12-03", Receipt: pdfFile,
	})
	if err != nil {
		t.Fatal(err)
	}

	pdfViewPath := "/expenses/" + pdfEntry.ID + "/receipt/view"
	pdfRcptPath := "/expenses/" + pdfEntry.ID + "/receipt"
	run(t, app, "pdf modal fragment english", call{
		method: http.MethodGet, url: pdfViewPath, tok: tok, htmx: true, status: http.StatusOK,
		want: []string{
			`<dialog class="receipt-dialog" aria-labelledby="receipt-dialog-title">`,
			`<iframe`, `src="` + pdfRcptPath + `"`, `title="Receipt file"`,
			`href="` + pdfRcptPath + `"`, `target="_blank"`, `rel="noopener noreferrer"`,
			`href="` + pdfRcptPath + `?download=1"`,
		},
		notWant: []string{`<img`, `<!doctype html>`},
		check: func(t testing.TB, _ *tests.TestApp, res *http.Response, _ string) {
			if got := res.Header.Get("Cache-Control"); got != "private, no-store" {
				t.Errorf("Cache-Control = %q, want private, no-store", got)
			}
			if got := res.Header.Get("Content-Security-Policy"); got != ui.ContentSecurityPolicyForTest {
				t.Errorf("CSP = %q, want %q", got, ui.ContentSecurityPolicyForTest)
			}
		},
	})

	run(t, app, "pdf modal fragment tamil", call{
		method: http.MethodGet, url: pdfViewPath, tok: tok + "; lang=ta", htmx: true, status: http.StatusOK,
		want: []string{`title="ரசீது கோப்பு"`, `<iframe`},
	})

	// HEIC: renders <img> plus always-visible footer links (RV-6).
	heicFile, err := filesystem.NewFileFromBytes(testHEIC, "phone.heic")
	if err != nil {
		t.Fatal(err)
	}
	heicEntry, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "199", CategoryID: catID, OccurredOn: "2026-12-03", Receipt: heicFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	heicRcptPath := "/expenses/" + heicEntry.ID + "/receipt"
	run(t, app, "heic modal renders img and footer links", call{
		method: http.MethodGet, url: "/expenses/" + heicEntry.ID + "/receipt/view", tok: tok, htmx: true, status: http.StatusOK,
		want: []string{
			`<img`, `src="` + heicRcptPath + `"`, `alt="Receipt: ₹199 Food &amp; Dining, 3 Dec 2026"`,
			`href="` + heicRcptPath + `"`, `href="` + heicRcptPath + `?download=1"`,
		},
		notWant: []string{`<iframe`},
	})
}

func TestReceiptViewModalAccessAndNotFound(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	acc := user.GetString("account")
	catID := getSeededCategoryID(t, app, acc, "Food & Dining")
	e := seedEntryWithReceipt(t, app, acc, user.Id, catID, testPNG)
	viewPath := "/expenses/" + e.ID + "/receipt/view"

	run(t, app, "signed out plain redirects to login", call{
		method: http.MethodGet, url: viewPath, status: http.StatusSeeOther,
		check: func(t testing.TB, _ *tests.TestApp, res *http.Response, _ string) {
			if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
				t.Errorf("Location = %q, want /login prefix", loc)
			}
		},
	})

	run(t, app, "signed out htmx returns HX-Redirect", call{
		method: http.MethodGet, url: viewPath, htmx: true, status: http.StatusUnauthorized,
		check: func(t testing.TB, _ *tests.TestApp, res *http.Response, _ string) {
			if got := res.Header.Get("HX-Redirect"); got != "/login" {
				t.Errorf("HX-Redirect = %q, want /login", got)
			}
		},
	})

	run(t, app, "unknown id", call{method: http.MethodGet, url: "/expenses/doesnotexist1/receipt/view", tok: tok, htmx: true, status: http.StatusNotFound})

	plain, err := ledger.New(app, fixedNow().Location()).Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "5", CategoryID: catID, OccurredOn: "2026-12-03", Note: "plain",
	})
	if err != nil {
		t.Fatal(err)
	}
	run(t, app, "expense without receipt", call{method: http.MethodGet, url: "/expenses/" + plain.ID + "/receipt/view", tok: tok, htmx: true, status: http.StatusNotFound})

	_, tokB := createSecondAccountUser(t, app)
	run(t, app, "other account", call{method: http.MethodGet, url: viewPath, tok: tokB, htmx: true, status: http.StatusNotFound})

	// Dashboard never shows receipt links (RV-7).
	run(t, app, "dashboard hides receipt links", call{
		method: http.MethodGet, url: "/", tok: tok, status: http.StatusOK,
		want: []string{`with receipt`}, notWant: []string{`/receipt`},
	})

	// Trashed expense is not found on /receipt/view and Trash shows no receipt links (RV-7); restore brings it back.
	run(t, app, "delete", call{method: http.MethodDelete, url: "/expenses/" + e.ID, tok: tok, htmx: true, status: http.StatusOK})
	run(t, app, "trashed expense view is 404", call{method: http.MethodGet, url: viewPath, tok: tok, htmx: true, status: http.StatusNotFound})
	run(t, app, "trash shows no receipt link", call{
		method: http.MethodGet, url: "/trash", tok: tok, status: http.StatusOK,
		want: []string{`with receipt`}, notWant: []string{`/receipt`},
	})
	run(t, app, "restore", call{method: http.MethodPost, url: "/expenses/" + e.ID + "/restore", tok: tok, htmx: true, status: http.StatusOK})
	run(t, app, "view works after restore", call{method: http.MethodGet, url: viewPath, tok: tok, htmx: true, status: http.StatusOK, want: []string{`<dialog`}})
}

func TestReceiptModalHostAndRowLinks(t *testing.T) {
	app, user, tok := newQuickAddApp(t, "rules", discardLogger())
	acc := user.GetString("account")
	catID := getSeededCategoryID(t, app, acc, "Food & Dining")
	e := seedEntryWithReceipt(t, app, acc, user.Id, catID, testPNG)
	rcptHref := `href="/expenses/` + e.ID + `/receipt"`
	hxView := `hx-get="/expenses/` + e.ID + `/receipt/view"`

	for _, pageURL := range []string{"/ledger?month=2026-12", "/add", "/expenses/" + e.ID + "/edit"} {
		run(t, app, "full page "+pageURL, call{
			method: http.MethodGet, url: pageURL, tok: tok, status: http.StatusOK,
			want:    []string{`<div id="receipt-dialog-host"></div>`, rcptHref, hxView, `hx-target="#receipt-dialog-host"`, `hx-swap="innerHTML"`},
			notWant: []string{`target="_blank"`},
			check: func(t testing.TB, _ *tests.TestApp, res *http.Response, _ string) {
				if got := res.Header.Get("Content-Security-Policy"); got != ui.ContentSecurityPolicyForTest {
					t.Errorf("CSP on %s = %q, want %q", pageURL, got, ui.ContentSecurityPolicyForTest)
				}
			},
		})
	}
}

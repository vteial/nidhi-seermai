package ui_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"io/fs"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/pocketbase/pocketbase/tools/filesystem"

	"github.com/vteial/oorangadi/internal/ledger"
	"github.com/vteial/oorangadi/internal/ui"
	"github.com/vteial/oorangadi/internal/web"
)

var backupPNG = append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), make([]byte, 80)...)

func seedBackupData(t testing.TB, app core.App, user *core.Record) (accountID string) {
	t.Helper()
	acc := user.GetString("account")
	food := getSeededCategoryID(t, app, acc, "Food & Dining")
	svc := ledger.New(app, ist(t))
	ctx := context.Background()
	file, err := filesystem.NewFileFromBytes(backupPNG, "r.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, acc, user.Id, ledger.Input{Amount: "250", CategoryID: food, OccurredOn: "2026-12-04", Note: "mine", Receipt: file}); err != nil {
		t.Fatal(err)
	}
	gone, err := svc.Create(ctx, acc, user.Id, ledger.Input{Amount: "40", CategoryID: food, OccurredOn: "2026-12-03", Note: "trashed"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SoftDelete(ctx, acc, gone.ID); err != nil {
		t.Fatal(err)
	}
	return acc
}

func openZip(t testing.TB, body string) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(strings.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("response is not a zip: %v", err)
	}
	out := map[string][]byte{}
	for _, zf := range zr.File {
		rc, err := zf.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		out[zf.Name] = b
	}
	return out
}

func TestBackupRequiresSignIn(t *testing.T) {
	app, _, _ := newSeededApp(t)
	run(t, app, "unauth backup", call{
		method: http.MethodGet, url: "/settings/backup.zip", status: http.StatusSeeOther,
		check: func(t testing.TB, _ *tests.TestApp, res *http.Response, _ string) {
			if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
				t.Errorf("Location = %q", loc)
			}
		},
	})
}

func TestBackupHeadersAndBody(t *testing.T) {
	app, user, tok := newSeededApp(t)
	seedBackupData(t, app, user)
	// Another account's data must not appear.
	accB, _ := createSecondAccountUser(t, app)
	catCol, _ := app.FindCollectionByNameOrId("categories")
	cb := core.NewRecord(catCol)
	cb.Set("account", accB)
	cb.Set("name", "Zeta Only In B")
	if err := app.Save(cb); err != nil {
		t.Fatal(err)
	}
	addEntry(t, app, accB, user.Id, ledger.Input{Amount: "9", CategoryID: cb.Id, OccurredOn: "2026-12-04", Note: "SECRET-B"})

	today := time.Now().In(ist(t)).Format("2006-01-02")
	run(t, app, "backup", call{
		method: http.MethodGet, url: "/settings/backup.zip", tok: tok, status: http.StatusOK,
		check: func(t testing.TB, _ *tests.TestApp, res *http.Response, body string) {
			if got := res.Header.Get("Content-Type"); got != "application/zip" {
				t.Errorf("Content-Type = %q", got)
			}
			want := `attachment; filename="oorangadi-backup-` + today + `.zip"`
			if got := res.Header.Get("Content-Disposition"); got != want {
				t.Errorf("Content-Disposition = %q, want %q", got, want)
			}
			if got := res.Header.Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q", got)
			}
			if got := res.Header.Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("nosniff = %q", got)
			}
			files := openZip(t, body)
			for _, name := range []string{"ledger_entries.csv", "categories.csv", "README.txt", "manifest.json"} {
				if _, ok := files[name]; !ok {
					t.Errorf("zip lacks %s", name)
				}
			}
			receipts := 0
			for name, b := range files {
				if strings.HasPrefix(name, "receipts/") {
					receipts++
					if !bytes.Equal(b, backupPNG) {
						t.Errorf("receipt %s differs from the stored file", name)
					}
				}
				for _, bad := range []string{"SECRET-B", "Zeta Only In B", "example.invalid"} {
					if bytes.Contains(b, []byte(bad)) {
						t.Errorf("%s contains %q", name, bad)
					}
				}
			}
			if receipts != 1 {
				t.Errorf("receipts = %d, want 1", receipts)
			}
			csv := string(files["ledger_entries.csv"])
			if !strings.Contains(csv, "mine") || !strings.Contains(csv, "trashed") {
				t.Errorf("entries csv lacks the account's rows (trash included): %q", csv)
			}
			if !strings.Contains(string(files["manifest.json"]), `"entries_in_trash": 1`) {
				t.Errorf("manifest: %s", files["manifest.json"])
			}
		},
	})
}

func TestBackupSecFetchSite(t *testing.T) {
	app, user, tok := newSeededApp(t)
	seedBackupData(t, app, user)
	for _, tc := range []struct {
		site   string
		status int
	}{
		{"cross-site", http.StatusForbidden},
		{"same-origin", http.StatusOK},
		{"same-site", http.StatusOK},
		{"none", http.StatusOK},
		{"", http.StatusOK},
	} {
		t.Run("site="+tc.site, func(t *testing.T) {
			headers := map[string]string{"Cookie": ui.SessionCookieName + "=" + tok}
			if tc.site != "" {
				headers["Sec-Fetch-Site"] = tc.site
			}
			(&tests.ApiScenario{
				Name: "backup " + tc.site, Method: http.MethodGet, URL: "/settings/backup.zip", Headers: headers,
				ExpectedStatus:        tc.status,
				NotExpectedContent:    []string{"\x00never-present\x00"},
				DisableTestAppCleanup: true,
				TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
				AfterTestFunc: func(t testing.TB, _ *tests.TestApp, res *http.Response) {
					body, _ := io.ReadAll(res.Body)
					isZip := bytes.HasPrefix(body, []byte("PK"))
					if tc.status == http.StatusForbidden && (isZip || res.Header.Get("Content-Type") == "application/zip") {
						t.Errorf("cross-site request got a zip")
					}
					if tc.status == http.StatusOK && !isZip {
						t.Errorf("expected a zip body")
					}
				},
			}).Test(t)
		})
	}
}

func TestSettingsShowsBackupSection(t *testing.T) {
	app, user, tok := newSeededApp(t)
	seedBackupData(t, app, user)
	run(t, app, "settings", call{
		method: http.MethodGet, url: "/settings", tok: tok, status: http.StatusOK,
		want: []string{
			"<h2>Backup</h2>", `href="/settings/backup.zip"`, "Download backup",
			"Expenses: 2", "In the Trash: 1", "Categories: 10", "Receipts: 1",
			"not encrypted", "copy a saved pb_data folder",
			"<h2>Theme</h2>", "data-theme-control", `id="settings-lang"`,
		},
		notWant: []string{"settings.backup"},
	})
	// The More menu is unchanged: no direct backup link there.
	run(t, app, "nav", call{
		method: http.MethodGet, url: "/ledger", tok: tok, status: http.StatusOK,
		notWant: []string{`href="/settings/backup.zip"`},
	})
}

func TestSettingsTemplateIsStatic(t *testing.T) {
	banned := regexp.MustCompile(`(?i)hx-on|\son[a-z]+\s*=|<script|style\s*=|javascript:`)
	raw, err := fs.ReadFile(web.Templates, "templates/pages/settings.html")
	if err != nil {
		t.Fatal(err)
	}
	if m := banned.FindString(string(raw)); m != "" {
		t.Errorf("settings.html contains %q", m)
	}
}

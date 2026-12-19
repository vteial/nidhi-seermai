package ui_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

func extractTrashBlock(t testing.TB, rowHTML, classNeedle string) (int, string) {
	t.Helper()
	prefix := `<div class="` + classNeedle
	idx := strings.Index(rowHTML, prefix)
	if idx < 0 {
		t.Fatalf("block %q not found in trash row:\n%s", classNeedle, rowHTML)
	}
	// Match balanced <div>...</div> from idx so nested divs (if any) don't truncate early.
	rest := rowHTML[idx:]
	depth := 0
	pos := 0
	divTagRE := regexp.MustCompile(`<(/?)div\b[^>]*>`)
	for _, loc := range divTagRE.FindAllStringSubmatchIndex(rest, -1) {
		isClose := loc[2] != loc[3]
		if !isClose {
			depth++
		} else {
			depth--
			if depth == 0 {
				pos = loc[1]
				break
			}
		}
	}
	if pos == 0 {
		t.Fatalf("unclosed div for %q in:\n%s", classNeedle, rowHTML)
	}
	return idx, rest[:pos]
}

func assertTrashCardStructure(t testing.TB, rowHTML, id string, expectLabels bool) {
	t.Helper()

	mustNotContain(t, rowHTML,
		`class="expense-row-top"`, `class="expense-row-bottom"`, `class="expense-actions"`,
		"trash-row-head", "trash-row-meta", "trash-row-actions",
		`class="receipt-chip"`, `/receipt"`,
	)

	headIdx, head := extractTrashBlock(t, rowHTML, "card-row-head")
	metaIdx, meta := extractTrashBlock(t, rowHTML, "card-row-meta")
	actionsIdx, actions := extractTrashBlock(t, rowHTML, "card-row-actions")
	mustContain(t, meta, `class="card-row-meta muted"`)

	catIdx := strings.Index(head, `class="expense-category"`)
	amtIdx := strings.Index(head, `class="amount"`)
	if !(catIdx >= 0 && amtIdx > catIdx) {
		t.Errorf("card-row-head must put expense-category before amount:\n%s", head)
	}

	mustNotContain(t, meta, "<form", "<button", "<a ")

	if expectLabels {
		labelsIdx, _ := extractTrashBlock(t, rowHTML, "expense-labels")
		if !(headIdx < metaIdx && metaIdx < labelsIdx && labelsIdx < actionsIdx) {
			t.Errorf("DOM order wrong with labels: head=%d meta=%d labels=%d actions=%d\n%s", headIdx, metaIdx, labelsIdx, actionsIdx, rowHTML)
		}
	} else {
		if strings.Contains(rowHTML, `class="expense-labels"`) {
			t.Errorf("unexpected expense-labels block when entry has no project or tags:\n%s", rowHTML)
		}
		if !(headIdx < metaIdx && metaIdx < actionsIdx) {
			t.Errorf("DOM order wrong without labels: head=%d meta=%d actions=%d\n%s", headIdx, metaIdx, actionsIdx, rowHTML)
		}
	}

	// Actions block holds exactly two forms: Purge first, Restore second, and no other control.
	if got := strings.Count(actions, "<form"); got != 2 {
		t.Errorf("card-row-actions form count = %d, want 2\n%s", got, actions)
	}
	if got := strings.Count(actions, "<button"); got != 2 {
		t.Errorf("card-row-actions button count = %d, want 2\n%s", got, actions)
	}
	if strings.Contains(actions, "<a ") || strings.Contains(actions, "<a\n") || strings.Contains(actions, "<input") || strings.Contains(rowHTML, "data-draft") {
		t.Errorf("card-row-actions must contain no other controls or data-draft:\n%s", rowHTML)
	}
	wantPurge := "/trash/" + id + "/purge"
	wantRestore := "/expenses/" + id + "/restore?from=trash"
	purgeIdx := strings.Index(actions, `action="`+wantPurge+`"`)
	restoreIdx := strings.Index(actions, `action="`+wantRestore+`"`)
	if !(purgeIdx >= 0 && restoreIdx > purgeIdx) {
		t.Errorf("card-row-actions must place purge form before restore form (purge=%d, restore=%d):\n%s", purgeIdx, restoreIdx, actions)
	}
	mustContain(t, actions,
		`action="`+wantPurge+`"`,
		`hx-post="`+wantPurge+`"`,
		`hx-confirm="`,
		`action="`+wantRestore+`"`,
		`hx-post="`+wantRestore+`"`,
		`hx-target="#trash-row-`+id+`"`,
		`hx-swap="outerHTML"`,
	)
	if got := strings.Count(actions, `hx-target="#trash-row-`+id+`"`); got != 2 {
		t.Errorf("hx-target count = %d, want 2\n%s", got, actions)
	}
	if got := strings.Count(actions, `hx-swap="outerHTML"`); got != 2 {
		t.Errorf("hx-swap count = %d, want 2\n%s", got, actions)
	}
}

func TestTrashCardDOMOrderControlsAndLedgerTC5(t *testing.T) {
	app, user, tok, logs := newLoggedApp(t)
	acc := user.GetString("account")
	svc := ledger.New(app, ist(t))
	foodID := getSeededCategoryID(t, app, acc, "Food & Dining")

	proj, err := svc.CreateProject(context.Background(), acc, ledger.ProjectInput{Name: "Kitchen"})
	if err != nil {
		t.Fatal(err)
	}

	activeEntry, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "310", CategoryID: foodID, OccurredOn: "2026-12-06", PaymentMethod: "upi", Note: "active row",
		ProjectID: proj.ID, Tags: []string{"Groceries"},
	})
	if err != nil {
		t.Fatal(err)
	}

	withLabels, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "540", CategoryID: foodID, OccurredOn: "2026-12-05", PaymentMethod: "card", Note: "trashed with labels",
		ProjectID: proj.ID, Tags: []string{"Refund", "Home"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SoftDelete(context.Background(), acc, withLabels.ID); err != nil {
		t.Fatal(err)
	}

	plainTrash, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "190", CategoryID: foodID, OccurredOn: "2026-12-04", PaymentMethod: "cash", Note: "trashed plain",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SoftDelete(context.Background(), acc, plainTrash.ID); err != nil {
		t.Fatal(err)
	}

	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, lang := range []string{"en", "ta"} {
		tr := bundle.Translator(lang)
		cookie := ui.SessionCookieName + "=" + tok + "; lang=" + lang

		t.Run(lang+" trash card dom order", func(t *testing.T) {
			runLang(t, app, lang+" trash", langCall{
				method: http.MethodGet, url: "/trash", cookie: cookie, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					rLabels := extractTrashRowHTML(t, body, withLabels.ID)
					assertTrashCardStructure(t, rLabels, withLabels.ID, true)
					mustContain(t, rLabels, "trashed with labels", tr.T("payment.card"))
					amtLabels := money.Format(withLabels.AmountMinor, money.List)
					dateLabels := formatDateLongTest(tr, withLabels.OccurredOn)
					mustContain(t, rLabels,
						esc(tr.T("trash.purge")),
						`hx-confirm="`+esc(tr.T("trash.purge_confirm", "amount", amtLabels, "category", withLabels.CategoryName, "date", dateLabels))+`"`,
						`aria-label="`+esc(tr.T("trash.purge_aria", "amount", amtLabels, "category", withLabels.CategoryName, "date", dateLabels))+`"`,
					)

					rPlain := extractTrashRowHTML(t, body, plainTrash.ID)
					assertTrashCardStructure(t, rPlain, plainTrash.ID, false)
					mustContain(t, rPlain, "trashed plain", tr.T("payment.cash"))
				},
			})
		})

		t.Run(lang+" ledger and recent use shared card classes and dashboard keeps existing classes", func(t *testing.T) {
			runLang(t, app, lang+" ledger", langCall{
				method: http.MethodGet, url: "/ledger?month=2026-12", cookie: cookie, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					row := extractExpenseRowHTML(t, body, activeEntry.ID)
					mustContain(t, row, `class="card-row-head"`, `class="card-row-meta muted"`, `class="card-row-actions"`, `class="expense-labels"`)
					mustNotContain(t, row, `class="expense-row-top"`, `class="expense-row-bottom"`, `class="expense-actions"`, "trash-row-head", "trash-row-meta", "trash-row-actions")
				},
			})
			runLang(t, app, lang+" add recent", langCall{
				method: http.MethodGet, url: "/add", cookie: cookie, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					recentIdx := strings.Index(body, `id="recent-list"`)
					if recentIdx < 0 {
						t.Fatalf("missing #recent-list in /add")
					}
					row := extractExpenseRowHTML(t, body[recentIdx:], activeEntry.ID)
					mustContain(t, row, `class="card-row-head"`, `class="card-row-meta muted"`, `class="card-row-actions"`, `class="expense-labels"`)
					mustNotContain(t, row, `class="expense-row-top"`, `class="expense-row-bottom"`, `class="expense-actions"`, "trash-row-head", "trash-row-meta", "trash-row-actions")
				},
			})
			runLang(t, app, lang+" dashboard recent", langCall{
				method: http.MethodGet, url: "/", cookie: cookie, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					_, cards := dashCards(body)
					rec := cards["dashboard-recent-heading"]
					mustContain(t, rec, `class="expense-row-top"`, `class="expense-row-bottom"`, `class="expense-meta muted"`, `class="expense-labels"`)
					mustNotContain(t, rec, "card-row-head", "card-row-meta", "card-row-actions")
				},
			})
		})
	}

	// Restoring all trashed entries: first leaves rows, last triggers empty state and status line.
	trEN := bundle.Translator("en")
	cookieEN := ui.SessionCookieName + "=" + tok + "; lang=en"
	runLang(t, app, "restore first card", langCall{
		method: http.MethodPost, url: "/expenses/" + withLabels.ID + "/restore?from=trash", cookie: cookieEN,
		headers: map[string]string{"HX-Request": "true"}, form: url.Values{}, status: http.StatusOK,
		check: func(t testing.TB, _ *http.Response, body string) {
			wantStatus := trEN.T("trash.restored_status", "amount", money.Format(withLabels.AmountMinor, money.List), "category", withLabels.CategoryName)
			mustContain(t, body, `role="status"`, esc(wantStatus))
			mustNotContain(t, body, esc(trEN.T("trash.empty")))
		},
	})
	runLang(t, app, "restore last card shows empty state", langCall{
		method: http.MethodPost, url: "/expenses/" + plainTrash.ID + "/restore?from=trash", cookie: cookieEN,
		headers: map[string]string{"HX-Request": "true"}, form: url.Values{}, status: http.StatusOK,
		check: func(t testing.TB, _ *http.Response, body string) {
			wantStatus := trEN.T("trash.restored_status", "amount", money.Format(plainTrash.AmountMinor, money.List), "category", plainTrash.CategoryName)
			mustContain(t, body, `role="status"`, esc(wantStatus), `id="trash-rows"`, esc(trEN.T("trash.empty")))
		},
	})

	if out := logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, "odd number") || strings.Contains(out, `"level":"WARN"`) || strings.Contains(out, `"level":"ERROR"`) {
		t.Errorf("warnings or errors logged during trash card tests:\n%s", out)
	}
}

func TestTrashLoadMoreUsesFourRowMarkup(t *testing.T) {
	app, user, tok, _ := newLoggedApp(t)
	acc := user.GetString("account")
	svc := ledger.New(app, ist(t))
	foodID := getSeededCategoryID(t, app, acc, "Food & Dining")

	baseDel := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	var oldestID string
	for i := 1; i <= 26; i++ {
		e, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
			Amount: fmt.Sprintf("%d0", i), CategoryID: foodID, OccurredOn: "2026-12-04", Note: fmt.Sprintf("page-note-%02d", i),
		})
		if err != nil {
			t.Fatal(err)
		}
		rec, _ := app.FindRecordById("ledger_entries", e.ID)
		rec.Set("deleted_at", baseDel.Add(time.Duration(i)*time.Minute).Format("2006-01-02 15:04:05.000Z"))
		if err := app.Save(rec); err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			oldestID = e.ID
		}
	}

	cookie := ui.SessionCookieName + "=" + tok + "; lang=en"
	var loadMoreURL string
	loadMoreRe := regexp.MustCompile(`hx-get="([^"]+)"`)
	runLang(t, app, "trash page 1", langCall{
		method: http.MethodGet, url: "/trash", cookie: cookie, status: http.StatusOK,
		check: func(t testing.TB, _ *http.Response, body string) {
			idx := strings.Index(body, `id="trash-load-more-wrap"`)
			if idx < 0 {
				t.Fatal("missing trash-load-more-wrap")
			}
			m := loadMoreRe.FindStringSubmatch(body[idx:])
			if len(m) < 2 {
				t.Fatal("missing hx-get in trash-load-more-wrap")
			}
			loadMoreURL = strings.ReplaceAll(m[1], "&amp;", "&")
		},
	})

	runLang(t, app, "trash load more", langCall{
		method: http.MethodGet, url: loadMoreURL, cookie: cookie,
		headers: map[string]string{"HX-Request": "true"}, status: http.StatusOK,
		check: func(t testing.TB, _ *http.Response, body string) {
			row := extractTrashRowHTML(t, body, oldestID)
			assertTrashCardStructure(t, row, oldestID, false)
		},
	})
}

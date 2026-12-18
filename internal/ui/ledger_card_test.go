package ui_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

func assertExpenseCardStructure(t testing.TB, tr *i18n.Translator, rowHTML string, e ledger.Entry, wantProj, wantTags, wantReceipt, wantDuplicate bool) {
	t.Helper()

	mustNotContain(t, rowHTML,
		`class="expense-row-top"`, `class="expense-row-bottom"`, `class="expense-actions"`,
		"trash-row-head", "trash-row-meta", "trash-row-actions",
	)

	headIdx, head := extractTrashBlock(t, rowHTML, "card-row-head")
	metaIdx, meta := extractTrashBlock(t, rowHTML, "card-row-meta")
	actionsIdx, actions := extractTrashBlock(t, rowHTML, "card-row-actions")

	catIdx := strings.Index(head, `class="expense-category"`)
	amtIdx := strings.Index(head, `class="amount"`)
	if !(catIdx >= 0 && amtIdx > catIdx) {
		t.Errorf("card-row-head must put expense-category before amount:\n%s", head)
	}

	mustNotContain(t, meta, "<form", "<button", "<a ")

	expectLabels := wantProj || wantTags || wantReceipt
	if expectLabels {
		labelsIdx, labels := extractTrashBlock(t, rowHTML, "expense-labels")
		if !(headIdx < metaIdx && metaIdx < labelsIdx && labelsIdx < actionsIdx) {
			t.Errorf("DOM order wrong with labels: head=%d meta=%d labels=%d actions=%d\n%s", headIdx, metaIdx, labelsIdx, actionsIdx, rowHTML)
		}

		projIdx := strings.Index(labels, `class="expense-project"`)
		tagsIdx := strings.Index(labels, `class="tag-chips"`)
		rcptIdx := strings.Index(labels, `class="receipt-chip"`)
		if wantProj && projIdx < 0 {
			t.Errorf("expected expense-project in labels:\n%s", labels)
		}
		if !wantProj && projIdx >= 0 {
			t.Errorf("unexpected expense-project in labels:\n%s", labels)
		}
		if wantTags && tagsIdx < 0 {
			t.Errorf("expected tag-chips in labels:\n%s", labels)
		}
		if !wantTags && tagsIdx >= 0 {
			t.Errorf("unexpected tag-chips in labels:\n%s", labels)
		}
		if wantReceipt {
			if rcptIdx < 0 {
				t.Errorf("expected receipt-chip in row 3 labels:\n%s", labels)
			}
			if wantProj && !(projIdx < rcptIdx) {
				t.Errorf("receipt-chip must follow project: proj=%d rcpt=%d\n%s", projIdx, rcptIdx, labels)
			}
			if wantTags && !(tagsIdx < rcptIdx) {
				t.Errorf("receipt-chip must follow tags: tags=%d rcpt=%d\n%s", tagsIdx, rcptIdx, labels)
			}
			amt := money.Format(e.AmountMinor, money.List)
			dateLong := formatDateLongTest(tr, e.OccurredOn)
			wantRcptAria := esc(tr.T("expense.receipt_aria", "amount", amt, "category", e.CategoryName, "date", dateLong))
			mustContain(t, labels,
				`href="/expenses/`+e.ID+`/receipt"`,
				`hx-get="/expenses/`+e.ID+`/receipt/view"`,
				`hx-target="#receipt-dialog-host"`,
				`hx-swap="innerHTML"`,
				`aria-label="`+wantRcptAria+`"`,
				`>`+esc(tr.T("expense.receipt_link"))+`</a>`,
			)
		} else if rcptIdx >= 0 {
			t.Errorf("unexpected receipt-chip in labels:\n%s", labels)
		}
	} else {
		if strings.Contains(rowHTML, `class="expense-labels"`) || strings.Contains(rowHTML, `class="receipt-chip"`) {
			t.Errorf("unexpected labels/receipt block when entry has no project, tags, or receipt:\n%s", rowHTML)
		}
		if !(headIdx < metaIdx && metaIdx < actionsIdx) {
			t.Errorf("DOM order wrong without labels: head=%d meta=%d actions=%d\n%s", headIdx, metaIdx, actionsIdx, rowHTML)
		}
	}

	// Receipt link must never sit in row 4 actions.
	mustNotContain(t, actions, "receipt-chip", `/receipt"`, `/receipt/view`)

	// Actions row: Delete first (left), then card-row-actions-group with Edit and optional Duplicate.
	delIdx := strings.Index(actions, `hx-delete="/expenses/`+e.ID+`"`)
	groupIdx := strings.Index(actions, `class="card-row-actions-group"`)
	editIdx := strings.Index(actions, `href="/expenses/`+e.ID+`/edit"`)
	dupIdx := strings.Index(actions, `href="/add?from=`+e.ID+`"`)

	if !(delIdx >= 0 && groupIdx > delIdx && editIdx > groupIdx) {
		t.Errorf("actions order wrong (want Delete before group with Edit): del=%d group=%d edit=%d\n%s", delIdx, groupIdx, editIdx, actions)
	}
	if wantDuplicate {
		if !(dupIdx > editIdx) {
			t.Errorf("actions order wrong (want Duplicate after Edit): edit=%d dup=%d\n%s", editIdx, dupIdx, actions)
		}
		if got := strings.Count(actions, "</a>"); got != 2 {
			t.Errorf("actions anchor count with Duplicate = %d, want 2\n%s", got, actions)
		}
	} else {
		if dupIdx >= 0 {
			t.Errorf("unexpected Duplicate link when ShowDuplicate is false:\n%s", actions)
		}
		if got := strings.Count(actions, "</a>"); got != 1 {
			t.Errorf("actions anchor count without Duplicate = %d, want 1\n%s", got, actions)
		}
	}
	if got := strings.Count(actions, "<button"); got != 1 {
		t.Errorf("actions button count = %d, want 1\n%s", got, actions)
	}
}

func TestLedgerAndRecentFourRowCardStructure(t *testing.T) {
	app, user, tok, logs := newLoggedApp(t)
	acc := user.GetString("account")
	svc := ledger.New(app, ist(t))
	foodID := getSeededCategoryID(t, app, acc, "Food & Dining")

	proj, err := svc.CreateProject(context.Background(), acc, ledger.ProjectInput{Name: "Kitchen"})
	if err != nil {
		t.Fatal(err)
	}

	makePNG := func() *filesystem.File {
		f, err := filesystem.NewFileFromBytes(testPNG, "receipt.png")
		if err != nil {
			t.Fatal(err)
		}
		return f
	}

	allExtras, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "450", CategoryID: foodID, OccurredOn: "2026-12-06", PaymentMethod: "upi",
		Note: "all extras", ProjectID: proj.ID, Tags: []string{"Groceries", "Home"}, Receipt: makePNG(),
	})
	if err != nil {
		t.Fatal(err)
	}

	receiptOnly, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "120", CategoryID: foodID, OccurredOn: "2026-12-05", PaymentMethod: "card",
		Note: "receipt only", Receipt: makePNG(),
	})
	if err != nil {
		t.Fatal(err)
	}

	plain, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "80", CategoryID: foodID, OccurredOn: "2026-12-04", PaymentMethod: "cash",
		Note: "nothing extra",
	})
	if err != nil {
		t.Fatal(err)
	}

	trashedReceipt, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "330", CategoryID: foodID, OccurredOn: "2026-12-03", PaymentMethod: "upi",
		Note: "trashed with receipt", ProjectID: proj.ID, Tags: []string{"Refund"}, Receipt: makePNG(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SoftDelete(context.Background(), acc, trashedReceipt.ID); err != nil {
		t.Fatal(err)
	}

	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, lang := range []string{"en", "ta"} {
		tr := bundle.Translator(lang)
		cookie := ui.SessionCookieName + "=" + tok + "; lang=" + lang

		t.Run(lang+" ledger four-row structure", func(t *testing.T) {
			runLang(t, app, lang+" ledger", langCall{
				method: http.MethodGet, url: "/ledger?month=2026-12", cookie: cookie, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					assertExpenseCardStructure(t, tr, extractExpenseRowHTML(t, body, allExtras.ID), allExtras, true, true, true, true)
					assertExpenseCardStructure(t, tr, extractExpenseRowHTML(t, body, receiptOnly.ID), receiptOnly, false, false, true, true)
					assertExpenseCardStructure(t, tr, extractExpenseRowHTML(t, body, plain.ID), plain, false, false, false, true)
				},
			})
		})

		t.Run(lang+" add recent four-row structure", func(t *testing.T) {
			runLang(t, app, lang+" add", langCall{
				method: http.MethodGet, url: "/add", cookie: cookie, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					recentIdx := strings.Index(body, `id="recent-list"`)
					if recentIdx < 0 {
						t.Fatalf("missing #recent-list in /add")
					}
					recent := body[recentIdx:]
					assertExpenseCardStructure(t, tr, extractExpenseRowHTML(t, recent, allExtras.ID), allExtras, true, true, true, true)
					assertExpenseCardStructure(t, tr, extractExpenseRowHTML(t, recent, receiptOnly.ID), receiptOnly, false, false, true, true)
					assertExpenseCardStructure(t, tr, extractExpenseRowHTML(t, recent, plain.ID), plain, false, false, false, true)
				},
			})
		})

		t.Run(lang+" single row with Duplicate absent and present", func(t *testing.T) {
			runLang(t, app, lang+" row without duplicate", langCall{
				method: http.MethodGet, url: "/expenses/" + allExtras.ID, cookie: cookie,
				headers: map[string]string{"HX-Request": "true"}, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					assertExpenseCardStructure(t, tr, body, allExtras, true, true, true, false)
				},
			})
			runLang(t, app, lang+" row with duplicate", langCall{
				method: http.MethodPut, url: "/expenses/" + receiptOnly.ID, cookie: cookie,
				headers: map[string]string{"HX-Request": "true", "HX-Current-URL": "http://localhost/ledger?month=2026-12"},
				form: url.Values{
					"amount": {"120"}, "category_id": {foodID}, "occurred_on": {"2026-12-05"},
					"payment_method": {"card"}, "note": {"receipt only"},
				},
				status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					assertExpenseCardStructure(t, tr, body, receiptOnly, false, false, true, true)
				},
			})
		})

		t.Run(lang+" trash card never gains receipt chip", func(t *testing.T) {
			runLang(t, app, lang+" trash", langCall{
				method: http.MethodGet, url: "/trash", cookie: cookie, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					row := extractTrashRowHTML(t, body, trashedReceipt.ID)
					assertTrashCardStructure(t, row, trashedReceipt.ID, true)
				},
			})
		})
	}

	if out := logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, "odd number") || strings.Contains(out, `"level":"WARN"`) || strings.Contains(out, `"level":"ERROR"`) {
		t.Errorf("warnings or errors logged:\n%s", out)
	}
}

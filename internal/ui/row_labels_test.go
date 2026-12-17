package ui_test

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

var ariaLabelRE = regexp.MustCompile(`aria-label="([^"]*)"`)

func extractExpenseRowHTML(t testing.TB, body, id string) string {
	t.Helper()
	re := regexp.MustCompile(`(?s)<article id="expense-row-` + regexp.QuoteMeta(id) + `"[^>]*>.*?</article>`)
	m := re.FindString(body)
	if m == "" {
		t.Fatalf("expense row %s not found in:\n%s", id, body)
	}
	return m
}

func extractTrashRowHTML(t testing.TB, body, id string) string {
	t.Helper()
	re := regexp.MustCompile(`(?s)<article id="trash-row-` + regexp.QuoteMeta(id) + `"[^>]*>.*?</article>`)
	m := re.FindString(body)
	if m == "" {
		t.Fatalf("trash row %s not found in:\n%s", id, body)
	}
	return m
}

func extractTagBySubstr(t testing.TB, htmlBody, openTag, closeTag, needle string) string {
	t.Helper()
	re := regexp.MustCompile(`(?s)` + regexp.QuoteMeta(openTag) + `\b[^>]*` + regexp.QuoteMeta(needle) + `[^>]*>.*?` + regexp.QuoteMeta(closeTag))
	m := re.FindString(htmlBody)
	if m == "" {
		t.Fatalf("%s...%s matching %q not found in:\n%s", openTag, closeTag, needle, htmlBody)
	}
	return m
}

func extractFormSubmitButton(t testing.TB, htmlBody, action string) string {
	t.Helper()
	re := regexp.MustCompile(`(?s)<form\b[^>]*action="` + regexp.QuoteMeta(action) + `"[^>]*>.*?(<button\b[^>]*>.*?</button>).*?</form>`)
	m := re.FindStringSubmatch(htmlBody)
	if len(m) < 2 {
		t.Fatalf("form button for action %q not found in:\n%s", action, htmlBody)
	}
	return m[1]
}

func assertAriaLabelAndVisibleText(t testing.TB, snippet, openTag, closeTag string, hasIcon bool, wantAria, wantVisible string) string {
	t.Helper()
	mustContain(t, snippet, `aria-label="`+esc(wantAria)+`"`)
	m := ariaLabelRE.FindStringSubmatch(snippet)
	if len(m) < 2 {
		t.Fatalf("missing aria-label attribute in:\n%s", snippet)
	}
	if m[1] != esc(wantAria) {
		t.Errorf("aria-label = %q, want %q", m[1], esc(wantAria))
	}
	if !strings.Contains(wantAria, wantVisible) {
		t.Errorf("aria-label %q missing visible word %q", wantAria, wantVisible)
	}
	if hasIcon {
		if !iconThenLabel(snippet, openTag, closeTag, wantVisible) {
			t.Errorf("expected icon then visible label %q in:\n%s", wantVisible, snippet)
		}
	} else {
		mustContain(t, snippet, ">"+esc(wantVisible)+closeTag)
	}
	return m[1]
}

func TestExpenseAndTrashRowButtonAriaLabels(t *testing.T) {
	app, user, tok, logs := newLoggedApp(t)
	acc := user.GetString("account")
	svc := ledger.New(app, ist(t))
	foodID := getSeededCategoryID(t, app, acc, "Food & Dining")
	transportID := getSeededCategoryID(t, app, acc, "Transport")

	// eReceipt has a receipt; eDay1 and eDay2 share amount and category on different days.
	eReceipt := seedEntryWithReceipt(t, app, acc, user.Id, foodID, testPNG)
	eDay1, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "250", CategoryID: foodID, OccurredOn: "2026-12-05", PaymentMethod: "upi", Note: "day one",
	})
	if err != nil {
		t.Fatal(err)
	}
	eDay2, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "250", CategoryID: foodID, OccurredOn: "2026-12-06", PaymentMethod: "cash", Note: "day two",
	})
	if err != nil {
		t.Fatal(err)
	}
	eSwap, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "180", CategoryID: transportID, OccurredOn: "2026-12-04", PaymentMethod: "upi", Note: "swap row",
	})
	if err != nil {
		t.Fatal(err)
	}
	eTrash, err := svc.Create(context.Background(), acc, user.Id, ledger.Input{
		Amount: "750", CategoryID: transportID, OccurredOn: "2026-12-02", PaymentMethod: "card", Note: "trashed ride",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SoftDelete(context.Background(), acc, eTrash.ID); err != nil {
		t.Fatal(err)
	}

	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}

	checkExpenseRow := func(t testing.TB, tr *i18n.Translator, rowHTML string, e ledger.Entry, wantReceipt bool) (editAria, deleteAria string) {
		t.Helper()
		amt := money.Format(e.AmountMinor, money.List)
		dateLong := formatDateLongTest(tr, e.OccurredOn)

		wantEdit := tr.T("expense.edit_aria", "amount", amt, "category", e.CategoryName, "date", dateLong)
		wantDelete := tr.T("expense.delete_aria", "amount", amt, "category", e.CategoryName, "date", dateLong)
		for _, want := range []string{wantEdit, wantDelete} {
			if !strings.Contains(want, amt) || !strings.Contains(want, e.CategoryName) || !strings.Contains(want, dateLong) {
				t.Errorf("expense aria-label %q missing placeholder (amt=%q cat=%q date=%q)", want, amt, e.CategoryName, dateLong)
			}
		}

		editLink := extractTagBySubstr(t, rowHTML, "<a", "</a>", `href="/expenses/`+e.ID+`/edit"`)
		editAria = assertAriaLabelAndVisibleText(t, editLink, "<a", "</a>", true, wantEdit, tr.T("expense.edit"))

		delBtn := extractTagBySubstr(t, rowHTML, "<button", "</button>", `hx-delete="/expenses/`+e.ID+`"`)
		deleteAria = assertAriaLabelAndVisibleText(t, delBtn, "<button", "</button>", true, wantDelete, tr.T("expense.delete"))

		if wantReceipt {
			wantRcpt := tr.T("expense.receipt_aria", "amount", amt, "category", e.CategoryName, "date", dateLong)
			if !strings.Contains(wantRcpt, amt) || !strings.Contains(wantRcpt, e.CategoryName) || !strings.Contains(wantRcpt, dateLong) {
				t.Errorf("receipt aria-label %q missing placeholder", wantRcpt)
			}
			rcptLink := extractTagBySubstr(t, rowHTML, "<a", "</a>", `href="/expenses/`+e.ID+`/receipt"`)
			assertAriaLabelAndVisibleText(t, rcptLink, "<a", "</a>", false, wantRcpt, tr.T("expense.receipt_link"))
		} else {
			mustNotContain(t, rowHTML, `/receipt"`)
		}
		return editAria, deleteAria
	}

	for _, lang := range []string{"en", "ta"} {
		tr := bundle.Translator(lang)
		cookie := ui.SessionCookieName + "=" + tok + "; lang=" + lang

		t.Run(lang+" ledger and same-amount-different-day", func(t *testing.T) {
			runLang(t, app, lang+" ledger", langCall{
				method: http.MethodGet, url: "/ledger?month=2026-12", cookie: cookie, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					rRcpt := extractExpenseRowHTML(t, body, eReceipt.ID)
					checkExpenseRow(t, tr, rRcpt, eReceipt, true)
					if lang == "en" {
						mustContain(t, rRcpt,
							`aria-label="Receipt: ₹99 Food &amp; Dining, 3 Dec 2026"`,
							`aria-label="Edit ₹99 Food &amp; Dining, 3 Dec 2026"`,
							`aria-label="Delete ₹99 Food &amp; Dining, 3 Dec 2026"`,
						)
					}

					rDay1 := extractExpenseRowHTML(t, body, eDay1.ID)
					rDay2 := extractExpenseRowHTML(t, body, eDay2.ID)
					edit1, del1 := checkExpenseRow(t, tr, rDay1, eDay1, false)
					edit2, del2 := checkExpenseRow(t, tr, rDay2, eDay2, false)
					if edit1 == edit2 {
						t.Errorf("same-amount/category rows on different days produced identical edit aria-label %q", edit1)
					}
					if del1 == del2 {
						t.Errorf("same-amount/category rows on different days produced identical delete aria-label %q", del1)
					}

					exportRow := extractTagBySubstr(t, body, "<a", "</a>", `class="btn-compact export-link"`)
					// Phone layout hides the text, so the link carries the same text as its aria-label (NS-082).
					mustContain(t, exportRow, `aria-label="`+tr.T("ledger.export_csv")+`"`)
				},
			})
		})

		t.Run(lang+" add recent list", func(t *testing.T) {
			runLang(t, app, lang+" add", langCall{
				method: http.MethodGet, url: "/add", cookie: cookie, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					recentIdx := strings.Index(body, `id="recent-list"`)
					if recentIdx < 0 {
						t.Fatalf("missing #recent-list in /add")
					}
					recentSection := body[recentIdx:]
					checkExpenseRow(t, tr, extractExpenseRowHTML(t, recentSection, eReceipt.ID), eReceipt, true)
					checkExpenseRow(t, tr, extractExpenseRowHTML(t, recentSection, eDay1.ID), eDay1, false)
				},
			})
		})

		t.Run(lang+" htmx edit cancel delete and undo swaps", func(t *testing.T) {
			// Inline edit form: Save and Cancel must NOT gain aria-label.
			runLang(t, app, lang+" edit form", langCall{
				method: http.MethodGet, url: "/expenses/" + eSwap.ID + "/edit", cookie: cookie,
				headers: map[string]string{"HX-Request": "true"}, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					actions := extractTagBySubstr(t, body, "<div", "</div>", `class="form-actions"`)
					mustContain(t, actions, tr.T("form.save"), tr.T("form.cancel"))
					mustNotContain(t, actions, "aria-label")
				},
			})

			// Cancel edit returns expense_row with labels intact.
			runLang(t, app, lang+" cancel edit", langCall{
				method: http.MethodGet, url: "/expenses/" + eSwap.ID, cookie: cookie,
				headers: map[string]string{"HX-Request": "true"}, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					checkExpenseRow(t, tr, extractExpenseRowHTML(t, body, eSwap.ID), eSwap, false)
				},
			})

			// Update amount via htmx PUT and check updated aria-label; then restore original amount for next lang.
			newAmount := "320"
			if lang == "ta" {
				newAmount = "420"
			}
			runLang(t, app, lang+" put edit", langCall{
				method: http.MethodPut, url: "/expenses/" + eSwap.ID, cookie: cookie,
				headers: map[string]string{"HX-Request": "true"},
				form: url.Values{
					"amount":         {newAmount},
					"category_id":    {transportID},
					"occurred_on":    {"2026-12-04"},
					"payment_method": {"upi"},
					"note":           {"swap row"},
				},
				status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					updated, err := svc.Get(context.Background(), acc, eSwap.ID)
					if err != nil {
						t.Fatal(err)
					}
					eSwap = updated
					checkExpenseRow(t, tr, extractExpenseRowHTML(t, body, eSwap.ID), eSwap, false)
				},
			})

			// htmx delete returns expense_deleted_row with Undo aria-label.
			runLang(t, app, lang+" htmx delete", langCall{
				method: http.MethodDelete, url: "/expenses/" + eSwap.ID, cookie: cookie,
				headers: map[string]string{"HX-Request": "true"}, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					amt := money.Format(eSwap.AmountMinor, money.List)
					dateLong := formatDateLongTest(tr, eSwap.OccurredOn)
					wantUndo := tr.T("expense.undo_aria", "amount", amt, "category", eSwap.CategoryName, "date", dateLong)
					if !strings.Contains(wantUndo, amt) || !strings.Contains(wantUndo, eSwap.CategoryName) || !strings.Contains(wantUndo, dateLong) {
						t.Errorf("undo aria-label %q missing placeholder", wantUndo)
					}
					if lang == "en" {
						mustContain(t, body, `aria-label="Undo delete: `+esc(amt)+` Transport, 4 Dec 2026"`)
					}
					undoBtn := extractFormSubmitButton(t, body, "/expenses/"+eSwap.ID+"/restore")
					assertAriaLabelAndVisibleText(t, undoBtn, "<button", "</button>", true, wantUndo, tr.T("expense.undo"))
				},
			})

			// htmx undo restore returns expense_row with Edit and Delete labels intact.
			runLang(t, app, lang+" htmx undo restore", langCall{
				method: http.MethodPost, url: "/expenses/" + eSwap.ID + "/restore", cookie: cookie,
				headers: map[string]string{"HX-Request": "true"}, form: url.Values{}, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					checkExpenseRow(t, tr, extractExpenseRowHTML(t, body, eSwap.ID), eSwap, false)
				},
			})
		})

		t.Run(lang+" trash row", func(t *testing.T) {
			runLang(t, app, lang+" trash", langCall{
				method: http.MethodGet, url: "/trash", cookie: cookie, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					tRow := extractTrashRowHTML(t, body, eTrash.ID)
					amt := money.Format(eTrash.AmountMinor, money.List)
					dateLong := formatDateLongTest(tr, eTrash.OccurredOn)
					wantRestore := tr.T("trash.restore_aria", "amount", amt, "category", eTrash.CategoryName, "date", dateLong)
					if !strings.Contains(wantRestore, amt) || !strings.Contains(wantRestore, eTrash.CategoryName) || !strings.Contains(wantRestore, dateLong) {
						t.Errorf("trash restore aria-label %q missing placeholder", wantRestore)
					}
					if lang == "en" {
						mustContain(t, tRow, `aria-label="Restore ₹750 Transport, 2 Dec 2026"`)
					}
					restoreBtn := extractFormSubmitButton(t, tRow, "/expenses/"+eTrash.ID+"/restore?from=trash")
					assertAriaLabelAndVisibleText(t, restoreBtn, "<button", "</button>", true, wantRestore, tr.T("trash.restore"))
				},
			})
		})
	}

	if out := logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, "odd number") || strings.Contains(out, `"level":"WARN"`) || strings.Contains(out, `"level":"ERROR"`) {
		t.Errorf("warnings or errors logged during expense/trash row label tests:\n%s", out)
	}
}

func TestCategoryRowButtonAriaLabels(t *testing.T) {
	c := newCatEnv(t)
	pets := c.create("Pets")
	archived := c.create("Old Hobby")
	if _, err := c.svc.ArchiveCategory(t.Context(), c.acc, archived.ID); err != nil {
		t.Fatal(err)
	}

	checkActiveRow := func(t testing.TB, tr *i18n.Translator, row, id, name string) {
		t.Helper()
		wantRename := tr.T("categories.edit_aria", "name", name)
		wantArchive := tr.T("categories.archive_aria", "name", name)
		if !strings.Contains(wantRename, name) || !strings.Contains(wantArchive, name) {
			t.Errorf("category aria-labels (%q, %q) missing name %q", wantRename, wantArchive, name)
		}
		renameLink := extractTagBySubstr(t, row, "<a", "</a>", `href="/categories/`+id+`/rename"`)
		assertAriaLabelAndVisibleText(t, renameLink, "<a", "</a>", true, wantRename, tr.T("categories.edit"))

		archiveBtn := extractFormSubmitButton(t, row, "/categories/"+id+"/archive")
		assertAriaLabelAndVisibleText(t, archiveBtn, "<button", "</button>", false, wantArchive, tr.T("categories.archive"))
	}

	checkArchivedRow := func(t testing.TB, tr *i18n.Translator, row, id, name string) {
		t.Helper()
		wantUnarchive := tr.T("categories.unarchive_aria", "name", name)
		if !strings.Contains(wantUnarchive, name) {
			t.Errorf("category unarchive aria-label %q missing name %q", wantUnarchive, name)
		}
		restoreBtn := extractFormSubmitButton(t, row, "/categories/"+id+"/restore")
		assertAriaLabelAndVisibleText(t, restoreBtn, "<button", "</button>", true, wantUnarchive, tr.T("categories.unarchive"))
	}

	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)

		c.call(lang, http.MethodGet, "/categories", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			activeRow := rowHTML(t, body, pets.ID)
			checkActiveRow(t, tr, activeRow, pets.ID, pets.Name)
			if lang == "en" {
				mustContain(t, activeRow, `aria-label="Edit Pets"`, `aria-label="Archive Pets"`)
			}

			archRow := rowHTML(t, body, archived.ID)
			checkArchivedRow(t, tr, archRow, archived.ID, archived.Name)
			if lang == "en" {
				mustContain(t, archRow, `aria-label="Restore Old Hobby"`)
			}

			// Other protected row: Edit (budget only), but no Archive or Restore.
			otherRow := rowHTML(t, body, c.otherID())
			mustContain(t, otherRow, `aria-label="`+esc(tr.T("categories.edit_aria", "name", "Other"))+`"`)
			mustNotContain(t, otherRow, "/archive", "/restore")
			mustContain(t, otherRow, esc(tr.T("categories.protected_note", "name", "Other")))
		})

		// Inline rename form: Save and Cancel must NOT gain aria-label.
		c.call(lang, http.MethodGet, "/categories/"+pets.ID+"/rename", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, tr.T("form.save"), tr.T("form.cancel"))
			mustNotContain(t, body, "aria-label")
		})

		// htmx archive swap updates row aria-label to Restore {name}, then htmx restore brings back Rename/Archive.
		c.call(lang, http.MethodPost, "/categories/"+pets.ID+"/archive", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			checkArchivedRow(t, tr, rowHTML(t, body, pets.ID), pets.ID, pets.Name)
		})
		c.call(lang, http.MethodPost, "/categories/"+pets.ID+"/restore", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			checkActiveRow(t, tr, rowHTML(t, body, pets.ID), pets.ID, pets.Name)
		})
	}

	if out := c.logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, "odd number") || strings.Contains(out, `"level":"WARN"`) || strings.Contains(out, `"level":"ERROR"`) {
		t.Errorf("warnings or errors logged during category row label tests:\n%s", out)
	}
}

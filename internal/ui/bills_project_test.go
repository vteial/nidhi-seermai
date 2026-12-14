package ui_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

func (b *billEnv) project(name string) ledger.Project {
	b.t.Helper()
	p, err := b.lsvc.CreateProject(b.t.Context(), b.acc, ledger.ProjectInput{Name: name})
	if err != nil {
		b.t.Fatal(err)
	}
	return p
}

func (b *billEnv) closeProject(id string) {
	b.t.Helper()
	if _, err := b.lsvc.CloseProject(b.t.Context(), b.acc, id); err != nil {
		b.t.Fatal(err)
	}
}

func (b *billEnv) billProjectID(id string) string {
	b.t.Helper()
	got, err := b.svc.Get(b.t.Context(), b.acc, id)
	if err != nil {
		b.t.Fatal(err)
	}
	return got.ProjectID
}

// BP-1: the bill form's Project select lists open projects only, keeps a
// closed project already on the bill (PJ-8), and saves the choice.
func TestBillFormProjectSelect(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	open := b.project("Open Effort")
	closed := b.project("Closed Effort")
	b.closeProject(closed.ID)
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		b.call(lang, http.MethodGet, "/bills", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			sel := selectChunk(t, body, "bill-add-project")
			mustContain(t, sel, `<option value="">`+esc(tr.T("form.project_none"))+`</option>`, `<option value="`+open.ID+`">Open Effort</option>`)
			mustNotContain(t, sel, closed.ID, "Closed Effort")
			mustContain(t, body, `<label for="bill-add-project">`+esc(tr.T("bills.project_label"))+`</label>`, esc(tr.T("bills.project_hint")))
		})
	}
	// Create with an open project saves it.
	b.call("en", http.MethodPost, "/bills", url.Values{
		"name": {"Contractor"}, "amount": {"500"}, "category_id": {b.catID},
		"cycle": {"monthly"}, "due_date": {"2026-12-15"}, "project_id": {open.ID},
	}, false, http.StatusSeeOther, nil)
	list, err := b.svc.List(t.Context(), b.acc, bills.ListOptions{})
	if err != nil || len(list) != 1 || list[0].ProjectID != open.ID {
		t.Fatalf("created bill = %+v, err=%v, want project %s", list, err, open.ID)
	}
	// A closed project is refused on create.
	b.call("en", http.MethodPost, "/bills", url.Values{
		"name": {"Other"}, "amount": {"500"}, "category_id": {b.catID},
		"cycle": {"monthly"}, "due_date": {"2026-12-15"}, "project_id": {closed.ID},
	}, false, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, esc(b.tr("en").T("error.project.closed")))
	})
	// Edit keeps a closed project the bill already has, shows it as "(closed)".
	bill := list[0]
	b.closeProject(open.ID)
	b.call("en", http.MethodGet, "/bills/"+bill.ID+"/edit", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `<option value="`+open.ID+`" selected>`+esc(b.tr("en").T("form.project_closed_option", "name", "Open Effort"))+`</option>`)
		mustNotContain(t, body, `<option value="`+closed.ID+`"`)
	})
	b.call("en", http.MethodPost, "/bills/"+bill.ID, url.Values{
		"name": {"Contractor"}, "amount": {"600"}, "category_id": {b.catID},
		"cycle": {"monthly"}, "due_date": {"2026-12-15"}, "project_id": {open.ID},
	}, false, http.StatusSeeOther, nil)
	if got := b.billProjectID(bill.ID); got != open.ID {
		t.Errorf("project after edit keeping closed project = %q, want %q", got, open.ID)
	}
	// Switching to None clears it.
	b.call("en", http.MethodPost, "/bills/"+bill.ID, url.Values{
		"name": {"Contractor"}, "amount": {"600"}, "category_id": {b.catID},
		"cycle": {"monthly"}, "due_date": {"2026-12-15"}, "project_id": {""},
	}, false, http.StatusSeeOther, nil)
	if got := b.billProjectID(bill.ID); got != "" {
		t.Errorf("project after clearing = %q, want empty", got)
	}
}

// BP-1 and RB-6: Mark paid pre-fills Project from the bill; the owner can
// override it before Save.
func TestBillMarkPaidPrefillsAndOverridesProject(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	billProj := b.project("Bill Effort")
	other := b.project("Other Effort")
	bill := b.createBill(bills.Input{Name: "Contractor", Amount: "500", Cycle: bills.CycleMonthly, DueDate: "2026-12-12", ProjectID: billProj.ID})
	plain := b.createBill(bills.Input{Name: "Plain", Amount: "100", Cycle: bills.CycleMonthly, DueDate: "2026-12-12"})
	for _, htmx := range []bool{false, true} {
		b.call("en", http.MethodGet, "/bills/"+bill.ID+"/pay", nil, htmx, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			sel := selectChunk(t, body, "bill-pay-project-"+bill.ID)
			mustContain(t, sel, `<option value="`+billProj.ID+`" selected>Bill Effort</option>`, `<option value="`+other.ID+`">Other Effort</option>`)
		})
	}
	b.call("en", http.MethodGet, "/bills/"+plain.ID+"/pay", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, selectChunk(t, body, "bill-pay-project-"+plain.ID), " selected")
	})
	// Save with the pre-filled project.
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", url.Values{
		"amount": {"500"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"},
		"due": {"2026-12-12"}, "project_id": {billProj.ID},
	}, false, http.StatusSeeOther, nil)
	hist, err := b.lsvc.ListByBill(t.Context(), b.acc, bill.ID, "", 0)
	if err != nil || len(hist.Entries) != 1 || hist.Entries[0].ProjectID != billProj.ID {
		t.Fatalf("paid entry = %+v, err=%v, want project %s", hist.Entries, err, billProj.ID)
	}
	// Next cycle: override the project before Save.
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", url.Values{
		"amount": {"500"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"},
		"due": {"2027-01-12"}, "project_id": {other.ID},
	}, false, http.StatusSeeOther, nil)
	hist, err = b.lsvc.ListByBill(t.Context(), b.acc, bill.ID, "", 0)
	if err != nil || len(hist.Entries) != 2 || hist.Entries[0].ProjectID != other.ID {
		t.Fatalf("overridden entry = %+v, err=%v, want newest project %s", hist.Entries, err, other.ID)
	}
	if got := b.billProjectID(bill.ID); got != billProj.ID {
		t.Errorf("bill project changed by Mark paid override = %q, want %q", got, billProj.ID)
	}
}

// BP-2: Undo payment keeps the entry's own project, not the bill's.
func TestBillUndoPaymentKeepsEntryProject(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	billProj := b.project("Bill Effort")
	other := b.project("Other Effort")
	bill := b.createBill(bills.Input{Name: "Contractor", Amount: "500", Cycle: bills.CycleMonthly, DueDate: "2026-12-12", ProjectID: billProj.ID})
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", url.Values{
		"amount": {"500"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"},
		"due": {"2026-12-12"}, "project_id": {other.ID},
	}, false, http.StatusSeeOther, nil)
	hist, err := b.lsvc.ListByBill(t.Context(), b.acc, bill.ID, "", 0)
	if err != nil || len(hist.Entries) != 1 {
		t.Fatalf("history = %+v, err=%v", hist, err)
	}
	entry := hist.Entries[0]
	advanced, _ := b.svc.Get(t.Context(), b.acc, bill.ID)
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/payments/"+entry.ID+"/undo", url.Values{
		"due": {advanced.DueDateString()},
	}, true, http.StatusOK, nil)
	trashed, err := b.lsvc.GetIncludingDeleted(t.Context(), b.acc, entry.ID)
	if err != nil || trashed.DeletedAt == "" {
		t.Fatalf("undone entry = %+v, err=%v", trashed, err)
	}
	if trashed.ProjectID != other.ID {
		t.Errorf("undone entry project = %q, want its own %q (bill has %q)", trashed.ProjectID, other.ID, billProj.ID)
	}
	if got := b.billProjectID(bill.ID); got != billProj.ID {
		t.Errorf("bill project after undo = %q, want %q", got, billProj.ID)
	}
}

// BP-3: a closed project stays on the bill but is not pre-filled on Mark paid
// and the form says nothing extra.
func TestBillMarkPaidClosedProjectNotPrefilled(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	proj := b.project("Wrapped Up")
	bill := b.createBill(bills.Input{Name: "Contractor", Amount: "500", Cycle: bills.CycleMonthly, DueDate: "2026-12-12", ProjectID: proj.ID})
	b.closeProject(proj.ID)
	if got := b.billProjectID(bill.ID); got != proj.ID {
		t.Fatalf("closing cleared the bill's project: %q", got)
	}
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		for _, htmx := range []bool{false, true} {
			b.call(lang, http.MethodGet, "/bills/"+bill.ID+"/pay", nil, htmx, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				sel := selectChunk(t, body, "bill-pay-project-"+bill.ID)
				mustNotContain(t, sel, " selected", proj.ID, "Wrapped Up")
				mustContain(t, sel, `<option value="">`+esc(tr.T("form.project_none"))+`</option>`)
				mustNotContain(t, body, esc(tr.T("form.project_closed_option", "name", "Wrapped Up")), esc(tr.T("error.project.closed")), `alert-error`)
			})
		}
	}
	// Saving with None works and the bill keeps its project link.
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", url.Values{
		"amount": {"500"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-12"},
	}, false, http.StatusSeeOther, nil)
	hist, err := b.lsvc.ListByBill(t.Context(), b.acc, bill.ID, "", 0)
	if err != nil || len(hist.Entries) != 1 || hist.Entries[0].ProjectID != "" {
		t.Fatalf("paid entry = %+v, err=%v, want no project", hist.Entries, err)
	}
	if got := b.billProjectID(bill.ID); got != proj.ID {
		t.Errorf("bill project after Mark paid = %q, want %q", got, proj.ID)
	}
}

// BP-3 / PJ-5: delete is refused while a bill uses the project, including a
// bill given the project through the bill form.
func TestProjectDeleteRefusedWhenBillUsesIt(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	proj := b.project("Used By Bill")
	b.call("en", http.MethodPost, "/bills", url.Values{
		"name": {"Contractor"}, "amount": {"500"}, "category_id": {b.catID},
		"cycle": {"monthly"}, "due_date": {"2026-12-15"}, "project_id": {proj.ID},
	}, false, http.StatusSeeOther, nil)
	tr := b.tr("en")
	b.call("en", http.MethodPost, "/projects/"+proj.ID+"/delete", nil, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, esc(tr.T("error.project.in_use", "name", "Used By Bill")))
	})
	if _, err := b.lsvc.GetProject(t.Context(), b.acc, proj.ID); err != nil {
		t.Errorf("project deleted although a bill uses it: %v", err)
	}
	b.closeProject(proj.ID)
	b.call("en", http.MethodPost, "/projects/"+proj.ID+"/delete", nil, true, http.StatusUnprocessableEntity, nil)
}

// BP-2: the detail page shows the project line only when a project is set.
func TestBillDetailShowsProjectLineOnlyWhenSet(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	proj := b.project("Kitchen Reno")
	with := b.createBill(bills.Input{Name: "With", Amount: "500", Cycle: bills.CycleMonthly, DueDate: "2026-12-15", ProjectID: proj.ID})
	without := b.createBill(bills.Input{Name: "Without", Amount: "500", Cycle: bills.CycleMonthly, DueDate: "2026-12-15"})
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		line := esc(tr.T("bills.project_line", "name", "Kitchen Reno"))
		b.call(lang, http.MethodGet, "/bills/"+with.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, line)
		})
		b.call(lang, http.MethodGet, "/bills/"+without.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustNotContain(t, body, "bill-project-line", "Kitchen Reno")
			if strings.Contains(body, esc(tr.T("bills.project_line", "name", ""))) {
				t.Errorf("project line rendered without a project")
			}
		})
	}
}

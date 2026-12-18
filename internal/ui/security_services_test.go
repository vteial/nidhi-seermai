package ui_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

// D4 (services). The cross-account suites share one fixture, so the service
// tests live in internal/ui next to the handler tests (see the PR body).
//
// With B's account id and A's ids, every public read and write of the ledger
// and bills services returns the not-found error and changes nothing.
func TestCrossAccountServiceByID(t *testing.T) {
	e := newSecEnv(t)
	ctx := context.Background()
	b := e.accB
	own := ledger.Input{Amount: "1", CategoryID: e.catB, OccurredOn: "2026-12-09", Note: "ZZSEC-B-tamper"}
	billIn := bills.Input{Name: "ZZSEC-B-tamper", Amount: "1", CategoryID: e.catB, Cycle: bills.CycleMonthly, DueDate: "2026-12-20"}

	notFoundLedger := []struct {
		name string
		call func() error
	}{
		{"Get", func() error { _, err := e.led.Get(ctx, b, e.entryA); return err }},
		{"Get (trashed)", func() error { _, err := e.led.Get(ctx, b, e.entryTrashA); return err }},
		{"GetIncludingDeleted", func() error { _, err := e.led.GetIncludingDeleted(ctx, b, e.entryTrashA); return err }},
		{"Update", func() error { _, err := e.led.Update(ctx, b, e.entryA, own); return err }},
		{"Update (remove receipt)", func() error {
			in := own
			in.RemoveReceipt = true
			_, err := e.led.Update(ctx, b, e.entryA, in)
			return err
		}},
		{"SoftDelete", func() error { _, err := e.led.SoftDelete(ctx, b, e.entryA); return err }},
		{"Restore", func() error { _, err := e.led.Restore(ctx, b, e.entryTrashA); return err }},
		{"PurgeEntry", func() error { _, err := e.led.PurgeEntry(ctx, b, e.entryTrashA); return err }},
		{"PurgeEntry (active)", func() error { _, err := e.led.PurgeEntry(ctx, b, e.entryA); return err }},
		{"OpenReceipt", func() error {
			rc, _, _, err := e.led.OpenReceipt(ctx, b, e.receiptEntryA)
			if rc != nil {
				rc.Close()
			}
			return err
		}},
		{"UndoPayment", func() error { _, err := e.led.UndoPayment(ctx, b, e.payEntryA); return err }},
		{"SetCategoryBudget", func() error { _, err := e.led.SetCategoryBudget(ctx, b, e.catBudgetedA, "1"); return err }},
		{"SetCategoryBudget (clear)", func() error { _, err := e.led.SetCategoryBudget(ctx, b, e.catBudgetedA, ""); return err }},
		{"RenameCategory", func() error { _, err := e.led.RenameCategory(ctx, b, e.catBudgetedA, "ZZSEC-B-tamper"); return err }},
		{"ArchiveCategory", func() error { _, err := e.led.ArchiveCategory(ctx, b, e.catBudgetedA); return err }},
		{"RestoreCategory", func() error { _, err := e.led.RestoreCategory(ctx, b, e.catArchivedA); return err }},
		{"GetTag", func() error { _, err := e.led.GetTag(ctx, b, e.tag1A); return err }},
		{"RenameTag", func() error { _, err := e.led.RenameTag(ctx, b, e.tag1A, "ZZSEC-B-tamper"); return err }},
		{"DeleteTag", func() error { _, err := e.led.DeleteTag(ctx, b, e.tag1A); return err }},
		{"GetProject", func() error { _, err := e.led.GetProject(ctx, b, e.projA); return err }},
		{"ProjectDetail", func() error { _, err := e.led.ProjectDetail(ctx, b, e.projA, 10); return err }},
		{"UpdateProject", func() error {
			_, err := e.led.UpdateProject(ctx, b, e.projA, ledger.ProjectInput{Name: "ZZSEC-B-tamper", Budget: "1"})
			return err
		}},
		{"CloseProject", func() error { _, err := e.led.CloseProject(ctx, b, e.projA); return err }},
		{"ReopenProject", func() error { _, err := e.led.ReopenProject(ctx, b, e.projClosedA); return err }},
		{"DeleteProject", func() error { _, err := e.led.DeleteProject(ctx, b, e.projA); return err }},
		{"GetSavedFilter", func() error { _, err := e.led.GetSavedFilter(ctx, b, e.filterA); return err }},
		{"DeleteSavedFilter", func() error { _, err := e.led.DeleteSavedFilter(ctx, b, e.filterA); return err }},
	}
	for _, c := range notFoundLedger {
		t.Run("ledger "+c.name, func(t *testing.T) {
			before := e.snapshot()
			err := c.call()
			if !errors.Is(err, ledger.ErrNotFound) {
				t.Errorf("error = %v, want ledger.ErrNotFound", err)
			}
			e.assertUnchanged(t, before)
		})
	}

	notFoundBills := []struct {
		name string
		call func() error
	}{
		{"Get", func() error { _, err := e.bil.Get(ctx, b, e.billA); return err }},
		{"Update", func() error { _, err := e.bil.Update(ctx, b, e.billA, billIn); return err }},
		{"Update (clear tags)", func() error {
			in := billIn
			in.TagIDs = []string{}
			_, err := e.bil.Update(ctx, b, e.billA, in)
			return err
		}},
		{"SetActive false", func() error { _, err := e.bil.SetActive(ctx, b, e.billA, false); return err }},
		{"SetActive true", func() error { _, err := e.bil.SetActive(ctx, b, e.billA, true); return err }},
		{"SoftDelete", func() error { _, err := e.bil.SoftDelete(ctx, b, e.billA); return err }},
		{"Restore", func() error { _, err := e.bil.Restore(ctx, b, e.billA); return err }},
		{"ApplyAdvance", func() error { _, err := e.bil.ApplyAdvance(ctx, b, e.billA, "2027-01-12", false); return err }},
		{"ApplyAdvance (allowOnce)", func() error { _, err := e.bil.ApplyAdvance(ctx, b, e.billA, "2027-01-12", true); return err }},
		{"RewindDue", func() error { _, err := e.bil.RewindDue(ctx, b, e.billA, "2026-12-12", "2027-01-12"); return err }},
	}
	for _, c := range notFoundBills {
		t.Run("bills "+c.name, func(t *testing.T) {
			before := e.snapshot()
			err := c.call()
			if !errors.Is(err, bills.ErrNotFound) {
				t.Errorf("error = %v, want bills.ErrNotFound", err)
			}
			e.assertUnchanged(t, before)
		})
	}
}

// Reads that return a list never include A's records for B.
func TestCrossAccountServiceReads(t *testing.T) {
	e := newSecEnv(t)
	ctx := context.Background()
	b := e.accB
	before := e.snapshot()

	isB := func(id string) bool { return !contains(e.aIDs(), id) }
	notA := func(t *testing.T, what string, ids ...string) {
		t.Helper()
		for _, id := range ids {
			if !isB(id) {
				t.Errorf("%s returned A's id %q", what, id)
			}
		}
	}
	noA := func(t *testing.T, what string, v any) {
		t.Helper()
		if l := secLeaks(sprintAll(v)); len(l) > 0 {
			t.Errorf("%s shows A markers %v", what, l)
		}
		for _, id := range e.aIDs() {
			if strings.Contains(sprintAll(v), id) {
				t.Errorf("%s shows A's id %q", what, id)
			}
		}
	}

	for _, month := range []string{"2026-12", "2026-11"} {
		t.Run("aggregates "+month, func(t *testing.T) {
			sum, err := e.led.Summary(ctx, b, month)
			e.must(err, "Summary")
			noA(t, "Summary", sum)
			wantTotal := int64(0)
			if month == "2026-12" {
				wantTotal = 12345 + 15000
			}
			if sum.TotalMinor != wantTotal {
				t.Errorf("Summary total = %d, want B's own %d", sum.TotalMinor, wantTotal)
			}

			spent, err := e.led.CategorySpent(ctx, b, month)
			e.must(err, "CategorySpent")
			for id := range spent {
				notA(t, "CategorySpent", id)
			}
			status, err := e.led.CategoryBudgetStatus(ctx, b, month)
			e.must(err, "CategoryBudgetStatus")
			noA(t, "CategoryBudgetStatus", status)
			lines, err := e.led.BudgetLines(ctx, b, month, 80, 10)
			e.must(err, "BudgetLines")
			noA(t, "BudgetLines", lines)
			if month == "2026-12" && len(lines) == 0 {
				t.Error("BudgetLines empty for B; the check is vacuous")
			}
			tags, err := e.led.TagSummaries(ctx, b, month)
			e.must(err, "TagSummaries")
			noA(t, "TagSummaries", tags)
			pm, err := e.led.ProjectSummaries(ctx, b, month)
			e.must(err, "ProjectSummaries")
			noA(t, "ProjectSummaries", pm)
			if month == "2026-12" && (len(tags) == 0 || len(pm.Rows) == 0) {
				t.Error("tag or project summaries empty for B; the check is vacuous")
			}
		})
	}

	t.Run("MonthlyTotals", func(t *testing.T) {
		mt, err := e.led.MonthlyTotals(ctx, b, "2026-12", 12)
		e.must(err, "MonthlyTotals")
		var total int64
		for _, m := range mt {
			total += m.TotalMinor
		}
		if total != 12345+15000 {
			t.Errorf("MonthlyTotals sum = %d, want B's own %d", total, 12345+15000)
		}
	})

	t.Run("DashboardProjects, projects, tags, categories, filters, months", func(t *testing.T) {
		dp, err := e.led.DashboardProjects(ctx, b, 10)
		e.must(err, "DashboardProjects")
		noA(t, "DashboardProjects", dp)
		if len(dp) != 1 {
			t.Errorf("DashboardProjects = %d rows, want B's 1", len(dp))
		}
		lp, err := e.led.ListProjects(ctx, b)
		e.must(err, "ListProjects")
		noA(t, "ListProjects", lp)
		op, err := e.led.ListOpenProjects(ctx, b)
		e.must(err, "ListOpenProjects")
		noA(t, "ListOpenProjects", op)
		lt, err := e.led.ListTags(ctx, b)
		e.must(err, "ListTags")
		noA(t, "ListTags", lt)
		cats, err := e.led.Categories(ctx, b)
		e.must(err, "Categories")
		noA(t, "Categories", cats)
		allCats, err := e.led.ListAllCategories(ctx, b)
		e.must(err, "ListAllCategories")
		noA(t, "ListAllCategories", allCats)
		sf, err := e.led.ListSavedFilters(ctx, b)
		e.must(err, "ListSavedFilters")
		noA(t, "ListSavedFilters", sf)
		months, err := e.led.Months(ctx, b)
		e.must(err, "Months")
		if len(months) != 1 || months[0] != "2026-12" {
			t.Errorf("Months = %v, want B's [2026-12]", months)
		}
		mb, err := e.led.MonthBounds(ctx, b)
		e.must(err, "MonthBounds")
		noA(t, "MonthBounds", mb)
		tr, err := e.led.Trash(ctx, b, "", 50)
		e.must(err, "Trash")
		noA(t, "Trash", tr)
		if len(tr.Entries) != 0 {
			t.Errorf("Trash lists %d entries for B, want 0", len(tr.Entries))
		}
		rc, err := e.led.Recent(ctx, b, 50)
		e.must(err, "Recent")
		noA(t, "Recent", rc)
		if len(rc) != 2 {
			t.Errorf("Recent = %d entries, want B's 2", len(rc))
		}
	})

	t.Run("List with A's ids and text as filters", func(t *testing.T) {
		filters := map[string]ledger.ListFilter{
			"A's category":         {Month: "2026-12", CategoryID: e.catBudgetedA},
			"A's archived":         {Month: "2026-11", CategoryID: e.catArchivedA},
			"A's tag":              {Month: "2026-12", TagID: e.tag1A},
			"A's project":          {Month: "2026-12", ProjectID: e.projA},
			"A's closed project":   {Month: "2026-11", ProjectID: e.projClosedA},
			"A's note":             {Month: "2026-12", Query: "ZZSEC-A-no"},
			"A's amount":           {Month: "2026-12", Query: "7654.32"},
			"A's month, no filter": {Month: "2026-11"},
			"all of A's":           {Month: "2026-12", CategoryID: e.catBudgetedA, TagID: e.tag1A, ProjectID: e.projA, Query: "ZZSEC-A-"},
			"A's range":            {From: "2026-11-01", To: "2026-12-31", Sort: ledger.SortAsc},
		}
		for name, f := range filters {
			res, err := e.led.List(ctx, b, f, "", 50)
			if err != nil {
				t.Errorf("List(%s): %v", name, err)
				continue
			}
			noA(t, "List("+name+")", res)
			if name != "A's range" && name != "A's month, no filter" && len(res.Entries) != 0 {
				t.Errorf("List(%s) returned %d entries for B, want 0", name, len(res.Entries))
			}
			// The CSV export honours the same filters.
			var buf bytes.Buffer
			if _, err := e.led.ExportCSV(ctx, b, ledger.ExportFilter{
				Month: f.Month, From: f.From, To: f.To, CategoryID: f.CategoryID,
				TagID: f.TagID, ProjectID: f.ProjectID, Query: f.Query,
			}, &buf); err != nil {
				t.Errorf("ExportCSV(%s): %v", name, err)
				continue
			}
			noA(t, "ExportCSV("+name+")", buf.String())
		}
	})

	t.Run("bills reads", func(t *testing.T) {
		for _, opts := range []bills.ListOptions{{}, {ActiveOnly: true}, {IncludeDeleted: true}} {
			bl, err := e.bil.List(ctx, b, opts)
			e.must(err, "bills List")
			noA(t, "bills List", bl)
			if len(bl) != 1 {
				t.Errorf("bills List(%+v) = %d bills, want B's 1", opts, len(bl))
			}
		}
		paid, err := e.bil.PaidBillIDs(ctx, b)
		e.must(err, "PaidBillIDs")
		if paid[e.billA] {
			t.Error("PaidBillIDs(B) lists A's bill")
		}
		h, err := e.led.ListByBill(ctx, b, e.billA, "", 50)
		e.must(err, "ListByBill")
		noA(t, "ListByBill", h)
		if h.Count != 0 || len(h.Entries) != 0 {
			t.Errorf("ListByBill(B, A's bill) = %d entries, want 0", h.Count)
		}
	})

	t.Run("backup writers", func(t *testing.T) {
		counts, err := e.led.CountBackup(ctx, b)
		e.must(err, "CountBackup")
		want := ledger.BackupCounts{Entries: 2, Categories: 2, Tags: 1, Bills: 1, Projects: 1, SavedFilters: 1}
		if counts != want {
			t.Errorf("CountBackup(B) = %+v, want B's own %+v", counts, want)
		}
		var zbuf bytes.Buffer
		sum, err := e.led.BackupZip(ctx, b, ledger.BackupMeta{AppTZ: "Asia/Kolkata", Now: e.now}, &zbuf)
		e.must(err, "BackupZip")
		if sum.BackupCounts != want {
			t.Errorf("BackupZip(B) counts = %+v, want %+v", sum.BackupCounts, want)
		}
		files := secZipFiles(t, zbuf.Bytes())
		if l := secLeaks(secAllText(files)); len(l) > 0 {
			t.Errorf("BackupZip(B) shows A markers %v", l)
		}
		var cbuf bytes.Buffer
		if _, err := e.led.ExportCSV(ctx, b, ledger.ExportFilter{}, &cbuf); err != nil {
			t.Fatal(err)
		}
		noA(t, "ExportCSV(all)", cbuf.String())
		pv, err := e.led.PreviewCSV(ctx, b, strings.NewReader("date,amount,category\r\n2026-12-01,1,"+secCatBudgeted+"\r\n"))
		e.must(err, "PreviewCSV")
		if len(pv.Rows) != 1 || len(pv.Rows[0].Errors) == 0 {
			t.Errorf("PreviewCSV accepted A's category name for B: %+v", pv.Rows)
		}
	})

	e.assertUnchanged(t, before)
}

// B cannot REFERENCE A's records when writing. Each attempt is refused and
// creates nothing.
func TestCrossAccountServiceForeignReferences(t *testing.T) {
	e := newSecEnv(t)
	ctx := context.Background()
	b := e.accB
	base := ledger.Input{Amount: "1", CategoryID: e.catB, OccurredOn: "2026-12-09"}
	bbase := bills.Input{Name: "ZZSEC-B-new", Amount: "1", CategoryID: e.catB, Cycle: bills.CycleMonthly, DueDate: "2026-12-20"}

	withCat := func(in ledger.Input, id string) ledger.Input { in.CategoryID = id; return in }
	withProj := func(in ledger.Input, id string) ledger.Input { in.ProjectID = id; return in }
	bCat := func(in bills.Input, id string) bills.Input { in.CategoryID = id; return in }
	bProj := func(in bills.Input, id string) bills.Input { in.ProjectID = id; return in }
	bTags := func(in bills.Input, ids ...string) bills.Input { in.TagIDs = ids; return in }

	cases := []struct {
		name string
		call func() error
	}{
		{"ledger Create, A's category", func() error { _, err := e.led.Create(ctx, b, e.userB, withCat(base, e.catBudgetedA)); return err }},
		{"ledger Create, A's archived category", func() error { _, err := e.led.Create(ctx, b, e.userB, withCat(base, e.catArchivedA)); return err }},
		{"ledger Create, A's project", func() error { _, err := e.led.Create(ctx, b, e.userB, withProj(base, e.projA)); return err }},
		{"ledger Create, A's closed project", func() error { _, err := e.led.Create(ctx, b, e.userB, withProj(base, e.projClosedA)); return err }},
		{"ledger Create, A's bill", func() error {
			in := base
			in.BillID, in.PaidDue = e.billA, "2027-01-12"
			_, err := e.led.Create(ctx, b, e.userB, in)
			return err
		}},
		{"ledger Update own entry, A's category", func() error { _, err := e.led.Update(ctx, b, e.entryB, withCat(base, e.catBudgetedA)); return err }},
		{"ledger Update own entry, A's project", func() error { _, err := e.led.Update(ctx, b, e.entryB, withProj(base, e.projA)); return err }},
		{"bills Create, A's category", func() error { _, err := e.bil.Create(ctx, b, bCat(bbase, e.catBudgetedA)); return err }},
		{"bills Create, A's project", func() error { _, err := e.bil.Create(ctx, b, bProj(bbase, e.projA)); return err }},
		{"bills Create, A's TagIDs", func() error { _, err := e.bil.Create(ctx, b, bTags(bbase, e.tag1A)); return err }},
		{"bills Create, own and A's TagIDs", func() error { _, err := e.bil.Create(ctx, b, bTags(bbase, e.tagB, e.tag2A)); return err }},
		{"bills Update own bill, A's category", func() error { _, err := e.bil.Update(ctx, b, e.billB, bCat(bbase, e.catBudgetedA)); return err }},
		{"bills Update own bill, A's project", func() error { _, err := e.bil.Update(ctx, b, e.billB, bProj(bbase, e.projA)); return err }},
		{"bills Update own bill, A's TagIDs", func() error { _, err := e.bil.Update(ctx, b, e.billB, bTags(bbase, e.tag1A)); return err }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := e.snapshot()
			err := c.call()
			if err == nil {
				t.Errorf("a foreign reference was accepted")
			}
			e.assertUnchanged(t, before)
		})
	}
}

// ResolveTags never matches A's tags by name: it creates B's own tag. Entries
// B creates with A's tag names (or A's tag ids used as names) reference only
// B's tags. This test writes, so it has its own app.
func TestCrossAccountResolveTags(t *testing.T) {
	e := newSecEnv(t)
	ctx := context.Background()
	b := e.accB
	before := e.snapshot()

	got, err := e.led.ResolveTags(ctx, b, []string{secTag1, secTag2})
	e.must(err, "ResolveTags")
	if len(got) != 2 {
		t.Fatalf("ResolveTags returned %d tags, want 2", len(got))
	}
	for _, tg := range got {
		if tg.ID == e.tag1A || tg.ID == e.tag2A {
			t.Errorf("ResolveTags matched A's tag %q (id %s)", tg.Name, tg.ID)
		}
		assertOwn(t, e, "tags", tg.ID)
	}

	en, err := e.led.Create(ctx, b, e.userB, ledger.Input{
		Amount: "2", CategoryID: e.catB, OccurredOn: "2026-12-09", Tags: []string{secTag1, e.tag1A},
	})
	e.must(err, "Create with A's tag name and id")
	for _, tg := range en.Tags {
		if tg.ID == e.tag1A || tg.ID == e.tag2A {
			t.Errorf("entry references A's tag %s", tg.ID)
		}
		assertOwn(t, e, "tags", tg.ID)
	}

	resolved, err := e.led.ResolveTags(ctx, b, []string{secTag1})
	e.must(err, "ResolveTags again")
	_, err = e.bil.Update(ctx, b, e.billB, bills.Input{
		Name: "ZZSEC-B-Bill", Amount: "77", CategoryID: e.catB, Cycle: bills.CycleMonthly,
		DueDate: "2026-12-14", TagIDs: []string{resolved[0].ID},
	})
	e.must(err, "bills Update with B's resolved tag")

	// A's records are byte-for-byte unchanged; everything new is B's.
	after := e.snapshot()
	for coll, recs := range before {
		for id, js := range recs {
			rec, err := e.app.FindRecordById(coll, id)
			if err != nil {
				continue
			}
			if rec.GetString("account") == e.accA && after[coll][id] != js {
				t.Errorf("A's %s/%s changed", coll, id)
			}
		}
		for id := range after[coll] {
			if _, ok := before[coll][id]; ok {
				continue
			}
			rec, _ := e.app.FindRecordById(coll, id)
			if rec != nil && rec.GetString("account") != e.accB {
				t.Errorf("new %s/%s is in account %q, want B", coll, id, rec.GetString("account"))
			}
		}
	}
}

// KNOWN: ledger.CreateSavedFilter does not check that the category, tag and
// project ids belong to the account (the handler does, through
// verifyAccountFilterRefs; the REST API does not). The service stores the
// foreign ids. Names do not surface, applying the filter shows nothing of A's,
// and A is unaffected. Reported as a finding in the PR body.
func TestCrossAccountSavedFilterForeignIDs(t *testing.T) {
	e := newSecEnv(t)
	ctx := context.Background()
	sf, err := e.led.CreateSavedFilter(ctx, e.accB, ledger.SavedFilterInput{
		Name: "zz-b-foreign", Period: ledger.PeriodThisMonth,
		CategoryID: e.catBudgetedA, TagID: e.tag1A, ProjectID: e.projA,
	})
	e.must(err, "CreateSavedFilter with A's ids (observed: accepted)")
	if sf.AccountID != e.accB {
		t.Errorf("saved filter account = %q, want B", sf.AccountID)
	}
	if sf.CategoryID != e.catBudgetedA || sf.TagID != e.tag1A || sf.ProjectID != e.projA {
		t.Errorf("observed behaviour changed: stored ids = %q %q %q; update this test and the PR finding", sf.CategoryID, sf.TagID, sf.ProjectID)
	}
	// Reads for B stay clean.
	for _, p := range []string{"/ledger", "/settings", "/", "/summary", "/filters/" + sf.ID + "/apply"} {
		r := e.do("B", http.MethodGet, p, nil, nil)
		if r.status != http.StatusOK && r.status != http.StatusSeeOther {
			t.Errorf("GET %s = %d", p, r.status)
		}
		if l := secLeaks(r.body); len(l) > 0 {
			t.Errorf("GET %s shows A markers %v", p, l)
		}
		if loc := r.header.Get("Location"); loc != "" {
			// The apply handler drops the foreign ids again, so the redirect
			// carries none of them and the page is B's own two entries.
			for _, id := range []string{e.catBudgetedA, e.tag1A, e.projA} {
				if strings.Contains(loc, id) {
					t.Errorf("apply redirects to %q carrying A's id", loc)
				}
			}
			follow := e.do("B", http.MethodGet, loc, nil, nil)
			e.secScan(t, follow.body)
			mustContain(t, follow.body, "2 expenses")
		}
	}
	z := secAllText(secZipFiles(t, e.do("B", http.MethodGet, "/settings/backup.zip", nil, nil).raw))
	if l := secLeaks(z); len(l) > 0 {
		t.Errorf("B's backup shows A markers %v", l)
	}
	rr := e.do("B", http.MethodGet, "/export.csv", nil, nil)
	e.secScan(t, rr.body)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// sprintAll renders any value as text for marker scanning.
func sprintAll(v any) string {
	return fmt.Sprintf("%+v", v)
}

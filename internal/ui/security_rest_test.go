package ui_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

const restBase = "/api/collections/"

// restTarget is one of A's records, with the statuses B gets for it today.
type restTarget struct {
	coll string
	id   string
	// listStatus is the status of B's list call. users has no list rule.
	listStatus int
	// patchStatus is the status of B's update of A's id (404 when the update
	// rule hides the record; 403 when the rule is superuser-only).
	patchStatus int
}

// D5 (read-only part): REST list, view, update and delete as B for every
// collection, aimed at A's real ids, plus creates with account set to A.
func TestCrossAccountREST(t *testing.T) {
	e := newSecEnv(t)
	targets := []restTarget{
		{"categories", e.catBudgetedA, 200, 404},
		{"ledger_entries", e.entryA, 200, 404},
		{"tags", e.tag1A, 200, 404},
		{"projects", e.projA, 200, 404},
		{"recurring_bills", e.billA, 200, 404},
		{"saved_filters", e.filterA, 200, 404},
		{"accounts", e.accA, 200, 403},
		{"users", e.userA, 403, 404},
	}
	for _, tg := range targets {
		t.Run(tg.coll, func(t *testing.T) {
			before := e.snapshot()

			l := e.rest(e.tokB, http.MethodGet, restBase+tg.coll+"/records?perPage=200", nil)
			if l.status != tg.listStatus {
				t.Errorf("list status = %d, want %d", l.status, tg.listStatus)
			}
			if strings.Contains(l.body, tg.id) || len(secLeaks(l.body)) > 0 {
				t.Errorf("B's list shows A's data: %v", secLeaks(l.body))
			}
			for _, id := range e.aIDs() {
				if id != e.accA && strings.Contains(l.body, id) {
					t.Errorf("B's list shows A's id %s", id)
				}
			}
			if tg.listStatus == 200 {
				var page struct {
					Items []map[string]any `json:"items"`
				}
				if err := json.Unmarshal([]byte(l.body), &page); err != nil {
					t.Fatal(err)
				}
				for _, it := range page.Items {
					if acc, ok := it["account"]; ok && acc != e.accB {
						t.Errorf("list item in account %v", acc)
					}
					if tg.coll == "accounts" && it["id"] != e.accB {
						t.Errorf("accounts list shows %v", it["id"])
					}
				}
			}

			if v := e.rest(e.tokB, http.MethodGet, restBase+tg.coll+"/records/"+tg.id, nil); v.status != http.StatusNotFound {
				t.Errorf("view A's id = %d, want 404 (%s)", v.status, v.body)
			}
			if u := e.rest(e.tokB, http.MethodPatch, restBase+tg.coll+"/records/"+tg.id, map[string]any{"name": "ZZSEC-B-tamper"}); u.status != tg.patchStatus {
				t.Errorf("update A's id = %d, want %d (%s)", u.status, tg.patchStatus, u.body)
			}
			if d := e.rest(e.tokB, http.MethodDelete, restBase+tg.coll+"/records/"+tg.id, nil); d.status != http.StatusForbidden {
				t.Errorf("delete A's id = %d, want 403 (delete is superuser-only)", d.status)
			}
			e.assertUnchanged(t, before)
		})
	}

	// Anonymous callers get nothing at all.
	for _, tg := range targets {
		t.Run("anonymous "+tg.coll, func(t *testing.T) {
			l := e.rest("", http.MethodGet, restBase+tg.coll+"/records", nil)
			if l.status != 200 && l.status != 403 {
				t.Errorf("anonymous list status = %d", l.status)
			}
			if strings.Contains(l.body, tg.id) || len(secLeaks(l.body)) > 0 {
				t.Errorf("anonymous list shows data")
			}
			if v := e.rest("", http.MethodGet, restBase+tg.coll+"/records/"+tg.id, nil); v.status != http.StatusNotFound {
				t.Errorf("anonymous view = %d, want 404", v.status)
			}
		})
	}

	// Create with account set to A is rejected for every collection.
	creates := map[string]map[string]any{
		"categories":      {"name": "ZZSEC-B-new"},
		"tags":            {"name": "ZZSEC-B-new"},
		"projects":        {"name": "ZZSEC-B-new", "status": "open"},
		"saved_filters":   {"name": "ZZSEC-B-new", "period": "this_month"},
		"recurring_bills": {"name": "ZZSEC-B-new", "amount_minor": 1, "category": e.catB, "cycle": "monthly", "due_date": "2026-12-20 00:00:00.000Z", "anchor_day": 20, "active": true},
		"ledger_entries":  {"direction": "out", "amount_minor": 1, "category": e.catB, "occurred_on": "2026-12-09 00:00:00.000Z", "created_by": e.userB, "currency": "INR"},
		"accounts":        {"name": "ZZSEC-B-new", "type": "personal"},
		"users":           {"email": "x@example.invalid", "password": "pass-word-123", "passwordConfirm": "pass-word-123", "account": e.accA},
	}
	for coll, payload := range creates {
		t.Run("create "+coll+" with account A", func(t *testing.T) {
			before := e.snapshot()
			p := map[string]any{}
			for k, v := range payload {
				p[k] = v
			}
			if coll != "accounts" && coll != "users" {
				p["account"] = e.accA
			}
			r := e.rest(e.tokB, http.MethodPost, restBase+coll+"/records", p)
			if r.status != http.StatusBadRequest && r.status != http.StatusForbidden {
				t.Errorf("create status = %d, want 400 or 403 (%s)", r.status, r.body)
			}
			e.assertUnchanged(t, before)
		})
	}
}

// D5 (write part, own app): B's own creates work, then B tries to point its own
// records at A's ids. The brief asks us to PROBE and RECORD what the API does.
//
// KNOWN: the REST create and update rules do not look at relation fields, so
// REST accepts a foreign relation id (category, project, tags, and the saved
// filter ids). Names do not surface: every join matches the account. This is a
// finding for the Operator, not a failure of this test.
func TestCrossAccountRESTRelationProbe(t *testing.T) {
	e := newSecEnv(t)
	pagesABefore := e.userPages("A", e.accA)
	detail := func() map[string]string {
		out := map[string]string{}
		for _, p := range []string{
			"/bills/" + e.billA, "/projects/" + e.projA, "/projects/" + e.projClosedA,
			"/ledger?category=" + e.catBudgetedA, "/ledger?tag=" + e.tag1A, "/ledger?project=" + e.projA,
		} {
			out[p] = e.do("A", http.MethodGet, p, nil, nil).body
		}
		return out
	}
	detailBefore := detail()

	// B's own create works.
	own := e.rest(e.tokB, http.MethodPost, restBase+"categories/records", map[string]any{"account": e.accB, "name": "ZZSEC-B-RestOwn"})
	if own.status != http.StatusOK {
		t.Fatalf("B's own create = %d: %s", own.status, own.body)
	}
	for coll, p := range map[string]map[string]any{
		"tags":     {"name": "ZZSEC-B-RestTag"},
		"projects": {"name": "ZZSEC-B-RestProject", "status": "open"},
	} {
		p["account"] = e.accB
		if r := e.rest(e.tokB, http.MethodPost, restBase+coll+"/records", p); r.status != http.StatusOK {
			t.Fatalf("B's own create of %s = %d: %s", coll, r.status, r.body)
		}
	}

	day := "2026-12-09 00:00:00.000Z"
	entry := func(extra map[string]any) map[string]any {
		p := map[string]any{
			"account": e.accB, "direction": "out", "amount_minor": 5555, "currency": "INR",
			"category": e.catB, "occurred_on": day, "created_by": e.userB, "note": "ZZSEC-B-restprobe",
		}
		for k, v := range extra {
			p[k] = v
		}
		return p
	}
	billP := func(extra map[string]any) map[string]any {
		p := map[string]any{
			"account": e.accB, "name": "ZZSEC-B-RestBill", "amount_minor": 100, "category": e.catB,
			"cycle": "monthly", "due_date": "2026-12-21 00:00:00.000Z", "anchor_day": 21, "active": true,
		}
		for k, v := range extra {
			p[k] = v
		}
		return p
	}
	probes := []struct {
		name, coll string
		payload    map[string]any
		want       int // observed status today
	}{
		{"ledger entry, A's category", "ledger_entries", entry(map[string]any{"category": e.catBudgetedA}), 200},
		{"ledger entry, A's project", "ledger_entries", entry(map[string]any{"project": e.projA}), 200},
		{"ledger entry, A's tag", "ledger_entries", entry(map[string]any{"tags": []string{e.tag1A}}), 200},
		{"ledger entry, A's bill", "ledger_entries", entry(map[string]any{"bill": e.billA}), 200},
		{"ledger entry, all of A's", "ledger_entries", entry(map[string]any{"category": e.catBudgetedA, "project": e.projA, "tags": []string{e.tag1A, e.tag2A}, "bill": e.billA}), 200},
		{"bill, A's category", "recurring_bills", billP(map[string]any{"category": e.catBudgetedA}), 200},
		{"bill, A's project", "recurring_bills", billP(map[string]any{"project": e.projA}), 200},
		{"bill, A's tags", "recurring_bills", billP(map[string]any{"tags": []string{e.tag1A}}), 200},
		{"saved filter, A's ids", "saved_filters", map[string]any{"account": e.accB, "name": "ZZSEC-B-RestFilter", "period": "this_month", "category": e.catBudgetedA, "tag": e.tag1A, "project": e.projA}, 200},
	}
	for _, p := range probes {
		r := e.rest(e.tokB, http.MethodPost, restBase+p.coll+"/records", p.payload)
		t.Logf("REST create %s -> %d", p.name, r.status)
		if r.status != p.want {
			t.Errorf("%s: status = %d, want observed %d (%s)", p.name, r.status, p.want, r.body)
		}
		// Whatever the API did, the new record is in B's account.
		if r.status == http.StatusOK {
			var rec map[string]any
			_ = json.Unmarshal([]byte(r.body), &rec)
			if rec["account"] != e.accB {
				t.Errorf("%s: record account = %v", p.name, rec["account"])
			}
		}
	}
	// An update of B's own entry to point at A's category is accepted the same way.
	var created map[string]any
	_ = json.Unmarshal([]byte(e.rest(e.tokB, http.MethodPost, restBase+"ledger_entries/records", entry(nil)).body), &created)
	id, _ := created["id"].(string)
	if up := e.rest(e.tokB, http.MethodPatch, restBase+"ledger_entries/records/"+id, map[string]any{"category": e.catBudgetedA, "project": e.projA}); up.status != http.StatusOK {
		t.Errorf("update own entry to A's category = %d, want observed 200 (%s)", up.status, up.body)
	}

	// Detail and edit pages and the services, for every record B owns now
	// (including those whose relation fields point at A's ids).
	t.Run("B's records with foreign relations render without A's names", func(t *testing.T) {
		ctx := context.Background()
		bBills, err := e.bil.List(ctx, e.accB, bills.ListOptions{IncludeDeleted: true})
		e.must(err, "bills List")
		if len(bBills) < 4 {
			t.Fatalf("B has %d bills, want the probe bills too", len(bBills))
		}
		if l := secLeaks(sprintAll(bBills)); len(l) > 0 {
			t.Errorf("bills.List(B) shows A markers %v", l)
		}
		for _, b := range bBills {
			got, err := e.bil.Get(ctx, e.accB, b.ID)
			e.must(err, "bills Get")
			if l := secLeaks(sprintAll(got)); len(l) > 0 {
				t.Errorf("bills.Get(%s) shows A markers %v", b.ID, l)
			}
			for _, p := range []string{"/bills/" + b.ID, "/bills/" + b.ID + "/edit", "/bills/" + b.ID + "/pay"} {
				r := e.do("B", http.MethodGet, p, nil, nil)
				if r.status != http.StatusOK {
					t.Errorf("GET %s = %d", p, r.status)
				}
				if l := secLeaks(r.body); len(l) > 0 {
					t.Errorf("GET %s shows A markers %v", p, l)
				}
			}
		}
		recs, err := e.app.FindAllRecords("ledger_entries")
		e.must(err, "entries")
		for _, rec := range recs {
			if rec.GetString("account") != e.accB {
				continue
			}
			got, err := e.led.Get(ctx, e.accB, rec.Id)
			e.must(err, "ledger Get")
			if l := secLeaks(sprintAll(got)); len(l) > 0 {
				t.Errorf("ledger.Get(%s) shows A markers %v", rec.Id, l)
			}
			for _, p := range []string{"/expenses/" + rec.Id, "/expenses/" + rec.Id + "/edit", "/add?from=" + rec.Id} {
				r := e.do("B", http.MethodGet, p, nil, map[string]string{"HX-Request": "true"})
				if r.status != http.StatusOK {
					t.Errorf("GET %s = %d", p, r.status)
				}
				if l := secLeaks(r.body); len(l) > 0 {
					t.Errorf("GET %s shows A markers %v", p, l)
				}
			}
		}
		for _, f := range []ledger.ListFilter{{Month: "2026-12"}, {Month: "2026-12", TagID: e.tag1A}, {Month: "2026-12", ProjectID: e.projA}, {Month: "2026-12", CategoryID: e.catBudgetedA}} {
			res, err := e.led.List(ctx, e.accB, f, "", 100)
			e.must(err, "ledger List")
			if l := secLeaks(sprintAll(res)); len(l) > 0 {
				t.Errorf("ledger.List(%+v) shows A markers %v", f, l)
			}
		}
		tl, err := e.led.ListTags(ctx, e.accB)
		e.must(err, "ListTags")
		if l := secLeaks(sprintAll(tl)); len(l) > 0 {
			t.Errorf("ListTags(B) shows A markers %v", l)
		}
		sf, err := e.led.ListSavedFilters(ctx, e.accB)
		e.must(err, "ListSavedFilters")
		if l := secLeaks(sprintAll(sf)); len(l) > 0 {
			t.Errorf("ListSavedFilters(B) shows A markers %v", l)
		}
	})

	// A's names never surface for B on any page, export or zip.
	pagesB := e.userPages("B", e.accB)
	for p, body := range pagesB {
		t.Run("B "+p, func(t *testing.T) {
			if l := secLeaks(body); len(l) > 0 {
				t.Errorf("B's %s shows A markers %v after foreign relations were written", p, l)
			}
			// The ids B itself wrote through REST come back as plain ids (for
			// example a Summary row linking /ledger?category=<id> with an empty
			// name). Any other id of A's must stay out.
			supplied := []string{e.catBudgetedA, e.projA, e.tag1A, e.tag2A, e.billA}
			for _, id := range e.aIDs() {
				if contains(supplied, id) {
					continue
				}
				if strings.Contains(body, id) {
					t.Errorf("B's %s shows A's id %s", p, id)
				}
			}
		})
	}
	// The foreign category shows with an EMPTY name, not A's name.
	mustContain(t, pagesB["/summary?month=2026-12"], `<span class="summary-category-name"></span>`)
	// B's own REST records appear for B.
	mustContain(t, pagesB["/categories"], "ZZSEC-B-RestOwn")
	mustContain(t, pagesB["/tags"], "ZZSEC-B-RestTag")
	mustContain(t, pagesB["/projects"], "ZZSEC-B-RestProject")
	mustContain(t, pagesB["/bills"], "ZZSEC-B-RestBill")

	// Links from B's records into A do not change what A sees.
	pagesAAfter := e.userPages("A", e.accA)
	for p, before := range pagesABefore {
		if after := pagesAAfter[p]; after != before {
			t.Errorf("A's %s changed after B wrote records that point at A's ids", p)
		}
	}
	for p, before := range detailBefore {
		if after := detail()[p]; after != before {
			t.Errorf("A's %s changed after B wrote records that point at A's ids", p)
		}
	}
}

package ui_test

// NS-067 shared fixture: ONE app, TWO accounts. Every value owned by account A
// carries a "ZZSEC-A-" marker (or a distinctive amount) that cannot appear by
// accident; account B gets its own, differently marked data. The cross-account
// suites (security_*_test.go) drive the HTTP handlers, the services and the
// PocketBase REST API as user B against A's real ids.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/seed"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

// Markers of account A. Amounts are distinctive; the formatted and raw paise
// forms are markers too.
const (
	secCatBudgeted = "ZZSEC-A-Category"
	secCatArchived = "ZZSEC-A-Archived"
	secTag1        = "ZZSEC-A-tag"
	secTag2        = "ZZSEC-A-tag2"
	secProject     = "ZZSEC-A-Project"
	secProjClosed  = "ZZSEC-A-ClosedProject"
	secBill        = "ZZSEC-A-Bill"
	secFilter      = "ZZSEC-A-filter"
	secNote        = "ZZSEC-A-note"
	secNoteNov     = "ZZSEC-A-nov-note"
	secNoteTrash   = "ZZSEC-A-trashed-note"
	secReceipt     = "ZZSEC-A-receipt-bytes"
	secReceiptName = "zzsec-a-receipt"

	secBPrefix = "ZZSEC-B-"
)

// secAMarkers is every text marker that must never reach user B.
var secAMarkers = []string{
	"ZZSEC-A-",
	"7,654.32", "7654.32", // entry amount (display and CSV form)
	"4,321.09", "4321.09", // trashed entry
	"1,111.11", "1111.11", // November entry
	"8,765.43", "876543", // category budget (display and backup paise form)
	"54,321.98", "5432198", // project budget (display and backup paise form)
	"3,210.98", "3210.98", // bill amount and its payment
}

// secBMarkers are B's own markers: B's pages must show them.
var secBMarkers = []string{
	"ZZSEC-B-Category", "ZZSEC-B-tag", "ZZSEC-B-Project", "ZZSEC-B-Bill",
	"ZZSEC-B-note", "ZZSEC-B-filter", "123.45", "ZZSEC-B-Overspent",
}

// secEnv is the shared two-account app. It is built once per test function
// group (not per assertion) and never mutated by the cross-account attempts.
type secEnv struct {
	t   *testing.T
	app *tests.TestApp
	now time.Time
	loc *time.Location
	led *ledger.Service
	bil *bills.Service

	mux http.Handler
	mu  sync.Mutex

	accA, accB   string
	userA, userB string
	tokA, tokB   string

	// Account A's data.
	catBudgetedA, catArchivedA, catPlainA string
	tag1A, tag2A                          string
	projA, projClosedA                    string
	billA                                 string
	filterA                               string
	entryA, entryNovA, entryTrashA        string
	payEntryA                             string // a payment linked to billA
	receiptEntryA                         string

	// Account B's data.
	catB, catOverB string
	tagB           string
	projB          string
	billB          string
	filterB        string
	entryB         string
}

func secNow(t testing.TB) time.Time {
	t.Helper()
	return time.Date(2026, time.December, 10, 10, 0, 0, 0, ist(t))
}

func secSave(t testing.TB, app core.App, rec *core.Record) {
	t.Helper()
	if err := app.Save(rec); err != nil {
		t.Fatalf("save %s: %v", rec.Collection().Name, err)
	}
}

// newSecEnv builds the app, the two accounts and users, and both data sets.
func newSecEnv(t *testing.T) *secEnv {
	t.Helper()
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp: %v", err)
	}
	t.Cleanup(app.Cleanup)
	cfg := testConfig()
	if err := seed.Run(app, cfg, discardLogger()); err != nil {
		t.Fatalf("seed.Run: %v", err)
	}
	loc := ist(t)
	now := secNow(t)
	nowFn := func() time.Time { return now }
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		opts := ui.Options{Location: loc, AIMode: "rules", Now: nowFn}
		if err := ui.RegisterWithOptions(se.Router, opts, discardLogger()); err != nil {
			return err
		}
		return se.Next()
	})

	e := &secEnv{
		t: t, app: app, now: now, loc: loc,
		led: ledger.New(app, loc).WithNow(nowFn),
		bil: bills.New(app, loc, nowFn),
	}

	userA, err := app.FindAuthRecordByEmail("users", cfg.UserEmail)
	if err != nil {
		t.Fatalf("find user A: %v", err)
	}
	e.userA, e.accA = userA.Id, userA.GetString("account")
	if e.tokA, err = userA.NewAuthToken(); err != nil {
		t.Fatal(err)
	}

	accCol, _ := app.FindCollectionByNameOrId("accounts")
	accB := core.NewRecord(accCol)
	accB.Set("name", "ZZSEC-B-Account")
	accB.Set("type", "personal")
	secSave(t, app, accB)
	usrCol, _ := app.FindCollectionByNameOrId("users")
	userB := core.NewRecord(usrCol)
	userB.SetEmail("user-b@example.invalid")
	userB.SetPassword("user-b-test-pass")
	userB.SetVerified(true)
	userB.Set("account", accB.Id)
	secSave(t, app, userB)
	e.accB, e.userB = accB.Id, userB.Id
	if e.tokB, err = userB.NewAuthToken(); err != nil {
		t.Fatal(err)
	}

	baseRouter, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	se := &core.ServeEvent{App: app, Router: baseRouter}
	if err := app.OnServe().Trigger(se, func(se *core.ServeEvent) error {
		mux, err := se.Router.BuildMux()
		e.mux = mux
		return err
	}); err != nil {
		t.Fatalf("build router: %v", err)
	}

	e.seedA()
	e.seedB()
	return e
}

func (e *secEnv) must(err error, what string) {
	e.t.Helper()
	if err != nil {
		e.t.Fatalf("%s: %v", what, err)
	}
}

func (e *secEnv) seedA() {
	ctx := context.Background()
	t := e.t
	acc := e.accA

	cat, err := e.led.CreateCategory(ctx, acc, secCatBudgeted)
	e.must(err, "create category A")
	e.catBudgetedA = cat.ID
	_, err = e.led.SetCategoryBudget(ctx, acc, cat.ID, "8765.43")
	e.must(err, "budget category A")
	arch, err := e.led.CreateCategory(ctx, acc, secCatArchived)
	e.must(err, "create archived category A")
	e.catArchivedA = arch.ID
	plain, err := e.led.CreateCategory(ctx, acc, "ZZSEC-A-Plain")
	e.must(err, "create plain category A")
	e.catPlainA = plain.ID

	proj, err := e.led.CreateProject(ctx, acc, ledger.ProjectInput{Name: secProject, Start: "2026-12-01", End: "2026-12-31", Budget: "54321.98"})
	e.must(err, "create project A")
	e.projA = proj.ID
	closed, err := e.led.CreateProject(ctx, acc, ledger.ProjectInput{Name: secProjClosed})
	e.must(err, "create closed project A")
	e.projClosedA = closed.ID

	// Spending this month in the budgeted category: 7,654.32 of 8,765.43 (87%).
	en, err := e.led.Create(ctx, acc, e.userA, ledger.Input{
		Amount: "7654.32", CategoryID: cat.ID, OccurredOn: "2026-12-05", PaymentMethod: "upi",
		Note: secNote, Tags: []string{secTag1, secTag2}, ProjectID: proj.ID,
	})
	e.must(err, "create entry A")
	e.entryA, e.receiptEntryA = en.ID, en.ID
	for _, tg := range en.Tags {
		switch tg.Name {
		case secTag1:
			e.tag1A = tg.ID
		case secTag2:
			e.tag2A = tg.ID
		}
	}
	if e.tag1A == "" || e.tag2A == "" {
		t.Fatalf("tags of entry A not resolved: %+v", en.Tags)
	}
	// Receipt: stored directly so the bytes carry the marker (the service
	// would re-encode a real image).
	rec, err := e.app.FindRecordById("ledger_entries", en.ID)
	e.must(err, "load entry A")
	f, err := filesystem.NewFileFromBytes(append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, []byte(secReceipt)...), secReceiptName+".jpg")
	e.must(err, "receipt file")
	rec.Set("receipt", f)
	secSave(t, e.app, rec)

	nov, err := e.led.Create(ctx, acc, e.userA, ledger.Input{
		Amount: "1111.11", CategoryID: arch.ID, OccurredOn: "2026-11-20", Note: secNoteNov, ProjectID: closed.ID,
	})
	e.must(err, "create november entry A")
	e.entryNovA = nov.ID
	_, err = e.led.ArchiveCategory(ctx, acc, arch.ID)
	e.must(err, "archive category A")
	_, err = e.led.CloseProject(ctx, acc, closed.ID)
	e.must(err, "close project A")

	tr, err := e.led.Create(ctx, acc, e.userA, ledger.Input{
		Amount: "4321.09", CategoryID: plain.ID, OccurredOn: "2026-12-06", Note: secNoteTrash,
	})
	e.must(err, "create trashed entry A")
	_, err = e.led.SoftDelete(ctx, acc, tr.ID)
	e.must(err, "trash entry A")
	e.entryTrashA = tr.ID

	tags, err := e.led.ResolveTags(ctx, acc, []string{secTag1})
	e.must(err, "resolve tags for bill A")
	bill, err := e.bil.Create(ctx, acc, bills.Input{
		Name: secBill, Amount: "3210.98", CategoryID: cat.ID, ProjectID: proj.ID,
		Cycle: bills.CycleMonthly, DueDate: "2026-12-12", Note: "ZZSEC-A-bill-note",
		TagIDs: []string{tags[0].ID},
	})
	e.must(err, "create bill A")
	e.billA = bill.ID

	sf, err := e.led.CreateSavedFilter(ctx, acc, ledger.SavedFilterInput{
		Name: secFilter, Period: ledger.PeriodThisMonth, CategoryID: cat.ID, TagID: e.tag1A, ProjectID: proj.ID, Query: "ZZSEC-A-note",
	})
	e.must(err, "create saved filter A")
	e.filterA = sf.ID

	// A payment history row: pay the bill as A through the handler.
	r := e.do("A", http.MethodPost, "/bills/"+bill.ID+"/pay", url.Values{
		"amount": {"3210.98"}, "category_id": {cat.ID}, "occurred_on": {"2026-12-08"},
		"due": {"2026-12-12"}, "project_id": {proj.ID}, "tags": {secTag1},
	}, nil)
	if r.status != http.StatusOK && r.status != http.StatusSeeOther {
		t.Fatalf("pay bill A: status %d: %s", r.status, r.body)
	}
	hist, err := e.led.ListByBill(ctx, acc, bill.ID, "", 10)
	e.must(err, "bill history A")
	if len(hist.Entries) != 1 {
		t.Fatalf("bill A payments = %d, want 1", len(hist.Entries))
	}
	e.payEntryA = hist.Entries[0].ID
}

func (e *secEnv) seedB() {
	ctx := context.Background()
	acc := e.accB
	cat, err := e.led.CreateCategory(ctx, acc, secBPrefix+"Category")
	e.must(err, "create category B")
	e.catB = cat.ID
	_, err = e.led.SetCategoryBudget(ctx, acc, cat.ID, "500")
	e.must(err, "budget category B")
	over, err := e.led.CreateCategory(ctx, acc, secBPrefix+"Overspent")
	e.must(err, "create overspent category B")
	e.catOverB = over.ID
	_, err = e.led.SetCategoryBudget(ctx, acc, over.ID, "100")
	e.must(err, "budget overspent category B")
	proj, err := e.led.CreateProject(ctx, acc, ledger.ProjectInput{Name: secBPrefix + "Project", Budget: "999"})
	e.must(err, "create project B")
	e.projB = proj.ID
	en, err := e.led.Create(ctx, acc, e.userB, ledger.Input{
		Amount: "123.45", CategoryID: cat.ID, OccurredOn: "2026-12-04", Note: secBPrefix + "note",
		Tags: []string{secBPrefix + "tag"}, ProjectID: proj.ID,
	})
	e.must(err, "create entry B")
	e.entryB = en.ID
	e.tagB = en.Tags[0].ID
	_, err = e.led.Create(ctx, acc, e.userB, ledger.Input{
		Amount: "150", CategoryID: over.ID, OccurredOn: "2026-12-03", Note: secBPrefix + "over",
	})
	e.must(err, "create overspend entry B")
	tags, err := e.led.ResolveTags(ctx, acc, []string{secBPrefix + "tag"})
	e.must(err, "resolve tags B")
	bill, err := e.bil.Create(ctx, acc, bills.Input{
		Name: secBPrefix + "Bill", Amount: "77", CategoryID: cat.ID, ProjectID: proj.ID,
		Cycle: bills.CycleMonthly, DueDate: "2026-12-14", TagIDs: []string{tags[0].ID},
	})
	e.must(err, "create bill B")
	e.billB = bill.ID
	sf, err := e.led.CreateSavedFilter(ctx, acc, ledger.SavedFilterInput{
		Name: secBPrefix + "filter", Period: ledger.PeriodThisMonth, CategoryID: cat.ID,
	})
	e.must(err, "create saved filter B")
	e.filterB = sf.ID
}

// ---- HTTP driver ----

type secResp struct {
	status int
	header http.Header
	body   string
	raw    []byte
}

// do sends one request through the real router as user "A", "B" or "" (signed
// out). Form values are sent url-encoded.
func (e *secEnv) do(who, method, path string, form url.Values, headers map[string]string) secResp {
	e.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	return e.send(who, method, path, body, "application/x-www-form-urlencoded", headers)
}

func (e *secEnv) send(who, method, path string, body io.Reader, ctype string, headers map[string]string) secResp {
	e.t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	req := httptest.NewRequest(method, path, body)
	if body != nil {
		req.Header.Set("Content-Type", ctype)
	}
	switch who {
	case "A":
		req.Header.Set("Cookie", ui.SessionCookieName+"="+e.tokA+"; lang=en")
	case "B":
		req.Header.Set("Cookie", ui.SessionCookieName+"="+e.tokB+"; lang=en")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	res := rec.Result()
	raw, _ := io.ReadAll(res.Body)
	return secResp{status: res.StatusCode, header: res.Header, body: string(raw), raw: raw}
}

// rest sends a PocketBase REST request with a user token (empty = anonymous).
func (e *secEnv) rest(token, method, path string, payload any) secResp {
	e.t.Helper()
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			e.t.Fatal(err)
		}
		body = strings.NewReader(string(b))
	}
	h := map[string]string{}
	if token != "" {
		h["Authorization"] = token
	}
	return e.send("", method, path, body, "application/json", h)
}

// ---- DB snapshot: proves "A unchanged, nothing created anywhere" ----

var secCollections = []string{
	"accounts", "users", "categories", "ledger_entries", "tags", "projects",
	"recurring_bills", "saved_filters",
}

// snapshot returns collection -> record id -> JSON of every field (including
// updated), for both accounts.
func (e *secEnv) snapshot() map[string]map[string]string {
	e.t.Helper()
	out := map[string]map[string]string{}
	for _, name := range secCollections {
		recs, err := e.app.FindAllRecords(name)
		if err != nil {
			e.t.Fatalf("snapshot %s: %v", name, err)
		}
		m := map[string]string{}
		for _, r := range recs {
			b, err := json.Marshal(r)
			if err != nil {
				e.t.Fatal(err)
			}
			m[r.Id] = string(b)
		}
		out[name] = m
	}
	return out
}

func (e *secEnv) assertUnchanged(t testing.TB, before map[string]map[string]string) {
	t.Helper()
	after := e.snapshot()
	for _, name := range secCollections {
		b, a := before[name], after[name]
		for id, js := range b {
			got, ok := a[id]
			if !ok {
				t.Errorf("%s/%s was deleted", name, id)
			} else if got != js {
				t.Errorf("%s/%s changed:\n before %s\n after  %s", name, id, js, got)
			}
		}
		var added []string
		for id := range a {
			if _, ok := b[id]; !ok {
				added = append(added, id)
			}
		}
		sort.Strings(added)
		if len(added) > 0 {
			t.Errorf("%s gained records %v", name, added)
		}
	}
}

// secLeaks returns the A markers found in s.
func secLeaks(s string, extra ...string) []string {
	var found []string
	for _, m := range append(append([]string{}, secAMarkers...), extra...) {
		if strings.Contains(s, m) {
			found = append(found, m)
		}
	}
	return found
}

// aIDs lists the ids of A's records; a page for B must not echo them unless
// the request itself carried them.
func (e *secEnv) aIDs() []string {
	return []string{
		e.catBudgetedA, e.catArchivedA, e.catPlainA, e.tag1A, e.tag2A, e.projA, e.projClosedA,
		e.billA, e.filterA, e.entryA, e.entryNovA, e.entryTrashA, e.payEntryA, e.accA, e.userA,
	}
}

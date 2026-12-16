package ledger_test

import (
	"context"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

type dashProjectEnv struct {
	t   *testing.T
	f   fixture
	ctx context.Context
}

func newDashProjectEnv(t *testing.T) *dashProjectEnv {
	t.Helper()
	return &dashProjectEnv{t: t, f: newFixture(t, nil), ctx: context.Background()}
}

func (e *dashProjectEnv) project(acc, name, budget string) ledger.Project {
	e.t.Helper()
	p, err := e.f.svc.CreateProject(e.ctx, acc, ledger.ProjectInput{Name: name, Budget: budget})
	if err != nil {
		e.t.Fatalf("CreateProject %q: %v", name, err)
	}
	return p
}

func (e *dashProjectEnv) spend(project, amount, date string) ledger.Entry {
	e.t.Helper()
	en, err := e.f.svc.Create(e.ctx, e.f.accountA, e.f.userA, ledger.Input{
		Amount: amount, CategoryID: e.f.foodCatA, OccurredOn: date, ProjectID: project,
	})
	if err != nil {
		e.t.Fatalf("Create: %v", err)
	}
	return en
}

func (e *dashProjectEnv) names(limit int) []string {
	e.t.Helper()
	got, err := e.f.svc.DashboardProjects(e.ctx, e.f.accountA, limit)
	if err != nil {
		e.t.Fatalf("DashboardProjects: %v", err)
	}
	out := make([]string, len(got))
	for i, g := range got {
		out[i] = g.Name
	}
	return out
}

func sameNames(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestDashboardProjectsOrdering(t *testing.T) {
	e := newDashProjectEnv(t)
	a := e.f.accountA

	over := e.project(a, "Over", "100")
	e.spend(over.ID, "150", "2026-12-01") // 150%
	full := e.project(a, "Full", "100")
	e.spend(full.ID, "100", "2026-12-02") // exactly 100%
	tieB := e.project(a, "tie b", "200")
	e.spend(tieB.ID, "100", "2026-12-03") // 50%
	tieA := e.project(a, "Tie A", "100")
	e.spend(tieA.ID, "50", "2026-12-04") // 50%, folded name sorts first
	e.project(a, "Zero budgeted", "500") // budget, nothing spent

	oldNB := e.project(a, "Old nb", "")
	e.spend(oldNB.ID, "1", "2026-11-01")
	newNB := e.project(a, "New nb", "")
	e.spend(newNB.ID, "9999", "2026-12-20")
	sameB := e.project(a, "alpha nb", "")
	e.spend(sameB.ID, "5", "2026-11-01") // same date as Old nb: name breaks the tie
	e.project(a, "Empty nb", "")         // no expenses: last

	want := []string{"Over", "Full", "Tie A", "tie b", "Zero budgeted", "New nb", "alpha nb", "Old nb", "Empty nb"}
	if got := e.names(20); !sameNames(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	if got := e.names(3); !sameNames(got, want[:3]) {
		t.Fatalf("limit 3 = %v, want %v", got, want[:3])
	}
	for _, n := range []int{0, -1} {
		if got := e.names(n); len(got) != 0 {
			t.Errorf("limit %d = %v, want none", n, got)
		}
	}
}

func TestDashboardProjectsFigures(t *testing.T) {
	e := newDashProjectEnv(t)
	a := e.f.accountA
	p := e.project(a, "Kitchen", "1000")
	e.spend(p.ID, "100", "2026-10-01") // all time, not just this month
	e.spend(p.ID, "50.50", "2026-12-15")
	e.spend(p.ID, "20", "2026-12-10")
	trashed := e.spend(p.ID, "777", "2026-12-30") // newest date, but trashed
	if _, err := e.f.svc.SoftDelete(e.ctx, a, trashed.ID); err != nil {
		t.Fatal(err)
	}
	// A direction=in entry is not spending and must not set the latest date.
	col, _ := e.f.app.FindCollectionByNameOrId("ledger_entries")
	in := core.NewRecord(col)
	in.Set("account", a)
	in.Set("direction", "in")
	in.Set("amount_minor", 123400)
	in.Set("currency", "INR")
	in.Set("category", e.f.foodCatA)
	in.Set("project", p.ID)
	in.Set("occurred_on", "2026-12-31 00:00:00.000Z")
	in.Set("created_by", e.f.userA)
	if err := e.f.app.Save(in); err != nil {
		t.Fatal(err)
	}
	empty := e.project(a, "Empty", "")

	got, err := e.f.svc.DashboardProjects(e.ctx, a, 5)
	if err != nil {
		t.Fatal(err)
	}
	want := []ledger.DashboardProject{
		{ID: p.ID, Name: "Kitchen", BudgetMinor: 100000, SpentMinor: 17050, LatestOn: "2026-12-15"},
		{ID: empty.ID, Name: "Empty"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	// The figure equals the Projects page figure.
	list, err := e.f.svc.ListProjects(e.ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		if s.ID == p.ID && s.SpentMinor != got[0].SpentMinor {
			t.Errorf("Projects page spent %d != dashboard %d", s.SpentMinor, got[0].SpentMinor)
		}
	}
}

func TestDashboardProjectsClosedAndOtherAccount(t *testing.T) {
	e := newDashProjectEnv(t)
	a := e.f.accountA
	open := e.project(a, "Open one", "")
	closed := e.project(a, "Closed one", "100")
	e.spend(closed.ID, "99", "2026-12-01")
	if _, err := e.f.svc.CloseProject(e.ctx, a, closed.ID); err != nil {
		t.Fatal(err)
	}
	e.project(e.f.accountB, "B project", "100")

	if got := e.names(10); !sameNames(got, []string{open.Name}) {
		t.Fatalf("got %v, want only the open project", got)
	}
	gotB, err := e.f.svc.DashboardProjects(e.ctx, e.f.accountB, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotB) != 1 || gotB[0].Name != "B project" || gotB[0].SpentMinor != 0 {
		t.Fatalf("account B got %+v", gotB)
	}
	for _, id := range []string{"", "  "} {
		none, err := e.f.svc.DashboardProjects(e.ctx, id, 3)
		if err != nil || len(none) != 0 {
			t.Errorf("blank account %q: %v, %v", id, none, err)
		}
	}
}

func TestDashboardProjectsHugeAmountsDoNotOverflow(t *testing.T) {
	e := newDashProjectEnv(t)
	a := e.f.accountA
	tiny := e.project(a, "Tiny budget", "0.01") // 1 paisa
	for i := 0; i < 3; i++ {
		e.spend(tiny.ID, "999999999.99", "2026-12-01")
	}
	big := e.project(a, "Big budget", "999999999.99")
	e.spend(big.ID, "999999999.99", "2026-12-02")
	small := e.project(a, "Small", "10")
	e.spend(small.ID, "5", "2026-12-03")

	got, err := e.f.svc.DashboardProjects(e.ctx, a, 5)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, g := range got {
		names = append(names, g.Name)
	}
	if !sameNames(names, []string{"Tiny budget", "Big budget", "Small"}) {
		t.Fatalf("order = %v", names)
	}
	if got[0].SpentMinor != 3*99_999_999_999 {
		t.Errorf("spent = %d", got[0].SpentMinor)
	}
}

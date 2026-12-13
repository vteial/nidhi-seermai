package ledger_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

// fixedNow returns a clock fixed at the given IST wall time.
func fixedNow(t *testing.T, s string) func() time.Time {
	t.Helper()
	ist, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	tm, err := time.ParseInLocation("2006-01-02 15:04", s, ist)
	if err != nil {
		t.Fatal(err)
	}
	return func() time.Time { return tm }
}

func TestResolveRange(t *testing.T) {
	cases := []struct {
		name     string
		now      string
		in       ledger.ListFilter
		wantFrom string
		wantTo   string
		wantErr  bool
	}{
		{"no params use the current month", "2026-12-13 10:00", ledger.ListFilter{}, "2026-12-01", "2026-12-31", false},
		{"no params in February of a leap year", "2028-02-10 10:00", ledger.ListFilter{}, "2028-02-01", "2028-02-29", false},
		{"month only", "2026-12-13 10:00", ledger.ListFilter{Month: "2026-02"}, "2026-02-01", "2026-02-28", false},
		{"month plus range: range wins", "2026-12-13 10:00", ledger.ListFilter{Month: "2026-02", From: "2026-05-03", To: "2026-05-09"}, "2026-05-03", "2026-05-09", false},
		{"from only stays open-ended", "2026-12-13 10:00", ledger.ListFilter{From: "2026-05-03"}, "2026-05-03", "", false},
		{"to only stays open-ended", "2026-12-13 10:00", ledger.ListFilter{To: "2026-05-09"}, "", "2026-05-09", false},
		{"month with from and to empty (old form URL)", "2026-12-13 10:00", ledger.ListFilter{Month: "2026-11", From: "", To: ""}, "2026-11-01", "2026-11-30", false},
		{"from only drops the month", "2026-12-13 10:00", ledger.ListFilter{Month: "2026-11", From: "2026-12-02"}, "2026-12-02", "", false},
		{"invalid month", "2026-12-13 10:00", ledger.ListFilter{Month: "2026-13"}, "", "", true},
		{"clock at 00:30 IST on the 1st is still the new month", "2027-01-01 00:30", ledger.ListFilter{}, "2027-01-01", "2027-01-31", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, fixedNow(t, tc.now))
			got, err := f.svc.ResolveRange(tc.in)
			if tc.wantErr {
				if !errors.Is(err, ledger.ErrMonthInvalid) {
					t.Fatalf("err = %v, want ErrMonthInvalid", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolveRange: %v", err)
			}
			if got.From != tc.wantFrom || got.To != tc.wantTo || got.Month != "" {
				t.Errorf("got From=%q To=%q Month=%q, want %q %q and no month", got.From, got.To, got.Month, tc.wantFrom, tc.wantTo)
			}
		})
	}
}

func TestNormalizeSort(t *testing.T) {
	for in, want := range map[string]string{"asc": "asc", "desc": "desc", "": "desc", "ASC": "desc", "x": "desc", " asc ": "asc"} {
		if got := ledger.NormalizeSort(in); got != want {
			t.Errorf("NormalizeSort(%q) = %q, want %q", in, got, want)
		}
	}
}

// seedTied creates n entries on a few dates, then rewrites created so that
// several rows tie on occurred_on and created (the id then breaks the tie).
func seedTied(t *testing.T, f fixture, n int) []string {
	t.Helper()
	ctx := context.Background()
	var ids []string
	for i := 0; i < n; i++ {
		e, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
			Amount:     fmt.Sprintf("%d", 10+i),
			CategoryID: f.foodCatA,
			OccurredOn: fmt.Sprintf("2026-12-%02d", 1+i%4),
			Note:       fmt.Sprintf("tied %02d", i),
		})
		if err != nil {
			t.Fatalf("Create %d: %v", i, err)
		}
		ids = append(ids, e.ID)
		// Groups of three share the same created value.
		created := fmt.Sprintf("2026-12-0%d 08:00:%02d.000Z", 1+i%4, i/3)
		if _, err := f.app.DB().NewQuery("UPDATE ledger_entries SET created = {:c} WHERE id = {:id}").
			Bind(dbx.Params{"c": created, "id": e.ID}).Execute(); err != nil {
			t.Fatalf("set created: %v", err)
		}
	}
	return ids
}

type sortKey struct{ occ, created, id string }

func keysOf(t *testing.T, f fixture, ids []string) map[string]sortKey {
	t.Helper()
	out := map[string]sortKey{}
	for _, id := range ids {
		var row struct {
			Occ     string `db:"occurred_on"`
			Created string `db:"created"`
		}
		if err := f.app.DB().NewQuery("SELECT occurred_on, created FROM ledger_entries WHERE id = {:id}").
			Bind(dbx.Params{"id": id}).One(&row); err != nil {
			t.Fatal(err)
		}
		out[id] = sortKey{row.Occ, row.Created, id}
	}
	return out
}

func wantOrder(keys map[string]sortKey, asc bool) []string {
	list := make([]sortKey, 0, len(keys))
	for _, k := range keys {
		list = append(list, k)
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		less := a.occ < b.occ || (a.occ == b.occ && (a.created < b.created || (a.created == b.created && a.id < b.id)))
		if asc {
			return less
		}
		return !less && a != b
	})
	out := make([]string, len(list))
	for i, k := range list {
		out[i] = k.id
	}
	return out
}

func TestListSortOrderTiesAndLoadMore(t *testing.T) {
	for _, dir := range []string{"desc", "asc", ""} {
		t.Run("sort="+dir, func(t *testing.T) {
			f := newFixture(t, fixedNow(t, "2026-12-13 10:00"))
			ctx := context.Background()
			ids := seedTied(t, f, 30)
			want := wantOrder(keysOf(t, f, ids), dir == "asc")
			filter := ledger.ListFilter{From: "2026-12-01", To: "2026-12-31", Sort: dir}

			var got []string
			cursor := ""
			pages := 0
			for {
				res, err := f.svc.List(ctx, f.accountA, filter, cursor, 12)
				if err != nil {
					t.Fatalf("List page %d: %v", pages, err)
				}
				pages++
				if res.Count != 30 {
					t.Errorf("Count = %d, want 30", res.Count)
				}
				for _, e := range res.Entries {
					got = append(got, e.ID)
				}
				if res.NextCursor == "" {
					break
				}
				cursor = res.NextCursor
			}
			if pages != 3 {
				t.Errorf("pages = %d, want 3", pages)
			}
			if len(got) != len(want) {
				t.Fatalf("got %d rows, want %d (duplicate or missing)", len(got), len(want))
			}
			seen := map[string]bool{}
			for i := range got {
				if seen[got[i]] {
					t.Fatalf("duplicate row %s", got[i])
				}
				seen[got[i]] = true
				if got[i] != want[i] {
					t.Fatalf("row %d = %s, want %s", i, got[i], want[i])
				}
			}
		})
	}
}

func TestListCursorDirectionIsEnforced(t *testing.T) {
	f := newFixture(t, fixedNow(t, "2026-12-13 10:00"))
	ctx := context.Background()
	seedTied(t, f, 8)
	base := ledger.ListFilter{From: "2026-12-01", To: "2026-12-31"}

	desc := base
	desc.Sort = "desc"
	asc := base
	asc.Sort = "asc"
	pd, err := f.svc.List(ctx, f.accountA, desc, "", 3)
	if err != nil || pd.NextCursor == "" {
		t.Fatalf("desc page: %v cursor=%q", err, pd.NextCursor)
	}
	pa, err := f.svc.List(ctx, f.accountA, asc, "", 3)
	if err != nil || pa.NextCursor == "" {
		t.Fatalf("asc page: %v cursor=%q", err, pa.NextCursor)
	}
	if _, err := f.svc.List(ctx, f.accountA, asc, pd.NextCursor, 3); !errors.Is(err, ledger.ErrCursorInvalid) {
		t.Errorf("desc cursor with sort=asc: err = %v, want ErrCursorInvalid", err)
	}
	if _, err := f.svc.List(ctx, f.accountA, desc, pa.NextCursor, 3); !errors.Is(err, ledger.ErrCursorInvalid) {
		t.Errorf("asc cursor with sort=desc: err = %v, want ErrCursorInvalid", err)
	}
	if _, err := f.svc.List(ctx, f.accountA, base, pa.NextCursor, 3); !errors.Is(err, ledger.ErrCursorInvalid) {
		t.Errorf("asc cursor with default sort: err = %v, want ErrCursorInvalid", err)
	}
	// A cursor with no direction (made before OOR-039) still works newest first
	// and is refused for sort=asc.
	raw, err := base64.RawURLEncoding.DecodeString(pd.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]string
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["d"] != "desc" {
		t.Fatalf("desc cursor carries d=%q, want desc", payload["d"])
	}
	delete(payload, "d")
	stripped, _ := json.Marshal(payload)
	old := base64.RawURLEncoding.EncodeToString(stripped)
	if _, err := f.svc.List(ctx, f.accountA, desc, old, 3); err != nil {
		t.Errorf("direction-less cursor with sort=desc: %v", err)
	}
	if _, err := f.svc.List(ctx, f.accountA, asc, old, 3); !errors.Is(err, ledger.ErrCursorInvalid) {
		t.Errorf("direction-less cursor with sort=asc: err = %v, want ErrCursorInvalid", err)
	}
}

func TestListCountRespectsFiltersBeyondOnePage(t *testing.T) {
	f := newFixture(t, fixedNow(t, "2026-12-13 10:00"))
	ctx := context.Background()
	tag, err := f.svc.CreateTag(ctx, f.accountA, "trip")
	if err != nil {
		t.Fatalf("CreateTag: %v", err)
	}
	for i := 0; i < 31; i++ {
		in := ledger.Input{Amount: "10", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", Note: fmt.Sprintf("lunch %d", i)}
		if i < 28 {
			in.Tags = []string{tag.Name}
		}
		if _, err := f.svc.Create(ctx, f.accountA, f.userA, in); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 4; i++ {
		if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{Amount: "7", CategoryID: f.otherCatA, OccurredOn: "2026-12-06", Note: "rent share"}); err != nil {
			t.Fatal(err)
		}
	}
	// Outside the range and in the trash: never counted.
	if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{Amount: "9", CategoryID: f.foodCatA, OccurredOn: "2026-11-30", Note: "lunch old"}); err != nil {
		t.Fatal(err)
	}
	gone, _ := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{Amount: "9", CategoryID: f.foodCatA, OccurredOn: "2026-12-07", Note: "lunch gone"})
	if _, err := f.svc.SoftDelete(ctx, f.accountA, gone.ID); err != nil {
		t.Fatal(err)
	}
	rng := ledger.ListFilter{From: "2026-12-01", To: "2026-12-31"}
	cases := []struct {
		name string
		f    ledger.ListFilter
		want int
	}{
		{"range", rng, 35},
		{"category", ledger.ListFilter{From: rng.From, To: rng.To, CategoryID: f.foodCatA}, 31},
		{"tag", ledger.ListFilter{From: rng.From, To: rng.To, TagID: tag.ID}, 28},
		{"search", ledger.ListFilter{From: rng.From, To: rng.To, Query: "RENT"}, 4},
		{"category and search", ledger.ListFilter{From: rng.From, To: rng.To, CategoryID: f.foodCatA, Query: "lunch 3"}, 2},
	}
	for _, tc := range cases {
		res, err := f.svc.List(ctx, f.accountA, tc.f, "", 25)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if res.Count != tc.want {
			t.Errorf("%s: Count = %d, want %d", tc.name, res.Count, tc.want)
		}
		if tc.want > 25 && len(res.Entries) != 25 {
			t.Errorf("%s: page rows = %d, want 25 (Count must exceed one page)", tc.name, len(res.Entries))
		}
	}
}

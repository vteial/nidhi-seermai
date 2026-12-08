package ledger_test

import (
	"encoding/base64"
	"encoding/json"
	"slices"
	"testing"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

func TestByTagJSONEachQueryProof(t *testing.T) {
	f := newFixture(t, nil)

	tagsCol, err := f.app.FindCollectionByNameOrId("tags")
	if err != nil {
		t.Fatalf("find tags collection: %v", err)
	}
	leCol, err := f.app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("find ledger_entries collection: %v", err)
	}

	makeTag := func(acc, name string) string {
		r := core.NewRecord(tagsCol)
		r.Set("account", acc)
		r.Set("name", name)
		if err := f.app.Save(r); err != nil {
			t.Fatalf("save tag %q: %v", name, err)
		}
		return r.Id
	}
	tagGoa := makeTag(f.accountA, "goa")
	tagWork := makeTag(f.accountA, "work")
	tagB := makeTag(f.accountB, "goa")

	makeEntry := func(acc, usr, cat, occ string, amt int64, note, deletedAt string, tags []string) *core.Record {
		r := core.NewRecord(leCol)
		r.Set("account", acc)
		r.Set("direction", "out")
		r.Set("amount_minor", amt)
		r.Set("currency", "INR")
		r.Set("category", cat)
		r.Set("occurred_on", occ+" 00:00:00.000Z")
		r.Set("source", "manual")
		r.Set("note", note)
		r.Set("created_by", usr)
		if deletedAt != "" {
			r.Set("deleted_at", deletedAt)
		}
		if tags != nil {
			r.Set("tags", tags)
		}
		if err := f.app.Save(r); err != nil {
			t.Fatalf("save entry %q: %v", note, err)
		}
		return r
	}

	// 5 active Account A entries carrying tagGoa (sum = 150000), including same-day tie and multi-tag rows.
	e1 := makeEntry(f.accountA, f.userA, f.foodCatA, "2026-12-01", 10000, "goa-1", "", []string{tagGoa})
	e2 := makeEntry(f.accountA, f.userA, f.foodCatA, "2026-12-02", 20000, "goa-2", "", []string{tagGoa, tagWork})
	e3 := makeEntry(f.accountA, f.userA, f.foodCatA, "2026-12-03", 30000, "goa-3", "", []string{tagGoa})
	e4 := makeEntry(f.accountA, f.userA, f.foodCatA, "2026-12-03", 40000, "goa-4", "", []string{tagGoa, tagWork})
	e5 := makeEntry(f.accountA, f.userA, f.foodCatA, "2026-12-04", 50000, "goa-5", "", []string{tagGoa})

	// Excluded rows: trashed with tagGoa, other tag only, untagged, other account.
	eTrashed := makeEntry(f.accountA, f.userA, f.foodCatA, "2026-12-05", 99900, "goa-trashed", "2026-12-08 10:00:00.000Z", []string{tagGoa})
	makeEntry(f.accountA, f.userA, f.foodCatA, "2026-12-06", 77700, "work-only", "", []string{tagWork})
	eUntagged := makeEntry(f.accountA, f.userA, f.foodCatA, "2026-12-06", 88800, "untagged", "", nil)
	makeEntry(f.accountB, f.userB, f.catB, "2026-12-06", 66600, "other-account", "", []string{tagB})

	// Confirm raw JSON column storage matches PocketBase v0.40.6 expectation.
	var rawUntagged string
	if err := f.app.DB().NewQuery("SELECT tags FROM ledger_entries WHERE id = {:id}").Bind(dbx.Params{"id": eUntagged.Id}).Row(&rawUntagged); err != nil {
		t.Fatalf("select untagged raw tags: %v", err)
	}
	if rawUntagged != "[]" {
		t.Fatalf("raw untagged tags = %q, want %q", rawUntagged, "[]")
	}

	var rawMulti string
	if err := f.app.DB().NewQuery("SELECT tags FROM ledger_entries WHERE id = {:id}").Bind(dbx.Params{"id": e2.Id}).Row(&rawMulti); err != nil {
		t.Fatalf("select multi raw tags: %v", err)
	}
	var decodedMulti []string
	if err := json.Unmarshal([]byte(rawMulti), &decodedMulti); err != nil {
		t.Fatalf("unmarshal raw multi tags %q: %v", rawMulti, err)
	}
	if len(decodedMulti) != 2 || !slices.Contains(decodedMulti, tagGoa) || !slices.Contains(decodedMulti, tagWork) {
		t.Fatalf("decoded multi tags = %v, want [%s %s]", decodedMulti, tagGoa, tagWork)
	}

	// Prove Total query excludes trashed, other-tag, untagged, and other-account entries.
	var total int64
	if err := f.app.DB().NewQuery(`
		SELECT COALESCE(SUM(le.amount_minor), 0) AS total
		FROM ledger_entries le
		WHERE le.account = {:account}
		  AND (le.deleted_at = '' OR le.deleted_at IS NULL)
		  AND EXISTS (SELECT 1 FROM json_each(le.tags) WHERE value = {:tag})
	`).Bind(dbx.Params{
		"account": f.accountA,
		"tag":     tagGoa,
	}).Row(&total); err != nil {
		t.Fatalf("by-tag total query: %v", err)
	}
	if total != 150000 {
		t.Fatalf("by-tag total = %d, want 150000", total)
	}

	// Determine expected exact descending order of the 5 active tagGoa entries.
	activeGoa := []*core.Record{e1, e2, e3, e4, e5}
	slices.SortFunc(activeGoa, func(a, b *core.Record) int {
		if c := cmpDesc(a.GetString("occurred_on"), b.GetString("occurred_on")); c != 0 {
			return c
		}
		if c := cmpDesc(a.GetString("created"), b.GetString("created")); c != 0 {
			return c
		}
		return cmpDesc(a.Id, b.Id)
	})
	wantOrder := make([]string, len(activeGoa))
	for i, r := range activeGoa {
		wantOrder[i] = r.Id
	}

	// Prove keyset paging over EXISTS (SELECT 1 FROM json_each(le.tags) WHERE value = {:tag}).
	type pageCursor struct {
		OccurredOn string `json:"o"`
		Created    string `json:"c"`
		ID         string `json:"i"`
	}
	const pageSize = 2
	var gotIDs []string
	var pageSizes []int
	var cursor string

	for page := 0; page < 5; page++ {
		where := `le.account = {:account}
		  AND (le.deleted_at = '' OR le.deleted_at IS NULL)
		  AND EXISTS (SELECT 1 FROM json_each(le.tags) WHERE value = {:tag})`
		params := dbx.Params{
			"account": f.accountA,
			"tag":     tagGoa,
			"limit":   pageSize + 1,
		}
		if cursor != "" {
			rawCur, err := base64.RawURLEncoding.DecodeString(cursor)
			if err != nil {
				t.Fatalf("decode cursor: %v", err)
			}
			var cur pageCursor
			if err := json.Unmarshal(rawCur, &cur); err != nil {
				t.Fatalf("unmarshal cursor: %v", err)
			}
			where += ` AND (
				le.occurred_on < {:curOcc}
				OR (le.occurred_on = {:curOcc} AND le.created < {:curCreated})
				OR (le.occurred_on = {:curOcc} AND le.created = {:curCreated} AND le.id < {:curID})
			)`
			params["curOcc"] = cur.OccurredOn
			params["curCreated"] = cur.Created
			params["curID"] = cur.ID
		}

		var rows []struct {
			ID         string `db:"id"`
			OccurredOn string `db:"occurred_on"`
			Created    string `db:"created"`
		}
		if err := f.app.DB().NewQuery(`
			SELECT le.id, le.occurred_on, le.created
			FROM ledger_entries le
			WHERE ` + where + `
			ORDER BY le.occurred_on DESC, le.created DESC, le.id DESC
			LIMIT {:limit}
		`).Bind(params).All(&rows); err != nil {
			t.Fatalf("page %d query: %v", page, err)
		}

		hasMore := len(rows) > pageSize
		if hasMore {
			rows = rows[:pageSize]
		}
		pageSizes = append(pageSizes, len(rows))
		for _, r := range rows {
			gotIDs = append(gotIDs, r.ID)
		}
		if !hasMore {
			cursor = ""
			break
		}
		last := rows[len(rows)-1]
		b, _ := json.Marshal(pageCursor{
			OccurredOn: last.OccurredOn,
			Created:    last.Created,
			ID:         last.ID,
		})
		cursor = base64.RawURLEncoding.EncodeToString(b)
	}

	if cursor != "" {
		t.Fatalf("expected paging to terminate, cursor=%q", cursor)
	}
	if !slices.Equal(pageSizes, []int{2, 2, 1}) {
		t.Fatalf("page sizes = %v, want [2 2 1]", pageSizes)
	}
	if !slices.Equal(gotIDs, wantOrder) {
		t.Fatalf("paged IDs = %v, want %v", gotIDs, wantOrder)
	}

	// Prove trashed entry still matches json_each(le.tags) when deleted_at != '' (needed for TG-5 tag delete).
	var trashedIDs []string
	if err := f.app.DB().NewQuery(`
		SELECT le.id
		FROM ledger_entries le
		WHERE le.account = {:account}
		  AND le.deleted_at != ''
		  AND EXISTS (SELECT 1 FROM json_each(le.tags) WHERE value = {:tag})
	`).Bind(dbx.Params{
		"account": f.accountA,
		"tag":     tagGoa,
	}).Column(&trashedIDs); err != nil {
		t.Fatalf("trashed json_each query: %v", err)
	}
	if !slices.Equal(trashedIDs, []string{eTrashed.Id}) {
		t.Fatalf("trashed IDs matching tagGoa = %v, want [%s]", trashedIDs, eTrashed.Id)
	}

	// Also prove Account A query with Account B's tag ID returns 0.
	var foreignCount int
	if err := f.app.DB().NewQuery(`
		SELECT COUNT(*)
		FROM ledger_entries le
		WHERE le.account = {:account}
		  AND EXISTS (SELECT 1 FROM json_each(le.tags) WHERE value = {:tag})
	`).Bind(dbx.Params{
		"account": f.accountA,
		"tag":     tagB,
	}).Row(&foreignCount); err != nil {
		t.Fatalf("foreign tag query: %v", err)
	}
	if foreignCount != 0 {
		t.Fatalf("foreign tag count in accountA = %d, want 0", foreignCount)
	}
}

func cmpDesc(a, b string) int {
	if a > b {
		return -1
	}
	if a < b {
		return 1
	}
	return 0
}

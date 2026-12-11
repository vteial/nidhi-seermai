package ledger_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

func wantReason(t *testing.T, err error, reason ledger.Reason) {
	t.Helper()
	var le *ledger.Error
	if !errors.As(err, &le) || le.Reason != reason {
		t.Fatalf("error = %v, want reason %q", err, reason)
	}
}

func categoryByName(t *testing.T, cats []ledger.Category, name string) ledger.Category {
	t.Helper()
	for _, c := range cats {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("category %q not in list %v", name, cats)
	return ledger.Category{}
}

func TestCategoryCreateRenameArchiveRestore(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	created, err := f.svc.CreateCategory(ctx, f.accountA, "  Pets  ")
	if err != nil {
		t.Fatal(err)
	}
	if created.Name != "Pets" || created.Archived || created.ID == "" {
		t.Fatalf("created = %+v", created)
	}

	res, err := f.svc.RenameCategory(ctx, f.accountA, created.ID, "Pet care")
	if err != nil {
		t.Fatal(err)
	}
	if res.PreviousName != "Pets" || res.Category.Name != "Pet care" {
		t.Fatalf("rename result = %+v", res)
	}

	arch, err := f.svc.ArchiveCategory(ctx, f.accountA, created.ID)
	if err != nil || !arch.Archived {
		t.Fatalf("archive = %+v, %v", arch, err)
	}
	// Archiving twice is a no-op, not an error.
	if _, err := f.svc.ArchiveCategory(ctx, f.accountA, created.ID); err != nil {
		t.Fatalf("second archive: %v", err)
	}
	// An archived category can still be renamed.
	if _, err := f.svc.RenameCategory(ctx, f.accountA, created.ID, "Pet care 2"); err != nil {
		t.Fatalf("rename archived: %v", err)
	}

	rest, err := f.svc.RestoreCategory(ctx, f.accountA, created.ID)
	if err != nil || rest.Archived {
		t.Fatalf("restore = %+v, %v", rest, err)
	}
	// Restoring an active category is a no-op.
	if _, err := f.svc.RestoreCategory(ctx, f.accountA, created.ID); err != nil {
		t.Fatalf("second restore: %v", err)
	}

	// Renaming to the same name with other capitals is allowed (not its own duplicate).
	if _, err := f.svc.RenameCategory(ctx, f.accountA, created.ID, "PET CARE 2"); err != nil {
		t.Fatalf("rename own capitals: %v", err)
	}
	// Renaming to the identical name succeeds without change.
	if res, err := f.svc.RenameCategory(ctx, f.accountA, created.ID, "PET CARE 2"); err != nil || res.PreviousName != "PET CARE 2" {
		t.Fatalf("rename identical = %+v, %v", res, err)
	}
}

func TestListAllCategoriesIncludesArchivedAndOrders(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()
	if _, err := f.svc.CreateCategory(ctx, f.accountA, "zebra"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateCategory(ctx, f.accountA, "apple"); err != nil {
		t.Fatal(err)
	}
	cats, err := f.svc.ListAllCategories(ctx, f.accountA)
	if err != nil {
		t.Fatal(err)
	}
	// 10 defaults + Archived Cat (fixture) + zebra + apple.
	if len(cats) != 13 {
		t.Fatalf("len = %d, want 13", len(cats))
	}
	categoryByName(t, cats, "Archived Cat")
	// Archived last; within the active group "Other" is last; names sort ignoring capitals.
	if !cats[len(cats)-1].Archived || cats[len(cats)-1].Name != "Archived Cat" {
		t.Errorf("last = %+v, want the archived category", cats[len(cats)-1])
	}
	if cats[len(cats)-2].Name != "Other" || !cats[len(cats)-2].Protected() {
		t.Errorf("last active = %+v, want Other", cats[len(cats)-2])
	}
	if cats[0].Name != "apple" {
		t.Errorf("first = %q, want apple (sorted ignoring capitals)", cats[0].Name)
	}
	// Account B sees only its own.
	catsB, err := f.svc.ListAllCategories(ctx, f.accountB)
	if err != nil {
		t.Fatal(err)
	}
	if len(catsB) != 1 || catsB[0].ID != f.catB {
		t.Errorf("account B categories = %+v", catsB)
	}
}

func TestCategoryNameDuplicateIgnoresCapitalsAndArchived(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	for _, name := range []string{"food & dining", "FOOD & DINING", " Food & Dining ", "archived cat", "ARCHIVED CAT", "oTHER"} {
		_, err := f.svc.CreateCategory(ctx, f.accountA, name)
		wantReason(t, err, ledger.ReasonCategoryNameDuplicate)
	}
	// Unicode folding beyond ASCII: the SQLite lower() index would miss these.
	if _, err := f.svc.CreateCategory(ctx, f.accountA, "Café"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"CAFÉ", "café"} {
		_, err := f.svc.CreateCategory(ctx, f.accountA, name)
		wantReason(t, err, ledger.ReasonCategoryNameDuplicate)
	}
	if _, err := f.svc.CreateCategory(ctx, f.accountA, "Ärger"); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.CreateCategory(ctx, f.accountA, "ärger")
	wantReason(t, err, ledger.ReasonCategoryNameDuplicate)

	// Rename onto another category's name (capitals differ) is a duplicate.
	food := f.foodCatA
	_, err = f.svc.RenameCategory(ctx, f.accountA, food, "ARCHIVED CAT")
	wantReason(t, err, ledger.ReasonCategoryNameDuplicate)

	// The same name in another account is fine.
	if _, err := f.svc.CreateCategory(ctx, f.accountB, "food & dining"); err != nil {
		t.Fatalf("same name in other account: %v", err)
	}
}

func TestCategoryDBUniqueIndexMessageIsRecognised(t *testing.T) {
	// The Go check runs first, so prove the DB error text the mapping relies
	// on by forcing a collision the index sees (ASCII case) past the service.
	f := newFixture(t, nil)
	col, _ := f.app.FindCollectionByNameOrId("categories")
	rec := core.NewRecord(col)
	rec.Set("account", f.accountA)
	rec.Set("name", "FOOD & DINING")
	err := f.app.Save(rec)
	if err == nil || !strings.Contains(err.Error(), "UNIQUE constraint failed") {
		t.Fatalf("direct duplicate save error = %v, want a UNIQUE constraint error", err)
	}
}

func TestCategoryNameRules(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	for _, name := range []string{"", "   ", "\t\n ", "a\nb", "a\rb", "a\tb", "a\x00b", "a\u2028b", "a\u2029b", "a\x7fb", "bad\xffutf8"} {
		_, err := f.svc.CreateCategory(ctx, f.accountA, name)
		wantReason(t, err, ledger.ReasonCategoryNameRequired)
	}

	// 40 runes pass, 41 fail, for Latin and for Tamil (3 bytes per rune).
	ok40 := strings.Repeat("a", 40)
	if c, err := f.svc.CreateCategory(ctx, f.accountA, ok40); err != nil || c.Name != ok40 {
		t.Fatalf("40 Latin runes: %v", err)
	}
	_, err := f.svc.CreateCategory(ctx, f.accountA, strings.Repeat("a", 41))
	wantReason(t, err, ledger.ReasonCategoryNameTooLong)

	// "த" is one rune and three bytes: 40 of them are 120 bytes and must pass.
	ta40 := strings.Repeat("த", 40)
	if len(ta40) != 120 {
		t.Fatalf("test setup: %d bytes", len(ta40))
	}
	if c, err := f.svc.CreateCategory(ctx, f.accountA, ta40); err != nil || c.Name != ta40 {
		t.Fatalf("40 Tamil runes: %v", err)
	}
	_, err = f.svc.CreateCategory(ctx, f.accountA, strings.Repeat("த", 41))
	wantReason(t, err, ledger.ReasonCategoryNameTooLong)

	// A real Tamil name, with a combining vowel sign, is accepted as is.
	if c, err := f.svc.CreateCategory(ctx, f.accountA, "  செல்லப்பிராணிகள்  "); err != nil || c.Name != "செல்லப்பிராணிகள்" {
		t.Fatalf("Tamil name = %+v, %v", c, err)
	}

	// Length is checked after trimming.
	if _, err := f.svc.CreateCategory(ctx, f.accountA, "  "+strings.Repeat("b", 40)+"  "); err != nil {
		t.Fatalf("40 runes plus padding: %v", err)
	}

	// The same rules apply to rename.
	c, err := f.svc.CreateCategory(ctx, f.accountA, "Gifts")
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.RenameCategory(ctx, f.accountA, c.ID, "  ")
	wantReason(t, err, ledger.ReasonCategoryNameRequired)
	_, err = f.svc.RenameCategory(ctx, f.accountA, c.ID, strings.Repeat("த", 41))
	wantReason(t, err, ledger.ReasonCategoryNameTooLong)
}

func TestOtherCategoryIsProtected(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	_, err := f.svc.RenameCategory(ctx, f.accountA, f.otherCatA, "Misc")
	wantReason(t, err, ledger.ReasonCategoryProtected)
	_, err = f.svc.RenameCategory(ctx, f.accountA, f.otherCatA, "Other")
	wantReason(t, err, ledger.ReasonCategoryProtected)
	_, err = f.svc.ArchiveCategory(ctx, f.accountA, f.otherCatA)
	wantReason(t, err, ledger.ReasonCategoryProtected)

	rec, err := f.app.FindRecordById("categories", f.otherCatA)
	if err != nil {
		t.Fatal(err)
	}
	if rec.GetString("name") != "Other" || rec.GetBool("archived") {
		t.Errorf("Other changed: name=%q archived=%v", rec.GetString("name"), rec.GetBool("archived"))
	}
	// Restoring an active Other is harmless.
	if _, err := f.svc.RestoreCategory(ctx, f.accountA, f.otherCatA); err != nil {
		t.Errorf("restore Other: %v", err)
	}
}

func TestCategoryActionsAreAccountScoped(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// f.catB belongs to account B; f.foodCatA to account A.
	if _, err := f.svc.RenameCategory(ctx, f.accountA, f.catB, "Hijacked"); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("rename other account's id: %v, want not_found", err)
	}
	if _, err := f.svc.ArchiveCategory(ctx, f.accountA, f.catB); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("archive other account's id: %v, want not_found", err)
	}
	if _, err := f.svc.RestoreCategory(ctx, f.accountA, f.catB); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("restore other account's id: %v, want not_found", err)
	}
	if _, err := f.svc.RenameCategory(ctx, f.accountB, f.foodCatA, "Hijacked"); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("account B renames A's category: %v, want not_found", err)
	}
	// A missing id and an empty id answer the same way.
	for _, id := range []string{"doesnotexist", "", "  "} {
		if _, err := f.svc.ArchiveCategory(ctx, f.accountA, id); !errors.Is(err, ledger.ErrNotFound) {
			t.Errorf("archive %q: %v, want not_found", id, err)
		}
	}
	rec, err := f.app.FindRecordById("categories", f.catB)
	if err != nil {
		t.Fatal(err)
	}
	if rec.GetString("name") != "Account B Food" || rec.GetBool("archived") {
		t.Errorf("account B category changed: %q archived=%v", rec.GetString("name"), rec.GetBool("archived"))
	}
}

func TestArchiveKeepsEntriesAndBlocksNewUse(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	cat, err := f.svc.CreateCategory(ctx, f.accountA, "Hobby")
	if err != nil {
		t.Fatal(err)
	}
	entry := mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "120", CategoryID: cat.ID, OccurredOn: "2026-12-04", Note: "kept"})
	other := mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "5", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", Note: "other"})

	if _, err := f.svc.ArchiveCategory(ctx, f.accountA, cat.ID); err != nil {
		t.Fatal(err)
	}

	// The entry keeps its category and still lists, filtered or not.
	res, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12", CategoryID: cat.ID}, "", 25)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 1 || res.Entries[0].ID != entry.ID || res.Entries[0].CategoryName != "Hobby" || res.Entries[0].CategoryID != cat.ID {
		t.Fatalf("entries after archive = %+v", res.Entries)
	}

	// Not offered on the Add and Edit forms (Categories lists active only).
	active, err := f.svc.Categories(ctx, f.accountA)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range active {
		if c.ID == cat.ID {
			t.Errorf("archived category offered by Categories(): %+v", c)
		}
	}

	// Create and Update of an entry reject it.
	_, err = f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{Amount: "1", CategoryID: cat.ID, OccurredOn: "2026-12-04"})
	var ve *ledger.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("Create in archived category: %v", err)
	}
	if fe, ok := ve.HasField("category"); !ok || fe.Reason != ledger.ReasonCategoryArchived {
		t.Errorf("Create field error = %+v", fe)
	}
	_, err = f.svc.Update(ctx, f.accountA, other.ID, ledger.Input{Amount: "5", CategoryID: cat.ID, OccurredOn: "2026-12-04"})
	if !errors.As(err, &ve) {
		t.Fatalf("Update to archived category: %v", err)
	}
	if fe, ok := ve.HasField("category"); !ok || fe.Reason != ledger.ReasonCategoryArchived {
		t.Errorf("Update field error = %+v", fe)
	}

	// Editing the entry that already holds the archived category to keep it is
	// rejected too (existing behaviour: archived is never accepted on save).
	// CSV import rejects the archived name.
	csvBody := "date,amount,category,payment_method,note\n2026-12-05,10,Hobby,,x\n2026-12-05,10,hobby,,y\n"
	prev, err := f.svc.PreviewCSV(ctx, f.accountA, strings.NewReader(csvBody))
	if err != nil {
		t.Fatal(err)
	}
	if prev.Errors != 2 || prev.OK != 0 {
		t.Fatalf("preview = %+v, want 2 errors", prev)
	}
	for _, r := range prev.Rows {
		if len(r.Errors) != 1 || r.Errors[0].Reason != ledger.ReasonCategoryArchived {
			t.Errorf("row %d errors = %+v", r.Line, r.Errors)
		}
	}
	// Restoring brings it back everywhere.
	if _, err := f.svc.RestoreCategory(ctx, f.accountA, cat.ID); err != nil {
		t.Fatal(err)
	}
	prev, err = f.svc.PreviewCSV(ctx, f.accountA, strings.NewReader(csvBody))
	if err != nil || prev.OK != 2 {
		t.Fatalf("preview after restore = %+v, %v", prev, err)
	}
	if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{Amount: "1", CategoryID: cat.ID, OccurredOn: "2026-12-04"}); err != nil {
		t.Errorf("Create after restore: %v", err)
	}
}

func TestCategoryQueriesAreScopedByAccountNotName(t *testing.T) {
	// The same name can exist in two accounts and renames never cross over.
	f := newFixture(t, nil)
	ctx := context.Background()
	a, err := f.svc.CreateCategory(ctx, f.accountA, "Shared")
	if err != nil {
		t.Fatal(err)
	}
	b, err := f.svc.CreateCategory(ctx, f.accountB, "Shared")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RenameCategory(ctx, f.accountA, a.ID, "Renamed"); err != nil {
		t.Fatal(err)
	}
	rec, err := f.app.FindFirstRecordByFilter("categories", "id = {:id}", dbx.Params{"id": b.ID})
	if err != nil || rec.GetString("name") != "Shared" {
		t.Fatalf("account B's category changed: %v", err)
	}
}

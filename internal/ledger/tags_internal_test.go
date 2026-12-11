package ledger

import (
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/config"
	"github.com/vteial/nidhi-seermai/internal/seed"
	_ "github.com/vteial/nidhi-seermai/migrations"
)

func TestVerifyTagOwnershipRejectsOtherAccount(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	cfg := config.Config{
		AdminEmail:    "admin@example.invalid",
		AdminPassword: "admin-test-password",
		UserEmail:     "user@example.invalid",
		UserPassword:  "user-test-password",
	}
	if err := seed.Run(app, cfg, slog.New(slog.NewJSONHandler(io.Discard, nil))); err != nil {
		t.Fatalf("seed.Run failed: %v", err)
	}

	accA, _ := app.FindFirstRecordByFilter("accounts", "type = 'personal'")
	accCol, _ := app.FindCollectionByNameOrId("accounts")
	accB := core.NewRecord(accCol)
	accB.Set("name", "Second")
	accB.Set("type", "personal")
	if err := app.Save(accB); err != nil {
		t.Fatal(err)
	}

	tagsCol, _ := app.FindCollectionByNameOrId("tags")
	makeTag := func(acc, name string) string {
		r := core.NewRecord(tagsCol)
		r.Set("account", acc)
		r.Set("name", name)
		if err := app.Save(r); err != nil {
			t.Fatal(err)
		}
		return r.Id
	}
	tagA1 := makeTag(accA.Id, "a1")
	tagA2 := makeTag(accA.Id, "a2")
	tagB := makeTag(accB.Id, "b1")

	if err := verifyTagOwnership(app, accA.Id, nil); err != nil {
		t.Errorf("empty tag list = %v, want nil", err)
	}
	if err := verifyTagOwnership(app, accA.Id, []string{tagA1, tagA2, tagA1}); err != nil {
		t.Errorf("own tags = %v, want nil", err)
	}
	if err := verifyTagOwnership(app, accA.Id, []string{tagA1, tagB}); !errors.Is(err, ErrNotFound) {
		t.Errorf("foreign tag id = %v, want ErrNotFound", err)
	}
	if err := verifyTagOwnership(app, accA.Id, []string{"missing"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing tag id = %v, want ErrNotFound", err)
	}
	if err := verifyTagOwnership(app, accA.Id, []string{""}); !errors.Is(err, ErrNotFound) {
		t.Errorf("blank tag id = %v, want ErrNotFound", err)
	}
}

func TestAttachEntryTagsIgnoresForeignTagID(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	cfg := config.Config{
		AdminEmail:    "admin@example.invalid",
		AdminPassword: "admin-test-password",
		UserEmail:     "user@example.invalid",
		UserPassword:  "user-test-password",
	}
	if err := seed.Run(app, cfg, slog.New(slog.NewJSONHandler(io.Discard, nil))); err != nil {
		t.Fatalf("seed.Run failed: %v", err)
	}

	accA, _ := app.FindFirstRecordByFilter("accounts", "type = 'personal'")
	accCol, _ := app.FindCollectionByNameOrId("accounts")
	accB := core.NewRecord(accCol)
	accB.Set("name", "Second")
	accB.Set("type", "personal")
	if err := app.Save(accB); err != nil {
		t.Fatal(err)
	}

	tagsCol, _ := app.FindCollectionByNameOrId("tags")
	tagA := core.NewRecord(tagsCol)
	tagA.Set("account", accA.Id)
	tagA.Set("name", "own")
	if err := app.Save(tagA); err != nil {
		t.Fatal(err)
	}
	tagB := core.NewRecord(tagsCol)
	tagB.Set("account", accB.Id)
	tagB.Set("name", "foreign-secret")
	if err := app.Save(tagB); err != nil {
		t.Fatal(err)
	}

	rows := []entryRow{{ID: "e1", TagsJSON: `["` + tagA.Id + `","` + tagB.Id + `"]`}}
	entries := []Entry{{ID: "e1"}}
	if err := attachEntryTags(app, accA.Id, rows, entries); err != nil {
		t.Fatal(err)
	}
	if len(entries[0].Tags) != 1 || entries[0].Tags[0].ID != tagA.Id || entries[0].Tags[0].Name != "own" {
		t.Fatalf("attachEntryTags leaked foreign tag: %+v", entries[0].Tags)
	}
}

func TestParseTagIDsJSON(t *testing.T) {
	if got := parseTagIDsJSON(""); got != nil {
		t.Errorf("empty = %v, want nil", got)
	}
	if got := parseTagIDsJSON("[]"); got != nil {
		t.Errorf("[] = %v, want nil", got)
	}
	if got := parseTagIDsJSON("not-json"); got != nil {
		t.Errorf("invalid = %v, want nil", got)
	}
	if got := parseTagIDsJSON(`["t1","","t2"]`); !slices.Equal(got, []string{"t1", "t2"}) {
		t.Errorf(`["t1","","t2"] = %v, want [t1 t2]`, got)
	}
}

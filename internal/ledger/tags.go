package ledger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

const (
	// MaxTagNameLength is the longest tag name, counted in runes (TG-1).
	MaxTagNameLength = 30

	// MaxTagsPerEntry is the maximum number of tags allowed on one entry (TG-2).
	MaxTagsPerEntry = 5
)

// Tag represents an account-scoped tag.
type Tag struct {
	ID   string
	Name string
}

// TagCount holds a Tag and the counts of non-deleted entries and non-deleted
// recurring bills that use it.
type TagCount struct {
	Tag
	Count     int
	BillCount int
}

// TagRenamed is the result of RenameTag.
type TagRenamed struct {
	Tag          Tag
	PreviousName string
}

// normalizeTagName trims raw and enforces TG-1 rules: 1 to MaxTagNameLength
// runes, valid UTF-8, no ';', ',', or control characters.
func normalizeTagName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", &Error{Reason: ReasonTagNameRequired}
	}
	if !utf8.ValidString(name) {
		return "", &Error{Reason: ReasonTagNameInvalid, Detail: "invalid_utf8"}
	}
	for _, r := range name {
		switch {
		case r == ';':
			return "", &Error{Reason: ReasonTagNameInvalid, Detail: "semicolon"}
		case r == ',':
			return "", &Error{Reason: ReasonTagNameInvalid, Detail: "comma"}
		case unicode.IsControl(r) || r == '\u2028' || r == '\u2029':
			return "", &Error{Reason: ReasonTagNameInvalid, Detail: "control_character"}
		}
	}
	if utf8.RuneCountInString(name) > MaxTagNameLength {
		return "", &Error{Reason: ReasonTagNameTooLong}
	}
	return name, nil
}

// normalizeEntryTagNames validates raw tag names, collapses case-folded
// duplicates (keeping first spelling), and enforces MaxTagsPerEntry (TG-2).
func normalizeEntryTagNames(raw []string) ([]string, Reason) {
	if len(raw) == 0 {
		return nil, ""
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, min(len(raw), MaxTagsPerEntry))
	for _, item := range raw {
		clean, err := normalizeTagName(item)
		if err != nil {
			var se *Error
			if errors.As(err, &se) {
				return nil, se.Reason
			}
			return nil, ReasonTagNameInvalid
		}
		key := foldName(clean)
		if _, ok := seen[key]; ok {
			continue
		}
		if len(out) >= MaxTagsPerEntry {
			return nil, ReasonTagsTooMany
		}
		seen[key] = struct{}{}
		out = append(out, clean)
	}
	return out, ""
}

// ValidateTagNames applies the entry tag rules (TG-1, TG-2) to raw names typed
// on a form: each name is trimmed and checked, case-folded duplicates collapse
// to the first spelling, and at most MaxTagsPerEntry remain. A failure is a
// *ValidationError on field "tags" with the same reasons an entry reports. It
// reads nothing and writes nothing.
func ValidateTagNames(raw []string) ([]string, error) {
	names, reason := normalizeEntryTagNames(raw)
	if reason != "" {
		return nil, &ValidationError{Fields: []FieldError{{Field: "tags", Reason: reason}}}
	}
	return names, nil
}

// ResolveTags validates raw names with ValidateTagNames, matches them against
// accountID's tags ignoring capitals (reusing the stored spelling) and creates
// the unknown ones. The result follows the order of the validated names.
//
// Unknown tags are created with the Service's own app. Call it on a Service
// built on a transaction app and save whatever uses the tags in the same
// transaction, so a failed save leaves no new tag behind.
func (s *Service) ResolveTags(ctx context.Context, accountID string, raw []string) ([]Tag, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	names, err := ValidateTagNames(raw)
	if err != nil {
		return nil, err
	}
	tags, err := resolveOrCreateTags(s.app, accountID, names)
	if err != nil {
		return nil, unwrapServiceError(err)
	}
	return tags, nil
}

func sortTags(tags []Tag) {
	sort.SliceStable(tags, func(i, j int) bool {
		fi, fj := foldName(tags[i].Name), foldName(tags[j].Name)
		if fi != fj {
			return fi < fj
		}
		return tags[i].ID < tags[j].ID
	})
}

func recordToTag(rec *core.Record) Tag {
	return Tag{ID: rec.Id, Name: rec.GetString("name")}
}

func findTagRecord(app core.App, accountID, id string) (*core.Record, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ErrNotFound
	}
	rec, err := app.FindFirstRecordByFilter(
		"tags",
		"id = {:id} && account = {:account}",
		dbx.Params{"id": id, "account": accountID},
	)
	if err != nil || rec == nil {
		// Another account's tag id returns the same not-found error (TG-9).
		return nil, ErrNotFound
	}
	return rec, nil
}

// tagNameTaken reports whether another tag of accountID already uses name,
// ignoring capitals via foldName. exceptID is skipped.
func tagNameTaken(app core.App, accountID, name, exceptID string) (bool, error) {
	var rows []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	if err := app.DB().NewQuery(`SELECT id, name FROM tags WHERE account = {:account}`).
		Bind(dbx.Params{"account": accountID}).All(&rows); err != nil {
		return false, fmt.Errorf("check tag name: %w", err)
	}
	want := foldName(name)
	for _, r := range rows {
		if r.ID != exceptID && foldName(r.Name) == want {
			return true, nil
		}
	}
	return false, nil
}

// verifyTagOwnership verifies that every tag ID in tagIDs exists and belongs to
// accountID (TG-2). Returns ErrNotFound if any ID is missing or belongs to
// another account.
func verifyTagOwnership(app core.App, accountID string, tagIDs []string) error {
	if len(tagIDs) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(tagIDs))
	unique := make([]string, 0, len(tagIDs))
	for _, id := range tagIDs {
		if id == "" {
			return ErrNotFound
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	iface := make([]any, len(unique))
	for i, id := range unique {
		iface[i] = id
	}
	var count int
	if err := app.DB().Select("COUNT(*)").From("tags").
		Where(dbx.And(dbx.HashExp{"account": accountID}, dbx.In("id", iface...))).
		Row(&count); err != nil {
		return fmt.Errorf("verify tag ownership: %w", err)
	}
	if count != len(unique) {
		return ErrNotFound
	}
	return nil
}

// resolveOrCreateTags matches cleanNames against accountID's existing tags
// (ignoring capitals via foldName, reusing stored spelling) and creates any
// unknown tags inside tx (TG-3).
func resolveOrCreateTags(tx core.App, accountID string, cleanNames []string) ([]Tag, error) {
	if len(cleanNames) == 0 {
		return nil, nil
	}

	var rows []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	if err := tx.DB().NewQuery(`SELECT id, name FROM tags WHERE account = {:account}`).
		Bind(dbx.Params{"account": accountID}).All(&rows); err != nil {
		return nil, fmt.Errorf("list account tags: %w", err)
	}

	existing := make(map[string]Tag, len(rows))
	for _, r := range rows {
		existing[foldName(r.Name)] = Tag{ID: r.ID, Name: r.Name}
	}

	var tagsCol *core.Collection
	out := make([]Tag, 0, len(cleanNames))
	for _, clean := range cleanNames {
		key := foldName(clean)
		if t, ok := existing[key]; ok {
			out = append(out, t)
			continue
		}
		if tagsCol == nil {
			var err error
			tagsCol, err = tx.FindCollectionByNameOrId("tags")
			if err != nil {
				return nil, fmt.Errorf("find tags collection: %w", err)
			}
		}
		rec := core.NewRecord(tagsCol)
		rec.Set("account", accountID)
		rec.Set("name", clean)
		if err := tx.Save(rec); err != nil {
			return nil, fmt.Errorf("create tag: %w", err)
		}
		t := Tag{ID: rec.Id, Name: clean}
		existing[key] = t
		out = append(out, t)
	}
	return out, nil
}

func parseTagIDsJSON(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" {
		return nil
	}
	var ids []string
	if err := json.Unmarshal([]byte(raw), &ids); err != nil {
		return nil
	}
	out := ids[:0]
	for _, id := range ids {
		if id != "" {
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func attachEntryTags(app core.App, accountID string, rows []entryRow, entries []Entry) error {
	if len(rows) == 0 {
		return nil
	}
	rowTagIDs := make([][]string, len(rows))
	seen := map[string]struct{}{}
	var uniqueIDs []string
	for i, r := range rows {
		ids := parseTagIDsJSON(r.TagsJSON)
		rowTagIDs[i] = ids
		for _, id := range ids {
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				uniqueIDs = append(uniqueIDs, id)
			}
		}
	}
	if len(uniqueIDs) == 0 {
		return nil
	}

	iface := make([]any, len(uniqueIDs))
	for i, id := range uniqueIDs {
		iface[i] = id
	}
	var tagRows []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	if err := app.DB().Select("id", "name").From("tags").
		Where(dbx.And(dbx.HashExp{"account": accountID}, dbx.In("id", iface...))).
		All(&tagRows); err != nil {
		return fmt.Errorf("load entry tags: %w", err)
	}
	byID := make(map[string]Tag, len(tagRows))
	for _, tr := range tagRows {
		byID[tr.ID] = Tag{ID: tr.ID, Name: tr.Name}
	}

	for i, ids := range rowTagIDs {
		if len(ids) == 0 {
			continue
		}
		var tags []Tag
		rowSeen := make(map[string]struct{}, len(ids))
		for _, id := range ids {
			if _, dup := rowSeen[id]; dup {
				continue
			}
			rowSeen[id] = struct{}{}
			if t, ok := byID[id]; ok {
				tags = append(tags, t)
			}
		}
		if len(tags) > 0 {
			sortTags(tags)
			entries[i].Tags = tags
		}
	}
	return nil
}

// ListTags returns every tag of accountID with its counts of non-deleted
// ledger entries and non-deleted recurring bills, sorted alphabetically
// ignoring capitals.
func (s *Service) ListTags(ctx context.Context, accountID string) ([]TagCount, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var rows []struct {
		ID        string `db:"id"`
		Name      string `db:"name"`
		Count     int    `db:"entry_count"`
		BillCount int    `db:"bill_count"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT t.id, t.name,
		       COALESCE(c.cnt, 0) AS entry_count,
		       COALESCE(b.cnt, 0) AS bill_count
		FROM tags t
		LEFT JOIN (
			SELECT je.value AS tag_id, COUNT(DISTINCT le.id) AS cnt
			FROM ledger_entries le, json_each(le.tags) je
			WHERE le.account = {:account}
			  AND (le.deleted_at = '' OR le.deleted_at IS NULL)
			GROUP BY je.value
		) c ON c.tag_id = t.id
		LEFT JOIN (
			SELECT je.value AS tag_id, COUNT(DISTINCT rb.id) AS cnt
			FROM recurring_bills rb, json_each(rb.tags) je
			WHERE rb.account = {:account}
			  AND (rb.deleted_at = '' OR rb.deleted_at IS NULL)
			GROUP BY je.value
		) b ON b.tag_id = t.id
		WHERE t.account = {:account}
	`).Bind(dbx.Params{"account": accountID}).All(&rows); err != nil {
		return nil, fmt.Errorf("list tags: %w", err)
	}
	out := make([]TagCount, len(rows))
	for i, r := range rows {
		out[i] = TagCount{
			Tag:       Tag{ID: r.ID, Name: r.Name},
			Count:     r.Count,
			BillCount: r.BillCount,
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		fi, fj := foldName(out[i].Name), foldName(out[j].Name)
		if fi != fj {
			return fi < fj
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// GetTag returns a single tag belonging to accountID along with the counts of
// non-deleted entries and non-deleted recurring bills that use it. Returns
// ErrNotFound for unknown or foreign IDs.
func (s *Service) GetTag(ctx context.Context, accountID, id string) (TagCount, error) {
	if err := ctx.Err(); err != nil {
		return TagCount{}, err
	}
	rec, err := findTagRecord(s.app, accountID, id)
	if err != nil {
		return TagCount{}, err
	}
	var counts struct {
		Count     int `db:"entry_count"`
		BillCount int `db:"bill_count"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT
			(SELECT COUNT(*)
			 FROM ledger_entries le
			 WHERE le.account = {:account}
			   AND (le.deleted_at = '' OR le.deleted_at IS NULL)
			   AND EXISTS (SELECT 1 FROM json_each(le.tags) WHERE value = {:tag})) AS entry_count,
			(SELECT COUNT(*)
			 FROM recurring_bills rb
			 WHERE rb.account = {:account}
			   AND (rb.deleted_at = '' OR rb.deleted_at IS NULL)
			   AND EXISTS (SELECT 1 FROM json_each(rb.tags) WHERE value = {:tag})) AS bill_count
	`).Bind(dbx.Params{
		"account": accountID,
		"tag":     rec.Id,
	}).One(&counts); err != nil {
		return TagCount{}, fmt.Errorf("count tag usages: %w", err)
	}
	return TagCount{Tag: recordToTag(rec), Count: counts.Count, BillCount: counts.BillCount}, nil
}

// CreateTag adds a tag named name to accountID.
func (s *Service) CreateTag(ctx context.Context, accountID, name string) (Tag, error) {
	if err := ctx.Err(); err != nil {
		return Tag{}, err
	}
	clean, err := normalizeTagName(name)
	if err != nil {
		return Tag{}, err
	}
	var out Tag
	err = s.app.RunInTransaction(func(tx core.App) error {
		taken, err := tagNameTaken(tx, accountID, clean, "")
		if err != nil {
			return err
		}
		if taken {
			return &Error{Reason: ReasonTagNameDuplicate}
		}
		col, err := tx.FindCollectionByNameOrId("tags")
		if err != nil {
			return fmt.Errorf("find tags collection: %w", err)
		}
		rec := core.NewRecord(col)
		rec.Set("account", accountID)
		rec.Set("name", clean)
		if err := tx.Save(rec); err != nil {
			return fmt.Errorf("create tag: %w", err)
		}
		out = recordToTag(rec)
		return nil
	})
	if err != nil {
		return Tag{}, unwrapServiceError(err)
	}
	return out, nil
}

// RenameTag renames a tag of accountID while enforcing uniqueness ignoring capitals.
func (s *Service) RenameTag(ctx context.Context, accountID, id, name string) (TagRenamed, error) {
	if err := ctx.Err(); err != nil {
		return TagRenamed{}, err
	}
	var out TagRenamed
	err := s.app.RunInTransaction(func(tx core.App) error {
		rec, err := findTagRecord(tx, accountID, id)
		if err != nil {
			return err
		}
		prev := rec.GetString("name")
		clean, err := normalizeTagName(name)
		if err != nil {
			return err
		}
		taken, err := tagNameTaken(tx, accountID, clean, rec.Id)
		if err != nil {
			return err
		}
		if taken {
			return &Error{Reason: ReasonTagNameDuplicate}
		}
		if clean != prev {
			rec.Set("name", clean)
			if err := tx.Save(rec); err != nil {
				return fmt.Errorf("rename tag: %w", err)
			}
		}
		out = TagRenamed{Tag: recordToTag(rec), PreviousName: prev}
		return nil
	})
	if err != nil {
		return TagRenamed{}, unwrapServiceError(err)
	}
	return out, nil
}

// DeleteTag removes a tag of accountID from every entry (including trashed
// entries, TG-5) and from every recurring bill (including deleted bills, BT-3),
// then deletes the tag record, all in one transaction. Entries and bills are
// otherwise unchanged, including their updated timestamp, so removing a tag
// never reorders Recent.
func (s *Service) DeleteTag(ctx context.Context, accountID, id string) (Tag, error) {
	if err := ctx.Err(); err != nil {
		return Tag{}, err
	}
	var deleted Tag
	err := s.app.RunInTransaction(func(tx core.App) error {
		rec, err := findTagRecord(tx, accountID, id)
		if err != nil {
			return err
		}
		deleted = recordToTag(rec)

		var entryIDs []string
		if err := tx.DB().NewQuery(`
			SELECT id
			FROM ledger_entries
			WHERE account = {:account}
			  AND EXISTS (SELECT 1 FROM json_each(tags) WHERE value = {:tag})
		`).Bind(dbx.Params{
			"account": accountID,
			"tag":     rec.Id,
		}).Column(&entryIDs); err != nil {
			return fmt.Errorf("find tagged entries: %w", err)
		}

		for _, entryID := range entryIDs {
			entryRec, err := tx.FindRecordById("ledger_entries", entryID)
			if err != nil {
				return fmt.Errorf("load tagged entry %s: %w", entryID, err)
			}
			curIDs := entryRec.GetStringSlice("tags")
			remaining := make([]string, 0, len(curIDs))
			for _, tid := range curIDs {
				if tid != rec.Id {
					remaining = append(remaining, tid)
				}
			}
			entryRec.Set("tags", remaining)
			// The autodate field renews updated on every save. Keep the old
			// value and write it back below.
			prevUpdated := entryRec.GetString("updated")
			if err := tx.SaveNoValidate(entryRec); err != nil {
				return fmt.Errorf("remove tag from entry %s: %w", entryID, err)
			}
			if _, err := tx.DB().NewQuery(`UPDATE ledger_entries SET updated = {:updated} WHERE id = {:id}`).
				Bind(dbx.Params{"updated": prevUpdated, "id": entryID}).Execute(); err != nil {
				return fmt.Errorf("restore updated of entry %s: %w", entryID, err)
			}
		}

		var billIDs []string
		if err := tx.DB().NewQuery(`
			SELECT id
			FROM recurring_bills
			WHERE account = {:account}
			  AND EXISTS (SELECT 1 FROM json_each(tags) WHERE value = {:tag})
		`).Bind(dbx.Params{
			"account": accountID,
			"tag":     rec.Id,
		}).Column(&billIDs); err != nil {
			return fmt.Errorf("find tagged bills: %w", err)
		}

		for _, billID := range billIDs {
			billRec, err := tx.FindRecordById("recurring_bills", billID)
			if err != nil {
				return fmt.Errorf("load tagged bill %s: %w", billID, err)
			}
			curIDs := billRec.GetStringSlice("tags")
			remaining := make([]string, 0, len(curIDs))
			for _, tid := range curIDs {
				if tid != rec.Id {
					remaining = append(remaining, tid)
				}
			}
			billRec.Set("tags", remaining)
			prevUpdated := billRec.GetString("updated")
			if err := tx.SaveNoValidate(billRec); err != nil {
				return fmt.Errorf("remove tag from bill %s: %w", billID, err)
			}
			if _, err := tx.DB().NewQuery(`UPDATE recurring_bills SET updated = {:updated} WHERE id = {:id}`).
				Bind(dbx.Params{"updated": prevUpdated, "id": billID}).Execute(); err != nil {
				return fmt.Errorf("restore updated of bill %s: %w", billID, err)
			}
		}

		if err := tx.Delete(rec); err != nil {
			return fmt.Errorf("delete tag: %w", err)
		}
		return nil
	})
	if err != nil {
		return Tag{}, unwrapServiceError(err)
	}
	return deleted, nil
}

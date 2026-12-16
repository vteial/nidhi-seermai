package bills

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

// MaxTags is the most default tags one bill can carry (BT-2). It matches the
// limit on an entry's tags.
const MaxTags = 5

// Tag is an account tag attached to a bill as a default (BT-2). Tag names are
// validated, resolved and created by internal/ledger; this package only stores
// and reads the relation, so it does not import internal/ledger.
type Tag struct {
	ID   string
	Name string
}

// prepareTagIDs de-duplicates ids, rejects more than MaxTags and verifies that
// every id is a tag of accountID. Any id that is empty, unknown or belongs to
// another account yields ErrNotFound, like any other foreign id (never trust
// ids from a form).
func (s *Service) prepareTagIDs(accountID string, ids []string) ([]string, error) {
	seen := make(map[string]struct{}, len(ids))
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			return nil, ErrNotFound
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) > MaxTags {
		return nil, &ValidationError{Fields: []FieldError{{Field: "tags", Reason: ReasonTagsTooMany}}}
	}
	if len(unique) == 0 {
		return unique, nil
	}
	iface := make([]any, len(unique))
	for i, id := range unique {
		iface[i] = id
	}
	var count int
	if err := s.app.DB().Select("COUNT(*)").From("tags").
		Where(dbx.And(dbx.HashExp{"account": accountID}, dbx.In("id", iface...))).
		Row(&count); err != nil {
		return nil, fmt.Errorf("verify bill tags: %w", err)
	}
	if count != len(unique) {
		return nil, ErrNotFound
	}
	return unique, nil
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
	return out
}

func foldName(name string) string {
	var b strings.Builder
	for _, r := range name {
		low := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if f < low {
				low = f
			}
		}
		b.WriteRune(low)
	}
	return b.String()
}

// loadTags resolves tag ids to Tags with one query. Result i holds the tags of
// idLists[i], ordered by name ignoring capitals, then id. Ids that no longer
// resolve are dropped.
func (s *Service) loadTags(accountID string, idLists [][]string) ([][]Tag, error) {
	out := make([][]Tag, len(idLists))
	seen := map[string]struct{}{}
	var unique []any
	for _, ids := range idLists {
		for _, id := range ids {
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				unique = append(unique, id)
			}
		}
	}
	if len(unique) == 0 {
		return out, nil
	}
	var rows []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	if err := s.app.DB().Select("id", "name").From("tags").
		Where(dbx.And(dbx.HashExp{"account": accountID}, dbx.In("id", unique...))).
		All(&rows); err != nil {
		return nil, fmt.Errorf("load bill tags: %w", err)
	}
	byID := make(map[string]Tag, len(rows))
	for _, r := range rows {
		byID[r.ID] = Tag{ID: r.ID, Name: r.Name}
	}
	for i, ids := range idLists {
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
		sort.SliceStable(tags, func(a, b int) bool {
			fa, fb := foldName(tags[a].Name), foldName(tags[b].Name)
			if fa != fb {
				return fa < fb
			}
			return tags[a].ID < tags[b].ID
		})
		out[i] = tags
	}
	return out, nil
}

// attachRowTags fills Tags on bills (built from rows, same order) with one
// query for the whole set.
func (s *Service) attachRowTags(accountID string, rows []billRow, bills []Bill) error {
	lists := make([][]string, len(rows))
	for i, r := range rows {
		lists[i] = parseTagIDsJSON(r.TagsJSON)
	}
	tags, err := s.loadTags(accountID, lists)
	if err != nil {
		return err
	}
	for i := range bills {
		bills[i].Tags = tags[i]
	}
	return nil
}

func recordTags(s *Service, rec *core.Record) ([]Tag, error) {
	tags, err := s.loadTags(rec.GetString("account"), [][]string{rec.GetStringSlice("tags")})
	if err != nil {
		return nil, err
	}
	return tags[0], nil
}

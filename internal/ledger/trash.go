package ledger

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/pocketbase/dbx"
)

// TrashResult holds one keyset-paged slice of soft-deleted expenses.
type TrashResult struct {
	Entries    []Entry
	NextCursor string
}

type trashCursor struct {
	DeletedAt string `json:"d"`
	ID        string `json:"i"`
}

// Trash returns soft-deleted expenses belonging to accountID, newest deletion first,
// keyset-paged on (deleted_at DESC, id DESC).
func (s *Service) Trash(ctx context.Context, accountID, cursor string, limit int) (TrashResult, error) {
	if err := ctx.Err(); err != nil {
		return TrashResult{}, err
	}

	if limit <= 0 {
		limit = DefaultPageSize
	}

	where := []string{
		"le.account = {:account}",
		"le.deleted_at != ''",
		"le.deleted_at IS NOT NULL",
	}
	params := dbx.Params{
		"account": accountID,
		"limit":   limit + 1,
	}

	if trimmedCur := strings.TrimSpace(cursor); trimmedCur != "" {
		cur, err := decodeTrashCursor(trimmedCur)
		if err != nil {
			return TrashResult{}, err
		}
		where = append(where, `(
			le.deleted_at < {:curDel}
			OR (le.deleted_at = {:curDel} AND le.id < {:curID})
		)`)
		params["curDel"] = cur.DeletedAt
		params["curID"] = cur.ID
	}

	var rows []entryRow
	if err := s.app.DB().NewQuery(`
		SELECT le.id, le.account, le.direction, le.amount_minor, le.currency,
		       le.category, COALESCE(c.name, '') AS category_name,
		       le.occurred_on, le.payment_method, le.note, le.receipt, le.bill, le.paid_due,
		       le.project, COALESCE(p.name, '') AS project_name,
		       le.tags, le.created, le.deleted_at
		FROM ledger_entries le
		LEFT JOIN categories c ON c.id = le.category AND c.account = le.account
		LEFT JOIN projects p ON p.id = le.project AND p.account = le.account
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY le.deleted_at DESC, le.id DESC
		LIMIT {:limit}
	`).Bind(params).All(&rows); err != nil {
		return TrashResult{}, fmt.Errorf("list trashed ledger entries: %w", err)
	}

	var nextCursor string
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		nextCursor = encodeTrashCursor(trashCursor{
			DeletedAt: last.DeletedAt,
			ID:        last.ID,
		})
	}

	entries := make([]Entry, len(rows))
	for i, r := range rows {
		entries[i] = r.toEntry()
	}
	if err := attachEntryTags(s.app, accountID, rows, entries); err != nil {
		return TrashResult{}, err
	}

	return TrashResult{
		Entries:    entries,
		NextCursor: nextCursor,
	}, nil
}

func encodeTrashCursor(c trashCursor) string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeTrashCursor(raw string) (trashCursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return trashCursor{}, &Error{Reason: ReasonCursorInvalid, Detail: "invalid base64"}
	}
	var c trashCursor
	if err := json.Unmarshal(b, &c); err != nil || c.DeletedAt == "" || c.ID == "" {
		return trashCursor{}, &Error{Reason: ReasonCursorInvalid, Detail: "invalid cursor payload"}
	}
	return c, nil
}

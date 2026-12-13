package ledger

import (
	"context"
	"fmt"
	"strings"

	"github.com/pocketbase/dbx"
)

// BillHistoryPageSize is the default number of payment history rows per page (RB-18).
const BillHistoryPageSize = 12

// BillHistory holds one keyset-paged slice of non-deleted ledger entries linked
// to a bill plus summary aggregates computed over the entire linked set.
type BillHistory struct {
	Entries        []Entry
	NextCursor     string
	Count          int
	TotalMinor     int64
	LastOccurredOn string // YYYY-MM-DD, empty when Count == 0
}

// ListByBill returns one keyset-paged slice of active (non-deleted) ledger entries
// belonging to accountID and linked to billID, ordered newest first
// (occurred_on DESC, created DESC, id DESC). Count, TotalMinor, and LastOccurredOn
// cover ALL matching entries, not only the returned page.
func (s *Service) ListByBill(ctx context.Context, accountID, billID, cursor string, limit int) (BillHistory, error) {
	if err := ctx.Err(); err != nil {
		return BillHistory{}, err
	}

	accountID = strings.TrimSpace(accountID)
	billID = strings.TrimSpace(billID)
	trimmedCur := strings.TrimSpace(cursor)

	var cur pageCursor
	if trimmedCur != "" {
		var err error
		cur, err = decodeCursor(trimmedCur)
		if err != nil {
			return BillHistory{}, err
		}
	}

	// Never query le.bill = '' which would match unlinked expenses.
	if accountID == "" || billID == "" {
		return BillHistory{}, nil
	}

	if limit <= 0 {
		limit = BillHistoryPageSize
	}

	baseWhere := `le.account = {:account} AND le.bill = {:bill} AND (le.deleted_at = '' OR le.deleted_at IS NULL)`
	baseParams := dbx.Params{
		"account": accountID,
		"bill":    billID,
	}

	var agg struct {
		Count   int    `db:"cnt"`
		Total   int64  `db:"total"`
		LastOcc string `db:"last_occ"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT COUNT(*) AS cnt,
		       COALESCE(SUM(le.amount_minor), 0) AS total,
		       COALESCE(MAX(substr(le.occurred_on, 1, 10)), '') AS last_occ
		FROM ledger_entries le
		WHERE ` + baseWhere,
	).Bind(baseParams).One(&agg); err != nil {
		return BillHistory{}, fmt.Errorf("aggregate bill history: %w", err)
	}

	pageWhere := baseWhere
	pageParams := dbx.Params{
		"account": accountID,
		"bill":    billID,
		"limit":   limit + 1,
	}
	if trimmedCur != "" {
		pageWhere += ` AND (
			le.occurred_on < {:curOcc}
			OR (le.occurred_on = {:curOcc} AND le.created < {:curCreated})
			OR (le.occurred_on = {:curOcc} AND le.created = {:curCreated} AND le.id < {:curID})
		)`
		pageParams["curOcc"] = cur.OccurredOn
		pageParams["curCreated"] = cur.Created
		pageParams["curID"] = cur.ID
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
		WHERE ` + pageWhere + `
		ORDER BY le.occurred_on DESC, le.created DESC, le.id DESC
		LIMIT {:limit}
	`).Bind(pageParams).All(&rows); err != nil {
		return BillHistory{}, fmt.Errorf("list bill history: %w", err)
	}

	var nextCursor string
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		nextCursor = encodeCursor(pageCursor{
			OccurredOn: last.OccurredOn,
			Created:    last.Created,
			ID:         last.ID,
		})
	}

	entries := make([]Entry, len(rows))
	for i, r := range rows {
		entries[i] = r.toEntry()
	}
	if err := attachEntryTags(s.app, accountID, rows, entries); err != nil {
		return BillHistory{}, err
	}

	return BillHistory{
		Entries:        entries,
		NextCursor:     nextCursor,
		Count:          agg.Count,
		TotalMinor:     agg.Total,
		LastOccurredOn: agg.LastOcc,
	}, nil
}

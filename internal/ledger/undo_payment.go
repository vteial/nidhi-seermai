package ledger

import (
	"context"
	"fmt"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/tools/types"
)

// UndoPayment reverses a bill-linked payment entry belonging to accountID: the
// entry must be active (not in the Trash) and carry both bill and paid_due. It
// soft-deletes the entry (same effect as SoftDelete) and clears bill and
// paid_due on s.app so callers can run it inside RunInTransaction alongside
// bills.RewindDue.
func (s *Service) UndoPayment(ctx context.Context, accountID, entryID string) (Entry, error) {
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}
	accountID = strings.TrimSpace(accountID)
	entryID = strings.TrimSpace(entryID)
	if accountID == "" || entryID == "" {
		return Entry{}, ErrNotFound
	}

	rec, err := s.app.FindFirstRecordByFilter(
		"ledger_entries",
		"id = {:id} && account = {:account}",
		dbx.Params{"id": entryID, "account": accountID},
	)
	if err != nil || rec == nil {
		return Entry{}, ErrNotFound
	}
	if strings.TrimSpace(rec.GetString("deleted_at")) != "" {
		return Entry{}, &Error{Reason: ReasonNotUndoable, Detail: "entry is in trash"}
	}
	if strings.TrimSpace(rec.GetString("bill")) == "" {
		return Entry{}, &Error{Reason: ReasonNotUndoable, Detail: "entry has no bill"}
	}
	if strings.TrimSpace(rec.GetString("paid_due")) == "" {
		return Entry{}, &Error{Reason: ReasonNotUndoable, Detail: "entry has no paid_due"}
	}

	entry, err := s.Get(ctx, accountID, entryID)
	if err != nil {
		return Entry{}, err
	}

	nowDT := types.NowDateTime()
	rec.Set("deleted_at", nowDT)
	rec.Set("bill", "")
	rec.Set("paid_due", "")
	if err := s.app.Save(rec); err != nil {
		return Entry{}, fmt.Errorf("undo payment on ledger entry: %w", err)
	}

	entry.DeletedAt = nowDT.String()
	entry.BillID = ""
	entry.PaidDue = ""
	return entry, nil
}

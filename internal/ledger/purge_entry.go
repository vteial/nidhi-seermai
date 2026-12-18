package ledger

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

// PurgeEntry permanently deletes a single trashed ledger entry belonging to
// accountID. Unknown ids, entries of another account, and non-trashed entries
// return ErrNotFound and leave storage unchanged.
func (s *Service) PurgeEntry(ctx context.Context, accountID, id string) (Entry, error) {
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}
	accountID = strings.TrimSpace(accountID)
	id = strings.TrimSpace(id)
	if accountID == "" || id == "" {
		return Entry{}, ErrNotFound
	}

	entry, err := s.GetIncludingDeleted(ctx, accountID, id)
	if err != nil {
		return Entry{}, err
	}
	if strings.TrimSpace(entry.DeletedAt) == "" {
		return Entry{}, ErrNotFound
	}

	var receiptKey string
	err = s.app.RunInTransaction(func(tx core.App) error {
		rec, err := tx.FindFirstRecordByFilter(
			"ledger_entries",
			"id = {:id} && account = {:account} && deleted_at != ''",
			dbx.Params{"id": id, "account": accountID},
		)
		if err != nil || rec == nil || strings.TrimSpace(rec.GetString("deleted_at")) == "" {
			return ErrNotFound
		}
		if receipt := rec.GetString("receipt"); receipt != "" {
			receiptKey = rec.BaseFilesPath() + "/" + receipt
		}
		if err := tx.Delete(rec); err != nil {
			return fmt.Errorf("purge trashed entry %s: %w", rec.Id, err)
		}
		return nil
	})
	if err != nil {
		return Entry{}, unwrapServiceError(err)
	}

	if receiptKey != "" {
		waitForReceiptCleanup(ctx, s.app, []string{receiptKey}, 2*time.Second)
	}

	return entry, nil
}

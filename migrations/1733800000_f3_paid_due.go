package migrations

import (
	"fmt"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(txApp core.App) error {
		ledger, err := txApp.FindCollectionByNameOrId("ledger_entries")
		if err != nil {
			return fmt.Errorf("find ledger_entries collection: %w", err)
		}

		// Optional YYYY-MM-DD due date paid when Mark paid creates the entry (UP-1, section 5).
		ledger.Fields.Add(&core.TextField{
			Name:    "paid_due",
			Pattern: `^\d{4}-\d{2}-\d{2}$`,
		})

		if err := txApp.Save(ledger); err != nil {
			return fmt.Errorf("add paid_due field to ledger_entries: %w", err)
		}

		return nil
	}, func(txApp core.App) error {
		if ledger, err := txApp.FindCollectionByNameOrId("ledger_entries"); err == nil {
			ledger.Fields.RemoveByName("paid_due")
			if err := txApp.Save(ledger); err != nil {
				return fmt.Errorf("remove paid_due field from ledger_entries: %w", err)
			}
		}

		return nil
	})
}

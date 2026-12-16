package migrations

import (
	"fmt"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(txApp core.App) error {
		bills, err := txApp.FindCollectionByNameOrId("recurring_bills")
		if err != nil {
			return fmt.Errorf("find recurring_bills collection: %w", err)
		}
		tags, err := txApp.FindCollectionByNameOrId("tags")
		if err != nil {
			return fmt.Errorf("find tags collection: %w", err)
		}

		// Optional default tags on a bill (BT-2, BT-3). Same shape as
		// ledger_entries.tags: multi relation, at most 5, no cascade delete.
		bills.Fields.Add(&core.RelationField{
			Name:          "tags",
			CollectionId:  tags.Id,
			MaxSelect:     5,
			CascadeDelete: false,
		})
		if err := txApp.Save(bills); err != nil {
			return fmt.Errorf("add tags relation to recurring_bills: %w", err)
		}
		return nil
	}, func(txApp core.App) error {
		if bills, err := txApp.FindCollectionByNameOrId("recurring_bills"); err == nil {
			bills.Fields.RemoveByName("tags")
			if err := txApp.Save(bills); err != nil {
				return fmt.Errorf("remove tags relation from recurring_bills: %w", err)
			}
		}
		return nil
	})
}

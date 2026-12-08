package migrations

import (
	"fmt"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

func init() {
	m.Register(func(txApp core.App) error {
		accounts, err := txApp.FindCollectionByNameOrId("accounts")
		if err != nil {
			return fmt.Errorf("find accounts collection: %w", err)
		}
		ledger, err := txApp.FindCollectionByNameOrId("ledger_entries")
		if err != nil {
			return fmt.Errorf("find ledger_entries collection: %w", err)
		}

		// 1. tags collection (TG-1, TG-9, section 5).
		tags := core.NewBaseCollection("tags")
		tags.ListRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account`)
		tags.ViewRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account`)
		tags.CreateRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && @request.body.account = @request.auth.account`)
		tags.UpdateRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account && (@request.body.account:isset = false || @request.body.account = @request.auth.account)`)
		tags.DeleteRule = nil

		tags.Fields.Add(
			&core.RelationField{
				Name:         "account",
				CollectionId: accounts.Id,
				MaxSelect:    1,
				Required:     true,
			},
			&core.TextField{
				Name:     "name",
				Required: true,
				Pattern:  `\S`,
			},
			&core.AutodateField{
				Name:     "created",
				OnCreate: true,
			},
		)

		tags.AddIndex("idx_tags_account_name", false, "account, name", "")

		if err := txApp.Save(tags); err != nil {
			return fmt.Errorf("create tags collection: %w", err)
		}

		// 2. Add optional multi-relation tags field to ledger_entries (TG-2, section 5).
		ledger.Fields.Add(&core.RelationField{
			Name:          "tags",
			CollectionId:  tags.Id,
			MaxSelect:     5,
			CascadeDelete: false,
		})

		if err := txApp.Save(ledger); err != nil {
			return fmt.Errorf("add tags relation to ledger_entries: %w", err)
		}

		return nil
	}, func(txApp core.App) error {
		// Remove the relation from ledger_entries before deleting tags.
		if ledger, err := txApp.FindCollectionByNameOrId("ledger_entries"); err == nil {
			ledger.Fields.RemoveByName("tags")
			if err := txApp.Save(ledger); err != nil {
				return fmt.Errorf("remove tags relation from ledger_entries: %w", err)
			}
		}

		if tags, err := txApp.FindCollectionByNameOrId("tags"); err == nil {
			if err := txApp.Delete(tags); err != nil {
				return fmt.Errorf("delete tags collection: %w", err)
			}
		}

		return nil
	})
}

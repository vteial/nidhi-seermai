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
		categories, err := txApp.FindCollectionByNameOrId("categories")
		if err != nil {
			return fmt.Errorf("find categories collection: %w", err)
		}
		ledger, err := txApp.FindCollectionByNameOrId("ledger_entries")
		if err != nil {
			return fmt.Errorf("find ledger_entries collection: %w", err)
		}

		// 1. recurring_bills
		bills := core.NewBaseCollection("recurring_bills")
		bills.ListRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account`)
		bills.ViewRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account`)
		bills.CreateRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && @request.body.account = @request.auth.account`)
		bills.UpdateRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account && (@request.body.account:isset = false || @request.body.account = @request.auth.account)`)
		bills.DeleteRule = nil

		bills.Fields.Add(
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
			&core.NumberField{
				Name:     "amount_minor",
				OnlyInt:  true,
				Min:      types.Pointer(1.0),
				Required: true,
			},
			&core.RelationField{
				Name:         "category",
				CollectionId: categories.Id,
				MaxSelect:    1,
				Required:     true,
			},
			&core.SelectField{
				Name:      "payment_method",
				Values:    []string{"cash", "card", "upi", "other"},
				MaxSelect: 1,
			},
			&core.SelectField{
				Name:      "cycle",
				Values:    []string{"monthly", "quarterly", "yearly", "once"},
				MaxSelect: 1,
				Required:  true,
			},
			&core.DateField{
				Name:     "due_date",
				Required: true,
			},
			&core.NumberField{
				Name:    "anchor_day",
				OnlyInt: true,
				Min:     types.Pointer(1.0),
				Max:     types.Pointer(31.0),
			},
			&core.TextField{
				Name: "note",
			},
			&core.BoolField{
				Name: "active",
			},
			&core.DateField{
				Name: "deleted_at",
			},
			&core.AutodateField{
				Name:     "created",
				OnCreate: true,
			},
			&core.AutodateField{
				Name:     "updated",
				OnCreate: true,
				OnUpdate: true,
			},
		)

		bills.AddIndex("idx_recurring_bills_account_deleted_due", false, "account, deleted_at, due_date", "")
		bills.AddIndex("idx_recurring_bills_account_category", false, "account, category", "")

		if err := txApp.Save(bills); err != nil {
			return fmt.Errorf("create recurring_bills collection: %w", err)
		}

		// 2. Add optional bill relation to ledger_entries (RB-8).
		ledger.Fields.Add(&core.RelationField{
			Name:          "bill",
			CollectionId:  bills.Id,
			MaxSelect:     1,
			CascadeDelete: false,
		})
		ledger.AddIndex("idx_ledger_entries_account_bill", false, "account, bill", "")

		if err := txApp.Save(ledger); err != nil {
			return fmt.Errorf("add bill relation to ledger_entries: %w", err)
		}

		return nil
	}, func(txApp core.App) error {
		// Remove the relation from ledger_entries before deleting recurring_bills.
		if ledger, err := txApp.FindCollectionByNameOrId("ledger_entries"); err == nil {
			ledger.RemoveIndex("idx_ledger_entries_account_bill")
			ledger.Fields.RemoveByName("bill")
			if err := txApp.Save(ledger); err != nil {
				return fmt.Errorf("remove bill relation from ledger_entries: %w", err)
			}
		}

		if bills, err := txApp.FindCollectionByNameOrId("recurring_bills"); err == nil {
			if err := txApp.Delete(bills); err != nil {
				return fmt.Errorf("delete recurring_bills collection: %w", err)
			}
		}

		return nil
	})
}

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
		bills, err := txApp.FindCollectionByNameOrId("recurring_bills")
		if err != nil {
			return fmt.Errorf("find recurring_bills collection: %w", err)
		}

		// 1. projects collection (PJ-1 to PJ-6, section 6).
		projects := core.NewBaseCollection("projects")
		projects.ListRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account`)
		projects.ViewRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account`)
		projects.CreateRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && @request.body.account = @request.auth.account`)
		projects.UpdateRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account && (@request.body.account:isset = false || @request.body.account = @request.auth.account)`)
		projects.DeleteRule = nil

		projects.Fields.Add(
			&core.RelationField{
				Name:         "account",
				CollectionId: accounts.Id,
				MaxSelect:    1,
				Required:     true,
			},
			&core.TextField{
				Name:     "name",
				Required: true,
				Min:      1,
				Max:      60,
				Pattern:  `^[^\p{Cc}\x{2028}\x{2029}]*[^\s\p{Cc}\x{2028}\x{2029}][^\p{Cc}\x{2028}\x{2029}]*$`,
			},
			&core.DateField{
				Name: "start",
			},
			&core.DateField{
				Name: "end",
			},
			&core.NumberField{
				Name:    "budget_minor",
				OnlyInt: true,
				Min:     types.Pointer(1.0),
			},
			&core.SelectField{
				Name:      "status",
				Values:    []string{"open", "closed"},
				MaxSelect: 1,
				Required:  true,
			},
			&core.AutodateField{
				Name:     "created",
				OnCreate: true,
			},
		)

		projects.AddIndex("idx_projects_account_name", false, "account, name", "")

		if err := txApp.Save(projects); err != nil {
			return fmt.Errorf("create projects collection: %w", err)
		}

		// 2. Add optional single no-cascade-delete project relation to ledger_entries (PJ-7, section 6).
		ledger.Fields.Add(&core.RelationField{
			Name:          "project",
			CollectionId:  projects.Id,
			MaxSelect:     1,
			CascadeDelete: false,
		})
		ledger.AddIndex("idx_ledger_entries_account_project", false, "account, project", "")

		if err := txApp.Save(ledger); err != nil {
			return fmt.Errorf("add project relation to ledger_entries: %w", err)
		}

		// 3. Add optional single no-cascade-delete project relation to recurring_bills (BP-1, section 6).
		bills.Fields.Add(&core.RelationField{
			Name:          "project",
			CollectionId:  projects.Id,
			MaxSelect:     1,
			CascadeDelete: false,
		})
		bills.AddIndex("idx_recurring_bills_account_project", false, "account, project", "")

		if err := txApp.Save(bills); err != nil {
			return fmt.Errorf("add project relation to recurring_bills: %w", err)
		}

		return nil
	}, func(txApp core.App) error {
		// Remove the relation fields from recurring_bills and ledger_entries before deleting projects.
		if bills, err := txApp.FindCollectionByNameOrId("recurring_bills"); err == nil {
			bills.RemoveIndex("idx_recurring_bills_account_project")
			bills.Fields.RemoveByName("project")
			if err := txApp.Save(bills); err != nil {
				return fmt.Errorf("remove project relation from recurring_bills: %w", err)
			}
		}

		if ledger, err := txApp.FindCollectionByNameOrId("ledger_entries"); err == nil {
			ledger.RemoveIndex("idx_ledger_entries_account_project")
			ledger.Fields.RemoveByName("project")
			if err := txApp.Save(ledger); err != nil {
				return fmt.Errorf("remove project relation from ledger_entries: %w", err)
			}
		}

		if projects, err := txApp.FindCollectionByNameOrId("projects"); err == nil {
			if err := txApp.Delete(projects); err != nil {
				return fmt.Errorf("delete projects collection: %w", err)
			}
		}

		return nil
	})
}

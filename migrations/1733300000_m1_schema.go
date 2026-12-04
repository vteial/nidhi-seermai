package migrations

import (
	"fmt"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

const maxReceiptBytes int64 = 5 * 1024 * 1024

func init() {
	m.Register(func(txApp core.App) error {
		// 1. accounts
		accounts := core.NewBaseCollection("accounts")
		accounts.ListRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && id = @request.auth.account`)
		accounts.ViewRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && id = @request.auth.account`)
		accounts.CreateRule = nil
		accounts.UpdateRule = nil
		accounts.DeleteRule = nil

		accounts.Fields.Add(
			&core.TextField{
				Name:     "name",
				Required: true,
				Pattern:  `\S`,
			},
			&core.SelectField{
				Name:      "type",
				Values:    []string{"personal", "shop"},
				MaxSelect: 1,
				Required:  true,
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

		if err := txApp.Save(accounts); err != nil {
			return fmt.Errorf("create accounts collection: %w", err)
		}

		// 2. users (built-in auth collection): add account relation and disable public signups.
		users, err := txApp.FindCollectionByNameOrId("users")
		if err != nil {
			return fmt.Errorf("find users collection: %w", err)
		}

		users.ListRule = nil
		users.ViewRule = types.Pointer(`@request.auth.id != "" && id = @request.auth.id`)
		users.CreateRule = nil
		users.UpdateRule = types.Pointer(`@request.auth.id != "" && id = @request.auth.id && (@request.body.account:isset = false || @request.body.account = @request.auth.account)`)
		users.DeleteRule = nil

		users.Fields.Add(&core.RelationField{
			Name:         "account",
			CollectionId: accounts.Id,
			MaxSelect:    1,
		})

		if err := txApp.Save(users); err != nil {
			return fmt.Errorf("update users collection: %w", err)
		}

		// 3. categories
		categories := core.NewBaseCollection("categories")
		categories.ListRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account`)
		categories.ViewRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account`)
		categories.CreateRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && @request.body.account = @request.auth.account`)
		categories.UpdateRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account && (@request.body.account:isset = false || @request.body.account = @request.auth.account)`)
		categories.DeleteRule = nil

		categories.Fields.Add(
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
			&core.BoolField{
				Name: "archived",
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

		categories.AddIndex("idx_categories_account_lower_name", true, "account, lower(name)", "")

		if err := txApp.Save(categories); err != nil {
			return fmt.Errorf("create categories collection: %w", err)
		}

		// 4. ledger_entries
		ledger := core.NewBaseCollection("ledger_entries")
		ledger.ListRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account`)
		ledger.ViewRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account`)
		ledger.CreateRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && @request.body.account = @request.auth.account && @request.body.created_by = @request.auth.id`)
		ledger.UpdateRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account && (@request.body.account:isset = false || @request.body.account = @request.auth.account)`)
		ledger.DeleteRule = nil

		ledger.Fields.Add(
			&core.RelationField{
				Name:         "account",
				CollectionId: accounts.Id,
				MaxSelect:    1,
				Required:     true,
			},
			&core.SelectField{
				Name:      "direction",
				Values:    []string{"out", "in"},
				MaxSelect: 1,
				Required:  true,
			},
			&core.NumberField{
				Name:     "amount_minor",
				OnlyInt:  true,
				Min:      types.Pointer(0.0),
				Required: true,
			},
			&core.TextField{
				Name: "currency",
			},
			&core.RelationField{
				Name:         "category",
				CollectionId: categories.Id,
				MaxSelect:    1,
				Required:     true,
			},
			&core.DateField{
				Name:     "occurred_on",
				Required: true,
			},
			&core.SelectField{
				Name:      "payment_method",
				Values:    []string{"cash", "card", "upi", "other"},
				MaxSelect: 1,
			},
			&core.TextField{
				Name: "note",
			},
			&core.FileField{
				Name:      "receipt",
				MaxSelect: 1,
				MaxSize:   maxReceiptBytes,
				MimeTypes: []string{
					"image/jpeg",
					"image/png",
					"image/webp",
					"image/gif",
					"image/heic",
					"image/heif",
					"image/avif",
					"application/pdf",
				},
			},
			&core.SelectField{
				Name:      "source",
				Values:    []string{"manual"},
				MaxSelect: 1,
			},
			&core.TextField{
				Name: "ai_source_text",
			},
			&core.NumberField{
				Name: "ai_confidence",
				Min:  types.Pointer(0.0),
				Max:  types.Pointer(1.0),
			},
			&core.RelationField{
				Name:         "created_by",
				CollectionId: users.Id,
				MaxSelect:    1,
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

		ledger.AddIndex("idx_ledger_entries_account_deleted_occurred", false, "account, deleted_at, occurred_on", "")
		ledger.AddIndex("idx_ledger_entries_account_category", false, "account, category", "")

		if err := txApp.Save(ledger); err != nil {
			return fmt.Errorf("create ledger_entries collection: %w", err)
		}

		return nil
	}, func(txApp core.App) error {
		for _, name := range []string{"ledger_entries", "categories"} {
			if col, err := txApp.FindCollectionByNameOrId(name); err == nil {
				if err := txApp.Delete(col); err != nil {
					return err
				}
			}
		}

		if users, err := txApp.FindCollectionByNameOrId("users"); err == nil {
			users.Fields.RemoveByName("account")
			ownerRule := "id = @request.auth.id"
			users.ListRule = types.Pointer(ownerRule)
			users.ViewRule = types.Pointer(ownerRule)
			users.CreateRule = types.Pointer("")
			users.UpdateRule = types.Pointer(ownerRule)
			users.DeleteRule = types.Pointer(ownerRule)
			if err := txApp.Save(users); err != nil {
				return err
			}
		}

		if accounts, err := txApp.FindCollectionByNameOrId("accounts"); err == nil {
			if err := txApp.Delete(accounts); err != nil {
				return err
			}
		}

		return nil
	})
}

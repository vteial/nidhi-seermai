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

		// saved_filters collection (SF-1 to SF-7, section 5).
		// category and tag are plain text IDs, not relations, so deleting a tag or
		// archiving a category never touches a saved filter.
		sf := core.NewBaseCollection("saved_filters")
		sf.ListRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account`)
		sf.ViewRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account`)
		sf.CreateRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && @request.body.account = @request.auth.account`)
		sf.UpdateRule = types.Pointer(`@request.auth.id != "" && @request.auth.account != "" && account = @request.auth.account && (@request.body.account:isset = false || @request.body.account = @request.auth.account)`)
		sf.DeleteRule = nil

		sf.Fields.Add(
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
			&core.SelectField{
				Name:      "period",
				Values:    []string{"this_month", "last_month", "last_30", "last_90", "this_year", "range"},
				MaxSelect: 1,
				Required:  true,
			},
			&core.TextField{
				Name: "from_date",
			},
			&core.TextField{
				Name: "to_date",
			},
			&core.TextField{
				Name: "category",
			},
			&core.TextField{
				Name: "tag",
			},
			&core.TextField{
				Name: "q",
			},
			&core.AutodateField{
				Name:     "created",
				OnCreate: true,
			},
		)

		sf.AddIndex("idx_saved_filters_account_name", false, "account, name", "")

		if err := txApp.Save(sf); err != nil {
			return fmt.Errorf("create saved_filters collection: %w", err)
		}

		return nil
	}, func(txApp core.App) error {
		if sf, err := txApp.FindCollectionByNameOrId("saved_filters"); err == nil {
			if err := txApp.Delete(sf); err != nil {
				return fmt.Errorf("delete saved_filters collection: %w", err)
			}
		}

		return nil
	})
}

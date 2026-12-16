package migrations

import (
	"fmt"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

func init() {
	m.Register(func(txApp core.App) error {
		cats, err := txApp.FindCollectionByNameOrId("categories")
		if err != nil {
			return fmt.Errorf("find categories collection: %w", err)
		}

		// Optional monthly budget in paise (CB-1, CB-9). Empty means no budget.
		cats.Fields.Add(&core.NumberField{
			Name:    "monthly_budget_minor",
			OnlyInt: true,
			Min:     types.Pointer(1.0),
		})

		if err := txApp.Save(cats); err != nil {
			return fmt.Errorf("add monthly_budget_minor to categories: %w", err)
		}
		return nil
	}, func(txApp core.App) error {
		if cats, err := txApp.FindCollectionByNameOrId("categories"); err == nil {
			cats.Fields.RemoveByName("monthly_budget_minor")
			if err := txApp.Save(cats); err != nil {
				return fmt.Errorf("remove monthly_budget_minor from categories: %w", err)
			}
		}
		return nil
	})
}

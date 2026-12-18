package migrations

import (
	"fmt"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

func init() {
	m.Register(func(txApp core.App) error {
		sf, err := txApp.FindCollectionByNameOrId("saved_filters")
		if err != nil {
			return fmt.Errorf("find saved_filters collection: %w", err)
		}

		// Optional Min and Max amount bounds in paise (AM-7). Empty means no bound.
		sf.Fields.Add(
			&core.NumberField{
				Name:    "min_amount_minor",
				OnlyInt: true,
				Min:     types.Pointer(1.0),
			},
			&core.NumberField{
				Name:    "max_amount_minor",
				OnlyInt: true,
				Min:     types.Pointer(1.0),
			},
		)

		if err := txApp.Save(sf); err != nil {
			return fmt.Errorf("add amount fields to saved_filters: %w", err)
		}
		return nil
	}, func(txApp core.App) error {
		if sf, err := txApp.FindCollectionByNameOrId("saved_filters"); err == nil {
			sf.Fields.RemoveByName("min_amount_minor")
			sf.Fields.RemoveByName("max_amount_minor")
			if err := txApp.Save(sf); err != nil {
				return fmt.Errorf("remove amount fields from saved_filters: %w", err)
			}
		}
		return nil
	})
}

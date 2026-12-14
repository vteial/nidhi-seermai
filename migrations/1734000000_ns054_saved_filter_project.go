package migrations

import (
	"fmt"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(txApp core.App) error {
		sf, err := txApp.FindCollectionByNameOrId("saved_filters")
		if err != nil {
			return fmt.Errorf("find saved_filters collection: %w", err)
		}

		// Plain text field (not a relation), matching category and tag so
		// "none" can be stored and deleting a project never touches a saved filter (PJ-11).
		sf.Fields.Add(&core.TextField{
			Name: "project",
		})

		if err := txApp.Save(sf); err != nil {
			return fmt.Errorf("add project field to saved_filters: %w", err)
		}
		return nil
	}, func(txApp core.App) error {
		if sf, err := txApp.FindCollectionByNameOrId("saved_filters"); err == nil {
			sf.Fields.RemoveByName("project")
			if err := txApp.Save(sf); err != nil {
				return fmt.Errorf("remove project field from saved_filters: %w", err)
			}
		}
		return nil
	})
}

package migrations

import (
	"fmt"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// M5: receipt files are private. A protected file field makes PocketBase refuse
// /api/files/... requests that carry no file token, so a guessed or leaked URL
// is not enough; the app serves receipts only through an authenticated route.
func init() {
	m.Register(func(txApp core.App) error {
		return setReceiptProtected(txApp, true)
	}, func(txApp core.App) error {
		return setReceiptProtected(txApp, false)
	})
}

func setReceiptProtected(app core.App, protected bool) error {
	col, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		return fmt.Errorf("find ledger_entries collection: %w", err)
	}
	field, ok := col.Fields.GetByName("receipt").(*core.FileField)
	if !ok || field == nil {
		return fmt.Errorf("ledger_entries.receipt is not a file field")
	}
	field.Protected = protected
	if err := app.Save(col); err != nil {
		return fmt.Errorf("save ledger_entries collection: %w", err)
	}
	return nil
}

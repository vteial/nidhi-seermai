package migrations

import (
	"fmt"
	"slices"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(txApp core.App) error {
		accounts, err := txApp.FindCollectionByNameOrId("accounts")
		if err != nil {
			return fmt.Errorf("find accounts collection: %w", err)
		}
		typeField, ok := accounts.Fields.GetByName("type").(*core.SelectField)
		if !ok || typeField == nil {
			return fmt.Errorf("accounts.type field missing or unexpected type %T", accounts.Fields.GetByName("type"))
		}
		if !slices.Contains(typeField.Values, "test") {
			typeField.Values = append(typeField.Values, "test")
			if err := txApp.Save(accounts); err != nil {
				return fmt.Errorf("add test value to accounts.type: %w", err)
			}
		}
		return nil
	}, func(txApp core.App) error {
		accounts, err := txApp.FindCollectionByNameOrId("accounts")
		if err != nil {
			return nil
		}
		count, err := txApp.CountRecords("accounts", dbx.HashExp{"type": "test"})
		if err != nil {
			return fmt.Errorf("count test accounts: %w", err)
		}
		if count > 0 {
			return fmt.Errorf("cannot revert accounts.type migration: %d test account(s) exist", count)
		}
		typeField, ok := accounts.Fields.GetByName("type").(*core.SelectField)
		if !ok || typeField == nil {
			return nil
		}
		filtered := make([]string, 0, len(typeField.Values))
		for _, v := range typeField.Values {
			if v != "test" {
				filtered = append(filtered, v)
			}
		}
		typeField.Values = filtered
		if err := txApp.Save(accounts); err != nil {
			return fmt.Errorf("remove test value from accounts.type: %w", err)
		}
		return nil
	})
}

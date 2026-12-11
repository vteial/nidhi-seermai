package seed

import (
	"fmt"
	"log/slog"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/config"
)

const (
	PersonalAccountName = "Personal"
	PersonalAccountType = "personal"
	OtherCategoryName   = "Other"
)

// DefaultCategories lists the 10 editable V1 categories seeded for the personal account (FR-6).
var DefaultCategories = []string{
	"Food & Dining",
	"Groceries",
	"Transport",
	"Bills & Utilities",
	"Rent",
	"Shopping",
	"Health",
	"Entertainment",
	"Education",
	OtherCategoryName,
}

// Run idempotently seeds the personal account, superuser, app user, and default categories.
// A second run on an already seeded database changes nothing.
func Run(app core.App, cfg config.Config, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}

	return app.RunInTransaction(func(txApp core.App) error {
		personalAccount, err := ensurePersonalAccount(txApp, logger)
		if err != nil {
			return err
		}

		if err := ensureSuperuser(txApp, cfg, logger); err != nil {
			return err
		}

		if err := ensureAppUser(txApp, cfg, personalAccount.Id, logger); err != nil {
			return err
		}

		if err := ensureDefaultCategories(txApp, personalAccount.Id, logger); err != nil {
			return err
		}

		return nil
	})
}

func ensurePersonalAccount(app core.App, logger *slog.Logger) (*core.Record, error) {
	count, err := app.CountRecords("accounts")
	if err != nil {
		return nil, fmt.Errorf("count accounts: %w", err)
	}

	if count == 0 {
		col, err := app.FindCollectionByNameOrId("accounts")
		if err != nil {
			return nil, fmt.Errorf("find accounts collection: %w", err)
		}

		rec := core.NewRecord(col)
		rec.Set("name", PersonalAccountName)
		rec.Set("type", PersonalAccountType)
		if err := app.Save(rec); err != nil {
			return nil, fmt.Errorf("seed personal account: %w", err)
		}

		logger.Info("seeded personal account", "account_id", rec.Id, "name", PersonalAccountName)
		return rec, nil
	}

	rec, err := app.FindFirstRecordByFilter("accounts", "type = {:type}", dbx.Params{"type": PersonalAccountType})
	if err == nil {
		return rec, nil
	}

	all, err := app.FindAllRecords("accounts")
	if err != nil || len(all) == 0 {
		return nil, fmt.Errorf("load existing account: %w", err)
	}
	return all[0], nil
}

func ensureSuperuser(app core.App, cfg config.Config, logger *slog.Logger) error {
	count, err := app.CountRecords(core.CollectionNameSuperusers, dbx.Not(dbx.HashExp{
		"email": core.DefaultInstallerEmail,
	}))
	if err != nil {
		return fmt.Errorf("count superusers: %w", err)
	}
	if count > 0 {
		return nil
	}

	if cfg.AdminEmail == "" || cfg.AdminPassword == "" {
		logger.Warn("no superuser exists and ADMIN_EMAIL/ADMIN_PASSWORD are not both set; skipping superuser seed")
		return nil
	}

	col, err := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		return fmt.Errorf("find superusers collection: %w", err)
	}

	rec := core.NewRecord(col)
	rec.SetEmail(cfg.AdminEmail)
	rec.SetPassword(cfg.AdminPassword)
	if err := app.Save(rec); err != nil {
		return fmt.Errorf("seed superuser: %w", err)
	}

	logger.Info("seeded superuser", "email", cfg.AdminEmail)
	return nil
}

func ensureAppUser(app core.App, cfg config.Config, accountID string, logger *slog.Logger) error {
	count, err := app.CountRecords("users")
	if err != nil {
		return fmt.Errorf("count users: %w", err)
	}
	if count > 0 {
		return nil
	}

	if cfg.UserEmail == "" || cfg.UserPassword == "" {
		logger.Warn("no app user exists and USER_EMAIL/USER_PASSWORD are not both set; skipping app user seed")
		return nil
	}

	col, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}

	rec := core.NewRecord(col)
	rec.SetEmail(cfg.UserEmail)
	rec.SetPassword(cfg.UserPassword)
	rec.SetVerified(true)
	rec.Set("account", accountID)
	if err := app.Save(rec); err != nil {
		return fmt.Errorf("seed app user: %w", err)
	}

	logger.Info("seeded app user", "email", cfg.UserEmail, "account_id", accountID)
	return nil
}

func ensureDefaultCategories(app core.App, accountID string, logger *slog.Logger) error {
	count, err := app.CountRecords("categories", dbx.HashExp{"account": accountID})
	if err != nil {
		return fmt.Errorf("count categories: %w", err)
	}
	if count > 0 {
		return nil
	}

	col, err := app.FindCollectionByNameOrId("categories")
	if err != nil {
		return fmt.Errorf("find categories collection: %w", err)
	}

	for _, name := range DefaultCategories {
		rec := core.NewRecord(col)
		rec.Set("account", accountID)
		rec.Set("name", name)
		rec.Set("archived", false)
		if err := app.Save(rec); err != nil {
			return fmt.Errorf("seed category %q: %w", name, err)
		}
	}

	logger.Info("seeded default categories", "account_id", accountID, "count", len(DefaultCategories))
	return nil
}

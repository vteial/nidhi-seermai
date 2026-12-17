package seed

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/config"
)

const (
	PersonalAccountName = "Personal"
	PersonalAccountType = "personal"
	TestAccountName     = "Test"
	TestAccountType     = "test"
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

		if err := ensureTestAccount(txApp, cfg, logger); err != nil {
			return err
		}

		return nil
	})
}

func ensurePersonalAccount(app core.App, logger *slog.Logger) (*core.Record, error) {
	rec, err := app.FindFirstRecordByFilter("accounts", "type = {:type}", dbx.Params{"type": PersonalAccountType})
	if err == nil {
		return rec, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("find personal account: %w", err)
	}

	all, err := app.FindAllRecords("accounts")
	if err != nil {
		return nil, fmt.Errorf("load existing account: %w", err)
	}
	for _, a := range all {
		if a.GetString("type") != TestAccountType {
			return a, nil
		}
	}

	col, err := app.FindCollectionByNameOrId("accounts")
	if err != nil {
		return nil, fmt.Errorf("find accounts collection: %w", err)
	}

	rec = core.NewRecord(col)
	rec.Set("name", PersonalAccountName)
	rec.Set("type", PersonalAccountType)
	if err := app.Save(rec); err != nil {
		return nil, fmt.Errorf("seed personal account: %w", err)
	}

	logger.Info("seeded personal account", "account_id", rec.Id, "name", PersonalAccountName)
	return rec, nil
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
	count, err := app.CountRecords("users", dbx.HashExp{"account": accountID})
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

func ensureTestAccount(app core.App, cfg config.Config, logger *slog.Logger) error {
	if cfg.TestUserEmail == "" && cfg.TestUserPassword == "" {
		return nil
	}
	if cfg.TestUserEmail == "" || cfg.TestUserPassword == "" {
		logger.Warn("TEST_USER_EMAIL and TEST_USER_PASSWORD must both be set; skipping test account seed")
		return nil
	}

	testAccount, err := app.FindFirstRecordByFilter("accounts", "type = {:type}", dbx.Params{"type": TestAccountType})
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("find test account: %w", err)
		}
		col, err := app.FindCollectionByNameOrId("accounts")
		if err != nil {
			return fmt.Errorf("find accounts collection: %w", err)
		}
		testAccount = core.NewRecord(col)
		testAccount.Set("name", TestAccountName)
		testAccount.Set("type", TestAccountType)
		if err := app.Save(testAccount); err != nil {
			return fmt.Errorf("seed test account: %w", err)
		}
		logger.Info("seeded test account", "account_id", testAccount.Id, "name", TestAccountName)
	}

	if err := ensureDefaultCategories(app, testAccount.Id, logger); err != nil {
		return err
	}

	count, err := app.CountRecords("users", dbx.HashExp{"account": testAccount.Id})
	if err != nil {
		return fmt.Errorf("count test users: %w", err)
	}
	if count > 0 {
		return nil
	}

	existing, err := app.FindAuthRecordByEmail("users", cfg.TestUserEmail)
	if err == nil && existing != nil {
		logger.Warn("test user email already exists in another account; skipping test user seed",
			"email", cfg.TestUserEmail,
			"existing_account_id", existing.GetString("account"),
		)
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("lookup test user email: %w", err)
	}

	col, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}
	rec := core.NewRecord(col)
	rec.SetEmail(cfg.TestUserEmail)
	rec.SetPassword(cfg.TestUserPassword)
	rec.SetVerified(true)
	rec.Set("account", testAccount.Id)
	if err := app.Save(rec); err != nil {
		return fmt.Errorf("seed test user: %w", err)
	}

	logger.Info("seeded test user", "email", cfg.TestUserEmail, "account_id", testAccount.Id)
	return nil
}

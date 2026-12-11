package seed_test

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/config"
	"github.com/vteial/nidhi-seermai/internal/seed"
	_ "github.com/vteial/nidhi-seermai/migrations"
)

func TestSeedIdempotent(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	cfg := config.Config{
		AdminEmail:    "admin@example.invalid",
		AdminPassword: "admin-secret-pass",
		UserEmail:     "user@example.invalid",
		UserPassword:  "user-secret-pass",
	}

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

	if err := seed.Run(app, cfg, logger); err != nil {
		t.Fatalf("first seed.Run failed: %v", err)
	}

	// Second run must change nothing.
	if err := seed.Run(app, cfg, logger); err != nil {
		t.Fatalf("second seed.Run failed: %v", err)
	}

	accounts, err := app.FindAllRecords("accounts")
	if err != nil {
		t.Fatalf("FindAllRecords(accounts) failed: %v", err)
	}
	if len(accounts) != 1 {
		t.Fatalf("accounts count = %d, want 1", len(accounts))
	}
	if accounts[0].GetString("name") != seed.PersonalAccountName || accounts[0].GetString("type") != seed.PersonalAccountType {
		t.Errorf("account = (%q, %q), want (%q, %q)",
			accounts[0].GetString("name"), accounts[0].GetString("type"),
			seed.PersonalAccountName, seed.PersonalAccountType)
	}

	superusers, err := app.FindAllRecords(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatalf("FindAllRecords(_superusers) failed: %v", err)
	}
	if len(superusers) != 1 {
		t.Fatalf("superusers count = %d, want 1", len(superusers))
	}
	if superusers[0].Email() != cfg.AdminEmail {
		t.Errorf("superuser email = %q, want %q", superusers[0].Email(), cfg.AdminEmail)
	}

	users, err := app.FindAllRecords("users")
	if err != nil {
		t.Fatalf("FindAllRecords(users) failed: %v", err)
	}
	if len(users) != 1 {
		t.Fatalf("users count = %d, want 1", len(users))
	}
	if users[0].Email() != cfg.UserEmail {
		t.Errorf("user email = %q, want %q", users[0].Email(), cfg.UserEmail)
	}
	if users[0].GetString("account") != accounts[0].Id {
		t.Errorf("user.account = %q, want %q", users[0].GetString("account"), accounts[0].Id)
	}

	categories, err := app.FindAllRecords("categories")
	if err != nil {
		t.Fatalf("FindAllRecords(categories) failed: %v", err)
	}
	if len(categories) != 10 {
		t.Fatalf("categories count = %d, want 10", len(categories))
	}

	var gotNames []string
	for _, c := range categories {
		if c.GetString("account") != accounts[0].Id {
			t.Errorf("category %q account = %q, want %q", c.GetString("name"), c.GetString("account"), accounts[0].Id)
		}
		if c.GetBool("archived") {
			t.Errorf("category %q archived = true, want false", c.GetString("name"))
		}
		gotNames = append(gotNames, c.GetString("name"))
	}
	for _, want := range seed.DefaultCategories {
		if !slices.Contains(gotNames, want) {
			t.Errorf("missing default category %q in %v", want, gotNames)
		}
	}

	logs := logBuf.String()
	if strings.Contains(logs, cfg.AdminPassword) || strings.Contains(logs, cfg.UserPassword) {
		t.Fatalf("seed logs leaked passwords: %s", logs)
	}
}

func TestSeedWithoutCredentialsWarnsAndContinues(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

	if err := seed.Run(app, config.Config{}, logger); err != nil {
		t.Fatalf("seed.Run with empty credentials failed: %v", err)
	}

	accountsCount, _ := app.CountRecords("accounts")
	usersCount, _ := app.CountRecords("users")
	superusersCount, _ := app.CountRecords(core.CollectionNameSuperusers)
	categoriesCount, _ := app.CountRecords("categories")

	if accountsCount != 1 {
		t.Errorf("accounts count = %d, want 1", accountsCount)
	}
	if usersCount != 0 {
		t.Errorf("users count = %d, want 0", usersCount)
	}
	if superusersCount != 0 {
		t.Errorf("superusers count = %d, want 0", superusersCount)
	}
	if categoriesCount != 10 {
		t.Errorf("categories count = %d, want 10", categoriesCount)
	}

	logs := logBuf.String()
	if !strings.Contains(logs, "ADMIN_EMAIL/ADMIN_PASSWORD") {
		t.Errorf("expected warning for missing ADMIN credentials in logs: %s", logs)
	}
	if !strings.Contains(logs, "USER_EMAIL/USER_PASSWORD") {
		t.Errorf("expected warning for missing USER credentials in logs: %s", logs)
	}
}

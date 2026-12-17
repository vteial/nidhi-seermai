package seed_test

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/pocketbase/dbx"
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

func TestSeedWithTestAccount(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	cfg := config.Config{
		AdminEmail:       "admin@example.invalid",
		AdminPassword:    "admin-secret-pass",
		UserEmail:        "user@example.invalid",
		UserPassword:     "user-secret-pass",
		TestUserEmail:    "test-user-1@nidhi.invalid",
		TestUserPassword: "test-secret-pass",
	}

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

	if err := seed.Run(app, cfg, logger); err != nil {
		t.Fatalf("first seed.Run failed: %v", err)
	}

	personalAcc, err := app.FindFirstRecordByFilter("accounts", "type = 'personal'")
	if err != nil {
		t.Fatalf("find personal account: %v", err)
	}
	testAcc, err := app.FindFirstRecordByFilter("accounts", "type = 'test'")
	if err != nil {
		t.Fatalf("find test account: %v", err)
	}
	if testAcc.GetString("name") != seed.TestAccountName || testAcc.GetString("type") != seed.TestAccountType {
		t.Errorf("test account = (%q, %q), want (%q, %q)",
			testAcc.GetString("name"), testAcc.GetString("type"), seed.TestAccountName, seed.TestAccountType)
	}
	if personalAcc.Id == testAcc.Id {
		t.Fatalf("personal and test accounts share id %q", personalAcc.Id)
	}

	for _, accID := range []string{personalAcc.Id, testAcc.Id} {
		cats, err := app.FindAllRecords("categories", dbx.HashExp{"account": accID})
		if err != nil {
			t.Fatalf("find categories for %s: %v", accID, err)
		}
		if len(cats) != 10 {
			t.Errorf("account %s categories count = %d, want 10", accID, len(cats))
		}
		users, err := app.FindAllRecords("users", dbx.HashExp{"account": accID})
		if err != nil {
			t.Fatalf("find users for %s: %v", accID, err)
		}
		if len(users) != 1 {
			t.Errorf("account %s users count = %d, want 1", accID, len(users))
		}
	}

	mainUser, err := app.FindAuthRecordByEmail("users", cfg.UserEmail)
	if err != nil || mainUser.GetString("account") != personalAcc.Id {
		t.Errorf("main user = (%v, %v), want account %s", mainUser, err, personalAcc.Id)
	}
	testUser, err := app.FindAuthRecordByEmail("users", cfg.TestUserEmail)
	if err != nil || testUser.GetString("account") != testAcc.Id || !testUser.Verified() {
		t.Errorf("test user = (%v, %v), want verified in account %s", testUser, err, testAcc.Id)
	}

	logs := logBuf.String()
	if !strings.Contains(logs, "seeded test account") || !strings.Contains(logs, testAcc.Id) {
		t.Errorf("logs missing seeded test account / id: %s", logs)
	}
	if !strings.Contains(logs, "seeded test user") || !strings.Contains(logs, cfg.TestUserEmail) {
		t.Errorf("logs missing seeded test user / email: %s", logs)
	}
	if strings.Contains(logs, cfg.AdminPassword) || strings.Contains(logs, cfg.UserPassword) || strings.Contains(logs, cfg.TestUserPassword) {
		t.Fatalf("seed logs leaked passwords: %s", logs)
	}

	// Second Run with changed test password must change nothing (counts and IDs equal).
	recordIDs := func(coll string) []string {
		recs, err := app.FindAllRecords(coll)
		if err != nil {
			t.Fatalf("FindAllRecords(%s): %v", coll, err)
		}
		ids := make([]string, 0, len(recs))
		for _, r := range recs {
			ids = append(ids, r.Id)
		}
		slices.Sort(ids)
		return ids
	}
	accIDsBefore := recordIDs("accounts")
	userIDsBefore := recordIDs("users")
	catIDsBefore := recordIDs("categories")

	cfg2 := cfg
	cfg2.TestUserEmail = "other-test@nidhi.invalid"
	cfg2.TestUserPassword = "different-pass-123"
	if err := seed.Run(app, cfg2, logger); err != nil {
		t.Fatalf("second seed.Run failed: %v", err)
	}

	if !slices.Equal(accIDsBefore, recordIDs("accounts")) {
		t.Errorf("accounts changed on second Run: before %v, after %v", accIDsBefore, recordIDs("accounts"))
	}
	if !slices.Equal(userIDsBefore, recordIDs("users")) {
		t.Errorf("users changed on second Run: before %v, after %v", userIDsBefore, recordIDs("users"))
	}
	if !slices.Equal(catIDsBefore, recordIDs("categories")) {
		t.Errorf("categories changed on second Run: before %v, after %v", catIDsBefore, recordIDs("categories"))
	}
	if got, err := app.FindRecordById("users", testUser.Id); err != nil || got.Email() != cfg.TestUserEmail {
		t.Errorf("existing test user was renamed or removed: (%v, %v)", got, err)
	}
}

func TestSeedTestUserPartialCredentialsWarnsAndSkips(t *testing.T) {
	cases := []struct {
		name string
		cfg  config.Config
	}{
		{
			name: "only TEST_USER_EMAIL set",
			cfg: config.Config{
				AdminEmail:    "admin@example.invalid",
				AdminPassword: "admin-secret-pass",
				UserEmail:     "user@example.invalid",
				UserPassword:  "user-secret-pass",
				TestUserEmail: "test-user-1@nidhi.invalid",
			},
		},
		{
			name: "only TEST_USER_PASSWORD set",
			cfg: config.Config{
				AdminEmail:       "admin@example.invalid",
				AdminPassword:    "admin-secret-pass",
				UserEmail:        "user@example.invalid",
				UserPassword:     "user-secret-pass",
				TestUserPassword: "test-secret-pass",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, err := tests.NewTestApp(t.TempDir())
			if err != nil {
				t.Fatalf("NewTestApp failed: %v", err)
			}
			defer app.Cleanup()

			var logBuf bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

			if err := seed.Run(app, tc.cfg, logger); err != nil {
				t.Fatalf("seed.Run failed: %v", err)
			}

			if n, _ := app.CountRecords("accounts"); n != 1 {
				t.Errorf("accounts count = %d, want 1", n)
			}
			if n, _ := app.CountRecords("accounts", dbx.HashExp{"type": seed.TestAccountType}); n != 0 {
				t.Errorf("test accounts count = %d, want 0", n)
			}
			if n, _ := app.CountRecords("users"); n != 1 {
				t.Errorf("users count = %d, want 1", n)
			}
			logs := logBuf.String()
			if !strings.Contains(logs, "TEST_USER_EMAIL") || !strings.Contains(logs, "TEST_USER_PASSWORD") {
				t.Errorf("expected warning for partial TEST_USER_* in logs: %s", logs)
			}
			if tc.cfg.TestUserPassword != "" && strings.Contains(logs, tc.cfg.TestUserPassword) {
				t.Fatalf("seed logs leaked test password: %s", logs)
			}
		})
	}
}

func TestSeedMainUserCreatedOnLaterStartAfterTestUser(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))

	// First start: only TEST_USER_* set (no USER_* yet).
	firstCfg := config.Config{
		AdminEmail:       "admin@example.invalid",
		AdminPassword:    "admin-secret-pass",
		TestUserEmail:    "test-user-1@nidhi.invalid",
		TestUserPassword: "test-secret-pass",
	}
	if err := seed.Run(app, firstCfg, logger); err != nil {
		t.Fatalf("first seed.Run failed: %v", err)
	}
	if n, _ := app.CountRecords("users"); n != 1 {
		t.Fatalf("users after first run = %d, want 1 (only test user)", n)
	}

	// Later start: USER_* is now set.
	laterCfg := firstCfg
	laterCfg.UserEmail = "user@example.invalid"
	laterCfg.UserPassword = "user-secret-pass"
	if err := seed.Run(app, laterCfg, logger); err != nil {
		t.Fatalf("later seed.Run failed: %v", err)
	}

	personalAcc, err := app.FindFirstRecordByFilter("accounts", "type = 'personal'")
	if err != nil {
		t.Fatalf("find personal account: %v", err)
	}
	testAcc, err := app.FindFirstRecordByFilter("accounts", "type = 'test'")
	if err != nil {
		t.Fatalf("find test account: %v", err)
	}

	mainUser, err := app.FindAuthRecordByEmail("users", laterCfg.UserEmail)
	if err != nil {
		t.Fatalf("main user was not created on later run: %v", err)
	}
	if mainUser.GetString("account") != personalAcc.Id {
		t.Errorf("main user account = %q, want personal account %q", mainUser.GetString("account"), personalAcc.Id)
	}
	if n, _ := app.CountRecords("users", dbx.HashExp{"account": testAcc.Id}); n != 1 {
		t.Errorf("test account users = %d, want 1", n)
	}
}

func TestSeedTestUserEmailCollisionInAnotherAccount(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

	// First run seeds Personal with user@example.invalid.
	firstCfg := config.Config{
		AdminEmail:    "admin@example.invalid",
		AdminPassword: "admin-secret-pass",
		UserEmail:     "user@example.invalid",
		UserPassword:  "user-secret-pass",
	}
	if err := seed.Run(app, firstCfg, logger); err != nil {
		t.Fatalf("first seed.Run failed: %v", err)
	}

	// Second run sets TEST_USER_EMAIL to the same email already in Personal.
	collisionCfg := firstCfg
	collisionCfg.TestUserEmail = "user@example.invalid"
	collisionCfg.TestUserPassword = "test-secret-pass"
	if err := seed.Run(app, collisionCfg, logger); err != nil {
		t.Fatalf("seed.Run with colliding test email returned error: %v", err)
	}

	personalAcc, _ := app.FindFirstRecordByFilter("accounts", "type = 'personal'")
	testAcc, err := app.FindFirstRecordByFilter("accounts", "type = 'test'")
	if err != nil {
		t.Fatalf("test account missing: %v", err)
	}
	if n, _ := app.CountRecords("users", dbx.HashExp{"account": testAcc.Id}); n != 0 {
		t.Errorf("test account users = %d, want 0 on collision", n)
	}
	mainUser, err := app.FindAuthRecordByEmail("users", firstCfg.UserEmail)
	if err != nil || mainUser.GetString("account") != personalAcc.Id {
		t.Errorf("existing main user was modified: (%v, %v)", mainUser, err)
	}
	logs := logBuf.String()
	if !strings.Contains(logs, "already exists in another account") {
		t.Errorf("expected collision warning in logs: %s", logs)
	}
}

func TestSeedEnsurePersonalSkipsTestAccount(t *testing.T) {
	t.Run("DB holding only a Test account creates Personal and leaves Test untouched", func(t *testing.T) {
		app, err := tests.NewTestApp(t.TempDir())
		if err != nil {
			t.Fatalf("NewTestApp failed: %v", err)
		}
		defer app.Cleanup()

		accCol, err := app.FindCollectionByNameOrId("accounts")
		if err != nil {
			t.Fatalf("find accounts collection: %v", err)
		}
		testAcc := core.NewRecord(accCol)
		testAcc.Set("name", "Custom Test")
		testAcc.Set("type", seed.TestAccountType)
		if err := app.Save(testAcc); err != nil {
			t.Fatalf("save test account: %v", err)
		}

		cfg := config.Config{
			AdminEmail:    "admin@example.invalid",
			AdminPassword: "admin-secret-pass",
			UserEmail:     "user@example.invalid",
			UserPassword:  "user-secret-pass",
		}
		if err := seed.Run(app, cfg, slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))); err != nil {
			t.Fatalf("seed.Run failed: %v", err)
		}

		personalAcc, err := app.FindFirstRecordByFilter("accounts", "type = 'personal'")
		if err != nil {
			t.Fatalf("Personal account was not created: %v", err)
		}
		if personalAcc.Id == testAcc.Id {
			t.Fatalf("Personal account reused Test account id %s", testAcc.Id)
		}
		gotTest, err := app.FindRecordById("accounts", testAcc.Id)
		if err != nil || gotTest.GetString("name") != "Custom Test" || gotTest.GetString("type") != seed.TestAccountType {
			t.Errorf("Test account was modified: (%v, %v)", gotTest, err)
		}
		mainUser, err := app.FindAuthRecordByEmail("users", cfg.UserEmail)
		if err != nil || mainUser.GetString("account") != personalAcc.Id {
			t.Errorf("main user account = (%v, %v), want Personal %s", mainUser, err, personalAcc.Id)
		}
		if n, _ := app.CountRecords("categories", dbx.HashExp{"account": personalAcc.Id}); n != 10 {
			t.Errorf("Personal categories = %d, want 10", n)
		}
	})

	t.Run("DB with Test created first by hand still returns Personal", func(t *testing.T) {
		app, err := tests.NewTestApp(t.TempDir())
		if err != nil {
			t.Fatalf("NewTestApp failed: %v", err)
		}
		defer app.Cleanup()

		accCol, _ := app.FindCollectionByNameOrId("accounts")
		testAcc := core.NewRecord(accCol)
		testAcc.Set("name", seed.TestAccountName)
		testAcc.Set("type", seed.TestAccountType)
		if err := app.Save(testAcc); err != nil {
			t.Fatalf("save test account: %v", err)
		}

		personalAcc := core.NewRecord(accCol)
		personalAcc.Set("name", seed.PersonalAccountName)
		personalAcc.Set("type", seed.PersonalAccountType)
		if err := app.Save(personalAcc); err != nil {
			t.Fatalf("save personal account: %v", err)
		}

		cfg := config.Config{
			AdminEmail:       "admin@example.invalid",
			AdminPassword:    "admin-secret-pass",
			UserEmail:        "user@example.invalid",
			UserPassword:     "user-secret-pass",
			TestUserEmail:    "test-user-1@nidhi.invalid",
			TestUserPassword: "test-secret-pass",
		}
		if err := seed.Run(app, cfg, slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))); err != nil {
			t.Fatalf("seed.Run failed: %v", err)
		}

		mainUser, err := app.FindAuthRecordByEmail("users", cfg.UserEmail)
		if err != nil || mainUser.GetString("account") != personalAcc.Id {
			t.Errorf("main user account = (%v, %v), want Personal %s", mainUser, err, personalAcc.Id)
		}
		testUser, err := app.FindAuthRecordByEmail("users", cfg.TestUserEmail)
		if err != nil || testUser.GetString("account") != testAcc.Id {
			t.Errorf("test user account = (%v, %v), want Test %s", testUser, err, testAcc.Id)
		}
	})
}

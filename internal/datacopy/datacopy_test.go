package datacopy

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	_ "github.com/pocketbase/pocketbase/core"
)

func fixedNow() time.Time {
	return time.Date(2026, 12, 21, 9, 30, 0, 0, time.UTC)
}

func createTestDB(t *testing.T, dbPath string, applied []string) {
	t.Helper()
	db, err := dbx.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite %s: %v", dbPath, err)
	}
	defer db.Close()

	if applied != nil {
		if _, err := db.NewQuery("CREATE TABLE _migrations (file TEXT PRIMARY KEY NOT NULL, applied INTEGER NOT NULL)").Execute(); err != nil {
			t.Fatalf("create _migrations: %v", err)
		}
		for _, f := range applied {
			if _, err := db.NewQuery("INSERT INTO _migrations (file, applied) VALUES ({:file}, {:applied})").
				Bind(dbx.Params{"file": f, "applied": 1734300000}).Execute(); err != nil {
				t.Fatalf("insert migration %s: %v", f, err)
			}
		}
	} else {
		if _, err := db.NewQuery("CREATE TABLE dummy (id TEXT PRIMARY KEY)").Execute(); err != nil {
			t.Fatalf("create dummy table: %v", err)
		}
	}
}

func readMigrations(t *testing.T, dbPath string) []string {
	t.Helper()
	db, err := dbx.Open("sqlite", sqliteReadOnlyURI(dbPath))
	if err != nil {
		t.Fatalf("open read-only %s: %v", dbPath, err)
	}
	defer db.Close()

	var files []string
	if err := db.NewQuery("SELECT file FROM _migrations ORDER BY file").Column(&files); err != nil {
		t.Fatalf("query _migrations in %s: %v", dbPath, err)
	}
	return files
}

func fileSHA256(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestCopyBeforeMigrationFirstStart(t *testing.T) {
	parent := t.TempDir()
	dataDir := filepath.Join(parent, "pb_data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := CopyBeforeMigration(dataDir, Options{
		KnownMigrations: []string{"1734300000_ns077_test_account_type.go"},
		Now:             fixedNow,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Copied {
		t.Fatalf("expected Copied=false on first start, got %+v", res)
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("expected only pb_data in parent, got %d entries", len(entries))
	}
}

func TestCopyBeforeMigrationNothingPending(t *testing.T) {
	parent := t.TempDir()
	dataDir := filepath.Join(parent, "pb_data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	known := []string{
		"1734200000_ns070_bill_default_tags.go",
		"1734300000_ns077_test_account_type.go",
	}
	createTestDB(t, filepath.Join(dataDir, "data.db"), known)

	res, err := CopyBeforeMigration(dataDir, Options{
		KnownMigrations: known,
		Now:             fixedNow,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Copied {
		t.Fatalf("expected Copied=false when nothing is pending, got %+v", res)
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("expected no sibling backup folder, got %d entries", len(entries))
	}
}

func TestCopyBeforeMigrationDataCopyOff(t *testing.T) {
	parent := t.TempDir()
	dataDir := filepath.Join(parent, "pb_data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	createTestDB(t, filepath.Join(dataDir, "data.db"), []string{"1734200000_ns070_bill_default_tags.go"})

	res, err := MaybeCopy(dataDir, false, Options{
		KnownMigrations: []string{
			"1734200000_ns070_bill_default_tags.go",
			"1734300000_ns077_test_account_type.go",
		},
		Now: fixedNow,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Copied {
		t.Fatalf("expected Copied=false when DATA_COPY=off, got %+v", res)
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("expected no sibling backup folder when DATA_COPY=off, got %d entries", len(entries))
	}
}

func TestCopyBeforeMigrationPending(t *testing.T) {
	parent := t.TempDir()
	dataDir := filepath.Join(parent, "custom_data")
	if err := os.MkdirAll(filepath.Join(dataDir, "storage"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "backups"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dataDir, ".pb_temp_to_delete"), 0o755); err != nil {
		t.Fatal(err)
	}
	applied := []string{"1734200000_ns070_bill_default_tags.go"}
	known := []string{
		"1734200000_ns070_bill_default_tags.go",
		"1734300000_ns077_test_account_type.go",
		"1734400000_ns088_saved_filter_amount.go",
	}
	createTestDB(t, filepath.Join(dataDir, "data.db"), applied)
	if err := os.WriteFile(filepath.Join(dataDir, "auxiliary.db"), []byte("aux-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "storage", "receipt.txt"), []byte("receipt-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "backups", "old.zip"), []byte("skip-me"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, ".pb_temp_to_delete", "tmp.dat"), []byte("skip-temp"), 0o644); err != nil {
		t.Fatal(err)
	}

	origHash := fileSHA256(t, filepath.Join(dataDir, "data.db"))
	res, err := CopyBeforeMigration(dataDir, Options{
		KnownMigrations: known,
		Now:             fixedNow,
	})
	if err != nil {
		t.Fatalf("CopyBeforeMigration failed: %v", err)
	}
	if !res.Copied {
		t.Fatalf("expected Copied=true")
	}
	wantBase := "custom_data-backup-20261221T093000Z-before-1734300000_ns077_test_account_type"
	if filepath.Base(res.CopyDir) != wantBase {
		t.Errorf("CopyDir base = %q, want %q", filepath.Base(res.CopyDir), wantBase)
	}
	if filepath.Dir(res.CopyDir) != parent {
		t.Errorf("CopyDir parent = %q, want %q", filepath.Dir(res.CopyDir), parent)
	}
	if res.PendingCount != 2 {
		t.Errorf("PendingCount = %d, want 2", res.PendingCount)
	}
	if _, err := os.Stat(filepath.Join(res.CopyDir, "backups")); !os.IsNotExist(err) {
		t.Errorf("expected backups to be excluded from copy")
	}
	if _, err := os.Stat(filepath.Join(res.CopyDir, ".pb_temp_to_delete")); !os.IsNotExist(err) {
		t.Errorf("expected .pb_temp_to_delete to be excluded from copy")
	}
	if got := readMigrations(t, filepath.Join(res.CopyDir, "data.db")); !slices.Equal(got, applied) {
		t.Errorf("copied _migrations = %v, want %v", got, applied)
	}
	if gotHash := fileSHA256(t, filepath.Join(dataDir, "data.db")); gotHash != origHash {
		t.Errorf("original data.db changed during read/copy")
	}

	srcFiles, err := collectFiles(dataDir, true)
	if err != nil {
		t.Fatal(err)
	}
	dstFiles, err := collectFiles(res.CopyDir, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(srcFiles) != len(dstFiles) {
		t.Fatalf("file counts differ: src=%v dst=%v", srcFiles, dstFiles)
	}
	for rel, sz := range srcFiles {
		if dstFiles[rel] != sz {
			t.Errorf("file %s size: src=%d dst=%d", rel, sz, dstFiles[rel])
		}
	}
}

func TestCopyBeforeMigrationMissingMigrationsTable(t *testing.T) {
	parent := t.TempDir()
	dataDir := filepath.Join(parent, "pb_data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	createTestDB(t, filepath.Join(dataDir, "data.db"), nil)

	res, err := CopyBeforeMigration(dataDir, Options{
		KnownMigrations: []string{"1734300000_ns077_test_account_type.go"},
		Now:             fixedNow,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.Copied || res.PendingCount != 1 {
		t.Fatalf("expected Copied=true PendingCount=1, got %+v", res)
	}
}

func TestCopyBeforeMigrationNameCollision(t *testing.T) {
	parent := t.TempDir()
	dataDir := filepath.Join(parent, "pb_data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	createTestDB(t, filepath.Join(dataDir, "data.db"), []string{"m1.go"})
	base := "pb_data-backup-20261221T093000Z-before-m2"
	if err := os.MkdirAll(filepath.Join(parent, base), 0o755); err != nil {
		t.Fatal(err)
	}

	opts := Options{KnownMigrations: []string{"m1.go", "m2.go"}, Now: fixedNow}
	res2, err := CopyBeforeMigration(dataDir, opts)
	if err != nil {
		t.Fatalf("first collision copy failed: %v", err)
	}
	if filepath.Base(res2.CopyDir) != base+"-2" {
		t.Errorf("got %q, want %q", filepath.Base(res2.CopyDir), base+"-2")
	}
	res3, err := CopyBeforeMigration(dataDir, opts)
	if err != nil {
		t.Fatalf("second collision copy failed: %v", err)
	}
	if filepath.Base(res3.CopyDir) != base+"-3" {
		t.Errorf("got %q, want %q", filepath.Base(res3.CopyDir), base+"-3")
	}
}

func TestCopyBeforeMigrationWAL(t *testing.T) {
	parent := t.TempDir()
	dataDir := filepath.Join(parent, "pb_data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dataDir, "data.db")

	db, err := dbx.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=wal_autocheckpoint(0)&_pragma=synchronous(NORMAL)")
	if err != nil {
		t.Fatalf("open WAL db: %v", err)
	}
	defer db.Close()

	if _, err := db.NewQuery("CREATE TABLE _migrations (file TEXT PRIMARY KEY NOT NULL, applied INTEGER NOT NULL)").Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.NewQuery("INSERT INTO _migrations (file, applied) VALUES ('m1.go', 1)").Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.NewQuery("CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT NOT NULL)").Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.NewQuery("INSERT INTO items (id, name) VALUES (1, 'alpha'), (2, 'beta')").Execute(); err != nil {
		t.Fatal(err)
	}

	walPath := dbPath + "-wal"
	walInfo, err := os.Stat(walPath)
	if err != nil || walInfo.Size() == 0 {
		t.Fatalf("expected non-empty WAL file %s, err=%v", walPath, err)
	}

	origDBHash := fileSHA256(t, dbPath)
	res, err := CopyBeforeMigration(dataDir, Options{
		KnownMigrations: []string{"m1.go", "m2.go"},
		Now:             fixedNow,
	})
	if err != nil {
		t.Fatalf("CopyBeforeMigration on WAL db failed: %v", err)
	}
	if !res.Copied {
		t.Fatal("expected Copied=true")
	}
	if gotHash := fileSHA256(t, dbPath); gotHash != origDBHash {
		t.Errorf("original data.db bytes changed during read-only pending check/copy")
	}
	if _, err := os.Stat(filepath.Join(res.CopyDir, "data.db-wal")); err != nil {
		t.Fatalf("expected data.db-wal in copy: %v", err)
	}

	copiedDB, err := dbx.Open("sqlite", sqliteReadOnlyURI(filepath.Join(res.CopyDir, "data.db")))
	if err != nil {
		t.Fatalf("open copied WAL db: %v", err)
	}
	defer copiedDB.Close()

	var names []string
	if err := copiedDB.NewQuery("SELECT name FROM items ORDER BY id").Column(&names); err != nil {
		t.Fatalf("read items from copied WAL db: %v", err)
	}
	wantNames := []string{"alpha", "beta"}
	if !slices.Equal(names, wantNames) {
		t.Errorf("copied items = %v, want %v", names, wantNames)
	}
	if gotMigs := readMigrations(t, filepath.Join(res.CopyDir, "data.db")); !slices.Equal(gotMigs, []string{"m1.go"}) {
		t.Errorf("copied _migrations = %v, want [m1.go]", gotMigs)
	}
}

func TestCopyBeforeMigrationReadOnlyParentFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("read-only directory permissions are not enforced the same way on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("running as root bypasses read-only directory checks")
	}

	parent := t.TempDir()
	dataDir := filepath.Join(parent, "pb_data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dataDir, "data.db")
	createTestDB(t, dbPath, []string{"m1.go"})
	origHash := fileSHA256(t, dbPath)

	if err := os.Chmod(parent, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0o755) })

	_, err := CopyBeforeMigration(dataDir, Options{
		KnownMigrations: []string{"m1.go", "m2.go"},
		Now:             fixedNow,
	})
	if err == nil {
		t.Fatal("expected error with read-only parent folder, got nil")
	}
	wantTarget := filepath.Join(parent, "pb_data-backup-20261221T093000Z-before-m2")
	if !strings.Contains(err.Error(), wantTarget) {
		t.Errorf("error %q does not name target folder %q", err.Error(), wantTarget)
	}
	if gotHash := fileSHA256(t, dbPath); gotHash != origHash {
		t.Errorf("original data.db changed after failed copy")
	}
	if got := readMigrations(t, dbPath); !slices.Equal(got, []string{"m1.go"}) {
		t.Errorf("_migrations changed after failed copy: %v", got)
	}
}

func TestCopyBeforeMigrationVerificationFailure(t *testing.T) {
	t.Run("truncated file is caught and left in place", func(t *testing.T) {
		parent := t.TempDir()
		dataDir := filepath.Join(parent, "pb_data")
		if err := os.MkdirAll(dataDir, 0o755); err != nil {
			t.Fatal(err)
		}
		dbPath := filepath.Join(dataDir, "data.db")
		createTestDB(t, dbPath, []string{"m1.go"})
		origHash := fileSHA256(t, dbPath)

		var attemptedDst string
		_, err := CopyBeforeMigration(dataDir, Options{
			KnownMigrations: []string{"m1.go", "m2.go"},
			Now:             fixedNow,
			CopyFunc: func(srcDir, dstDir string) error {
				attemptedDst = dstDir
				return os.WriteFile(filepath.Join(dstDir, "data.db"), []byte("short"), 0o644)
			},
		})
		if err == nil {
			t.Fatal("expected verification error, got nil")
		}
		if !strings.Contains(err.Error(), attemptedDst) {
			t.Errorf("error %q does not name copy folder %q", err.Error(), attemptedDst)
		}
		if _, statErr := os.Stat(attemptedDst); statErr != nil {
			t.Errorf("expected half-written copy %s to remain on disk: %v", attemptedDst, statErr)
		}
		if gotHash := fileSHA256(t, dbPath); gotHash != origHash {
			t.Errorf("original data.db changed after failed verification")
		}
	})

	t.Run("same-size corrupt copied data.db is caught by read-only sqlite check", func(t *testing.T) {
		parent := t.TempDir()
		dataDir := filepath.Join(parent, "pb_data")
		if err := os.MkdirAll(dataDir, 0o755); err != nil {
			t.Fatal(err)
		}
		dbPath := filepath.Join(dataDir, "data.db")
		createTestDB(t, dbPath, []string{"m1.go"})
		srcBytes, err := os.ReadFile(dbPath)
		if err != nil {
			t.Fatal(err)
		}

		var attemptedDst string
		_, err = CopyBeforeMigration(dataDir, Options{
			KnownMigrations: []string{"m1.go", "m2.go"},
			Now:             fixedNow,
			CopyFunc: func(srcDir, dstDir string) error {
				attemptedDst = dstDir
				corrupt := make([]byte, len(srcBytes))
				for i := range corrupt {
					corrupt[i] = 'X'
				}
				return os.WriteFile(filepath.Join(dstDir, "data.db"), corrupt, 0o644)
			},
		})
		if err == nil {
			t.Fatal("expected verification error for corrupt same-size db, got nil")
		}
		if !strings.Contains(err.Error(), attemptedDst) {
			t.Errorf("error %q does not name copy folder %q", err.Error(), attemptedDst)
		}
		if _, statErr := os.Stat(attemptedDst); statErr != nil {
			t.Errorf("expected failed copy %s to remain on disk: %v", attemptedDst, statErr)
		}
	})
}

func TestCopyBeforeMigrationSymlinkFails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation may require elevated privileges on Windows")
	}
	parent := t.TempDir()
	dataDir := filepath.Join(parent, "pb_data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	createTestDB(t, filepath.Join(dataDir, "data.db"), []string{"m1.go"})
	target := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(target, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dataDir, "link.txt")); err != nil {
		t.Fatal(err)
	}

	_, err := CopyBeforeMigration(dataDir, Options{
		KnownMigrations: []string{"m1.go", "m2.go"},
		Now:             fixedNow,
	})
	if err == nil {
		t.Fatal("expected error for symlink inside data folder, got nil")
	}
	wantTarget := filepath.Join(parent, "pb_data-backup-20261221T093000Z-before-m2")
	if !strings.Contains(err.Error(), wantTarget) {
		t.Errorf("error %q does not name copy folder %q", err.Error(), wantTarget)
	}
}

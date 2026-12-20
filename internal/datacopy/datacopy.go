package datacopy

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

const (
	dataDBName    = "data.db"
	backupsDir    = "backups"
	pbTempDirName = ".pb_temp_to_delete"
)

// Result summarizes what CopyBeforeMigration did.
type Result struct {
	Copied       bool
	CopyDir      string
	PendingCount int
	FirstPending string
}

// Options configures CopyBeforeMigration.
type Options struct {
	KnownMigrations []string
	Now             func() time.Time
	CopyFunc        func(srcDir, dstDir string) error
}

// CollectMigrations returns unique migration file names from the given lists, preserving order.
func CollectMigrations(lists ...core.MigrationsList) []string {
	seen := make(map[string]bool)
	var out []string
	for _, list := range lists {
		for _, m := range list.Items() {
			if m == nil || m.File == "" || seen[m.File] {
				continue
			}
			seen[m.File] = true
			out = append(out, m.File)
		}
	}
	return out
}

// MaybeCopy runs CopyBeforeMigration only when enabled is true (DATA_COPY=on).
func MaybeCopy(dataDir string, enabled bool, opts Options) (Result, error) {
	if !enabled {
		return Result{}, nil
	}
	return CopyBeforeMigration(dataDir, opts)
}

// CopyBeforeMigration copies and verifies dataDir to a sibling folder before any pending
// migration runs. It returns Copied=false when data.db does not exist or nothing is pending.
// On any copy or verification error it leaves the destination folder in place and returns
// an error naming that folder and the reason.
func CopyBeforeMigration(dataDir string, opts Options) (Result, error) {
	absDataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return Result{}, fmt.Errorf("resolve data folder %s: %w", dataDir, err)
	}

	dbPath := filepath.Join(absDataDir, dataDBName)
	if _, err := os.Stat(dbPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Result{Copied: false}, nil
		}
		return Result{}, fmt.Errorf("check database in %s: %w", absDataDir, err)
	}

	pending, hasMigrationsTable, err := PendingMigrations(dbPath, opts.KnownMigrations)
	if err != nil {
		return Result{}, fmt.Errorf("read pending migrations from %s: %w", absDataDir, err)
	}
	if len(pending) == 0 {
		return Result{Copied: false}, nil
	}

	srcInfo, err := os.Lstat(absDataDir)
	if err != nil {
		return Result{}, fmt.Errorf("stat data folder %s: %w", absDataDir, err)
	}
	if !srcInfo.IsDir() {
		return Result{}, fmt.Errorf("data path %s is not a directory", absDataDir)
	}

	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	stamp := nowFn().UTC().Format("20060102T150405Z")
	firstMig := strings.TrimSuffix(filepath.Base(pending[0]), ".go")
	parent := filepath.Dir(absDataDir)
	baseName := filepath.Base(absDataDir)
	baseTarget := fmt.Sprintf("%s-backup-%s-before-%s", baseName, stamp, firstMig)

	destDir, err := createSiblingDir(parent, baseTarget, srcInfo.Mode().Perm())
	if err != nil {
		return Result{}, err
	}

	copyFn := opts.CopyFunc
	if copyFn == nil {
		copyFn = copyDir
	}
	if err := copyFn(absDataDir, destDir); err != nil {
		return Result{}, fmt.Errorf("copy data folder to %s: %w", destDir, err)
	}

	if err := verifyCopy(absDataDir, destDir, hasMigrationsTable); err != nil {
		return Result{}, fmt.Errorf("verify copied data folder %s: %w", destDir, err)
	}

	return Result{
		Copied:       true,
		CopyDir:      destDir,
		PendingCount: len(pending),
		FirstPending: pending[0],
	}, nil
}

// PendingMigrations opens dbPath read-only (without modifying data.db, while still reading
// any accompanying -wal file) and returns known migration names absent from _migrations.
// If _migrations does not exist yet, every migration in known is returned as pending.
func PendingMigrations(dbPath string, known []string) ([]string, bool, error) {
	db, err := dbx.Open("sqlite", sqliteReadOnlyURI(dbPath))
	if err != nil {
		return nil, false, fmt.Errorf("open %s read-only: %w", dbPath, err)
	}
	defer db.Close()

	var tableCount int
	if err := db.NewQuery("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = '_migrations'").Row(&tableCount); err != nil {
		return nil, false, fmt.Errorf("check _migrations table in %s: %w", dbPath, err)
	}
	if tableCount == 0 {
		return slices.Clone(known), false, nil
	}

	var applied []string
	if err := db.NewQuery("SELECT file FROM _migrations").Column(&applied); err != nil {
		return nil, true, fmt.Errorf("query _migrations in %s: %w", dbPath, err)
	}

	appliedSet := make(map[string]bool, len(applied))
	for _, name := range applied {
		appliedSet[name] = true
	}

	var pending []string
	for _, name := range known {
		if !appliedSet[name] {
			pending = append(pending, name)
		}
	}
	return pending, true, nil
}

// sqliteReadOnlyURI builds a SQLite URI that opens dbPath strictly read-only while still
// reading uncheckpointed WAL frames (unlike immutable=1, which ignores -wal files).
func sqliteReadOnlyURI(dbPath string) string {
	slash := filepath.ToSlash(dbPath)
	slash = strings.ReplaceAll(slash, "%", "%25")
	slash = strings.ReplaceAll(slash, "?", "%3F")
	slash = strings.ReplaceAll(slash, "#", "%23")
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	return "file:" + slash + "?mode=ro&_pragma=query_only(ON)&_pragma=busy_timeout(5000)"
}

func isExcludedTopLevel(name string) bool {
	return name == backupsDir || name == pbTempDirName
}

func createSiblingDir(parent, baseName string, perm os.FileMode) (string, error) {
	for n := 1; ; n++ {
		name := baseName
		if n > 1 {
			name = fmt.Sprintf("%s-%d", baseName, n)
		}
		cand := filepath.Join(parent, name)
		if _, err := os.Lstat(cand); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("copy data folder to %s: %w", cand, err)
		}
		if err := os.Mkdir(cand, perm); err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			return "", fmt.Errorf("copy data folder to %s: %w", cand, err)
		}
		return cand, nil
	}
}

func copyDir(srcDir, dstDir string) error {
	return copyDirRecursive(srcDir, dstDir, true)
}

func copyDirRecursive(srcDir, dstDir string, isRoot bool) error {
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if isRoot && isExcludedTopLevel(name) {
			continue
		}
		srcPath := filepath.Join(srcDir, name)
		dstPath := filepath.Join(dstDir, name)

		info, err := os.Lstat(srcPath)
		if err != nil {
			return err
		}
		mode := info.Mode()
		switch {
		case mode.IsDir():
			if err := os.Mkdir(dstPath, mode.Perm()); err != nil {
				return err
			}
			if err := copyDirRecursive(srcPath, dstPath, false); err != nil {
				return err
			}
		case mode.IsRegular():
			if err := copyFile(srcPath, dstPath, mode.Perm()); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported non-regular entry %s (%s)", srcPath, mode.Type())
		}
	}
	return nil
}

func copyFile(srcPath, dstPath string, perm os.FileMode) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		return err
	}
	if err := dst.Sync(); err != nil {
		_ = dst.Close()
		return err
	}
	return dst.Close()
}

func verifyCopy(srcDir, dstDir string, hasMigrationsTable bool) error {
	srcFiles, err := collectFiles(srcDir, true)
	if err != nil {
		return fmt.Errorf("scan source %s: %w", srcDir, err)
	}
	dstFiles, err := collectFiles(dstDir, false)
	if err != nil {
		return fmt.Errorf("scan copy %s: %w", dstDir, err)
	}

	if len(srcFiles) != len(dstFiles) {
		return fmt.Errorf("file count mismatch: source has %d, copy has %d", len(srcFiles), len(dstFiles))
	}

	rels := make([]string, 0, len(srcFiles))
	for rel := range srcFiles {
		rels = append(rels, rel)
	}
	sort.Strings(rels)

	for _, rel := range rels {
		dstSize, ok := dstFiles[rel]
		if !ok {
			return fmt.Errorf("missing file in copy: %s", rel)
		}
		if srcFiles[rel] != dstSize {
			return fmt.Errorf("size mismatch for %s: source %d bytes, copy %d bytes", rel, srcFiles[rel], dstSize)
		}
	}

	copiedDB := filepath.Join(dstDir, dataDBName)
	db, err := dbx.Open("sqlite", sqliteReadOnlyURI(copiedDB))
	if err != nil {
		return fmt.Errorf("open copied database read-only: %w", err)
	}
	defer db.Close()

	if hasMigrationsTable {
		var files []string
		if err := db.NewQuery("SELECT file FROM _migrations").Column(&files); err != nil {
			return fmt.Errorf("read _migrations in copied database: %w", err)
		}
	} else {
		var count int
		if err := db.NewQuery("SELECT COUNT(*) FROM sqlite_master").Row(&count); err != nil {
			return fmt.Errorf("read sqlite_master in copied database: %w", err)
		}
	}

	return nil
}

func collectFiles(root string, excludeTopLevel bool) (map[string]int64, error) {
	files := make(map[string]int64)
	if err := walkFiles(root, "", excludeTopLevel, files); err != nil {
		return nil, err
	}
	return files, nil
}

func walkFiles(dir, relPrefix string, isRoot bool, out map[string]int64) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if isRoot && isExcludedTopLevel(name) {
			continue
		}
		fullPath := filepath.Join(dir, name)
		relPath := filepath.Join(relPrefix, name)
		if relPrefix == "" {
			relPath = name
		}

		info, err := os.Lstat(fullPath)
		if err != nil {
			return err
		}
		mode := info.Mode()
		switch {
		case mode.IsDir():
			if err := walkFiles(fullPath, relPath, false, out); err != nil {
				return err
			}
		case mode.IsRegular():
			out[relPath] = info.Size()
		default:
			return fmt.Errorf("unsupported non-regular entry %s (%s)", fullPath, mode.Type())
		}
	}
	return nil
}

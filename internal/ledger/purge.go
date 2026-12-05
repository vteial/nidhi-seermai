package ledger

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
)

const (
	// MinPurgeAge is the minimum retention age allowed for PurgeTrash (1 day).
	MinPurgeAge = 24 * time.Hour

	maxPurgeDays = 36500 // ~100 years, guards against time.Duration int64 overflow
)

// ReasonDurationInvalid indicates an invalid or below-minimum purge-trash duration.
const ReasonDurationInvalid Reason = "duration_invalid"

// ErrDurationInvalid is the sentinel error matched with errors.Is for invalid purge durations.
var ErrDurationInvalid = &Error{Reason: ReasonDurationInvalid}

// PurgeResult summarizes a PurgeTrash invocation.
type PurgeResult struct {
	Cutoff  time.Time
	Matched int
	Deleted int
	DryRun  bool
}

// ParsePurgeDuration parses an integer duration ending in "d" (days) or "h" (hours),
// refusing anything shorter than 1 day (24h).
func ParsePurgeDuration(raw string) (time.Duration, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if len(s) < 2 {
		return 0, &Error{Reason: ReasonDurationInvalid, Detail: raw}
	}

	suffix := s[len(s)-1]
	numStr := s[:len(s)-1]
	for i := 0; i < len(numStr); i++ {
		if numStr[i] < '0' || numStr[i] > '9' {
			return 0, &Error{Reason: ReasonDurationInvalid, Detail: raw}
		}
	}

	n, err := strconv.ParseInt(numStr, 10, 64)
	if err != nil || n <= 0 {
		return 0, &Error{Reason: ReasonDurationInvalid, Detail: raw}
	}

	switch suffix {
	case 'd':
		if n > maxPurgeDays {
			return 0, &Error{Reason: ReasonDurationInvalid, Detail: raw}
		}
		return time.Duration(n) * 24 * time.Hour, nil
	case 'h':
		if n < 24 || n > maxPurgeDays*24 {
			return 0, &Error{Reason: ReasonDurationInvalid, Detail: raw}
		}
		return time.Duration(n) * time.Hour, nil
	default:
		return 0, &Error{Reason: ReasonDurationInvalid, Detail: raw}
	}
}

// PurgeTrash permanently removes trashed entries across all accounts whose deleted_at
// is older than olderThan. When dryRun is true, nothing is deleted and Matched reports
// how many entries would be removed. PocketBase's record deletion handles attached files.
func (s *Service) PurgeTrash(ctx context.Context, olderThan time.Duration, dryRun bool) (PurgeResult, error) {
	if err := ctx.Err(); err != nil {
		return PurgeResult{}, err
	}
	if olderThan < MinPurgeAge {
		return PurgeResult{}, &Error{Reason: ReasonDurationInvalid, Detail: "minimum is 1d (24h)"}
	}

	cutoff := s.now().UTC().Add(-olderThan)
	cutoffDT, err := types.ParseDateTime(cutoff)
	if err != nil {
		return PurgeResult{}, fmt.Errorf("format purge cutoff: %w", err)
	}

	records, err := s.app.FindRecordsByFilter(
		"ledger_entries",
		"deleted_at != '' && deleted_at < {:cutoff}",
		"deleted_at,id",
		0,
		0,
		dbx.Params{"cutoff": cutoffDT.String()},
	)
	if err != nil {
		return PurgeResult{}, fmt.Errorf("find expired trash entries: %w", err)
	}

	eligible := make([]*core.Record, 0, len(records))
	for _, rec := range records {
		if rec.GetString("deleted_at") == "" {
			continue
		}
		eligible = append(eligible, rec)
	}

	if dryRun {
		return PurgeResult{
			Cutoff:  cutoff,
			Matched: len(eligible),
			Deleted: 0,
			DryRun:  true,
		}, nil
	}

	var receiptKeys []string
	deleted := 0
	for _, rec := range eligible {
		if err := ctx.Err(); err != nil {
			return PurgeResult{}, err
		}
		if receipt := rec.GetString("receipt"); receipt != "" {
			receiptKeys = append(receiptKeys, rec.BaseFilesPath()+"/"+receipt)
		}
		if err := s.app.Delete(rec); err != nil {
			return PurgeResult{}, fmt.Errorf("delete trashed entry %s: %w", rec.Id, err)
		}
		deleted++
	}

	if len(receiptKeys) > 0 {
		waitForReceiptCleanup(ctx, s.app, receiptKeys, 2*time.Second)
	}

	return PurgeResult{
		Cutoff:  cutoff,
		Matched: len(eligible),
		Deleted: deleted,
		DryRun:  false,
	}, nil
}

// waitForReceiptCleanup waits briefly for PocketBase's asynchronous post-delete hook
// to finish removing storage files for deleted records without touching storage itself.
func waitForReceiptCleanup(ctx context.Context, app core.App, keys []string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for {
		fsys, err := app.NewFilesystem()
		if err != nil {
			return
		}
		allGone := true
		for _, k := range keys {
			exists, err := fsys.Exists(k)
			if err == nil && exists {
				allGone = false
				break
			}
		}
		_ = fsys.Close()
		if allGone || time.Now().After(deadline) || ctx.Err() != nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

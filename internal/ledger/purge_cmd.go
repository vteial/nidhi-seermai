package ledger

import (
	"fmt"
	"io"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/spf13/cobra"
)

// NewPurgeTrashCommand constructs the `purge-trash` CLI subcommand for operators.
func NewPurgeTrashCommand(app core.App, out io.Writer) *cobra.Command {
	return NewPurgeTrashCommandWithNow(app, out, nil)
}

// NewPurgeTrashCommandWithNow constructs `purge-trash` with an injectable clock for tests.
func NewPurgeTrashCommandWithNow(app core.App, out io.Writer, nowFn func() time.Time) *cobra.Command {
	var olderThanRaw string
	var yes bool

	cmd := &cobra.Command{
		Use:          "purge-trash",
		Short:        "Permanently delete trashed expenses older than a cutoff",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if olderThanRaw == "" {
				return fmt.Errorf("--older-than is required (e.g. --older-than 30d; minimum 1d)")
			}

			dur, err := ParsePurgeDuration(olderThanRaw)
			if err != nil {
				return fmt.Errorf("invalid --older-than %q: use <N>d or <N>h (minimum 1d / 24h)", olderThanRaw)
			}

			if err := app.RunAllMigrations(); err != nil {
				return fmt.Errorf("apply migrations: %w", err)
			}

			svc := New(app, time.UTC).WithNow(nowFn)
			res, err := svc.PurgeTrash(cmd.Context(), dur, !yes)
			if err != nil {
				return err
			}

			w := out
			if w == nil {
				w = cmd.OutOrStdout()
			}
			cutoffLabel := res.Cutoff.UTC().Format(time.RFC3339)

			if res.DryRun {
				_, _ = fmt.Fprintf(w, "Dry run: %d trashed expense(s) deleted before %s would be permanently removed.\n", res.Matched, cutoffLabel)
				if res.Matched > 0 {
					_, _ = fmt.Fprintln(w, "Re-run with --yes to delete them.")
				}
				return nil
			}

			_, _ = fmt.Fprintf(w, "Purged %d trashed expense(s) deleted before %s.\n", res.Deleted, cutoffLabel)
			return nil
		},
	}

	cmd.Flags().StringVar(&olderThanRaw, "older-than", "", "Minimum age in trash before purging (d or h suffix, minimum 1d)")
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm permanent deletion (default is a dry run)")

	return cmd
}

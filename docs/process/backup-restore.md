# Backup and restore (V1)

Two ways to keep a copy of your data. Use the first one for disaster recovery and the second for archiving and reading.

## 1. Copy `pb_data` (the real backup)

`pb_data/` holds the SQLite database, your receipt files and the PocketBase state. Copying it is the only full backup in V1 (NFR-3). Run these commands from the directory holding `pb_data` (or substitute your `PB_DATA_DIR` path):

1. Stop the app (Ctrl+C, or `launchctl bootout` if using [`launchd.md`](launchd.md)).
2. Create the backup folder if needed and copy `pb_data`:

   ```sh
   mkdir -p ~/backups
   cp -r pb_data ~/backups/nidhi-seermai-pb_data-$(date +%F)
   ```

   If a folder for today already exists, give the copy a distinct name (for example `$(date +%F-%H%M%S)`); otherwise `cp -r` copies `pb_data` *inside* the existing backup folder instead of creating a new one.
3. Start the app again.

Stopping first matters: SQLite runs in WAL mode, and a copy taken while the app writes can miss the latest changes.

## 2. The zip (Settings -> Backup)

Settings -> Backup -> Download backup gives `nidhi-seermai-backup-<date>.zip`:

| File | Content |
|---|---|
| `ledger_entries.csv` | Every expense, including the ones in the Trash (`deleted_at` is set for those), with ids, receipt paths, timestamps, `bill_id`, `tags`, `tag_ids` and `paid_due` |
| `categories.csv` | Every category, archived ones included |
| `tags.csv` | Every tag of the account (`id,name,created`) |
| `recurring_bills.csv` | Every recurring bill, deleted ones included |
| `saved_filters.csv` | Every saved filter of the account (`id,name,period,from_date,to_date,category,tag,q,created`) |
| `receipts/<entry id>/<file>` | The receipt files |
| `README.txt` | Short notes |
| `manifest.json` | Format version (`4`), schema version, counts (including `tags`, `bills` and `saved_filters`), size and sha256 of every other file, and any missing receipts |

The zip has no users, passwords, tokens or e-mail addresses. It is **not encrypted** and holds private receipts, so keep it somewhere safe.

### Verify a zip

```sh
unzip nidhi-seermai-backup-2026-12-05.zip -d check
cat check/manifest.json
shasum -a 256 check/ledger_entries.csv check/categories.csv check/tags.csv check/recurring_bills.csv check/saved_filters.csv check/README.txt
# Run only if the backup contains receipts (check/receipts/ is omitted when none exist):
shasum -a 256 check/receipts/*/*
```

Compare each hash and size with the `files` list in `manifest.json`. `counts.entries` should equal the number of data rows in `ledger_entries.csv`. If `missing_receipts` is not empty, those files were not in storage when the backup ran.

## Restore a `pb_data` copy by hand

1. Stop the app (Ctrl+C, or `launchctl bootout` if using [`launchd.md`](launchd.md)).
2. If `pb_data` currently exists, move it aside so the target path does not exist yet:

   ```sh
   mv pb_data pb_data.old
   ```

   (`pb_data` must not already exist before step 3, or `cp -r` will nest the backup inside `pb_data/nidhi-seermai-pb_data-...`.)
3. Copy the backup in:

   ```sh
   cp -r ~/backups/nidhi-seermai-pb_data-2026-12-05 pb_data
   ```

4. Start the app, sign in and open the Ledger. Check the latest entries, Trash, and a receipt. (`just validate` checks the code, not your data.)
5. Delete `pb_data.old` only when you are sure the restored data is right.

## What the zip can and cannot restore in V1

- It cannot be uploaded back. There is no in-app restore or zip import in V1.
- It is the full record of expenses, categories, tags, recurring bills, saved filters and receipts for reading, spreadsheets and archiving. `ledger_entries.csv` includes `bill_id` (linking each paid entry to its bill), `tags` (names joined by `; `), `tag_ids` (ids joined by `; `) and `paid_due` (`YYYY-MM-DD` on payments recorded with a due date, empty otherwise). The zip also includes `tags.csv`, `recurring_bills.csv` (every recurring bill, deleted ones included) and `saved_filters.csv` (`category` and `tag` are stored plain ids). The CSV files can be rebuilt into a database by a script, using `id`, `category_id`, `bill_id` and `tag_ids` to keep links.
- Zips made before format 4 are `format_version` 1 (no bills, no tags, no saved filters), `format_version` 2 (no tags, no saved filters) or `format_version` 3 (no saved filters, no `paid_due`).
- The M6a import (Import / Export) accepts the first five columns (`date,amount,category,payment_method,note`) and optional sixth column (`tags`) of `ledger_entries.csv`, but it creates new entries, brings Trash rows back as normal entries (remove them from the file first if you do not want that), and ignores receipts and ids. It is not a restore.


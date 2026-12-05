# Backup and restore (V1)

Two ways to keep a copy of your data. Use the first one for disaster recovery and the second for archiving and reading.

## 1. Copy `pb_data` (the real backup)

`pb_data/` holds the SQLite database, your receipt files and the PocketBase state. Copying it is the only full backup in V1 (NFR-3).

1. Stop the app (Ctrl+C, or stop the `launchd` job).
2. Copy the folder: `cp -r pb_data ~/backups/oorangadi-pb_data-$(date +%F)`.
3. Start the app again.

Stopping first matters: SQLite runs in WAL mode, and a copy taken while the app writes can miss the latest changes.

## 2. The zip (Settings -> Backup)

Settings -> Backup -> Download backup gives `oorangadi-backup-<date>.zip`:

| File | Content |
|---|---|
| `ledger_entries.csv` | Every expense, including the ones in the Trash (`deleted_at` is set for those), with ids, receipt paths and timestamps |
| `categories.csv` | Every category, archived ones included |
| `receipts/<entry id>/<file>` | The receipt files |
| `README.txt` | Short notes |
| `manifest.json` | Format version, schema version, counts, size and sha256 of every other file, and any missing receipts |

The zip has no users, passwords, tokens or e-mail addresses. It is **not encrypted** and holds private receipts, so keep it somewhere safe.

### Verify a zip

```
unzip oorangadi-backup-2026-12-05.zip -d check
cat check/manifest.json
shasum -a 256 check/ledger_entries.csv check/categories.csv check/README.txt
shasum -a 256 check/receipts/*/*
```

Compare each hash and size with the `files` list in `manifest.json`. `counts.entries` should equal the number of data rows in `ledger_entries.csv`. If `missing_receipts` is not empty, those files were not in storage when the backup ran.

## Restore a `pb_data` copy by hand

1. Stop the app.
2. Move the current folder aside: `mv pb_data pb_data.old`.
3. Copy the backup in: `cp -r ~/backups/oorangadi-pb_data-2026-12-05 pb_data`.
4. Start the app, sign in and open the Ledger. Check the latest entries and a receipt. (`just validate` checks the code, not your data.)
5. Delete `pb_data.old` only when you are sure the restored data is right.

## What the zip can and cannot restore in V1

- It cannot be uploaded back. There is no in-app restore or zip import in V1.
- It is the full record of expenses, categories and receipts for reading, spreadsheets and archiving. The CSV files can be rebuilt into a database by a script, using `id` and `category_id` to keep links.
- The M6a import (Import / Export) accepts the first five columns (`date,amount,category,payment_method,note`) of `ledger_entries.csv`, but it creates new entries, brings Trash rows back as normal entries (remove them from the file first if you do not want that), and ignores receipts and ids. It is not a restore.

M7 reviews this runbook before the release.

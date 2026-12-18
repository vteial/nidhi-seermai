# Backup and restore (V1)

Three ways to keep a copy of your data. Use the first and the third for disaster recovery and the second for archiving and reading. On the iMac the third runs by itself ([Scheduled backups and the iCloud Drive copy](#3-scheduled-backups-and-the-icloud-drive-copy)).

## 1. Copy `pb_data` (the real backup)

`pb_data/` holds the SQLite database, your receipt files and the PocketBase state. Copying it is a full backup (NFR-3); the PocketBase backup zip in section 3 is the other. The copies that `just deploy`, `just deploy-backup` and `rename-home` make leave out `data/backups` (the folder of PocketBase backup zips, which have their own copy); a plain `cp -r pb_data` takes it along. Run these commands from the directory holding `pb_data` (or substitute your `PB_DATA_DIR` path):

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
| `ledger_entries.csv` | Every expense, including the ones in the Trash (`deleted_at` is set for those), with ids, receipt paths, timestamps, `bill_id`, `tags`, `tag_ids`, `paid_due`, `project` (the name) and `project_id` |
| `categories.csv` | Every category, archived ones included (`id,name,archived,created,monthly_budget_minor`; `monthly_budget_minor` is the monthly budget in paise, or empty when the category has none) |
| `tags.csv` | Every tag of the account (`id,name,created`) |
| `recurring_bills.csv` | Every recurring bill, deleted ones included, with `project_id` (the bill's default project) and `tags` (the bill's default tags, names joined by `; `, formula-safe, empty when none) as its last column |
| `projects.csv` | Every project of the account, closed ones included (`id,name,start,end,budget_minor,status,created`; `start` and `end` are `YYYY-MM-DD` or empty, `budget_minor` is paise or empty, `status` is `open` or `closed`) |
| `saved_filters.csv` | Every saved filter of the account (`id,name,period,from_date,to_date,category,tag,q,created,min_amount_minor,max_amount_minor`; `min_amount_minor` and `max_amount_minor` are paise, or empty when not set) |
| `receipts/<entry id>/<file>` | The receipt files |
| `README.txt` | Short notes |
| `manifest.json` | Format version (`7`), schema version, counts (including `tags`, `bills`, `projects` and `saved_filters`), size and sha256 of every other file, and any missing receipts |

The zip has no users, passwords, tokens or e-mail addresses. It is **not encrypted** and holds private receipts, so keep it somewhere safe.

### Verify a zip

```sh
unzip nidhi-seermai-backup-2026-12-05.zip -d check
cat check/manifest.json
shasum -a 256 check/ledger_entries.csv check/categories.csv check/tags.csv check/recurring_bills.csv check/projects.csv check/saved_filters.csv check/README.txt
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

## 3. Scheduled backups and the iCloud Drive copy

PocketBase can make a full backup zip of the data on a schedule (OOR-040, spec decision 47). The zip holds `data.db` and `auxiliary.db` (and `storage/` when receipts exist), so it restores everything: users, entries, receipts, settings. A script then copies the newest zip to iCloud Drive, so a copy exists off the iMac disk. This is separate from the Settings zip in section 2, which has no restore.

### Set the schedule (owner, once)

Open the admin screen `/_/` (on the iMac: `https://nidhi-seermai.tail1a4155.ts.net/_/`), then Settings, Backups:

| Setting | Value |
|---|---|
| Cron | `30 5 * * *` |
| Max backups to keep | `7` |
| S3 storage | off |

Why `30 5`: PocketBase runs its cron in **UTC** (`tools/cron` sets `time.UTC`, checked in v0.40.6), not in the iMac's time zone. 05:30 UTC is 11:00 IST. The iMac must be awake then; a run that is missed while it sleeps is not made up later. "Backup now" on the same screen makes a zip at once.

### Where the files are

- PocketBase writes the zips to `~/prod-home/nidhi-seermai/data/backups`. Scheduled ones are named `@auto_pb_backup_<timestamp>.zip`, manual ones `pb_backup_<timestamp>.zip`. A `.attrs` file next to each zip is PocketBase's own and is not copied.
- `scripts/offsite-backup.sh` (run by a launchd agent at 11:30 and 18:30 local time, installed with `bash scripts/deploy.sh offsite-install`, see [deploy.md](deploy.md#offsite-backup-copy-imac-only)) copies the newest zip to `~/Library/Mobile Documents/com~apple~CloudDocs/Nidhi Seermai Backups`. It copies to a `.partial` name, checks size and SHA-256, then renames, so iCloud never uploads half a file. It keeps the newest 14 `*pb_backup_*.zip` files there and deletes nothing else.
- It fails loudly: if iCloud Drive is not set up, the copy does not verify, or the newest zip is older than 36 hours, it ends with `FAILED` and a reason.

### How to check it

- `just deploy-status` (iMac) prints an `offsite:` line from `run/OFFSITE`: `ok <time> <file> <12 hex of the sha256> <bytes>` with the age of the last run, or `FAILED <time> <reason>`, or `never ran`. The log is `~/prod-home/_shared/logs/nidhi-seermai/offsite.log`.
- By hand: open the iCloud Drive folder "Nidhi Seermai Backups" in Finder. A file shows a cloud icon until it has uploaded.

### Restore from a backup zip

Rehearsed on 2026-12-12 on a throwaway server (80 seeded entries; the restored server showed the same 80 and the user signed in). The owner repeats it once on MacBook staging after the merge (smoke row 294).

1. Get the zip. From the iCloud folder in Finder (click the cloud icon first if the file is not downloaded), or from `data/backups`. Put it somewhere simple, for example `~/Downloads/restore.zip`.
2. Stop the app. Staging: Ctrl+C in its terminal, or `just deploy-stop`. Private: `just deploy-stop`.
3. Move the data aside, make a new empty one, unzip the backup into it:

   ```sh
   PH=~/prod-home/nidhi-seermai
   mv "$PH/data" "$PH/data.aside"
   mkdir "$PH/data"
   unzip -q ~/Downloads/restore.zip -d "$PH/data"
   ls -A "$PH/data"        # expect auxiliary.db and data.db (and storage/ if there are receipts)
   ```

4. Start the app. Staging: `"$PH/run/start.sh"` (foreground, Ctrl+C stops it). Private: `launchctl bootstrap gui/$(id -u) ~/prod-home/_shared/launchd/local.nidhi-seermai.plist`.
5. Check: `just deploy-status`, sign in, open the Ledger, look at the newest entries, the Trash and one receipt. The restored `data/backups` is empty; the old zips are in `data.aside/backups`. Check Settings, Backups in `/_/` for the schedule.
6. Delete `data.aside` only when you are sure the restored data is right.

The exact commands of the rehearsal (a scratch folder outside the repo, the fake `.env.smoke` credentials, two servers on ports 8291 and 8292):

```sh
# server A: fresh data dir, seeded, then a backup through the API
env -i HOME="$HOME" PATH=/usr/bin:/bin ADMIN_EMAIL=... ADMIN_PASSWORD=... USER_EMAIL=... USER_PASSWORD=... \
    PORT=8291 BIND=127.0.0.1 PB_DATA_DIR="$S/dataA" "$S/nidhi-seermai" &
python3 scripts/smoke-seed.py --base http://127.0.0.1:8291 --user-email "$USER_EMAIL" --user-password "$USER_PASSWORD"
ATOK=$(curl -fsS -X POST http://127.0.0.1:8291/api/collections/_superusers/auth-with-password \
    -H 'Content-Type: application/json' -d '{"identity":"<admin email>","password":"<admin password>"}' | python3 -c 'import sys,json; print(json.load(sys.stdin)["token"])')
curl -fsS -X POST http://127.0.0.1:8291/api/backups -H "Authorization: Bearer $ATOK" \
    -H 'Content-Type: application/json' -d '{"name":"rehearsal.zip"}'      # HTTP 204; the zip is in dataA/backups
# stop A, move its data aside, unzip into a new empty data dir, start server B on it
mkdir "$S/offsite-copy"; cp -p "$S/dataA/backups/rehearsal.zip" "$S/offsite-copy/"    # the zip copied out
kill -TERM <pid of A>
mv "$S/dataA" "$S/dataA.aside"; mkdir "$S/dataB"; unzip -q "$S/offsite-copy/rehearsal.zip" -d "$S/dataB"
env -i ... PORT=8292 BIND=127.0.0.1 PB_DATA_DIR="$S/dataB" "$S/nidhi-seermai" &
# sign in on B (POST /api/collections/users/auth-with-password) and read /api/collections/ledger_entries/records: totalItems 80, as on A
```

### What is not protected

The zip is not encrypted by the app; iCloud's own protection applies. iCloud Drive must be signed in on the iMac. With "Optimize Mac Storage" on, macOS may keep only a cloud copy of old files in that folder.

## What the Settings zip (section 2) can and cannot restore in V1

- It cannot be uploaded back. There is no in-app restore or zip import in V1.
- It is the full record of expenses, categories, tags, recurring bills, projects, saved filters and receipts for reading, spreadsheets and archiving. `ledger_entries.csv` includes `bill_id` (linking each paid entry to its bill), `tags` (names joined by `; `), `tag_ids` (ids joined by `; `) `paid_due` (`YYYY-MM-DD` on payments recorded with a due date, empty otherwise), `project` (the project name, formula-safe) and `project_id`; trashed entries keep their project. The zip also includes `tags.csv`, `recurring_bills.csv` (every recurring bill, deleted ones included, with a `project_id` column and a last `tags` column holding the default tags), `projects.csv` and `saved_filters.csv` (`category` and `tag` are stored plain ids). The CSV files can be rebuilt into a database by a script, using `id`, `category_id`, `bill_id`, `tag_ids` and `project_id` to keep links.
- Zips made before format 7 have no `min_amount_minor` or `max_amount_minor` columns in `saved_filters.csv` (saved filters had no amount then). Zips made before format 6 have no `monthly_budget_minor` column in `categories.csv` (formats up to 5; the four earlier columns are the same). Bills carried no default tags before v1.9.0, so a `recurring_bills.csv` without the `tags` column (any zip made before it) means the bills had none; the format number stayed 6. Zips made before format 5 are `format_version` 1 (no bills, no tags, no saved filters), `format_version` 2 (no tags, no saved filters), `format_version` 3 (no saved filters, no `paid_due`) or `format_version` 4 (no projects: no `projects.csv`, no `project` or `project_id` columns).
- The M6a import (Import / Export) accepts the first five columns (`date,amount,category,payment_method,note`), the optional sixth column (`tags`) and the optional seventh column (`project`, the project name) of `ledger_entries.csv`. A project name is matched to your projects ignoring capitals: an open project is linked, a closed project makes the row an error, and a name that does not exist yet is created, open with no dates and no budget, when you confirm the import (one project per distinct name, in the same transaction as the entries, so nothing is created if the import fails). The import never reopens a project and never sets dates or a budget. It creates new entries, brings Trash rows back as normal entries (remove them from the file first if you do not want that), and ignores receipts and ids. It is not a restore.


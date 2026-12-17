[↑ Back to Docs Index](../README.md)

# Run Nidhi Seermai on your own Macs (`just deploy`)

Two Macs, one script (`scripts/deploy.sh`). Git origin is the only thing they share. Each Mac has its own `~/prod-home` and its own data.

| Mac | Role | Command | Port | How it runs |
|---|---|---|---|---|
| MacBook | **staging** and ad-hoc testing | `just deploy staging [ref]` | 8190 | Background child with terminal logs and Test-account seeding. Ctrl+C or `just deploy-stop` stops it. Placeholder credentials allowed with a warning. |
| iMac | **private prod**, reached over the tailnet | `just deploy private [ref]` | 9090 | `launchd` agent `local.nidhi-seermai`. Real credentials required. |

`BIND` is always `127.0.0.1`. `start.sh` forces it, whatever `env/.env` says.

The manual alternative to the managed setup is [launchd.md](launchd.md).

## First-time setup

On each Mac:

1. Clone the repo to `~/dev-home/personal/nidhi-seermai` (the deploy script reads `git` from that checkout and never edits its files).
2. Install Go (at least the version in `go.mod`), `git`, `just` and `curl`.
3. Run `just deploy-check`. It prints the machine, its role and whether each target is allowed.

**MacBook (staging):** `just deploy staging`. It builds `origin/main`, creates `env/.env` with placeholder credentials (warning) plus the staging Test account (`test-user-1@nidhi.invalid` / `passpass`), starts the app in the background with logs on the terminal, seeds `test-user-1` once `/healthz` answers, and waits until you press Ctrl+C or run `just deploy-stop`. Open `http://127.0.0.1:8190/`.

**iMac (private):**

1. `just deploy private`. It builds the latest annotated tag, creates `~/prod-home/nidhi-seermai/env/.env`, and **stops** because the credentials are placeholders.
2. Edit `~/prod-home/nidhi-seermai/env/.env`: set `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `USER_EMAIL`, `USER_PASSWORD` (passwords at least 8 characters). Optionally add `TEST_USER_EMAIL` and `TEST_USER_PASSWORD` (see [Credentials](#credentials) and [test-accounts.md](test-accounts.md)). The script refuses to go on while the file contains `.invalid` (except on `TEST_USER_EMAIL`) or `change-me`. These values are used on the first start only; once the superuser and users exist they are ignored.
3. `just deploy private` again. It starts the agent, polls `/healthz` for up to 30 seconds, and (when both `TEST_USER_*` keys are set) seeds the Test account once if it has no entries.
4. Symlink the plist once, so the agent starts at login (the script never touches `~/Library/LaunchAgents`):
   ```sh
   ln -s ~/prod-home/_shared/launchd/local.nidhi-seermai.plist ~/Library/LaunchAgents/local.nidhi-seermai.plist
   ```
5. Do the Tailscale steps below by hand.

## The machine guard

The first thing every `just deploy*` command does, before it creates any folder and also under `--dry-run`, is decide this machine's role:

1. If `~/prod-home/_shared/machine-role` exists, its single word (`staging` or `private`) is the role. Anything else in that file is refused.
2. Otherwise `sysctl -n hw.model`: a name starting with `iMac` is `private`, one starting with `MacBook` is `staging`.
3. Otherwise the script refuses and prints how to create the role file.

A target that differs from the role exits with code 2 and a message that names the machine (`scutil --get LocalHostName` and `hw.model`), the role, how it was decided and what to run instead. There is no override flag. `deploy-status`, `deploy-stop`, `deploy-logs` and `deploy-backup` use the same role, so they only ever touch their own environment.

To change a machine's role, edit the role file by hand:

```sh
mkdir -p ~/prod-home/_shared && echo private > ~/prod-home/_shared/machine-role
```

## Layout

Created only where missing. `_shared` is also used by arivagam-lab; the script never touches other apps' files.

```text
~/prod-home/nidhi-seermai/app/      detached git worktree of this repo at the deployed ref
~/prod-home/nidhi-seermai/data/     PB_DATA_DIR (the real data)
~/prod-home/nidhi-seermai/env/.env  ports and first-run credentials, mode 600
~/prod-home/nidhi-seermai/data/backups/     PocketBase's own backup zips (set up in the admin screen; not copied by deploy)
~/prod-home/nidhi-seermai/run/      nidhi-seermai, nidhi-seermai.prev, start.sh, DEPLOYED, nidhi-seermai.pid, OFFSITE (private)
~/prod-home/_shared/launchd/    local.nidhi-seermai.plist, local.nidhi-seermai.offsite.plist (private only)
~/prod-home/_shared/backups/nidhi-seermai/   pb_data-<UTC>-<ref> copies (without data/backups)
~/prod-home/_shared/logs/nidhi-seermai/      stdout.log, stderr.log, offsite.log, offsite.out.log, offsite.err.log (private)
~/prod-home/_shared/machine-role         optional role file
```

`run/DEPLOYED` holds `ref`, short `sha`, UTC `time` and `target`.

## Recipes

| Recipe | What it does |
|---|---|
| `just deploy staging [ref]` | Any branch, tag, commit or `pull/<N>/head`. Default: current `origin/main`. |
| `just deploy private [ref]` | Default: the latest annotated `vX.Y.Z` tag reachable from `origin/main`. Also accepts an explicit such tag, or `main`, which deploys the fetched `origin/main` (your local `main` branch is not consulted). Refuses any other ref, and a tag whose `AppVersion` (in `internal/ui/render.go`) differs from the tag. |
| `... --dry-run` | Runs the guard and read-only checks, prints the steps, writes nothing (no fetch, no folders). |
| `just deploy-check` | Hostname, `hw.model`, role and how it was decided, prod-home path, which targets are allowed, whether the app is running. |
| `just deploy-status` | Role, `run/DEPLOYED`, `/healthz`, and whether the listener on the port is our binary. Private also prints an `offsite:` line (the last iCloud Drive copy: `ok ...`, `FAILED ...` or `never ran`). |
| `just deploy-stop` | Private: `launchctl bootout`. Staging: stops the recorded background process (from `just deploy staging`). |
| `just deploy-logs` | Private: `tail -F` both logs. Staging: logs go to the terminal. |
| `just deploy-backup` | Verified copy of `data/` to `_shared/backups/nidhi-seermai/pb_data-<UTC>-manual`, without `data/backups` (the file count and bytes are compared without it). Private stops the agent first and restarts it. Staging needs the app stopped. |
| `just test-reseed <staging\|private> [--dry-run]` | Wipes and re-seeds **only** the Test account (`test-user-1`) on the running app. Runs the machine guard, prints `--plan` (Test and other-account counts), requires typing `staging` or `private` at a terminal, deletes only Test records, checks other accounts are untouched, and runs `scripts/smoke-seed.py`. Takes no backup (only invented Test data changes). |
| `bash scripts/deploy.sh offsite-install [--dry-run]` | Private only. Writes `_shared/launchd/local.nidhi-seermai.offsite.plist` (the iCloud Drive copy at 11:30 and 18:30) and prints the hand steps and the undo. Runs no `launchctl`. Not a `just` recipe. See [Offsite backup copy (iMac only)](#offsite-backup-copy-imac-only). |
| `bash scripts/deploy.sh rename-home [--dry-run]` | One-time move from the old Oorangadi names (v1.6.0). Not a `just` recipe. See [Renaming from Oorangadi (v1.6.0)](#renaming-from-oorangadi-v160). |

Deploy steps, in order: guard; preconditions (bash, git, Go at least the `go.mod` version, free port or our own binary, disk for a backup); fetch (tags too) and `git -C app checkout --detach <ref>`; build to `run/nidhi-seermai.new` (under 40 MB); create `env/.env` on first run (and append the staging `TEST_USER_*` keys on staging) and validate credentials before stopping; stop the app and back up `data/` (without `data/backups`); swap the binary (old one becomes `nidhi-seermai.prev`); start (private: launchd + health check + seed; staging: background `start.sh` + health check + seed + wait with `INT`/`TERM` forwarded to the app); print next steps. Any failure before the stop step leaves the running app alone. If the backup fails, the app stays **stopped** until you decide; nothing is deleted. Backups are never deleted automatically; the script warns when there are more than 20.

Test-account seeding after `/healthz` (`seed_test_account`) runs `scripts/smoke-seed.py --if-empty` when both `TEST_USER_*` keys are set. It skips when the Test account already has entries, when the keys are absent, or when an older ref lacks `--if-empty`, and on any seeding failure it logs a warning and returns 0 so seeding **never fails a deploy** and **never stops the app**.

`start.sh` starts the binary with a clean environment (`env -i`): only `HOME`, `PATH` and the keys `PORT`, `AUTH_MODE`, `APP_TZ`, `AI_MODE`, `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `USER_EMAIL`, `USER_PASSWORD`, `TEST_USER_EMAIL`, `TEST_USER_PASSWORD` from `env/.env`, plus a forced `BIND=127.0.0.1` and `PB_DATA_DIR`. The repo's dev `.env` (which `just` loads), `GOFLAGS` and any other variable from your shell do not reach the app. The plist holds no credentials.

## Credentials

`env/.env` holds four required first-run values (`ADMIN_EMAIL`, `ADMIN_PASSWORD`, `USER_EMAIL`, `USER_PASSWORD`) and two optional Test-account values (`TEST_USER_EMAIL`, `TEST_USER_PASSWORD`). Passwords need 8 characters or more. The file is mode 600 and never goes into git. The app reads these values **only while the corresponding user does not exist** (`internal/seed/seed.go`); once the superuser, main user, or Test user exists, editing `env/.env` changes nothing for that user. So set them **before the first start**, and treat the file afterwards as a record, not a control.

**Test account keys (`TEST_USER_EMAIL`, `TEST_USER_PASSWORD`):**

- **Staging (MacBook):** `deploy.sh` adds these automatically when creating `env/.env`, and appends them once to an existing `env/.env` that has neither active key:
  ```sh
  # Test account (NS-087): seeded after each deploy. passpass is for staging only.
  TEST_USER_EMAIL=test-user-1@nidhi.invalid
  TEST_USER_PASSWORD=passpass
  ```
- **Private (iMac):** optional; `deploy.sh` never writes these keys to a private `env/.env` (when absent, step 9 prints a one-line hint). To enable the Test account on private, add these two lines to `~/prod-home/nidhi-seermai/env/.env` by hand (with a real password, never `passpass`):
  ```sh
  TEST_USER_EMAIL=test-user-1@nidhi.invalid
  TEST_USER_PASSWORD=<real-password-at-least-8-chars>
  ```
- **Refusal rules (checked in step 5 before stopping the running app):**
  - Only one of `TEST_USER_EMAIL` / `TEST_USER_PASSWORD` is set.
  - `TEST_USER_EMAIL` equals `USER_EMAIL` or `ADMIN_EMAIL` (case-insensitive).
  - `TEST_USER_PASSWORD` has fewer than 8 characters.
  - On `private`, `TEST_USER_PASSWORD` equals `passpass`.
  - Placeholders: `.invalid` is allowed on `TEST_USER_EMAIL` only; `change-me` anywhere (including `TEST_USER_PASSWORD`) and `.invalid` on any other key are still refused on `private`.
- **Privacy note:** On `private`, the Test account shares the SQLite database with the real ledger, so its invented entries appear in whole-database copies (the verified copy each deploy takes, PocketBase's scheduled backups and the offsite iCloud copy). The Settings backup zip is scoped to the signed-in account, so the owner's own zip never includes Test data.

**Refreshing Test data (`just test-reseed`):** Run `just test-reseed staging` or `just test-reseed private` against a running app when relative dates ("due soon", "this month") go stale. It enforces the machine guard, prints `--plan` (Test and other-account counts), requires typing `staging` or `private` at a terminal, deletes only Test account data (never `users` or `accounts`), verifies all other accounts are untouched, and re-runs `scripts/smoke-seed.py`. No backup is taken because only invented Test data changes.

**Set them before the first start:**

- **Private (iMac):** the first `just deploy private` creates `env/.env` and stops. Edit it, then run the command again. The script refuses to start while the file contains `.invalid` (outside `TEST_USER_EMAIL`) or `change-me`.
- **Staging (MacBook):** the first `just deploy staging` creates `env/.env` (with the staging Test keys) and **starts at once** with the placeholder values (`user@example.invalid` and `change-me-user-pass`), which is fine for throwaway staging. To use real values instead, create the file first: `mkdir -p ~/prod-home/nidhi-seermai/env`, copy `.env.example` there as `.env`, edit it, `chmod 600` it, then run `just deploy staging`.

**Change them after the first start** (the app must be running for the first method; the data keeps the new values, and the backup covers them):

1. **App user (email or password):** open `http://127.0.0.1:<port>/_/` (staging 8190; private 9090, or the tailnet URL plus `/_/`), sign in as the admin, open the `users` collection, edit the record, set the new email, password and password confirm, and save. The old password stops working at once. (Verified through the REST API on a throwaway database.)
2. **Admin password:** stop the app, then run the PocketBase command against the data folder, for example `~/prod-home/nidhi-seermai/run/nidhi-seermai superuser upsert admin@yourmail.example 'new-password' --dir=$HOME/prod-home/nidhi-seermai/data`, and start the app again. (Verified on a throwaway database.)
3. **Start over (staging only):** `just deploy-stop`, move `~/prod-home/nidhi-seermai/data` aside (or delete it if you do not need it), edit `env/.env`, and run `just deploy staging`. This makes a new empty database. Never do this on private without a backup.

Do not keep real passwords anywhere else in the repo, in chat or in the plist. For private, pick a password you would use on a phone over the tailnet, because the sign-in limit (5 wrong attempts in 15 minutes) protects it.

## Rollback

Done by hand; migrations only move forward.

1. `just deploy-stop`
2. Restore the data copy that the deploy printed (`_shared/backups/nidhi-seermai/pb_data-...`): move `data/` aside and copy the backup to `data/`.
3. Put `run/nidhi-seermai.prev` back as `run/nidhi-seermai`, or run `just deploy private <previous tag>`.
4. Start it again (`launchctl bootstrap gui/$(id -u) ~/prod-home/_shared/launchd/local.nidhi-seermai.plist`, or `just deploy private <previous tag>`).

If the new version did not migrate (the backup equals the live data), `just deploy private <previous tag>` alone is enough. Restore steps for a backup are also in [backup-restore.md](backup-restore.md).

## Renaming from Oorangadi (v1.6.0)

> **Completed (2026-12-13):** The rename is now complete on both the MacBook (staging) and the iMac (private). The v1.6.0 text below describes the historical one-time migration steps, not something to redo.

Before v1.6.0 the app was called Oorangadi and its deploy names were `~/prod-home/oorangadi`, `_shared/backups/oorangadi`, `_shared/logs/oorangadi`, the `launchd` label `local.oorangadi`, the binary `run/oorangadi`, the Tailscale Service `svc:oorangadi` and the `OORANGADI_*` variables. v1.6.0 uses the Nidhi Seermai names everywhere in this guide. An existing install moves once, with `bash scripts/deploy.sh rename-home`. It is a `deploy.sh` subcommand, not a `just` recipe, and it takes `--dry-run`. The owner runs it on each Mac; agents never do.

**Order: the MacBook (staging) first, then the iMac (private).** Do the iMac only after staging worked.

**Outage windows.** MacBook: from the Ctrl+C in step 1 until `just deploy staging main` has started the app in step 4 (a few minutes: a data copy and a build). iMac: from `rename-home` (it boots the agent out) until `just deploy private v1.6.0` reports `healthz: ok` in step 4, and the tailnet URL `https://nidhi-seermai.tail1a4155.ts.net/` does not exist until step 5 is approved. The old URL points at nothing between `rename-home` and the deploy, and it should work again after the deploy only because the old Service still forwards to port 9090 (so remove `svc:oorangadi` last, step 6).

**What `rename-home` refuses** (one message, nothing changed): the old home `~/prod-home/oorangadi` is absent ("nothing to rename"); the new home `~/prod-home/nidhi-seermai` already exists ("already renamed or half-done; look before you retry"); the old binary still listens on this machine's port after the private agent was booted out (on staging: press Ctrl+C in the staging terminal, then run again); any other process listens on the port. It never kills a process. The same machine guard as `deploy` applies. A second run refuses at the first check because the old home is gone.

**What it does, in order:** checks the above and the free disk; private only: `launchctl bootout gui/<uid>/local.oorangadi` and waits for the port; makes a verified copy of the old `data/` to `_shared/backups/nidhi-seermai/pb_data-<UTC>-manual`; moves the app home, the backups (merged into the new backups folder, never overwriting a name) and the logs; removes the old `app/` worktree (`git worktree remove --force`, no `prune`; the next deploy re-creates it); renames `run/oorangadi`, `.prev` and `.pid`; deletes the old `run/start.sh`; private only: removes the old plist and writes the new one. `env/.env` and the credentials are kept as they are. It does not touch `~/Library/LaunchAgents`, and it runs no `tailscale` command. If a move fails it stops and prints the moves done and the `mv` that undoes each.

The steps, each with its undo:

1. **Stop the app.** Private: nothing to do, `rename-home` boots the agent out. Staging: press Ctrl+C in the staging terminal.
   Undo: start it again the way you started it (private: `launchctl bootstrap gui/$(id -u) ~/prod-home/_shared/launchd/local.oorangadi.plist`, staging: `just deploy staging`), as long as step 2 has not run.
2. **`bash scripts/deploy.sh rename-home --dry-run`**, read the output, then **`bash scripts/deploy.sh rename-home`**.
   Undo: run the printed `mv` lines in reverse (new home to old home, new backups entries to the old backups folder, new logs to the old logs folder). The verified data copy stays in `_shared/backups/nidhi-seermai` either way. After a full run with no failure, the reverse is: `mv ~/prod-home/nidhi-seermai ~/prod-home/oorangadi`, `mv ~/prod-home/_shared/backups/nidhi-seermai ~/prod-home/_shared/backups/oorangadi`, `mv ~/prod-home/_shared/logs/nidhi-seermai ~/prod-home/_shared/logs/oorangadi`, then put back the old `run/` file names and the old plist by hand (they were renamed or deleted inside the moved home).
3. **Replace the LaunchAgents symlink (private).** `rm ~/Library/LaunchAgents/local.oorangadi.plist`, then `ln -s ~/prod-home/_shared/launchd/local.nidhi-seermai.plist ~/Library/LaunchAgents/local.nidhi-seermai.plist`.
   Undo: remove the new symlink and re-add the old one (`ln -s ~/prod-home/_shared/launchd/local.oorangadi.plist ~/Library/LaunchAgents/local.oorangadi.plist`, which needs the old plist from the undo of step 2).
4. **Deploy.** iMac: `just deploy private v1.6.0`. MacBook: `just deploy staging main`. Then `just deploy-status`: expect the path `~/prod-home/nidhi-seermai` and `healthz: ok`.
   Undo (not rehearsed; the owner rehearses it on the MacBook before the iMac move):
   a. Stop the app (`just deploy-stop`) and reverse the `rename-home` moves with the `mv` lines it printed.
   b. `git worktree add ../nidhi-seermai-v150 v1.5.0`, then from that folder run `bash scripts/deploy.sh deploy private v1.5.0` (MacBook: `bash scripts/deploy.sh deploy staging v1.5.0`).
   c. `git worktree remove ../nidhi-seermai-v150`.
5. **New Tailscale Service (private).** Define `nidhi-seermai` (endpoint `tcp:443`) in the admin console, run `tailscale serve --service=svc:nidhi-seermai --https=443 127.0.0.1:9090` by hand, and approve the host (Services, nidhi-seermai, Service hosts). Check `https://nidhi-seermai.tail1a4155.ts.net/`.
   Undo: remove the new Service host in the admin console and stop advertising it (`tailscale serve --help` for the exact `off` syntax of your version).
6. **Remove `svc:oorangadi` last**, once the new URL works. Never before.
   Undo: re-create it with the old command, `tailscale serve --service=svc:oorangadi --https=443 127.0.0.1:9090`, and approve it again.
7. **Phone and tablet.** Remove and re-add the installed app (new name, icon and URL), and tell the MyHome chat the new private URL.

## Offsite backup copy (iMac only)

PocketBase makes a backup zip on a schedule in `data/backups`. `scripts/offsite-backup.sh` copies the newest zip to the iCloud Drive folder `Nidhi Seermai Backups`, verified (size and SHA-256), and keeps the newest 14 there (OOR-040, spec decision 47). Background, check and restore: [backup-restore.md](backup-restore.md#3-scheduled-backups-and-the-icloud-drive-copy). The owner does all of this by hand; agents never run `offsite-install`, `launchctl` or the script against the real home.

Do the steps in this order. Each has its undo.

1. **Set the PocketBase schedule.** Admin `/_/`, Settings, Backups: Cron `30 5 * * *` (UTC, so 11:00 IST), Max backups to keep `7`, S3 off. Press "Backup now" once; a zip appears in `~/prod-home/nidhi-seermai/data/backups`.
   Undo: clear the Cron field and save. Delete the zips in `data/backups` by hand if you want them gone.
2. **Deploy a ref that has the script:** `just deploy private v1.6.0` (or the later tag). The agent runs the script of the deployed ref, from `~/prod-home/nidhi-seermai/app/scripts/`.
   Undo: the normal [Rollback](#rollback).
3. **Write the plist:** `bash scripts/deploy.sh offsite-install --dry-run`, read it, then `bash scripts/deploy.sh offsite-install`. It writes `~/prod-home/_shared/launchd/local.nidhi-seermai.offsite.plist` (label `local.nidhi-seermai.offsite`; `/bin/bash` on the deployed script; 11:30 and 18:30 local time, two chances because the script is idempotent and the iMac may sleep; `RunAtLoad` off; logs `offsite.out.log` and `offsite.err.log`). It prints the steps below and runs none of them. It refuses on the MacBook.
   Undo: `rm ~/prod-home/_shared/launchd/local.nidhi-seermai.offsite.plist`.
4. **Symlink and bootstrap:**

   ```sh
   ln -s ~/prod-home/_shared/launchd/local.nidhi-seermai.offsite.plist ~/Library/LaunchAgents/local.nidhi-seermai.offsite.plist
   launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/local.nidhi-seermai.offsite.plist
   ```

   Undo: `launchctl bootout gui/$(id -u)/local.nidhi-seermai.offsite`, then `rm ~/Library/LaunchAgents/local.nidhi-seermai.offsite.plist`.
5. **First run by hand, in Terminal:** `bash ~/prod-home/nidhi-seermai/app/scripts/offsite-backup.sh`. macOS shows "bash wants to access files in your iCloud Drive": choose **Allow**. Then `just deploy-status`: the `offsite:` line says `ok`, and the zip is in the iCloud Drive folder "Nidhi Seermai Backups".
   Undo: delete the folder `Nidhi Seermai Backups` in Finder. To take the permission back, System Settings, Privacy & Security, Files and Folders (or Full Disk Access), and switch bash off.
6. **If a scheduled run later fails** with a permission error in `~/prod-home/_shared/logs/nidhi-seermai/offsite.err.log` (the agent has its own permission record; the Terminal one may not apply), the fallback is Full Disk Access for `/bin/bash`: System Settings, Privacy & Security, Full Disk Access, `+`, press Cmd+Shift+G, type `/bin/bash`, add it and switch it on. It lets every bash script run from launchd read protected folders, so use it only if needed.
   Undo: switch `/bin/bash` off (or remove it with `-`) in the same list.
7. **Monthly habit.** Run `just deploy-status` and read the `offsite:` line (`ok` with a recent age), and open the iCloud Drive folder: the newest zip should be from the last day or two.

What the script does on each run: copies the newest zip (`*.zip`, by modification time) to `<name>.partial`, checks size and SHA-256, renames it, then keeps the newest 14 files matching `*pb_backup_*.zip` there (it deletes nothing else, never folders, never the source). If the zip is already there and verifies, it only refreshes the status. A newest zip older than 36 hours is still copied but ends as `FAILED newest backup is stale (N h)`. The status is the one line in `run/OFFSITE` (and `offsite.log`). Exit codes: 0 ok, 2 refused or setup problem (not the private role, no iCloud Drive), 3 no or stale backup, 4 copy or verify failed. It uses no network.

What is **not** protected:

- The zip is not encrypted by the app. iCloud's own protection applies.
- iCloud must be signed in on the iMac, with iCloud Drive on. If it is not, the script fails with "iCloud Drive is not set up for this user" and never creates those folders itself.
- With "Optimize Mac Storage", macOS may keep only a cloud copy of old files in that folder. Restoring one means downloading it first (click the cloud icon in Finder).
- Between two PocketBase backups (one a day) new entries are only in the live data, and in the copy made at the next deploy.

## Tailscale (by hand; the script never runs it)

Tailnet-only access to the iMac, as a Tailscale Service (spec decision 35). The URL is `https://nidhi-seermai.tail1a4155.ts.net/`.

One-time setup, by hand:

1. **Tag the iMac.** In the admin console, Access controls, JSON editor, add `"tagOwners": { "tag:server": [] }` and save. Then Machines, the iMac's `...` menu, Edit tags, apply `tag:server`. This replaces the machine's user identity; the policy must still allow your devices to reach it (an allow-all policy does).
2. **Define the Service.** Network, Services, Define a Service: name `nidhi-seermai`, endpoint `tcp:443`.
3. **Advertise it on the iMac** (check `tailscale serve --help` for the syntax of your version):
   ```sh
   tailscale serve --service=svc:nidhi-seermai --https=443 127.0.0.1:9090
   tailscale serve status
   ```
4. **Approve the host** in the admin console (Services, nidhi-seermai, Service hosts).

Tailscale 1.86 or later is needed (the iMac ran 1.104.5 when this was set up).

- **Never run `tailscale funnel`.** It publishes the app to the internet.
- Keep `BIND=127.0.0.1`.
- The Service has its own hostname, so Nidhi Seermai and arivagam-lab (443 and 8443 on the machine's own name) do not share a browser origin.
- Retired: the old `tailscale serve --bg --https=10000 9090` mount. Remove it by hand with `tailscale serve --https=10000 off` (check `tailscale serve --help`), then `tailscale serve status`.
- If the Service does not work, undo it by removing the Service host in the admin console and the tag from Edit tags. Do not guess; ask the owner.

## Known limits

1. **Sign-in lockout is shared.** Behind `tailscale serve` the login limiter sees `127.0.0.1` for every request, so 5 wrong passwords from any tailnet device lock sign-in for 15 minutes for everyone (`internal/ui/ratelimit.go` ignores proxy headers by design).
2. **Cookies no longer cross over.** Nidhi Seermai has its own hostname (`nidhi-seermai.tail1a4155.ts.net`), so its cookies are not sent to arivagam-lab.
3. **Verified behind the Service (2026-12-07, owner):** the `Secure` flag is set, sign-in gives no 403, and adding an expense and uploading a receipt work from a Mac and an iPad Mini. A second deploy made a second backup (owner saw one backup folder per deploy on 2026-12-08). The reboot test of the launchd agent is still not done.
4. `git tag` existence is checked in your local clone after `git fetch --tags origin`; the script does not query the remote a second time.

## Testing the script

`bash scripts/deploy-selftest.sh` (by hand, not in `just gates`) clones the repo into a temp folder, uses a temp prod home, fake machine models and a stub binary, and skips `launchctl`. It picks two free local ports and exports `NIDHI_SEERMAI_TEST_STAGING_PORT` and `NIDHI_SEERMAI_TEST_PRIVATE_PORT`, so it no longer needs ports 8190 or 9090 to be free (only the extra busy-9090 independence test is skipped if 9090 is already held).

The self-test also covers `rename-home` for both roles (dry run, real run, the refusals, and the old `OORANGADI_*` variables being refused with the new name). It shims `launchctl` and `tailscale` and fails if either is called. An old `OORANGADI_*` variable in the environment makes `deploy.sh` stop with a message naming the new variable; it is never read as a fallback.

It also covers the `data/backups` exclusion of the deploy, `deploy-backup` and `rename-home` copies, `scripts/offsite-backup.sh` (a temp `HOME` with a fake iCloud Drive folder and a temp prod home: good copy, idempotent second run, missing iCloud Drive, staging refusal, no or stale zip, retention, no `.partial`, `--dry-run`, usage), `offsite-install` and the `offsite:` status line. It never touches the real iCloud folder.

Test hooks (`NIDHI_SEERMAI_FAKE_HW_MODEL`, `NIDHI_SEERMAI_FAKE_HOSTNAME`, `NIDHI_SEERMAI_SKIP_LAUNCHD`, `NIDHI_SEERMAI_TEST_NO_EXEC`, `NIDHI_SEERMAI_TEST_PRIVATE_PORT`, `NIDHI_SEERMAI_TEST_STAGING_PORT`, `NIDHI_SEERMAI_TEST_CONFIRM_REPLY`) are honoured only when `NIDHI_SEERMAI_PROD_HOME` is a plain folder path (no `//`, `/./` or `..`) whose physical path, with symlinks resolved, lies under the system temp directory (`$TMPDIR`, `/tmp` or `/private/tmp`) and is not the real `~/prod-home`. An alias of the real folder (a symlink, or a trailing slash) is treated as the real folder, and the hooks are ignored with a warning. Values with `//`, `/./` or `..` are refused.

Process ownership ("is the listener our binary?") compares the listener's executable path, read from the kernel's text mapping with `lsof -a -p <pid> -d txt`, with `ps -o comm=` as a fallback. It does not parse `ps -o command=`, which depends on argv and on what `ps` is allowed to show.

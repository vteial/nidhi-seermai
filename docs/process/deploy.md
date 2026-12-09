[↑ Back to Docs Index](../README.md)

# Run Oorangadi on your own Macs (`just deploy`)

Two Macs, one script (`scripts/deploy.sh`). Git origin is the only thing they share. Each Mac has its own `~/prod-home` and its own data.

| Mac | Role | Command | Port | How it runs |
|---|---|---|---|---|
| MacBook | **staging** and ad-hoc testing | `just deploy staging [ref]` | 8190 | Foreground. Ctrl+C stops it. Placeholder credentials allowed with a warning. |
| iMac | **private prod**, reached over the tailnet | `just deploy private [ref]` | 9090 | `launchd` agent `local.oorangadi`. Real credentials required. |

`BIND` is always `127.0.0.1`. `start.sh` forces it, whatever `env/.env` says.

The manual alternative to the managed setup is [launchd.md](launchd.md).

## First-time setup

On each Mac:

1. Clone the repo to `~/dev-home/personal/oorangadi` (the deploy script reads `git` from that checkout and never edits its files).
2. Install Go (at least the version in `go.mod`), `git`, `just` and `curl`.
3. Run `just deploy-check`. It prints the machine, its role and whether each target is allowed.

**MacBook (staging):** `just deploy staging`. It builds `origin/main`, creates `env/.env` with placeholder credentials (warning), and runs in the foreground at `http://127.0.0.1:8190/`.

**iMac (private):**

1. `just deploy private`. It builds the latest annotated tag, creates `~/prod-home/oorangadi/env/.env`, and **stops** because the credentials are placeholders.
2. Edit `~/prod-home/oorangadi/env/.env`: set `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `USER_EMAIL`, `USER_PASSWORD` (passwords at least 8 characters). The script refuses to go on while the file contains `.invalid` or `change-me`. These values are used on the first start only; once the superuser and app user exist they are ignored.
3. `just deploy private` again. It starts the agent and polls `/healthz` for up to 30 seconds.
4. Symlink the plist once, so the agent starts at login (the script never touches `~/Library/LaunchAgents`):
   ```sh
   ln -s ~/prod-home/_shared/launchd/local.oorangadi.plist ~/Library/LaunchAgents/local.oorangadi.plist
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
~/prod-home/oorangadi/app/      detached git worktree of this repo at the deployed ref
~/prod-home/oorangadi/data/     PB_DATA_DIR (the real data)
~/prod-home/oorangadi/env/.env  ports and first-run credentials, mode 600
~/prod-home/oorangadi/run/      oorangadi, oorangadi.prev, start.sh, DEPLOYED, oorangadi.pid
~/prod-home/_shared/launchd/    local.oorangadi.plist (private only)
~/prod-home/_shared/backups/oorangadi/   pb_data-<UTC>-<ref> copies
~/prod-home/_shared/logs/oorangadi/      stdout.log, stderr.log (private)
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
| `just deploy-status` | Role, `run/DEPLOYED`, `/healthz`, and whether the listener on the port is our binary. |
| `just deploy-stop` | Private: `launchctl bootout`. Staging: stops the recorded background process, or says it runs in the foreground. |
| `just deploy-logs` | Private: `tail -F` both logs. Staging: logs go to the terminal. |
| `just deploy-backup` | Verified copy of `data/` to `_shared/backups/oorangadi/pb_data-<UTC>-manual`. Private stops the agent first and restarts it. Staging needs the app stopped. |

Deploy steps, in order: guard; preconditions (bash, git, Go at least the `go.mod` version, free port or our own binary, disk for a backup); fetch (tags too) and `git -C app checkout --detach <ref>`; build to `run/oorangadi.new` (under 40 MB); create `env/.env` on first run; stop the app and back up `data/`; swap the binary (old one becomes `oorangadi.prev`); start; print next steps. Any failure before the stop step leaves the running app alone. If the backup fails, the app stays **stopped** until you decide; nothing is deleted. Backups are never deleted automatically; the script warns when there are more than 20.

`start.sh` starts the binary with a clean environment (`env -i`): only `HOME`, `PATH` and the keys `PORT`, `AUTH_MODE`, `APP_TZ`, `AI_MODE`, `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `USER_EMAIL`, `USER_PASSWORD` from `env/.env`, plus a forced `BIND=127.0.0.1` and `PB_DATA_DIR`. The repo's dev `.env` (which `just` loads), `GOFLAGS` and any other variable from your shell do not reach the app. The plist holds no credentials.

## Credentials

`env/.env` holds four first-run values: `ADMIN_EMAIL` and `ADMIN_PASSWORD` (the PocketBase admin at `/_/`) and `USER_EMAIL` and `USER_PASSWORD` (the login you use in the app). Passwords need 8 characters or more. The file is mode 600 and never goes into git. The app reads these values **only while no user exists** (`internal/seed/seed.go`); once the database has a superuser and an app user, editing `env/.env` changes nothing. So set them **before the first start**, and treat the file afterwards as a record, not a control.

**Set them before the first start:**

- **Private (iMac):** the first `just deploy private` creates `env/.env` and stops. Edit it, then run the command again. The script refuses to start while the file contains `.invalid` or `change-me`.
- **Staging (MacBook):** the first `just deploy staging` creates `env/.env` and **starts at once** with the placeholder values (`user@example.invalid` and `change-me-user-pass`), which is fine for throwaway staging. To use real values instead, create the file first: `mkdir -p ~/prod-home/oorangadi/env`, copy `.env.example` there as `.env`, edit it, `chmod 600` it, then run `just deploy staging`.

**Change them after the first start** (the app must be running for the first method; the data keeps the new values, and the backup covers them):

1. **App user (email or password):** open `http://127.0.0.1:<port>/_/` (staging 8190; private 9090, or the tailnet URL plus `/_/`), sign in as the admin, open the `users` collection, edit the record, set the new email, password and password confirm, and save. The old password stops working at once. (Verified through the REST API on a throwaway database.)
2. **Admin password:** stop the app, then run the PocketBase command against the data folder, for example `~/prod-home/oorangadi/run/oorangadi superuser upsert admin@yourmail.example 'new-password' --dir=$HOME/prod-home/oorangadi/data`, and start the app again. (Verified on a throwaway database.)
3. **Start over (staging only):** `just deploy-stop`, move `~/prod-home/oorangadi/data` aside (or delete it if you do not need it), edit `env/.env`, and run `just deploy staging`. This makes a new empty database. Never do this on private without a backup.

Do not keep real passwords anywhere else in the repo, in chat or in the plist. For private, pick a password you would use on a phone over the tailnet, because the sign-in limit (5 wrong attempts in 15 minutes) protects it.

## Rollback

Done by hand; migrations only move forward.

1. `just deploy-stop`
2. Restore the data copy that the deploy printed (`_shared/backups/oorangadi/pb_data-...`): move `data/` aside and copy the backup to `data/`.
3. Put `run/oorangadi.prev` back as `run/oorangadi`, or run `just deploy private <previous tag>`.
4. Start it again (`launchctl bootstrap gui/$(id -u) ~/prod-home/_shared/launchd/local.oorangadi.plist`, or `just deploy private <previous tag>`).

If the new version did not migrate (the backup equals the live data), `just deploy private <previous tag>` alone is enough. Restore steps for a backup are also in [backup-restore.md](backup-restore.md).

## Tailscale (by hand; the script never runs it)

Tailnet-only access to the iMac, as a Tailscale Service (spec decision 35). The URL is `https://oorangadi.tail1a4155.ts.net/`.

One-time setup, by hand:

1. **Tag the iMac.** In the admin console, Access controls, JSON editor, add `"tagOwners": { "tag:server": [] }` and save. Then Machines, the iMac's `...` menu, Edit tags, apply `tag:server`. This replaces the machine's user identity; the policy must still allow your devices to reach it (an allow-all policy does).
2. **Define the Service.** Network, Services, Define a Service: name `oorangadi`, endpoint `tcp:443`.
3. **Advertise it on the iMac** (check `tailscale serve --help` for the syntax of your version):
   ```sh
   tailscale serve --service=svc:oorangadi --https=443 127.0.0.1:9090
   tailscale serve status
   ```
4. **Approve the host** in the admin console (Services, oorangadi, Service hosts).

Tailscale 1.86 or later is needed (the iMac ran 1.104.5 when this was set up).

- **Never run `tailscale funnel`.** It publishes the app to the internet.
- Keep `BIND=127.0.0.1`.
- The Service has its own hostname, so Oorangadi and arivagam-lab (443 and 8443 on the machine's own name) do not share a browser origin.
- Retired: the old `tailscale serve --bg --https=10000 9090` mount. Remove it by hand with `tailscale serve --https=10000 off` (check `tailscale serve --help`), then `tailscale serve status`.
- If the Service does not work, undo it by removing the Service host in the admin console and the tag from Edit tags. Do not guess; ask the owner.

## Known limits

1. **Sign-in lockout is shared.** Behind `tailscale serve` the login limiter sees `127.0.0.1` for every request, so 5 wrong passwords from any tailnet device lock sign-in for 15 minutes for everyone (`internal/ui/ratelimit.go` ignores proxy headers by design).
2. **Cookies no longer cross over.** Oorangadi has its own hostname (`oorangadi.tail1a4155.ts.net`), so its cookies are not sent to arivagam-lab.
3. **Verified behind the Service (2026-12-07, owner):** the `Secure` flag is set, sign-in gives no 403, and adding an expense and uploading a receipt work from a Mac and an iPad Mini. A second deploy made a second backup (owner saw one backup folder per deploy on 2026-12-08). The reboot test of the launchd agent is still not done.
4. `git tag` existence is checked in your local clone after `git fetch --tags origin`; the script does not query the remote a second time.

## Testing the script

`bash scripts/deploy-selftest.sh` (by hand, not in `just gates`) clones the repo into a temp folder, uses a temp prod home, fake machine models and a stub binary, and skips `launchctl`. It picks two free local ports and exports `OORANGADI_TEST_STAGING_PORT` and `OORANGADI_TEST_PRIVATE_PORT`, so it no longer needs ports 8190 or 9090 to be free (only the extra busy-9090 independence test is skipped if 9090 is already held).

Test hooks (`OORANGADI_FAKE_HW_MODEL`, `OORANGADI_FAKE_HOSTNAME`, `OORANGADI_SKIP_LAUNCHD`, `OORANGADI_TEST_NO_EXEC`, `OORANGADI_TEST_PRIVATE_PORT`, `OORANGADI_TEST_STAGING_PORT`) are honoured only when `OORANGADI_PROD_HOME` is a plain folder path (no `//`, `/./` or `..`) whose physical path, with symlinks resolved, lies under the system temp directory (`$TMPDIR`, `/tmp` or `/private/tmp`) and is not the real `~/prod-home`. An alias of the real folder (a symlink, or a trailing slash) is treated as the real folder, and the hooks are ignored with a warning. Values with `//`, `/./` or `..` are refused.

Process ownership ("is the listener our binary?") compares the listener's executable path, read from the kernel's text mapping with `lsof -a -p <pid> -d txt`, with `ps -o comm=` as a fallback. It does not parse `ps -o command=`, which depends on argv and on what `ps` is allowed to show.

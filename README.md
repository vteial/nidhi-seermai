# Nidhi Seermai

A handy, local-first money/stock app that grows into a sellable small-shop manager.

**Roadmap:** V1 Expenses → V2 Shop → V3 Multi-user Shop.

**Stack (locked):** PocketBase (as a Go framework) + Go + htmx — one binary, SQLite, login required. V2 retires htmx and adds SvelteKit *or* Flutter against PocketBase's JSON API. Supabase dropped.

## Navigate

| What | Where |
|------|-------|
| **V1 requirements (authoritative spec)** | [`docs/product/V1-REQUIREMENTS.md`](docs/product/V1-REQUIREMENTS.md) |
| **All docs (grouped by purpose)** | [`docs/README.md`](docs/README.md) |
| **Session / decision state (resume here)** | [`RESUME.md`](RESUME.md) |

## Status
V1 is released as `v1.0.0`; V1.x as `v1.1.0` (recurring bills and the Dashboard), `v1.2.0` (bill history, screen-reader labels, the deploy tooling), `v1.3.0` (receipt photos resized on upload, a receipt viewer dialog, the Blades CSS base), `v1.4.0` (tags), `v1.5.0` (Ledger date range and saved filters, undo a payment, a Summary trend chart, backup format 4, the Parchment theme with a header theme switch), `v1.6.0` (the rename to Nidhi Seermai with a new logo, an in-app confirmation dialog, Recent by last added or edited, visible focus rings, versioned asset URLs, scheduled backups with an iCloud Drive copy) `v1.7.0` (the app shell with a left column, top bar and account panel, a floating Add button, one page header and card layout, and a range-first Ledger with quick-picks and a date sort) `v1.8.0` (Projects with a budget and a detail page, a Ledger Project filter, totals by tag on Summary, a default project for a bill, CSV and backup format 5 with projects), `v1.9.0` (a monthly budget per category, By project and Open projects cards, a quick-add `~project` token, Duplicate an entry, default tags on a bill, form drafts kept between pages, the year on every row date, a sticky Ledger header, backup format 6), `v1.10.0` (separate empty and seeded Test accounts, Duplicate on Add's Recent list, the year on Ledger day headings and Bills due dates, Export CSV in the Ledger result header, a Min and Max amount filter carried by saved filters, the Ledger filter draft, Summary by date range with scaled budgets and a day/week/month chart, By tag overflow and tag delete wording fixes, backup format 7), `v1.11.0` (Settings, theme icons, Sign out and version at the foot of the left column with the Account panel removed, Your name on Settings, the four-row Trash card and Delete permanently, the four-row Ledger and Recent card with the Receipt chip, the five-row Bills card, and the Summary range form with an Applied filter section), `v1.12.0` (compact Ledger, Recent and Bills cards and a shorter left column footer, the next due date shown once on the bill detail page, and a calculator with a tape on the amount fields, with the arithmetic in Go), and `v1.13.0` (an optional `nidhi-seermai.env` file beside the program, a verified copy of the data folder before a migration, a Change password card in Settings, a first-run guide, and a release workflow that builds Mac and Windows archives for friends and family; touch tablets get 44 px card buttons and the calculator announces the amount it sets). Current state and next steps: [`RESUME.md`](RESUME.md). Build history: [`docs/process/build-plan.md`](docs/process/build-plan.md). Decisions: the spec's §11.
## Run on your machines
`just deploy staging` (MacBook) and `just deploy private` (iMac, under launchd) build a ref into `~/prod-home/nidhi-seermai/`, back up the data and start the app. A machine guard refuses the wrong target. Setup, backups, rollback and the Tailscale steps: [`docs/process/deploy.md`](docs/process/deploy.md). `just run` below stays the development run.
## Run locally

### Prerequisites

- Go (at least the version declared in `go.mod`)
- [`just`](https://github.com/casey/just) (optional; see `AGENTS.md` for plain commands without `just`)

### Quickstart

1. Check dependencies, create `.env` from `.env.example`, and download Go modules:

   ```sh
   just setup
   ```

2. Edit `.env` to set your local first-run credentials (`ADMIN_EMAIL`, `ADMIN_PASSWORD`, `USER_EMAIL`, `USER_PASSWORD`) and any overrides (`PORT`, `BIND`, `PB_DATA_DIR`, `AUTH_MODE`, `APP_TZ`, `AI_MODE`). Once the superuser and app user exist, credential vars are ignored on subsequent starts.

3. Run all gates and hygiene checks:

   ```sh
   just validate
   ```

4. Build and start the server (`.env` is loaded automatically):

   ```sh
   just run
   ```

5. Open `http://127.0.0.1:8090/` and sign in with the `USER_EMAIL` and `USER_PASSWORD` from your local `.env` (or check `http://127.0.0.1:8090/healthz` for `200 OK` and `{"status":"ok"}`).

6. Run an isolated end-to-end smoke check on a spare port (`8099`) with a temporary data directory:

   ```sh
   just smoke
   ```

7. To test a PR or branch in an isolated worktree, see [`docs/process/smoke-test.md`](docs/process/smoke-test.md) (`just try <PR|branch|main>`).

## Maintenance

### Purging old trash entries

Soft-deleted expenses stay in **More → Trash** until purged (`FR-S3`). You can also delete one trashed entry permanently from the Trash page. To inspect and permanently remove trashed items older than a retention period (for example 30 days):

```sh
# Dry run (default — prints the matching count without deleting anything):
./bin/nidhi-seermai purge-trash --older-than 30d

# Permanently delete trashed expenses deleted more than 30 days ago:
./bin/nidhi-seermai purge-trash --older-than 30d --yes
```

- `--older-than` accepts whole integers with `d` (days) or `h` (hours) suffixes, with a minimum of `1d` (`24h`).
- Use `PB_DATA_DIR=/path/to/pb_data` or PocketBase's `--dir /path/to/pb_data` flag to target a specific data directory.
- Active (non-deleted) rows are never touched. Any attached receipt files on purged rows are cleaned up by PocketBase automatically.

## Name and logo

The code is AGPL-3.0, but the name "Nidhi Seermai", the subtitle, the tagline and the logo are not licensed for forks. (Oorangadi is now a separate shop project.)
A fork must use its own name, tagline and logo. See [`NOTICE`](NOTICE).

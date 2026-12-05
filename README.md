# Oorangadi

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

Planning. V1 requirements drafted; locked decisions in the spec's §11, open brainstorm items in §12. No code yet.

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

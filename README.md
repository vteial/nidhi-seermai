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

- Go 1.22+ (matches the version declared in `go.mod`)
- [`just`](https://github.com/casey/just) (optional; every recipe can also be run as plain Go commands)

### Start the server

Copy `.env.example` or export any overrides you want (`PORT`, `BIND`, `PB_DATA_DIR`, `AUTH_MODE`, `APP_TZ`, `AI_MODE`).

On first run against a fresh `PB_DATA_DIR`, set the bootstrap credentials so Oorangadi creates the PocketBase superuser (for `/_/`) and the separate app user (linked to the seeded `Personal` account and 10 default categories). Once created, these variables are ignored on subsequent starts:

```sh
export ADMIN_EMAIL="admin@example.invalid"
export ADMIN_PASSWORD="change-me-admin-pass"
export USER_EMAIL="user@example.invalid"
export USER_PASSWORD="change-me-user-pass"
just run
```

Without `just`:

```sh
go build -o bin/oorangadi ./cmd/server
./bin/oorangadi
```

Open `http://127.0.0.1:8090/healthz` (or run `curl -s -i http://127.0.0.1:8090/healthz`) to verify the server responds with `200 OK` and `{"status":"ok"}`.

### Run the gates

```sh
just gates
```

Without `just`, run the four commands directly in order:

```sh
test -z "$(gofmt -l .)"
go vet ./...
go test ./...
go build ./cmd/server
```


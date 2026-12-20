# AGENTS.md — Nidhi Seermai

Entry point for agents and humans. Product contract: `docs/product/V1-REQUIREMENTS.md`. Build order: `docs/process/build-plan.md`. Cross-machine resume state: `RESUME.md`. This file covers how work is done.

## Roles

| Role | Primary | Secondary (break-glass) |
| --- | --- | --- |
| **Owner** (Agni Eialarasu) | decides scope, holds the merge gate, tags releases | — |
| **Operator** | Kiro Crew | Kiro Cloud / Kiro Web |
| **Executor** | Antigravity Cloud | Antigravity IDE, Kiro IDE, Kiro Web |

- The Operator writes the spec slice and brief for each item, reviews PRs, and records decisions. It never merges, never pushes `main` for code, never tags.
- The Executor builds one milestone per PR against the spec. It never re-scopes and never edits the spec in a feature PR.
- Secondary surfaces are used only when the primary is unavailable. All state lives in git; no surface carries memory the repo lacks.
- **Trial (owner, 2026-12-19):** Kiro Bot is tried as a second Operator, and VS Code with GitHub Copilot as an additional Executor. Neither changes a rule above. One Operator per item at a time: two surfaces never brief, review or write the same item or file. The owner records the outcome of the trial here when it ends.
- `gh` must be signed in as `vteial` in every environment.

## Process

- One item = one branch = one PR. Branches: `feat/<id>-<slug>`, `fix/...`, `docs/...`. Items use ids `NS-nnn` from NS-041 (decision 44; earlier items keep `OOR-nnn`); milestones are `M0`..`M7` in `docs/process/build-plan.md`.
- Briefs live in chat, never in the repo. A brief names the spec sections, the Definition of Done and the files the PR may touch. The format, the Operator's pre-flight and review checklists and the common mistakes are in `docs/process/brief-template.md`; every Operator surface follows it.
- Push by explicit branch name. Never force-push over another agent's work; fetch and rebase.
- Review: the Operator runs the gates in a clean worktree and gives a verdict in chat: `READY` or a numbered fix list. No PR comments under the owner's account unless asked.
- UI changes need the owner's local check (`just run`); reply "all fine" or the item number. Passing tests do not replace a human look at the rendered page.
- The owner merges in the browser (squash). Delete a branch only after `gh pr view <n>` reads `MERGED`.
- Tick the milestone in `docs/process/build-plan.md` inside the same PR that completes it. There is no tidy PR.
- `docs/process/smoke-test.md` is the owner's manual smoke plan, run on demand. A PR that changes UI or money behaviour adds or edits its rows in the same PR.
- `main` is protected by a ruleset: every change, docs-only included, goes through a PR. Docs-only PRs may be merged as soon as they open, provided no open PR owns the same file.
- While a release tag is pending, nothing merges to `main`.
- Releases: the owner tags, never an agent. The Release workflow builds and attaches the archives and `SHA256SUMS` to a draft pre-release; the owner publishes it in the browser. Agents never publish a Release. The steps are in `docs/process/release.md`.

## Gates (same as CI)

`just gates` = `gofmt` check, `go vet ./...`, `go test ./...`, `go build ./cmd/server`. CI runs the same four plain commands (no `just`) and nothing else, with one exception: a pull request whose changed files are all documentation (`docs/**`, `README.md`, `RESUME.md`, `AGENTS.md`, but not `docs/product/TAMIL-APPROVAL.md`, which a Go test reads) skips the four commands, and the `gates` check still reports success. Every push to `main` and every other pull request runs all four. The rule is `scripts/ci-docs-only.sh`; run `bash scripts/ci-docs-only.sh --selftest` after changing it, and add any other file that a test starts reading to its exception. Environments without `just` run the four commands directly. Go at least the version in `go.mod` is required; the Executor verifies the toolchain first and reports if it is missing.

`just validate` = `gates` + hygiene checks (no tracked `pb_data/`, `bin/`, or `.env*` other than `.env.example`; `go mod verify`; `.invalid` TLD for test/fixture emails).

### Environments without `just`

| Recipe | Underlying command(s) |
| --- | --- |
| `just setup` | Verify `go`, `git`, `gh` (warn unless the active `gh` account is `vteial`); `cp -n .env.example .env`; `go mod download` |
| `just build` | `go build -o bin/nidhi-seermai ./cmd/server` |
| `just run` | `go build -o bin/nidhi-seermai ./cmd/server && ./bin/nidhi-seermai` (export `.env` vars first if needed) |
| `just test` | `go test ./...` |
| `just fmt` | `gofmt -w .` |
| `just fmt-check` | `test -z "$(gofmt -l .)"` |
| `just vet` | `go vet ./...` |
| `just tidy` | `go mod tidy` |
| `just gates` | `test -z "$(gofmt -l .)" && go vet ./... && go test ./... && go build ./cmd/server` |
| `just validate` | Run `gates`, then check `git ls-files pb_data bin` and tracked `.env*` (except `.env.example` and `.env.smoke`) are empty, run `go mod verify`, and verify emails in `.env.example` / `.env.smoke` / tests / fixtures / `scripts/*.py` / `docs/process/smoke-test.md` use `.invalid`. Final step: if the gitignored `_my_works` link exists, run `python3 _my_works/design/check_tokens.py internal/web/static/app.css` (Parchment drift check); without the link print `PARCHMENT CHECK SKIPPED` and pass. Not part of `gates`, CI or `release-check` |
| `just smoke` | Build `./bin/nidhi-seermai`, start with `PORT=8099 BIND=127.0.0.1 PB_DATA_DIR=$(mktemp -d)` and fake `.invalid` creds, curl `/healthz` for HTTP 200, then stop process and remove temp dir |
| `just try <ref> [port]` | Validate ref; `git fetch origin pull/<N>/head` (digits) or `git fetch origin <branch>`; `git worktree add --detach ../nidhi-seermai-try-<slug> FETCH_HEAD`; `(cd <worktree> && go build -o bin/nidhi-seermai ./cmd/server)`; read `ADMIN_*`, `USER_*`, `TEST_USER_*` from `.env.smoke`; check port free; start server in background, poll `/healthz` up to 30s, seed `test-user-1` with `scripts/smoke-seed.py --if-empty` (keep server running with a warning if seeding fails), print banner showing both accounts, `wait` on server and stop it cleanly on `INT`/`TERM`/`EXIT` |
| `just try-seed [port] [flags]` | `python3 scripts/smoke-seed.py --base http://127.0.0.1:<port> <flags>` — authenticates as the Test user (via `--user-email`/`--user-password`, `NS_SEED_*`, or `TEST_USER_*` in `.env.smoke`/`.env`; never falls back to `USER_EMAIL`), creates 61 recent ledger entries (3 soft-deleted) plus financial-year history entries (`History: ...`, 4 per month from April of the previous financial year up to the month before `m2`), 13 recurring bills (overdue, due soon, the 7-day boundary, upcoming, one-time, paused, settled, one soft-deleted, and Phone with 14 payments for the history page's Load more), paid entries linked to bills (a third Rent payment is in the Trash), an archived category with entries, 3 projects (an open one with a budget and 8 expenses, a closed one, an open one with no budget) with the Internet bill's default project and default tags, and a monthly budget on 3 categories (about 50%, 85% and 115% of this month's spending in each). Refuses if the account already has entries, bills, projects or a category budget (`--if-empty` exits 0 without writing when entries already exist). Flags need an explicit port: `just try-seed 8091 --bills-only` adds only the bill data to a database seeded before the bills existed, `just try-seed 8091 --projects-only` adds only the project data (refuses if the account has projects), `just try-seed 8091 --budgets-only` adds only the three category budgets (about 50%, 85% and 115% of this month's spending; refuses if any category already has a budget), and `--force` seeds anyway (`just try-seed --bills-only` without the port fails) |
| `just try-list` | `git worktree list --porcelain` filtered to basenames starting with `nidhi-seermai-try-`; prints path, short SHA, and whether `pb_data` exists |
| `just try-clean [ref]` | With ref: `git worktree remove --force ../nidhi-seermai-try-<slug>` (refuses if server process is running from that path). Without ref: removes all registered `nidhi-seermai-try-*` worktrees in the repo parent that are not currently running |
| `just release-check <vX.Y.Z>` | Fail unless on a clean `main` equal to `origin/main`, the tag is unused, `AppVersion` in `internal/ui/render.go` matches, `validate` and `smoke` pass and the binary is under 40 MB. Then print, never run, the `git tag -a` and `git push origin <tag>` commands |
| `just release-verify <vX.Y.Z>` | After the owner tags: the tag is on origin and in `main`'s history, `AppVersion` at the tag matches, CI `gates` passed for that commit, and a clean build from the tag works. For `v1.13.0` and later, also checks the GitHub Release (notes if absent or still a draft; fails if published without exactly the three archives and `SHA256SUMS`). Read-only |
| `just deploy <staging\|private> [ref] [--dry-run]` | `bash scripts/deploy.sh deploy <target> [ref] [--dry-run]` (machine guard first; full steps in `docs/process/deploy.md`) |
| `just deploy-check` | `bash scripts/deploy.sh check` |
| `just deploy-status` | `bash scripts/deploy.sh status` |
| `just deploy-stop` | `bash scripts/deploy.sh stop` |
| `just deploy-logs` | `bash scripts/deploy.sh logs` |
| `just deploy-backup` | `bash scripts/deploy.sh backup` |
| `just test-reseed <staging\|private> [--dry-run]` | `bash scripts/deploy.sh test-reseed <target> [--dry-run]` (machine guard first; prints `--plan`, asks to type the target name at a terminal, wipes ONLY the Test account and runs `scripts/smoke-seed.py`; takes no backup) |
| `just vuln` | `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` |
| `just reset-data` | Confirm and run `rm -rf ./pb_data` from repo root |
| `just clean` | `rm -rf bin` |

## Deploy machines

- MacBook = staging (`just deploy staging`). iMac = private prod (`just deploy private`). The role comes from `~/prod-home/_shared/machine-role` or the Mac model; the script refuses the wrong target. See `docs/process/deploy.md`.
- Agents never run `deploy private`, `just test-reseed private`, `launchctl` or `tailscale`, and never touch `~/prod-home` or `~/Library/LaunchAgents`. They test deploy changes only with `NIDHI_SEERMAI_PROD_HOME` set to a temp folder and `--dry-run` or `scripts/deploy-selftest.sh`.
- `scripts/deploy-selftest.sh` is run by hand; it is not part of `just gates`, CI or `just validate`.

## Tooling (Node)

- V1 is Go only. No `package.json`, lockfile or `node_modules` is ever committed to this repo.
- Throwaway Node tools, such as Playwright for screenshots, live in a scratch directory **outside the repo** and use **pnpm** only (the Homebrew formula on the owner's Mac). Install with `pnpm add playwright-core` in that directory; run one-off tools with `pnpm dlx <tool>`, not `npx`.
- Never run `npm`, `npx` or `yarn`. Never use `--force`. Never install globally (`-g`) without the owner's approval. If a step seems to need npm, stop and report it.
- Reuse the Playwright browsers already cached on the machine; do not download another set unless the needed version is missing, and report it if you do.
- Name the scratch directory in the PR report and remove it when the PR is done.

## Invariants

- Money is an integer count of paise (`amount_minor`). No floats anywhere in the money path.
- The parser only proposes. Only deterministic server code, after the user's Save, writes to the DB.
- Every ledger and category query is scoped by `account`.
- The app works with `AI_MODE=none`.
- `rules` mode is offline: no network calls.
- V1 UI is server-rendered Go templates + htmx. No JS build step, no `node_modules`.
- The spec changes only in a docs PR approved by the owner, with a new decision in §11.

## Public repo hygiene

This repo is public. Never commit: `pb_data/`, `.env*` (except `.env.example`; `.env.smoke` holds fake local test values only), real receipts, real expense data, exported CSVs or backup zips, admin credentials, API keys. Test fixtures use invented data. Run a secrets check on any PR that adds config or fixtures.

## Branch protection

Enable a GitHub ruleset on `main` once the repo is public: require a PR, require the `gates` check, block force-push and deletion. Until then, "never push `main`" in this file is the only guard.

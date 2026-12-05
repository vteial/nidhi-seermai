# Oorangadi — Resume / Decision State

> This file carries the project context across machines. KiroCrew memory is
> per-machine and does NOT sync; this committed file is the source of truth for
> "what we decided and why". To resume in a fresh KiroCrew chat, open this repo,
> `set_project` to it, and say "resume the oorangadi project".

Last updated: 2026-12-05.

## Where we are

V1 is built through milestone **M6**. Everything is merged to `main` through PRs that the owner (Agni Eialarasu) merged after a review and, for UI work, a local smoke pass.

| Milestone | What | State |
|---|---|---|
| M0 | Skeleton: Go, PocketBase, config, `/healthz`, justfile, CI | done |
| M1 | Data and auth: collections, seed, account-scoped rules | done |
| M2a, M2b | Amount utilities; Pico shell, i18n layer, login, expense CRUD | done |
| M3 | Monthly summary, Trash, `purge-trash` | done |
| M4a, M4b | Rules parser; quick-add UI with highlights and `#` autocomplete | done |
| M5 | Receipts (private, content-checked, replace and remove) | done |
| M6a, M6b | CSV export and import with preview; backup zip | done |
| OOR-001, OOR-003 | Dev tooling: `just setup`, `validate`, `try`, `try-seed`, `try-clean` | done |
| **OOR-002** | Branding: logo, tagline, icons, web manifest (no service worker) | **waiting for the owner's logo direction and tagline** |
| **M7a** | Tamil UI: every string owner-approved, never invented | **next; needs the approval register** |
| **M7** | Hardening and release: category management UI, rate limiting, CSRF review, secure cookies, empty states, `launchd` doc, runbook review, binary under 40 MB, owner tags `v1.0.0` | after M7a |

The plan with Definitions of Done is `docs/process/build-plan.md`. The requirements are `docs/product/V1-REQUIREMENTS.md` (decisions in §11, now 1 to 28). UI layout and i18n design is `docs/product/UI-DESIGN.md`.

## Strategy

A personal expense tracker is not a sellable product; a small-shop manager is.
So V1 (personal expenses) is **the foundation of the product, not the product** —
it must be a useful personal tracker *and* lay the money-ledger + account + auth
seams the shop needs, **without building shop features**.

## Roadmap

- **V1 — Expenses** (personal, single-user, local). Proving ground + money-ledger foundation.
- **V2 — Shop** (single shop: items/stock, sales, cash, expenses). Single operator. Earns its own requirements doc. Frontend (SvelteKit or Flutter) decided then; offline entry considered then.
- **V3 — Multi-user Shop** (staff accounts, roles, deployed, multi-org). The sellable product.

## Stack (locked)

- **V1:** PocketBase as a Go framework + Go handlers + htmx, vendored Pico CSS (v2.1.1, archived upstream, kept) and htmx. One binary, SQLite, behind login. English first, Tamil last.
- **V2:** same PocketBase backend unchanged; retire htmx; add **SvelteKit or Flutter** (decided then) as a JSON/API client against PocketBase's REST + auth.
- **Supabase dropped.**

## Platform seams baked into V1

1. **Owner = `account`/org**, not a person. Every query is scoped by account.
2. **Money table = generic `ledger_entries` with `direction` (in/out).** V1 writes only `out`.
3. **`AIParser` seam** — `AI_MODE = rules (default) | none`; `local` and `cloud` behave like `none` in V1.
4. **Money is integer paise** through `internal/money`; no floats.

## How we work (full detail in `AGENTS.md`)

- **Roles:** Operator = Kiro Crew (specs, briefs, PR review, tidy); Executor = Antigravity Cloud, with Kiro IDE while its quota is out; the owner holds the merge gate and tags releases. No agent merges or pushes `main`; `main` is protected and requires the `gates` check.
- **One item = one branch = one PR.** Briefs live in chat only. Review verdict is `READY` or a numbered fix list, in chat.
- **Gates:** `just validate` (gofmt, vet, tests, build, hygiene). CI runs the same four plain commands.
- **Owner smoke test, on demand:** `just try <PR|branch|main>`, then `just try-seed` in a second terminal, then `just try-clean <ref>`. Rows are in `docs/process/smoke-test.md`; test accounts there are fake and local (`user@example.invalid` / `admin@example.invalid`, password `passpass`, port 8091).
- **Public repo, AGPL-3.0:** never commit `pb_data/`, `.env`, real receipts, real data or exports.

## Locked V1 decisions (summary; spec §11 is authoritative)

- INR, `Asia/Kolkata`; full category management (the UI for it lands in M7); login required; soft-delete with Trash; receipts private; CSV import and export; backup zip; AI-assisted entry with a rules parser that only proposes.
- Parser: day-first numeric dates, `#category ^date @payment` tokens, no category aliases in V1 (V1.1 idea).
- CSV: BOM, formula-safe, preview then confirm, duplicates skipped unless opted in. Backup: includes the Trash, no credentials, not encrypted, restore is a `pb_data` copy.
- UI: Pico + one `app.css`, jade accent, light/dark/auto, mobile-first. PWA is manifest and icons only.

## Deferred to V1.1 (see `docs/process/backlog.md`)

Tags, Smart Lists, in-app restore, client-side receipt downscale and EXIF stripping, password-protected backups, category aliases, revoking a session on sign-out, login rate limiting (the last two are M7 hardening candidates).

## Next steps

1. Owner decides the logo direction and tagline (OOR-002), and the Tamil app name if one is wanted.
2. Operator drafts the Tamil approval register (`docs/product/TAMIL-APPROVAL.md`); the owner approves each row as written or edits it; then M7a.
3. M7 hardening, then the owner tags `v1.0.0`.
4. Parked: enable the `main` ruleset's `gates` required check if not yet on; Dependabot low alert (`imaging`, a PocketBase dependency) to be cleared by a PocketBase bump when one is released.

## Notes for whoever resumes

- Read `AGENTS.md` first, then `docs/process/build-plan.md`.
- Origin history: drafted on the MacBook under `~/.kiro/crew/workspace/expense-tracker/`, moved into this repo on 2026-10-30 for cross-machine portability. Machine notes (Go via Homebrew, 16 GB, one heavy process at a time) are in the owner's work-machine guide, which is not in this repo.

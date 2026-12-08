# Oorangadi — Resume / Decision State

> This file carries the project context across machines. KiroCrew memory is
> per-machine and does NOT sync; this committed file is the source of truth for
> "what we decided and why". To resume in a fresh KiroCrew chat, open this repo,
> `set_project` to it, and say "resume the oorangadi project".

Last updated: 2026-12-07 (Tailscale Service, decision 35).

## Where we are

**V1 is released as `v1.0.0` and the V1.x series (recurring bills and the Dashboard) is released as `v1.1.0`.** Every milestone (M0 to M7, including M7a Tamil UI, M7b hardening and M7c category management) and the side items OOR-001 to OOR-007 are merged to `main`, each through a PR that the owner (Agni Eialarasu) merged after a review and, for UI work, a local smoke pass. The release process is in `docs/process/release.md` and the notes are in `docs/releases/v1.0.0.md`.

| Milestone | What | State |
|---|---|---|
| M0 to M6 | Skeleton, data and auth, expense CRUD, summary and Trash, rules parser and quick add, receipts, CSV, backup zip | done |
| M7a | Tamil UI: every string owner-approved, never invented; language switch; Tamil font | done |
| M7b | Hardening: login rate limit, sign-out revokes the session, CSRF and cookie review, `launchd` doc, backup runbook check, NFR-1..10 checklist (in PR #35) | done |
| M7c | Category management page (add, rename, archive, restore; "Other" protected) and the sign-in lockout message | done |
| OOR-001 to OOR-007 | Dev tooling; branding; icons (nav, actions, More menu); Tamil app name ஊரங்காடி; Sign out alignment | done |
| **Release v1.0.0** | tagged by the owner on 2026-12-06 at `7b4e671`; `just release-check` and `just release-verify` both passed | **done** |
| B0 to B5 (V1.x) | Requirements (decision 32), `recurring_bills` collection and date logic, Bills page, Mark paid and Skip (one transaction, stale check), Dashboard and new nav, backup zip format 2 (decision 33), Tamil batches T11 to T16 | done |
| OOR-008 to OOR-010 | Ledger filter lists archived categories; `just try-seed` covers bills and flags; seed script refusal messages | done |
| OOR-011 | `just deploy staging|private` with a machine guard (spec decision 34): MacBook = staging, iMac = private prod over `tailscale serve`; `docs/process/deploy.md` | done; first real deploys are the owner's steps |
| **Release v1.1.0 (B6)** | tagged by the owner on 2026-12-06 at `2502a77`; `just release-check` and `just release-verify` both passed; GitHub Release published | **done** |

The plan with Definitions of Done is `docs/process/build-plan.md`. The requirements are `docs/product/V1-REQUIREMENTS.md` (decisions in §11, 1 to 36; the V1.x requirements are `docs/product/V1X-RECURRING-BILLS.md`). UI layout and i18n design is `docs/product/UI-DESIGN.md`. The Tamil register (332 rows, all approved) is `docs/product/TAMIL-APPROVAL.md`.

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

- INR, `Asia/Kolkata`; full category management; login required; soft-delete with Trash; receipts private; CSV import and export; backup zip; AI-assisted entry with a rules parser that only proposes.
- Parser: day-first numeric dates, `#category ^date @payment` tokens, no category aliases in V1 (V1.1 idea).
- CSV: BOM, formula-safe, preview then confirm, duplicates skipped unless opted in. Backup: includes the Trash, no credentials, not encrypted, restore is a `pb_data` copy.
- UI: Pico + one `app.css`, jade accent, light/dark/auto, mobile-first. PWA is manifest and icons only.

## Deferred past V1 (see `docs/process/backlog.md`)

Tags, Smart Lists, in-app restore, client-side receipt downscale and EXIF stripping, password-protected backups, category aliases, and the ideas taken from the shelved Nidhi Seermai project (recurring bills first, then a monthly budget per category, SVG charts, projects as a grouping). Known small gaps: the Ledger filter lists only active categories, and the stacked category rows at 390px have not been checked with a screen reader.

## Next steps

1. **First real deploys (owner, by hand):** MacBook `just deploy-check` then `just deploy staging`; iMac clone, `just deploy-check`, `just deploy private` (stops for credentials; see `docs/process/deploy.md`, Credentials), edit `env/.env`, run it again, then the `tailscale serve --bg --https=10000 9090` step and smoke rows 135 to 145. If sign-in over the tailnet returns 403, suspect the cross-origin check. Record what you find; decision 34 lists the unverified limits.
2. **Friendly URLs (OOR-012, done, spec decision 35):** Oorangadi is at `https://oorangadi.tail1a4155.ts.net/` as a Tailscale Service (the iMac carries `tag:server`); no code change and no `BASE_PATH`. The old `:10000` mount is retired. Still open: a reboot test, a second deploy that makes a second backup, and whether Arivagam gets its own Service (a question for its own session). The `scripts/deploy.sh` next-steps text was fixed in OOR-013 (PR #64). The deploy selftest shows 6 failures on the iMac (OOR-014, backlog).
3. Owner checks: VoiceOver on the Categories rows (smoke row 108; any gap becomes an OOR item); dismiss the Dependabot low alert (`imaging`, TIFF crash, no fix; TIFF receipts are not accepted); decide whether the installed app's `start_url` should be the Dashboard (it is still `/add`).
4. **v1.2.0 plan (decided 2026-12-08, spec decision 36):** OOR-015 row button labels on the Ledger, Trash and Categories pages (Tamil batch T17 approved; Antigravity building) and OOR-016 the bill detail page with payment history, history only (`V1X-RECURRING-BILLS.md` section 3.4; Tamil batch T18 awaits approval; built after OOR-015 merges). The owner tags `v1.2.0`. Later candidates: tags and saved filters (spec decision 17), in-app restore, undo of a payment (needs a migration), the Receipt link's new-tab hint for screen readers. Monthly budget per category is V2+. V2 Shop earns its own requirements doc. Hosted data (for example PocketBase on Fly) is a later decision.

## Notes for whoever resumes

- Read `AGENTS.md` first, then `docs/process/build-plan.md`.
- Origin history: drafted on the MacBook under `~/.kiro/crew/workspace/expense-tracker/`, moved into this repo on 2026-10-30 for cross-machine portability. Machine notes (Go via Homebrew, 16 GB, one heavy process at a time) are in the owner's work-machine guide, which is not in this repo.

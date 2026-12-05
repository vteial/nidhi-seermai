# Oorangadi V1 — Build Plan

Source of truth for requirements: `docs/product/V1-REQUIREMENTS.md`. Process: `AGENTS.md`. One milestone = one PR; tick the box in that PR.

## Milestones

### [x] M0 — Skeleton
- Go module, PocketBase as a framework, `embed.FS`, env config (§6), `GET /healthz`.
- `justfile` (`build`, `run`, `test`, `gates`), `.github/workflows/ci.yml` running `just gates`, `.env.example`, README run steps.
- **Done when:** the binary starts at `127.0.0.1:8090`, `/healthz` returns 200, CI is green.

### [x] M1 — Data and auth
- Collections: `accounts`, `categories`, `ledger_entries` (§5), including `payment_method` and `deleted_at`.
- Schema in Go migrations. Idempotent first-run seed: one `personal` account, the local user (from `USER_EMAIL`/`USER_PASSWORD`, linked via `users.account`), the PocketBase superuser (from `ADMIN_*`), 10 categories (FR-6).
- Signups off, API rules scoped to the account (FR-18, FR-19, FR-20). Backend only: the login page, session cookie and route guard (FR-21) are in M2b.
- **Done when:** unauthenticated requests are refused (tested); a second seed run changes nothing.

### [x] M2a — Amount utilities
- One normaliser (`1250`, `1,250`, `1.2k`, `250.50` to paise) and one formatter (lakh/crore, drop `.00` in lists). FR-4, FR-UI6, FR-UI7.
- **Done when:** a table-driven test suite passes, including rejection of negative, zero and more than 2 decimals.

### [x] M2b — Expense CRUD UI
- Login and logout pages, session cookie (HttpOnly, SameSite=Lax) and a route guard so every app page except `/healthz`, `/login` and static files requires sign-in (FR-21).
- App shell and styling per `docs/product/UI-DESIGN.md`: vendored Pico CSS, `app.css`, vendored htmx, top nav, theme toggle (FR-UI9, FR-UI10).
- i18n layer from the first template: `internal/i18n`, `en.json`, `T` template function, missing-key test (FR-UI8). No hard-coded UI strings.
- Form, create, edit, soft-delete (FR-1..5, FR-S1), list at 25/page with "Load more", month and category filter (FR-9, FR-10).
- **Done when:** the owner's local check passes in light and dark themes and on a phone-width window; money is stored as paise; the i18n test passes.
- **Depends on:** M1, M2a.

### [ ] M3 — Summary and trash
- Monthly total, per-category totals, trash view with restore (FR-13, FR-14, FR-S2, FR-S3 doc).
- **Done when:** totals cover the whole filter, not the visible page (tested).
- **Depends on:** M2b.

### [ ] M4 — Quick-add parser
- `AIParser` interface with `rules` and `none`. Amount, date, category heuristics, payment keywords, tokens `#category ^date @payment`, `POST /parse` pre-fill with highlighted fields (FR-AI1..9, FR-UI1..4).
- **Done when:** a table-driven suite passes, `AI_MODE=none` still gives a working form, and the parser has no DB access (checked by package boundary).
- **Depends on:** M2b.

### [ ] M5 — Receipts
- File field, 5 MB and type limits, `capture` input, view, replace, remove (FR-A1..A3).
- **Done when:** upload and download work; oversize and wrong-type uploads are rejected (tested).
- **Depends on:** M2b.

### [ ] M6 — Portability
- CSV export honoring filters, CSV import with dry-run preview, backup zip with manifest (FR-16, FR-17, FR-B1).
- **Done when:** export then import round-trips with no diff (tested).
- **Depends on:** M2b, M5.

### [ ] M7a — Tamil UI
- Operator drafts `docs/product/TAMIL-APPROVAL.md` (key, English, proposed Tamil, status). The owner approves each row as written or edits it. Only approved rows enter `ta.json`, copied verbatim (checked by script).
- Language setting (cookie `lang`), `<html lang>`, vendored Noto Sans Tamil subset used when `lang=ta`, layout check at phone width in Tamil.
- **Done when:** `ta.json` has every `en.json` key and matches the approval register; the owner's local check in Tamil passes.
- **Depends on:** M2b..M6 (all UI strings exist).

### [ ] M7 — Hardening and release
- CSRF, secure cookies, first-run empty state, category management UI (FR-7), `launchd` doc, backup/restore runbook, binary under 40 MB.
- **Done when:** NFR-1..10 are each checked off in the PR description, and `git tag v1.0.0` is made by the owner.
- **Depends on:** all, including M7a.

## Sequencing

```
M0 -> M1 -> M2a -> M2b -> +-- M3 --+
                          +-- M4 --+-> M6 -> M7a -> M7
                          +-- M5 --+
```

M3, M4 and M5 are independent and may run in parallel on separate branches. Merge in dependency order; later branches rebase, never force-push over another branch. Each parallel PR must touch only its own packages and templates, and shared files (router, layout) only by additive lines.

## Test and CI note (proposed spec §13)

- Go unit tests beside the code; table-driven for the normaliser, formatter and parser.
- Handler tests use PocketBase's test app with invented data.
- CI: one workflow, `just gates`, on every PR and on pushes to `main`.
- No e2e browser suite in V1; the owner's local check covers rendering.

## Out of scope for V1

Tags, Smart Lists, in-app restore, client-side receipt downscale (deferred to V1.1); all shop features (V2); multi-user (V3).

# Oorangadi — Resume / Decision State

> This file carries the project context across machines. KiroCrew memory is
> per-machine and does NOT sync; this committed file is the source of truth for
> "what we decided and why". To resume in a fresh KiroCrew chat, open this repo,
> `set_project` to it, and say "resume the oorangadi spec".

Last updated: 2026-10-30 (V1 requirements complete — all §11 decisions locked, §12 resolved).

## Strategy

A personal expense tracker is not a sellable product; a small-shop manager is.
So V1 (personal expenses) is **the foundation of the product, not the product** —
it must be a useful personal tracker *and* lay the money-ledger + account + auth
seams the shop needs, **without building shop features**.

## Roadmap

- **V1 — Expenses** (personal, single-user, local). Proving ground + money-ledger foundation.
- **V2 — Shop** (single shop: items/stock, sales, cash, expenses). Single operator. Earns its own requirements doc.
- **V3 — Multi-user Shop** (staff accounts, roles, deployed, multi-org). The sellable product.

## Stack (locked)

- **V1:** PocketBase as a Go framework + Go handlers + htmx. One binary, SQLite, behind login.
- **V2:** same PocketBase backend unchanged; retire htmx; add **SvelteKit or Flutter** (decided then) as a JSON/API client against PocketBase's REST + auth.
- **Supabase dropped.** (Data ports SQLite→Postgres; auth/authz/SDK/realtime would be a rewrite — not a smooth upgrade, so not a planned path.)

## Platform seams baked into V1 (so V2/V3 are additive, not rewrites)

1. **Owner = `account`/org**, not a person directly. Personal = org-of-one; shop = account of type `shop` (V2); staff = members (V3).
2. **Money table = generic `ledger_entries` with `direction` (in/out).** V1 writes only `out` (expenses); V2 sales write `in`; V2 cash reconciliation reads both. The V1 UI only ever says "expenses".
3. **Modules on one platform.** Expenses (V1) → +Items/Stock, Sales, Cash (V2) → +roles/staff (V3).
4. **`AIParser` seam** — `AI_MODE = rules (default) | local | cloud | none`. Chat/text is one input adapter; the ledger is the core.

## V1 decisions — LOCKED (see spec §11)

- Currency **INR**, timezone **Asia/Kolkata**.
- **Full category management** (add/rename/archive).
- **CSV import** in V1.
- **Login required** even single-user (`AUTH_MODE=single` = one account + signups off).
- **Receipts / attachment upload** (PocketBase file field; image+PDF ≤5MB).
- **Soft-delete + undo + audit fields** (`deleted_at`, trash+restore, `created_by`, PB `created/updated`).
- **AI-assisted entry from day 1**: `text → parser → PRE-FILLS the expense form → user reviews/edits → Save`.
  - The **form is the confirm step**; the parser **never writes to the DB** (code validates + commits).
  - **Rules** parser default = offline, zero cost, no model. `local` (Ollama) / `cloud` (BYO key) are flag flips.
  - **Best-effort pre-fill**: fill confident fields, leave unsure ones blank and highlighted.
- **Minimal-but-must UI** (inspired by Remember The Milk — proven 10+ yrs pre-AI). Three surfaces:
  1. Quick-add (text box + pre-filled form + Save), 2. Ledger list (edit/soft-delete, light filter), 3. Summary (month total + per-category).
- **Category seed list**: Food, Transport, Groceries, Bills & Utilities, Shopping, Health, Entertainment, Other (all renameable/archivable).
- **Payment method** `cash|card|upi|other` on `ledger_entries` (default cash) — added now; **free-form tags deferred**.
- **Amount-entry UX**: `₹` prefix, accepts `1,250`/`1.2k`/`250.50`, Indian digit grouping on display.
- **Pagination**: classic paged list, page size 50, newest-first (no infinite scroll).
- **Backup/restore**: copy-`pb_data` + CSV export/import; in-app export-all button **deferred**.
- **Receipt capture**: file picker in V1; native camera **deferred** to V2 till app.
- **RTM `#category ^date` mini-syntax** in the `rules` parser (e.g. `lunch 250 #food ^yesterday`).
- **Saved filters / Smart Lists**: **deferred** to backlog.

## Open items to brainstorm on resume (spec §12)

*(None — all resolved and locked into spec §11 on 2026-10-30; §12 is now a resolution record.)*

## Notes for whoever resumes

- The authoritative detail is in [`docs/product/V1-REQUIREMENTS.md`](docs/product/V1-REQUIREMENTS.md); this file is the executive summary + open list. The docs index is [`docs/README.md`](docs/README.md).
- No code yet. Requirements-first by the Director's standing preference.
- Origin history: drafted on the MacBook under `~/.kiro/crew/workspace/expense-tracker/`, moved into this git repo on 2026-10-30 for cross-machine portability.

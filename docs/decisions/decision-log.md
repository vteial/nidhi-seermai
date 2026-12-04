[↑ Back to Docs Index](../README.md)

# Oorangadi — Decision Log

> The **why** behind locked choices (problem → options → decision → outcome), append-only.
> Last verified: 2026-12-04.

The authoritative, signed-off V1 decisions live in the requirements spec
[`../product/V1-REQUIREMENTS.md` §11](../product/V1-REQUIREMENTS.md#11-decisions-signed-off).
This log is for the **narrative** — the reasoning that doesn't belong in a terse spec table.
Add an entry when a decision is non-obvious or was contested; routine decisions just live in §11.

---

## ADR-0001 — PocketBase-as-a-Go-framework over Supabase
- **Date:** (pre-2026-10) · **Status:** Accepted
- **Problem:** Need auth + DB + REST + admin in one cheap, local-first, single-binary package that upgrades additively to a multi-user shop product.
- **Options:** Supabase (Postgres + hosted auth/SDK/realtime) · PocketBase as a Go framework (SQLite, embedded).
- **Decision:** PocketBase. SQLite-on-one-binary serves the app's scale indefinitely; the riskiest V2 feature (multi-user auth) is already built.
- **Why not Supabase:** PocketBase→Supabase is a rewrite, not an upgrade (data ports, but auth/authz/SDK/realtime do not). See spec §2.2.
- **Outcome:** Locked. V1 backend == V2 backend unchanged; only presentation/modules/auth-mode change.

## ADR-0002 — Generic `ledger_entries` with `direction`, not an `expenses` table
- **Date:** (pre-2026-10) · **Status:** Accepted
- **Problem:** V1 is personal expenses, but it must not close the door on V2 shop sales + cash reconciliation.
- **Decision:** One money table `ledger_entries` carrying `direction` (`out`|`in`). V1 writes only `out`; the UI only ever says "expenses". V2 sales write `in`.
- **Outcome:** The money seam. Spec §5.4, §10.

## ADR-0003 — AI entry proposes, never writes
- **Date:** (pre-2026-10) · **Status:** Accepted
- **Decision:** `text → AIParser → pre-fills the form → user Save → deterministic server commit`. The parser never touches the DB; the form is the single write point. Default `AI_MODE=rules` (offline, zero cost); `local`/`cloud` are flag flips.
- **Outcome:** Correctness boundary NFR-10. Spec §3.8, §5.6.

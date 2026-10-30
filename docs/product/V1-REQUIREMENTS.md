# Expense Management System — V1 Requirements

**Status:** Requirements-complete (all §11 decisions signed off) · **Owner:** (you) · **Date:** 2026-09-29 · **Last updated:** 2026-10-30
**Scope of this document:** V1 (personal expenses) in full detail, with forward-compatibility seams for the product roadmap **V1 Expenses → V2 Shop → V3 Multi-user Shop**. This is a requirements spec — no implementation code.

> **Strategic framing:** A personal expense tracker is not itself a sellable product. The sellable product is a **small-shop manager** (V2) and then a **multi-user shop product** (V3). **V1 is therefore the foundation of that product, not the product** — it must be a genuinely useful personal expense tracker *and* lay the money-ledger + account + auth seams the shop needs, **without building shop features.**

---

## Table of Contents

1. [Product Overview](#1-product-overview) — [Roadmap](#11-roadmap) · [Goals](#12-goals-v1) · [Non-Goals](#13-non-goals-v1)
2. [Chosen Stack & Rationale](#2-chosen-stack--rationale) — [API is the contract](#21-architectural-principle-the-api-is-the-contract) · [Explicitly dropped](#22-explicitly-dropped)
3. [Functional Requirements (V1)](#3-functional-requirements-v1) — [CRUD](#31-expense-crud) · [Categories](#32-categories) · [Listing & Filtering](#33-listing--filtering) · [Summaries](#34-summaries--reporting) · [Portability](#35-data-portability) · [Receipts](#36-receipts--attachments) · [Soft-delete & Audit](#37-soft-delete--audit) · [AI-Assisted Entry](#38-ai-assisted-entry-chat-to-form-propose--review--commit) · [Auth](#39-auth-single-user-seam) · [Payment Method](#310-payment-method)
4. [Non-Functional Requirements](#4-non-functional-requirements)
5. [Data Model (PocketBase Collections)](#5-data-model-pocketbase-collections) — [users](#51-users-pocketbase-auth-collection--built-in) · [accounts](#52-accounts-the-ownership-seam--org-scoped) · [categories](#53-categories) · [ledger_entries](#54-ledger_entries-money-inout--serves-expenses-now-sales-later) · [Access rules](#55-access-rules-the-seam-in-action) · [AIParser seam](#56-the-aiparser-seam)
6. [Configuration (env vars)](#6-configuration-env-vars)
7. [Route Surface (V1, htmx)](#7-route-surface-v1-htmx)
7A. [UI / UX — minimal must-input, minimal must-show](#7a-ui--ux--minimal-must-input-minimal-must-show)
8. [Local Installation & Run (V1, macOS)](#8-local-installation--run-v1-macos)
9. [Deployment](#9-deployment-designed-now-first-used-in-v2v3--not-built-in-v1)
10. [Roadmap Forward-Compatibility](#10-roadmap-forward-compatibility-v1--v2-shop--v3-multi-user-shop)
11. [Decisions (signed off)](#11-decisions-signed-off)
12. [Resolved V1 Items](#12-resolved-v1-items-was-brainstorm--now-locked-into-11)

---

## 1. Product Overview

A **local, single-user personal expense tracker** that is the **first module of a shop-management platform**. It is architected so V2 adds shop capabilities (items/stock, sales, cash) and V3 adds multi-user/staff + deployment — each additive, **no backend rewrite**.

### 1.1 Roadmap
- **V1 — Expenses** (this doc): personal, single-user, local. Proving ground + money-ledger foundation.
- **V2 — Shop** (single shop, single operator): items/stock (≤100 items), sales, cash drawer/reconciliation, expenses. Deployable.
- **V3 — Multi-user Shop** (the sellable product): staff accounts, roles/permissions, multi-org, deployed at low cost.

### 1.2 Goals (V1)
- Track personal expenses (add / edit / delete, categorize, filter, summarize) through a browser UI.
- Ship as **one self-contained binary** — no runtime, no `node_modules`, no external database server.
- Run locally on macOS at `127.0.0.1`, behind login.
- Lay the platform seams (generic `account` owner, `direction` on the money ledger, module boundaries) so V2/V3 are additive — **without building any shop feature.**

### 1.3 Non-Goals (V1)
- No shop features: no items/stock, no sales, no cash drawer (all V2).
- No multi-user, no staff/roles, no public deployment, no signups (V3 + deploy).
- No double-entry accounting, no multi-currency, no bank/API import.
- No mobile app (frontend decided at V2/V3; Flutter is the likely till-app choice).
- No budgets / recurring expenses / charts (later backlog).

[↑ Back to TOC](#table-of-contents)

---

## 2. Chosen Stack & Rationale

| Layer | Choice | Why |
|---|---|---|
| **Backend framework** | **PocketBase used as a Go framework** (imported as a library via `pocketbase.New()`, extended with custom Go route handlers) | Bundles SQLite + auth + users + admin UI + REST API in one binary. The riskiest V2 feature (multi-user auth) is already built. |
| **Database** | **SQLite** (managed by PocketBase) | One file, zero server, robust, cheap. Sufficient for personal + small multi-user scale. |
| **V1 UI** | **Go `html/template` + htmx** | No JS build step, no `node_modules`. htmx is a single `<script>` tag. Fastest path to a working UI. |
| **Packaging** | **Single Go binary** (`embed.FS` for templates/assets) | Meets the long-run single-binary goal from day one. |
| **V2/V3 UI (deferred)** | **SvelteKit *or* Flutter** (decided at V2 time; Flutter leans likely for a shop till app) | Both are pure API clients against PocketBase's REST/auth API. |

### 2.1 Architectural principle: the API is the contract
V1's htmx handlers render **server-side HTML**. V2's frontend (SvelteKit or Flutter) is a **JSON API client**. Therefore:
- V2 talks to **PocketBase's built-in REST + auth API** (JSON), not to V1's htmx routes.
- The V1 Go/htmx layer is **disposable scaffolding** — it is retired in V2, and the PocketBase backend + data model are preserved unchanged.
- **Flutter validates this**: a Flutter app cannot consume HTML fragments, so JSON-over-PocketBase-REST is the only viable V2 contract — which is exactly what SvelteKit would use too. The backend is stack-agnostic for V2.

### 2.2 Explicitly dropped
- **Supabase** — removed from consideration. PocketBase → Supabase is *not* a smooth upgrade (data ports, but auth/authorization/SDK/realtime are a rewrite). SQLite-on-one-binary serves this app's scale indefinitely.

[↑ Back to TOC](#table-of-contents)

---

## 3. Functional Requirements (V1)

IDs use `FR-` prefix. **MUST** = required for V1; **SHOULD** = strongly desired; **MAY** = optional.

### 3.1 Expense CRUD
- **FR-1 (MUST)** Add an expense with: amount, category, date, note (optional).
- **FR-2 (MUST)** Edit any field of an existing expense.
- **FR-3 (MUST)** Delete an expense (with a confirm step in the UI).
- **FR-4 (MUST)** Amount stored as an integer count of minor units (e.g. paise/cents) to avoid floating-point drift; displayed as decimal.
- **FR-5 (MUST)** Date defaults to today; user can set any past/future date.

### 3.2 Categories
- **FR-6 (MUST)** A managed set of categories. First run auto-seeds a starter set: **Food, Transport, Groceries, Bills & Utilities, Shopping, Health, Entertainment, Other** — all renameable/archivable (§11.11).
- **FR-7 (MUST)** User can add / rename / archive categories (full category management in V1).
- **FR-8 (MUST)** Every expense references exactly one category.

### 3.3 Listing & Filtering
- **FR-9 (MUST)** List expenses, most recent first, **paginated** (classic paged list, not infinite scroll).
- **FR-9a (MUST)** Default page size **50**; page size is a V1 config constant (§11.14).
- **FR-10 (MUST)** Filter by month (year-month) and by category.
- **FR-11 (SHOULD)** Free-text search across notes.
- **FR-12 (SHOULD)** Sort by date or amount.

### 3.4 Summaries / Reporting
- **FR-13 (MUST)** Monthly total for a selected month.
- **FR-14 (MUST)** Per-category totals for a selected month.
- **FR-15 (MAY)** Simple all-time / range totals.

### 3.5 Data portability
- **FR-16 (MUST)** Export expenses to CSV (respecting current filter, or full export).
- **FR-17 (MUST)** Import expenses from CSV (with a dry-run/preview).

### 3.6 Receipts / Attachments
- **FR-A1 (MUST)** Attach an optional receipt/image file to an expense (PocketBase file storage).
- **FR-A2 (MUST)** View/download the attached file; replace or remove it on edit.
- **FR-A3 (SHOULD)** Accept common image + PDF types; enforce a max file size (e.g. 5 MB).

### 3.7 Soft-delete & Audit
- **FR-S1 (MUST)** Delete is a **soft-delete**: set `deleted_at`; the row is retained, hidden from normal lists.
- **FR-S2 (MUST)** A trash view lists soft-deleted entries with **undo/restore**.
- **FR-S3 (SHOULD)** A documented purge (hard-delete) of trashed rows older than N days (manual/admin in V1).
- **FR-S4 (MUST)** Every row carries audit fields: `created`, `updated` (PB-managed) and `created_by` (the user; single user in V1, real in V3).

### 3.8 AI-Assisted Entry (chat-to-form, propose → review → commit)
- **FR-AI1 (MUST)** A **quick-add text box**: the user types natural language (e.g. "spent 250 on lunch yesterday, cash") and submits it to a parse endpoint.
- **FR-AI2 (MUST)** The configured parser returns a structured **proposal** — `{amount_minor, category, date, note, direction, payment_method}` — that **pre-fills the expense form**. It **never writes to the DB**.
- **FR-AI3 (MUST)** The pre-filled form is the **confirm step**: the user reviews/edits any field and presses Save; deterministic server code validates and commits. This is the single point where money is written.
- **FR-AI4 (MUST)** **Best-effort pre-fill**: fill confidently-parsed fields, leave unparsed/ambiguous fields blank, and **visually highlight** the fields that need attention.
- **FR-AI5 (MUST)** **Graceful degradation**: if the parser is off (`AI_MODE=none`), down, or returns nothing, the form simply appears empty for manual entry. The form always works without AI.
- **FR-AI6 (MUST)** The parser is selected by `AI_MODE` behind an `AIParser` interface — **`rules` (default)**, `local`, `cloud`, `none` — all returning the same proposal shape (see §5.6 and §AI).
- **FR-AI7 (MUST)** V1 default parser is **`rules`**: a deterministic Go parser (no model, offline, zero cost). It parses amount, relative/absolute dates, and matches category keywords against the **user's own category list**; `direction` is always `out` in V1.
- **FR-AI8 (SHOULD)** The raw input text and the parser confidence are retained on the created entry (`ai_source_text`, `ai_confidence`) for future learning/debugging.
- **FR-AI9 (MUST)** The `rules` parser recognises RTM-style inline tokens in the quick-add text: **`#<category>`** selects a category by name against the user's own list, and **`^<date>`** sets the date using the same relative/absolute grammar as free-text dates. Example: `lunch 250 #food ^yesterday` → `{amount_minor: 25000, category: Food, occurred_on: <yesterday>, note: "lunch"}`. Tokens are stripped from the resulting `note`. An unmatched `#token` leaves category blank+highlighted (never auto-creates a category).

### 3.9 Auth (single-user seam)
- **FR-18 (MUST)** Exactly one local user account exists in V1; signups are disabled.
- **FR-19 (MUST)** Every expense row carries a `user` (owner) reference from day one, even though only one user exists — this is the multi-user seam.
- **FR-20 (MUST)** The PocketBase admin UI is reachable locally for data/user inspection, protected by an admin account.
- **FR-21 (MUST)** V1 app UI runs **behind PocketBase login** — the single local user must authenticate before accessing any expense screen. `AUTH_MODE=single` = one account, signups off, login required. (This also exercises the real auth path from day one, de-risking V2.)

### 3.10 Payment Method
- **FR-PM1 (MUST)** Every expense carries a `payment_method` (select: `cash` \| `card` \| `upi` \| `other`), defaulting to `cash`. Stored on `ledger_entries` from day one (§11.12); a V2 shop reuses it. The `rules` parser may pre-fill it from keywords (`cash`, `card`, `upi`/`gpay`/`phonepe`) best-effort (FR-AI4). Free-form tags are **deferred** to the backlog.

[↑ Back to TOC](#table-of-contents)

---

## 4. Non-Functional Requirements

- **NFR-1 (Portability)** Ships as a single static binary; runs on macOS (Apple Silicon + Intel) with no external dependencies.
- **NFR-2 (Startup)** Cold start < 1s; binary size target < 40 MB.
- **NFR-3 (Data safety)** SQLite in WAL mode; a documented one-command local backup (copy the `pb_data` directory). V2 adds Litestream.
- **NFR-4 (Security, V1)** Binds to `127.0.0.1` only; admin credentials required for the admin UI; no external network exposure.
- **NFR-5 (Security, forward)** Amounts and dates validated server-side; CSRF protection on state-changing htmx requests; secure cookies when `AUTH_MODE` requires login.
- **NFR-6 (Maintainability)** Business logic sits behind a thin service layer so handlers don't embed raw queries; keeps V2 frontend swap clean.
- **NFR-7 (Cost, forward)** V2 must run on the smallest Fly/Railway instance (256 MB) at ~zero idle cost.
- **NFR-8 (Observability)** Structured logs to stdout; a `/healthz` endpoint returning 200.
- **NFR-9 (Timezone)** All dates stored and interpreted in a single configured timezone (`APP_TZ`, default `Asia/Kolkata`); month boundaries computed in that TZ.
- **NFR-10 (AI correctness boundary)** The parser only ever **proposes**; it never writes to the DB. All money is committed by deterministic server-side code after explicit user Save + validation. The app is fully functional with `AI_MODE=none`. Default `rules` mode adds no runtime cost and no network dependency.

[↑ Back to TOC](#table-of-contents)

---

## 5. Data Model (PocketBase Collections)

Modeled as PocketBase collections. The `user` relation is present in V1 to make V2 multi-user a rules change, not a schema change.

### 5.1 `users` (PocketBase auth collection — built in)
- Standard PocketBase auth collection (id, email, password hash, verified, created, updated).
- **V1:** one record seeded (the local user), signups disabled, **login required**.
- **V3:** signups enabled; staff users added; nothing structural changes.

### 5.2 `accounts` (the ownership seam — org-scoped)
The owner of all data is an **account** (an org), not a person directly. Personal use = an "org of one." This is the single most important forward seam: it makes V2 (a shop is an account) and V3 (an account with multiple staff users) additive.
| Field | Type | Notes |
|---|---|---|
| `id` | text (PB auto) | primary key |
| `name` | text | e.g. "Personal" in V1; shop name in V2 |
| `type` | select | `personal` \| `shop` — V1 seeds one `personal` account |
| `created` / `updated` | autodate | PB-managed |
- **V1:** exactly one `accounts` record, auto-seeded; the local user is its sole member.
- **V2:** the shop is an `accounts` record of type `shop`.
- **V3:** a membership relation (user ↔ account + role) is added; schema below already scopes by `account`.

### 5.3 `categories`
| Field | Type | Notes |
|---|---|---|
| `id` | text (PB auto) | primary key |
| `account` | relation → accounts | **owner scope** |
| `name` | text | required, non-empty |
| `archived` | bool | default false |
| `created` / `updated` | autodate | PB-managed |

### 5.4 `ledger_entries` (money in/out — serves expenses now, sales later)
The core money model. V1 writes only `out` (expenses); V2 sales write `in`; V2 cash reconciliation reads both. Naming it a generic ledger (not `expenses`) is the money seam.
| Field | Type | Notes |
|---|---|---|
| `id` | text (PB auto) | primary key |
| `account` | relation → accounts | **owner scope — the multi-user/org seam** |
| `direction` | select | `out` \| `in` — **V1 always `out`**; V2 sales use `in` |
| `amount_minor` | number (int) | amount in minor units (e.g. paise); required, ≥ 0 |
| `currency` | text | default `INR`; single-currency in V1 |
| `category` | relation → categories | required in V1 (expense category) |
| `occurred_on` | date | the transaction date (expense date in V1) |
| `note` | text | optional |
| `payment_method` | select | `cash` \| `card` \| `upi` \| `other`; default `cash` — FR-PM1 |
| `receipt` | file | optional attachment (image/PDF, ≤ 5 MB) — FR-A1 |
| `source` | select | `manual` in V1; V2 adds `sale`, `cash_adjustment`, etc. |
| `ai_source_text` | text | optional — the raw natural-language input, if entry came via quick-add |
| `ai_confidence` | number | optional — parser confidence 0–1 |
| `created_by` | relation → users | audit — who created the row (single user in V1) |
| `deleted_at` | date | soft-delete marker; null = active, set = trashed (FR-S1) |
| `created` / `updated` | autodate | PB-managed |

> **V1 presentation note:** the UI calls these "expenses" and only ever creates `direction=out` rows. The generic ledger shape is internal — it does not leak shop concepts into the V1 UX.

### 5.5 Access rules (the seam in action)
- **V1:** the single local user must be logged in; API rules scope reads/writes to the one seeded `account`.
- **V3:** rules change to scope by the user's account membership + role — per-org, per-role isolation with **no schema migration** (the `account` relation is already present everywhere).

### 5.6 The `AIParser` seam
The natural-language parser sits behind one interface so the posture is a config swap (`AI_MODE`), never a rewrite — the same pattern used for auth and storage.

```
AI_MODE = rules (default) | local | cloud | none

interface AIParser {
    Parse(text, userCategories, tz) → ExpenseProposal{
        amount_minor, category, occurred_on, note, direction, payment_method, confidence
    }
}
```
- **`rules`** (V1 default): deterministic Go parser. No model, offline, zero cost.
  - **Amount:** matches `250`, `₹1,250`, `1.2k`, `250.50`; strips separators; converts to minor units.
  - **Date:** relative (`today`, `yesterday`, `last friday`, `3 days ago`) and absolute; resolved in `APP_TZ`; defaults to today.
  - **Category:** keyword-match against the **user's own category names** (so it improves as categories are added); leaves blank if no confident match.
  - **Inline tokens (RTM mini-syntax, FR-AI9):** `#<category>` selects a category by name; `^<date>` sets the date via the same date grammar. Both are stripped from the final `note`. An unmatched `#token` leaves category blank+highlighted (never auto-creates).
  - **Payment method:** best-effort keyword match — `cash` → `cash`; `card` → `card`; `upi`/`gpay`/`phonepe` → `upi`; otherwise defaults to `cash` (FR-PM1).
  - **Direction:** always `out` in V1.
- **`local`:** Ollama (separate process) — same interface, same proposal shape.
- **`cloud`:** OpenAI/Anthropic bring-your-own-key — same shape.
- **`none`:** no parsing; form starts empty.

**Invariant:** every backend returns the same `ExpenseProposal`; the **form** consumes it and the **user Save** commits. The parser is a convenience layer over a normal form, never the source of truth. **V2 shop inherits this for free** — "sold 3 × item at 50" parses into a sale proposal (`direction=in`) the same way.

[↑ Back to TOC](#table-of-contents)

---

## 6. Configuration (env vars)

Local run and deployed run are the **same binary** with different env.

| Var | Default | Purpose |
|---|---|---|
| `PORT` | `8090` | HTTP listen port |
| `BIND` | `127.0.0.1` (V1) / `0.0.0.0` (V2 deploy) | Listen address |
| `PB_DATA_DIR` | `./pb_data` | SQLite + PocketBase state directory |
| `AUTH_MODE` | `single` (V1/V2) / `multi` (V3) | `single` = one account, signups off, **login required**; `multi` = staff signups on, per-account/role rules |
| `APP_TZ` | `Asia/Kolkata` | Timezone for date/month logic |
| `AI_MODE` | `rules` (V1) | Parser backend: `rules` (default, offline, zero cost) \| `local` (Ollama) \| `cloud` (BYO key) \| `none` |
| `AI_ENDPOINT` / `AI_API_KEY` / `AI_MODEL` | — | Only for `local`/`cloud` modes; unused by `rules`/`none` |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD` | — | Bootstraps the PocketBase admin on first run |

[↑ Back to TOC](#table-of-contents)

---

## 7. Route Surface (V1, htmx)

Server-rendered HTML pages + htmx fragment endpoints (illustrative, not final):

- `GET  /`                     → dashboard (current month summary + recent expenses)
- `POST /parse`                → parse quick-add text → returns pre-filled expense **form fragment** (htmx swap; no DB write) — FR-AI2
- `GET  /expenses`             → list (with month/category filter params)
- `POST /expenses`             → create (htmx fragment: appends row)
- `GET  /expenses/{id}/edit`   → edit form fragment
- `PUT  /expenses/{id}`        → update (htmx fragment: swaps row)
- `DELETE /expenses/{id}`      → soft-delete (htmx: removes row; sets `deleted_at`)
- `GET  /trash`                → list soft-deleted entries
- `POST /expenses/{id}/restore`→ undo soft-delete (FR-S2)
- `GET  /categories`           → manage categories
- `POST /categories`           → add category
- `GET  /reports/monthly`      → monthly + per-category totals
- `GET  /export.csv`           → CSV export (honors filters)
- `POST /import`               → CSV import (with preview)
- `GET  /healthz`              → liveness

**Note:** PocketBase's built-in REST API (`/api/collections/expenses/records`, `/api/collections/users/...`) is *also* live underneath in V1 (used by the admin UI). This is the exact JSON API V2's SvelteKit/Flutter client will consume — no new API to build for V2.

[↑ Back to TOC](#table-of-contents)

---

## 7A. UI / UX — "minimal must-input, minimal must-show"

**Design principle (from the user's own long use of Remember The Milk):** the UI demands the *minimum required input* and shows the *minimum required data*; everything else is reached by typing natural language or via secondary navigation. Fast entry and a clean glance beat dense screens.

### 7A.1 Primary surfaces (the daily path: type → glance → save)
1. **Quick-add + form (the main action).** A single text box at the top ("spent 250 on lunch yesterday, cash"). On submit, the parser **pre-fills the expense form** directly below it (amount / category / date / note). The user reviews, edits the highlighted uncertain fields, and Saves. The **form is the confirm step** — no separate dialog. If AI is off/unsure, the same form appears empty for manual entry.
2. **Ledger list (the must-show data).** Recent entries, newest first; inline edit / soft-delete; light month + category filter. This is the only data shown by default.
3. **Summary.** Current-month total + per-category breakdown — one glance on the dashboard.

### 7A.2 Secondary (off the main surface)
Category management, CSV import/export, trash/restore, receipt viewing, and settings live behind secondary nav — present but not on the daily path.

### 7A.3 Quick-add interaction (htmx, no JS framework)
- Text box `POST /parse` → server runs `AIParser` → returns the **form fragment with values pre-filled** (htmx swaps it into the form region). Uncertain fields are rendered with a highlight class.
- User edits → `POST /expenses` (Save) → server validates + commits, returns the new ledger row fragment.
- No streaming, no chat transcript — a **pre-fill swap**, which is precisely what htmx does well. (A streaming chat-bubble UI is what would have forced the V2 frontend decision early; the pre-fill model keeps V1 cleanly in htmx.)

### 7A.4 Requirements
- **FR-UI1 (MUST)** The daily add path is reachable in one screen: text box + pre-filled form + Save.
- **FR-UI2 (MUST)** Uncertain/blank pre-filled fields are visually highlighted (FR-AI4).
- **FR-UI3 (MUST)** The form is fully usable with AI disabled (FR-AI5).
- **FR-UI4 (SHOULD)** Keyboard-first: focus the text box on load; Enter to parse, Enter again to save.
- **FR-UI5 (SHOULD)** Sensible empty-state / onboarding on first run (no entries yet).
- **FR-UI6 (MUST)** Amount field shows an INR `₹` prefix and accepts flexible input — `1,250`, `1.2k`, `250.50` — parsed to `amount_minor` by the same logic as the `rules` parser (§5.6). Displayed amounts use Indian digit grouping (e.g. `₹1,25,000.00`) (§11.13).

[↑ Back to TOC](#table-of-contents)

---

## 8. Local Installation & Run (V1, macOS)

**Prerequisites:** Go 1.22+ toolchain (build only; the shipped binary needs nothing).

**Build & first run (documented for the build phase):**
1. Build the single binary: `go build -o expense-tracker ./cmd/server`
2. Set bootstrap env: `ADMIN_EMAIL`, `ADMIN_PASSWORD` (first run only).
3. Run: `./expense-tracker` → serves at `http://127.0.0.1:8090`.
4. Open the admin UI once to confirm the admin account and seed the single `personal` account + local user + default categories.
5. Data lives in `./pb_data/` — **back up by copying that directory.**

**macOS launch-on-login (optional, V1 convenience):** a `launchd` plist or a simple `brew services`-style wrapper — documented, not required.

[↑ Back to TOC](#table-of-contents)

---

## 9. Deployment (designed now, first used in V2/V3 — not built in V1)

- **Container:** distroless/`scratch` image, single binary + `pb_data` volume. Target image < 25 MB.
- **Platform:** Fly.io (or Railway). Smallest `shared-cpu-1x` / 256 MB instance.
- **Bind:** `0.0.0.0:PORT`; TLS terminated by the platform.
- **Durability:** **Litestream** sidecar/embedded, continuously replicating SQLite → S3/R2. Restore-on-boot from object storage. This is what makes SQLite safe on ephemeral cloud disks at ~zero cost.
- **Config (V3):** `AUTH_MODE=multi`, `BIND=0.0.0.0`, secrets via platform env; enable signups/staff; switch collection rules to account-membership + role scoping.
- **Cost target:** free/near-free tier; scales to zero-ish when idle.

[↑ Back to TOC](#table-of-contents)

---

## 10. Roadmap Forward-Compatibility (V1 → V2 Shop → V3 Multi-user Shop)

The PocketBase backend + SQLite data model are the stable platform. Each phase is **additive**.

**V2 — Shop (single operator):** V1 backend unchanged; adds —
1. **Retire htmx routes**, add a JSON-API frontend client — **SvelteKit** (`adapter-static`, embeddable) **or Flutter** (till/tablet/phone; you have Flutter delivery experience). A shop counter app leans Flutter. Both consume PocketBase's **REST + auth JSON API**.
2. **New shop modules (new collections):** `items`/stock (≤100 items), `sales`, cash drawer/reconciliation. Sales write `ledger_entries` with `direction=in`; expenses stay `direction=out`. The generic ledger already supports both.
3. The account becomes a `shop`-type `accounts` record. No schema rewrite — the `account` scope and `direction` field are already present.

**V3 — Multi-user Shop (the sellable product):** V2 backend unchanged; adds —
1. **Staff + roles:** user↔account membership + roles/permissions; `AUTH_MODE=multi`, signups/staff invites on.
2. **Per-org, per-role access rules** — scope by account membership. Schema already carries `account` everywhere → **no migration.**
3. **Deploy** to Fly/Railway with Litestream (see §9), multi-org.

**Guaranteed stable across all phases:** the PocketBase backend, the SQLite money-ledger model (`accounts` + `ledger_entries` + `direction`), the auth machinery, and the REST API contract. Only presentation, modules, and auth *mode* change.

> **Note — V2 Shop deserves its own requirements doc.** Inventory movement, a sell flow, and cash reconciliation are meaningfully more than "money over time." When V1 ships, write a dedicated `V2-SHOP-REQUIREMENTS.md`; this doc only guarantees V1 does not close the door.

[↑ Back to TOC](#table-of-contents)

---

## 11. Decisions (signed off)
1. Default currency = **INR**, timezone = **Asia/Kolkata**. ✅
2. **Full category management** in V1 — add / rename / archive (FR-7 = MUST). ✅
3. **CSV import in V1** (FR-17 = MUST), with dry-run preview. ✅
4. V1 UI runs **behind PocketBase login** even for the single user (FR-21 = MUST). ✅
5. **Receipt/attachment upload** in V1 (FR-A1–A3 = MUST). ✅
6. **Soft-delete + undo + audit fields** in V1 (FR-S1–S4 = MUST). ✅
7. **AI-assisted entry from day 1** (FR-AI1–AI8): text → parser → **pre-filled form** → user review/edit → Save. Parser behind `AIParser` seam, `AI_MODE` config. ✅
8. V1 parser posture = **`rules`** (deterministic, offline, zero cost); `local` (Ollama) and `cloud` (BYO key) are flag-flip postures for later. ✅
9. Parse behaviour = **best-effort pre-fill**, highlight uncertain/blank fields (FR-AI4). ✅
10. UI principle = **minimal must-input, minimal must-show** (inspired by Remember The Milk); AI pre-fill + minimal deterministic UI, form is the confirm step (§7A). ✅
11. **Category seed list** — first run auto-seeds a starter set: **Food, Transport, Groceries, Bills & Utilities, Shopping, Health, Entertainment, Other** (user can rename/archive any; management is already MUST per #2). ✅
12. **Payment method in V1** — add `payment_method` (select: `cash` \| `card` \| `upi` \| `other`) to `ledger_entries` now (FR-PM1 = MUST). A V2 shop wants it and it is cheap now. **Free-form tags are deferred** to the backlog (added filter/UX surface, not load-bearing for V2). ✅
13. **Amount-entry UX** — manual input accepts `1,250` / `1.2k` / `250.50` parsed by the same logic as the `rules` parser; the field shows an INR `₹` prefix; stored values are `amount_minor` (FR-4) and displayed grouped Indian-style (FR-UI6). ✅
14. **Pagination** — classic **paged** list, default page size **50**, newest-first (FR-9). No infinite scroll (htmx-simpler, cheaper). Page size is a config/constant in V1 (FR-9a). ✅
15. **Backup/restore UX** — V1 ships the documented copy-`pb_data` backup (NFR-3) **plus** the CSV export/import already MUST (FR-16/FR-17). An in-app "export all / import all" button is **deferred**. ✅
16. **Receipt capture** — V1 uses a plain file picker (`<input type="file" accept="image/*,application/pdf">`, FR-A1). Native camera capture is **deferred** to the V2 Flutter till app where it matters. ✅
17. **RTM `#category ^date` mini-syntax** — the `rules` parser recognises inline tokens: `#<category>` selects a category by name, `^<date>` sets the date (same relative/absolute grammar as free-text dates). Example: `lunch 250 #food ^yesterday` (FR-AI9 = MUST). ✅
18. **Saved filters / Smart Lists** — **deferred** to the backlog (RTM-style saved queries are nice but not V1-critical). ✅

*(All V1 brainstorm items from §12 are now resolved and locked above.)*

[↑ Back to TOC](#table-of-contents)

---

## 12. Resolved V1 Items (was: brainstorm — now locked into §11)
These were the open brainstorm candidates on resume; each is now a signed-off decision in §11 and reflected in the FR list / data model. Kept here as a resolution record.

| # | Item | Resolution | Lands in |
|---|---|---|---|
| 1 | Category seed list | Seed 8 defaults, all renameable/archivable | §11.11, FR-6 |
| 2 | Payment method / tags | **Add** `payment_method`; **defer** free-form tags | §11.12, FR-PM1, §5.4 |
| 3 | Amount-entry UX | `1,250`/`1.2k`/`250.50`, `₹` prefix, Indian grouping | §11.13, FR-UI6 |
| 4 | Pagination | Paged, size 50, newest-first; no infinite scroll | §11.14, FR-9/FR-9a |
| 5 | Backup/restore UX | copy-`pb_data` + CSV; **defer** in-app export-all button | §11.15, NFR-3 |
| 6 | Receipt capture (mobile-web) | File picker in V1; **defer** camera to V2 | §11.16, FR-A1 |
| 7 | `#category ^date` mini-syntax | **Add** to `rules` parser | §11.17, FR-AI9, §5.6 |
| 8 | Saved filters / Smart Lists | **Defer** to backlog | §11.18 |

**Deferred to backlog (not V1):** free-form tags · in-app export-all/import-all button · native camera capture · saved filters / Smart Lists.

[↑ Back to TOC](#table-of-contents)

---

*End of V1 requirements draft.*

# Expense Management System — V1 Requirements

**Status:** V1 spec, built and released as `v1.0.0` (2026-12-06), extended by the V1.x series released as `v1.1.0` (decisions 32 and 33), `v1.2.0` (decision 36) and `v1.3.0` (decisions 38 and 39) and `v1.4.0` (decision 37, tags; see `docs/process/release.md`); deployment on the owner's Macs is decisions 34 and 35; the bill detail page is decision 36, tags (released in v1.4.0) are decision 37 and the v1.3.0 receipts and CSS base work is decisions 38 and 39 the installed-app start page is decision 40 and the v1.5.0 plan (date range and saved filters, undo a payment, charts) is decision 41 and the Parchment theme is decision 42 and `v1.5.0` (decisions 41 and 42) is released; the split into a personal app (Nidhi Seermai) and a separate shop app (Oorangadi) is decision 43; the v1.6.0 rebrand to Nidhi Seermai and its minor fixes are decision 44; Parchment palette v2 in v1.6.0 is decision 45; Recent (10 on Add, 5 on the Dashboard) is decision 46 and the iCloud Drive backup copy is decision 47; `v1.6.0` (decisions 44 to 47) is released; the v1.7.0 app shell and range-first Ledger are decision 48 and `v1.7.0` is cut by the release PR; the v1.8.0 Projects release (projects, totals by tag, a bill's default project, CSV and backup format 5) is decision 49 and `v1.8.0` is cut by the release PR; the v1.9.0 plan-and-see release (a monthly budget per category, By project and Open projects, the quick-add project token, Duplicate, default tags on a bill, form drafts, the year on every row date and a sticky Ledger header; backup format 6) is decisions 50 to 53 and `v1.9.0` is cut by the release PR; the v1.10.0 refine and test accounts release (separate empty and seeded Test accounts, Duplicate on Add's Recent list, the year on Ledger day headings and Bills due dates, Export CSV in the Ledger result header, a Min and Max amount filter carried by saved filters, the Ledger filter draft, Summary by date range with scaled budgets and a day/week/month chart, By tag overflow and tag delete wording fixes; backup format 7) is decisions 54 to 58 and `v1.10.0` is cut by the release PR; the v1.11.0 account controls, cards and Summary form release (Settings, theme icons, Sign out and version at the foot of the left column with the Account panel removed, Your name on Settings, the four-row Trash card and Delete permanently, the four-row Ledger and Recent card with the Receipt chip, the five-row Bills card, and the Summary range form with an Applied filter section; no migration, backup format 7) is decisions 60 to 63 and `v1.11.0` is cut by the release PR · **Owner:** Agni Eialarasu · **Date:** 2026-09-29 · **Last updated:** 2026-12-18
**Scope of this document:** V1 (personal expenses) in full detail, with forward-compatibility seams for the product roadmap **V1 Expenses → V2 Shop → V3 Multi-user Shop**. This is a requirements spec — no implementation code.

> **Strategic framing:** A personal expense tracker is not itself a sellable product. The sellable product is a **small-shop manager** (V2) and then a **multi-user shop product** (V3). **V1 is therefore the foundation of that product, not the product** — it must be a genuinely useful personal expense tracker *and* lay the money-ledger + account + auth seams the shop needs, **without building shop features.**

---

## 1. Product Overview

A **local, single-user personal expense tracker** that is the **first module of a shop-management platform**. It is architected so V2 adds shop capabilities (items/stock, sales, cash) and V3 adds multi-user/staff + deployment — each additive, **no backend rewrite**.

### 1.1 Roadmap

> **Superseded in part by decision 43 (2026-12-10).** This app stays personal and is to be rebranded Nidhi Seermai (Wealth Flow). V2 Shop and V3 Multi-user Shop are no longer phases of this app; they move to a new repository built from scratch, which takes the Oorangadi name. The lines below are kept as history.

- **V1 — Expenses** (this doc): personal, single-user, local. Proving ground + money-ledger foundation. Released as `v1.0.0`.
- **V1.x — Recurring bills and Dashboard** (`V1X-RECURRING-BILLS.md`, decision 32): first release `v1.1.0`; then tags, saved filters and other small items. Monthly budget per category is V2+.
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
- No budgets / recurring expenses / charts in V1 (later backlog). Recurring bills move to V1.x (decision 32); monthly budget per category is V2+.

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

---

## 3. Functional Requirements (V1)

IDs use `FR-` prefix. **MUST** = required for V1; **SHOULD** = strongly desired; **MAY** = optional.

### 3.1 Expense CRUD
- **FR-1 (MUST)** Add an expense with: amount, category, date, note (optional), payment method (optional: `cash | card | upi | other`; blank allowed and not highlighted as uncertain).
- **FR-2 (MUST)** Edit any field of an existing expense.
- **FR-3 (MUST)** Delete an expense (with a confirm step in the UI).
- **FR-4 (MUST)** Amount stored as an integer count of minor units (e.g. paise/cents) to avoid floating-point drift; displayed as decimal.
- **FR-5 (MUST)** Date defaults to today; user can set any past/future date.

### 3.2 Categories
- **FR-6 (MUST)** A managed set of categories. First run seeds 10 editable defaults: Food & Dining, Groceries, Transport, Bills & Utilities, Rent, Shopping, Health, Entertainment, Education, Other. "Other" is the parser fallback and can be neither renamed nor archived.
- **FR-7 (MUST)** User can add / rename / archive categories (full category management in V1), and restore an archived one. See decision 30.
- **FR-8 (MUST)** Every expense references exactly one category.

### 3.3 Listing & Filtering
- **FR-9 (MUST)** List expenses, most recent first, server-side paginated at 25 per page with a "Load more" button (htmx append). Totals (FR-13/14) are computed over the whole filter, not the visible page.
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
- **FR-A3 (SHOULD)** Accept common image + PDF types; enforce a max file size (e.g. 5 MB). The upload control is `<input type="file" accept="image/*,application/pdf" capture="environment">`: camera offered on phones, plain picker on desktop. No custom `getUserMedia` UI; client-side downscale only if 5 MB rejections become a complaint.

### 3.6a Backup
- **FR-B1 (SHOULD)** Settings -> Backup downloads a `.zip` containing `ledger_entries.csv`, `categories.csv`, a `receipts/` folder and a manifest with the schema version. In-app restore is deferred to V1.1; restore is an ops step (unzip, or copy `pb_data` back), see §8.

### 3.7 Soft-delete & Audit
- **FR-S1 (MUST)** Delete is a **soft-delete**: set `deleted_at`; the row is retained, hidden from normal lists.
- **FR-S2 (MUST)** A trash view lists soft-deleted entries with **undo/restore**.
- **FR-S3 (SHOULD)** A documented purge (hard-delete) of trashed rows older than N days (manual/admin in V1).
- **FR-S4 (MUST)** Every row carries audit fields: `created`, `updated` (PB-managed) and `created_by` (the user; single user in V1, real in V3).

### 3.8 AI-Assisted Entry (chat-to-form, propose → review → commit)
- **FR-AI1 (MUST)** A **quick-add text box**: the user types natural language (e.g. "spent 250 on lunch yesterday, cash") and submits it to a parse endpoint.
- **FR-AI2 (MUST)** The configured parser returns a structured **proposal** — `{amount_minor, category, date, note, direction}` — that **pre-fills the expense form**. It **never writes to the DB**.
- **FR-AI3 (MUST)** The pre-filled form is the **confirm step**: the user reviews/edits any field and presses Save; deterministic server code validates and commits. This is the single point where money is written.
- **FR-AI4 (MUST)** **Best-effort pre-fill**: fill confidently-parsed fields, leave unparsed/ambiguous fields blank, and **visually highlight** the fields that need attention.
- **FR-AI5 (MUST)** **Graceful degradation**: if the parser is off (`AI_MODE=none`), down, or returns nothing, the form simply appears empty for manual entry. The form always works without AI.
- **FR-AI6 (MUST)** The parser is selected by `AI_MODE` behind an `AIParser` interface — **`rules` (default)**, `local`, `cloud`, `none` — all returning the same proposal shape (see §5.6 and §AI).
- **FR-AI7 (MUST)** V1 default parser is **`rules`**: a deterministic Go parser (no model, offline, zero cost). It parses amount, relative/absolute dates, and matches category keywords against the **user's own category list**; `direction` is always `out` in V1.
- **FR-AI8 (SHOULD)** The raw input text and the parser confidence are retained on the created entry (`ai_source_text`, `ai_confidence`) for future learning/debugging.
- **FR-AI9 (MUST)** The `rules` parser supports explicit tokens that override heuristics with confidence 1.0 (see §5.6): `#category`, `^date`, `@payment`, and from v1.4.0 `+tag` (decision 37). Tokens are stripped from `note`; quick-add offers `#` autocomplete from the category list.

### 3.9 Auth (single-user seam)
- **FR-18 (MUST)** Exactly one local user account exists in V1; signups are disabled.
- **FR-19 (MUST)** Every expense row carries a `user` (owner) reference from day one, even though only one user exists — this is the multi-user seam.
- **FR-20 (MUST)** The PocketBase admin UI is reachable locally for data/user inspection, protected by an admin account.
- **FR-21 (MUST)** V1 app UI runs **behind PocketBase login** — the single local user must authenticate before accessing any expense screen. `AUTH_MODE=single` = one account, signups off, login required. (This also exercises the real auth path from day one, de-risking V2.)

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

---

## 5. Data Model (PocketBase Collections)

Modeled as PocketBase collections. The `user` relation is present in V1 to make V2 multi-user a rules change, not a schema change.

### 5.1 `users` (PocketBase auth collection — built in)
- Standard PocketBase auth collection (id, email, password hash, verified, created, updated).
- Adds one field: `account` (relation → accounts). It is the user's owning account in V1 and is what API rules compare against (`account = @request.auth.account`). V3 replaces it with a membership relation.
- **V1:** one record seeded (the local user, linked to the single `personal` account), signups disabled, **login required**.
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
| `payment_method` | select | optional: `cash` \| `card` \| `upi` \| `other`; blank allowed |
| `note` | text | optional |
| `receipt` | file | optional attachment (image/PDF, ≤ 5 MB) — FR-A1 |
| `source` | select | `manual` in V1; V2 adds `sale`, `cash_adjustment`, etc. |
| `ai_source_text` | text | optional — the raw natural-language input, if entry came via quick-add |
| `ai_confidence` | number | optional — parser confidence 0–1 |
| `created_by` | relation → users | audit — who created the row (single user in V1) |
| `deleted_at` | date | soft-delete marker; null = active, set = trashed (FR-S1) |
| `created` / `updated` | autodate | PB-managed |

> **V1 presentation note:** the UI calls these "expenses" and only ever creates `direction=out` rows. The generic ledger shape is internal — it does not leak shop concepts into the V1 UX.

### 5.6 The `AIParser` seam
The natural-language parser sits behind one interface so the posture is a config swap (`AI_MODE`), never a rewrite — the same pattern used for auth and storage.

```
AI_MODE = rules (default) | local | cloud | none

interface AIParser {
    Parse(text, userCategories, tz) → ExpenseProposal{
        amount_minor, category, occurred_on, note, direction, confidence
    }
}
```
- **`rules`** (V1 default): deterministic Go parser. No model, offline, zero cost.
  - **Amount:** matches `250`, `₹1,250`, `1.2k`, `250.50`; strips separators; converts to minor units. Uses `internal/money` only. Also accepts a preceding `Rs`, `Rs.` or `INR` and a trailing `/-` (`250/-`). The first valid amount wins; a second different amount in the text highlights the amount field.
  - **Date:** relative (`today`, `yesterday`, `tomorrow`, `day before yesterday`, `last friday`, `3 days ago`) and absolute; resolved in `APP_TZ`; defaults to today. A date that was not typed is not highlighted.
    - **Numeric dates are day-first** (Indian convention): `12/3` is 12 March and `03/04` is 3 April. Accepted forms: `D/M`, `D/M/YYYY` (also with `-` or `.`; a two-digit year means 20YY) and ISO `YYYY-MM-DD`.
    - Month names (English, full or three letters): `12 dec`, `dec 12`, `12 december 2026`, with optional `st`/`nd`/`rd`/`th`.
    - A date with no year uses the current year, or the previous year if that date would be later than today. An impossible date (`31/2`, 29 Feb in a non-leap year) is not treated as a date.
    - `last <weekday>` is the most recent such weekday strictly before today. A bare `<weekday>` (or `this <weekday>`) is the most recent such weekday on or before today, so it is today when today is that weekday.
  - **Category:** keyword-match against the **user's own category names** (so it improves as categories are added); leaves blank if no confident match. A word counts only when it equals a whole word of exactly one category name (words under 3 letters and `and`, `the`, `of`, `for`, `to`, `on`, `in`, `at` are ignored). There is no stemming and no synonym or alias list in V1, so `lunch` does not map to Food & Dining; an alias list is a V1.1 idea. The bare word `other` resolves the category Other and is never a payment method.
  - **Direction:** always `out` in V1.
  - **Payment method:** keywords `cash`, `card`, `upi`, `gpay`, `phonepe` set `payment_method` (gpay/phonepe map to `upi`). Two different keywords in one text leave it blank. A blank payment method is never highlighted. `@other` is valid as an explicit token only.
  - **Explicit tokens (FR-AI9):** override heuristics, confidence 1.0; free-text heuristics still run for anything not tokenised.
    - `#food`: matched against the user's categories in tiers: exact name, then name prefix, then the prefix of any word of the name; the first tier with a match is used, and exactly one match resolves it. An ambiguous or unknown token leaves the category blank and highlighted (`#e` matches both Entertainment and Education).
    - `^fri`, `^12/3`, `^yesterday`: reuse the existing date resolver.
    - `@upi`: sets `payment_method`.
    - Example: `250 lunch #food ^yesterday @cash`.
    - `+office` (v1.4.0, decision 37, TG-10): up to 5 tag names; a token must start with a Unicode letter, so `+500` is not a tag and a number with a leading plus sign is still read as an amount. A name matches the account's existing tags ignoring capitals and reuses the stored spelling; an unknown name is proposed as typed and nothing is created until Save. Duplicates collapse. A letter-led token that breaks a tag rule (over 30 characters, contains `;` or `,`) or comes after the fifth stays in `note`. Tags never highlight a field and do not change the confidence.
  - **Proposal details:** the parser returns an integer confidence percent (50 for a found amount, 30 for a resolved category, 20 for an explicit date or 10 for the default date). The UI stores it as `ai_confidence` = percent / 100 together with the raw text in `ai_source_text` (FR-AI8), only when the entry was filled through the quick-add box. Notes are cleaned: the verbs spent, paid, pay, bought, buy, got and leading or trailing connective words are removed, and the note is cut at 500 characters.
  - **Modes in V1:** only `rules` and `none` exist. `local` and `cloud` are accepted by the configuration but behave like `none` (the quick-add box is hidden) and log one startup warning.
  - **Token autocomplete:** typing `#` in the quick-add box suggests the user's categories; accepting inserts `#` plus the first word of the name in lower case (for example `#food`). Two categories that share a first word stay ambiguous until the user types more.
- **`local`:** Ollama (separate process) — same interface, same proposal shape.
- **`cloud`:** OpenAI/Anthropic bring-your-own-key — same shape.
- **`none`:** no parsing; form starts empty.

**Invariant:** every backend returns the same `ExpenseProposal`; the **form** consumes it and the **user Save** commits. The parser is a convenience layer over a normal form, never the source of truth. **V2 shop inherits this for free** — "sold 3 × item at 50" parses into a sale proposal (`direction=in`) the same way.

### 5.5 Access rules (the seam in action)
- **V1:** the single local user must be logged in; API rules scope reads/writes to the one seeded `account`.
- **V3:** rules change to scope by the user's account membership + role — per-org, per-role isolation with **no schema migration** (the `account` relation is already present everywhere).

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
| `ADMIN_EMAIL` / `ADMIN_PASSWORD` | — | Bootstraps the PocketBase superuser (admin UI) on first run |
| `USER_EMAIL` / `USER_PASSWORD` | — | Bootstraps the single app user on first run. Separate from the admin credentials. Ignored once the user exists |

---

## 7. Route Surface (V1, htmx)

Server-rendered HTML pages + htmx fragment endpoints (illustrative, not final):

- `GET  /`                     → V1: redirects to Add. **V1.x: the Dashboard** (Due soon, This month, Recent; decision 32)
- `GET  /bills`, `/bills/{id}`, `/bills/{id}/pay` → **V1.x**: recurring bills list, detail and Mark paid (pre-filled Add form); see `V1X-RECURRING-BILLS.md`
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
- `GET  /export.csv`           → CSV export (honors filters; `month=all` for everything)
- `GET  /settings/backup.zip`  → full backup zip (FR-B1)
- `GET  /data`                 → Import / Export page; `GET /import-sample.csv` sample file
- `POST /import`               → CSV import preview (no write); `POST /import/confirm` writes the rows
- `GET  /expenses/{id}/receipt`→ the receipt file, signed-in only (FR-A2)
- `GET  /summary`              → monthly summary (FR-13, FR-14)
- `GET  /healthz`              → liveness

**Note:** PocketBase's built-in REST API (`/api/collections/expenses/records`, `/api/collections/users/...`) is *also* live underneath in V1 (used by the admin UI). This is the exact JSON API V2's SvelteKit/Flutter client will consume — no new API to build for V2.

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
- **FR-UI6 (MUST)** Amount input is one text field with `inputmode="decimal"` and a static `₹` prefix. It accepts `1250`, `1,250`, `1.2k`, `250.50` via the same normaliser as the parser (one code path). Max 2 decimals; negative, zero and >2 decimals are rejected; stored as paise server-side.
- **FR-UI7 (MUST)** Amounts display with lakh/crore grouping (`₹1,25,000.50`) through a single formatter. Lists drop `.00` for whole rupees; the form keeps it.
- **FR-UI8 (MUST)** Every user-visible string comes from the message table (`internal/i18n`) through one template function; none are hard-coded in templates or handlers. V1 ships with English and, as the last V1 step, Tamil. See `UI-DESIGN.md` section 6.
- **FR-UI9 (MUST)** Styling uses vendored Pico CSS plus one `app.css`. The theme follows the OS (light/dark) with a manual Auto/Light/Dark override. See `UI-DESIGN.md` sections 2 and 3.
- **FR-UI10 (MUST)** Layout is mobile-first with one centered column and a top nav of Add, Ledger, Summary and More, per the wireframes in `UI-DESIGN.md` sections 4 and 5. **From V1.x (decision 32)** the top nav is Dashboard, Add, Ledger and More, with Summary and Bills in the More menu.

---

## 8. Local Installation & Run (V1, macOS)

**Prerequisites:** Go 1.22+ toolchain (build only; the shipped binary needs nothing).

**Build & first run (documented for the build phase):**
1. Build the single binary: `go build -o expense-tracker ./cmd/server`
2. Set bootstrap env: `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `USER_EMAIL`, `USER_PASSWORD` (first run only).
3. Run: `./expense-tracker` → serves at `http://127.0.0.1:8090`.
4. Open the admin UI once to confirm the admin account and seed the single `personal` account + local user + default categories.
5. Data lives in `./pb_data/` — **back up by copying that directory** (`cp -r pb_data <dest>`); this is the real disaster-recovery path. Restore = copy it back (or unzip a Settings -> Backup export, FR-B1) with the app stopped.

**macOS launch-on-login (optional, V1 convenience):** a `launchd` plist or a simple `brew services`-style wrapper — documented, not required.

---

## 9. Deployment (designed now, first used in V2/V3 — not built in V1)

- **Container:** distroless/`scratch` image, single binary + `pb_data` volume. Target image < 25 MB.
- **Platform:** Fly.io (or Railway). Smallest `shared-cpu-1x` / 256 MB instance.
- **Bind:** `0.0.0.0:PORT`; TLS terminated by the platform.
- **Durability:** **Litestream** sidecar/embedded, continuously replicating SQLite → S3/R2. Restore-on-boot from object storage. This is what makes SQLite safe on ephemeral cloud disks at ~zero cost.
- **Config (V3):** `AUTH_MODE=multi`, `BIND=0.0.0.0`, secrets via platform env; enable signups/staff; switch collection rules to account-membership + role scoping.
- **Cost target:** free/near-free tier; scales to zero-ish when idle.

---

## 10. Roadmap Forward-Compatibility (V1 → V2 Shop → V3 Multi-user Shop)

> **Superseded by decision 43 (2026-12-10).** The shop is a separate app in its own repository; nothing in this section is planned for this app any more. Kept as history.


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

*(All V1 brainstorm items are resolved; see decisions 11-17 below and §12.)*

11. **Category seed list** = 10 editable defaults (FR-6). ✅
12. **`payment_method`** (`cash|card|upi|other`, optional) added to V1 (§5.4, FR-1); **tags deferred to V1.1**. ✅
13. **Amount-entry UX** = single text field, `₹` prefix, shared normaliser, lakh/crore display (FR-UI6, FR-UI7). ✅
14. **Pagination** = server-side, 25/page, "Load more" (FR-9). ✅
15. **Backup** = in-app full-export zip (FR-B1); **in-app restore deferred**, restore via `pb_data` copy (§8). ✅
16. **Receipt capture** = file input with `capture="environment"`, no custom camera UI (FR-A3). ✅
17. **Rules mini-syntax** `#category ^date @payment` added (FR-AI9, §5.6); **Smart Lists (saved filters) deferred to V1.1**. ✅
18. **UI language** = English first; **Tamil UI is the last V1 step** (milestone M7a). Every string goes through the message table from the first template (FR-UI8); Tamil text is owner-approved, never invented. ✅
19. **CSS** = **Pico CSS v2.1.x**, vendored, plus one `app.css`; no CDN, no build step, no other framework (FR-UI9). ✅
20. **Theme** = automatic light/dark from the OS with a manual Auto/Light/Dark override stored in `localStorage` (FR-UI9). ✅
21. **Layout** = mobile-first, one centered column, top nav Add / Ledger / Summary / More; details and wireframes in `UI-DESIGN.md` (FR-UI10). Accent color = jade (Pico theme); Western digits in both languages; Tamil covers the whole UI including errors. Wireframe approval pending. ✅
22. **Bootstrap and scoping (M1)** = the app user is seeded from `USER_EMAIL`/`USER_PASSWORD`, separate from the superuser (`ADMIN_*`); `users` gets an `account` relation that API rules compare against; the seeded "Other" category can be neither renamed nor archived; the schema is defined in Go migrations. ✅
23. **PWA** = V1 ships an installable web manifest and icons only (with the branding item OOR-002). No service worker and no offline mode. Offline entry is considered for V2 together with the frontend choice. ✅
24. **Parser details (M4)** = recorded in §5.6: numeric dates are day-first, weekday rules, `Rs`/`INR`/`/-` amounts, category matching by whole words of the user's own category names (no aliases in V1), the bare word `other` is a category and never a payment method, `local` and `cloud` behave like `none` in V1. ✅
25. **Receipts are private (M5)** = the `receipt` file field is protected (PocketBase file URLs need a token); receipts are shown only through the signed-in route `GET /expenses/{id}/receipt`, which returns 404 for other accounts, trashed entries and entries without a receipt. The file type is decided from the file content (JPEG, PNG, GIF, WebP, PDF, HEIC, HEIF, AVIF; SVG and HTML are rejected), the size limit is exactly 5 MiB, and the stored name is generated, never the uploaded one. EXIF (GPS) data is kept as uploaded; stripping it is deferred to V1.1. ✅
26. **CSV (M6a)** = columns `date,amount,category,payment_method,note`; export is UTF-8 with a BOM, CRLF, rupee amounts with two decimals and category names; text cells that start with `=`, `+`, `-`, `@`, TAB or CR get a leading quote on export and import reverses it. Import accepts ISO or day-first dates, validates every row on the server, matches categories by name among the account's active ones (never creates them; unknown or archived is a row error), marks duplicates in the preview and skips them unless the user opts in, and writes in one transaction. Limits: 1 MiB and 2000 rows. Imports only add entries. Export, import, export is byte-identical. ✅
27. **Backup zip (M6b)** = Settings -> Backup downloads `oorangadi-backup-<date>.zip`: `ledger_entries.csv` (all entries including the Trash, with ids and `deleted_at`), `categories.csv` (archived included), `receipts/<entry id>/<file>`, `README.txt` and `manifest.json` (format version, counts, latest migration as schema version, size and sha256 of every file, missing receipts). It holds no users, passwords or e-mail addresses and is not encrypted (deferred to V1.1). It is streamed, holds no database lock, and the route refuses requests browsers mark as cross-site. V1 has no in-app restore: the disaster-recovery path is copying `pb_data` back with the app stopped (`docs/process/backup-restore.md`). ✅
28. **Pico CSS is archived upstream (2026-12-05)** = keep the vendored v2.1.1 for V1; nothing depends on npm or a CDN. Revisit if a browser change breaks the UI (patch the vendored copy and `app.css` first) or when the V2 frontend is chosen. See `docs/process/backlog.md`, Dependency watch. ✅
29. **Icons (OOR-004, extended by OOR-005 to the More menu items)** = a small inline-SVG set (Lucide, ISC, 20 icons at most) for the nav, the More menu items and key actions only, always beside the visible text label. This replaces the earlier "no icons in V1" line in `UI-DESIGN.md`. No icon font, CDN, JS or CSP change; no new i18n strings. Details in `UI-DESIGN.md` section 2.1. ✅
30. **Category management (M7c)** = page `/categories` under More (route `GET /categories`, `POST /categories` to add, plus rename, archive and restore actions). Add, rename, archive, and **restore** an archived category (restore added because import rejects archived names and an archived category could otherwise never return). Names are trimmed, 1 to 40 characters, and unique per account ignoring capitals, archived categories included. "Other" can be neither renamed nor archived (decision 22); its buttons are not offered and a forced request is refused. Archiving never changes existing entries, which keep the category; archived categories are not offered on the Add form or by the parser or CSV import (as today). Archive asks for confirmation. All text comes from the approved Tamil register batch T9 (27 strings, approved 2026-12-06). ✅
31. **Hardening (M7b)** = login attempts are limited in memory per direct peer address (5 failures in 15 minutes, then HTTP 429 with `Retry-After`; proxy headers are ignored; a successful login clears the count), because PocketBase's own rate limiter does not cover the app's `/login` route. Sign-out rotates the user's PocketBase token key, so an old session cookie stops working on every device (accepted for a single-user app), and signed-in pages are sent with `Cache-Control: no-store`. State-changing routes are protected by the cross-origin check (`Sec-Fetch-Site` and `Origin`); the session and language cookies are HttpOnly, SameSite=Lax and Secure on HTTPS. `docs/process/launchd.md` documents running the app at login; the NFR-1 to NFR-10 checklist was recorded in PR #35. ✅
32. **V1.x series: recurring bills and Dashboard (owner decision 2026-12-06, approved as proposed)** = recurring bills is the first V1.x item and the first release is `v1.1.0`; monthly budget per category moves to V2+. Requirements are in `V1X-RECURRING-BILLS.md`. Bills have cycles monthly, quarterly, yearly and one-time. Mark paid opens the Add form pre-filled and the owner's Save writes a normal ledger entry and advances the due date in one transaction; Skip this cycle advances the date with no entry; overdue is a badge only and nothing is posted automatically; the due-soon window is 7 days. The home page becomes a **Dashboard** at `/` with exactly three cards in this order (Due soon, This month, Recent). Nav option A: Dashboard, Add, Ledger and More, with Summary and Bills under More. `/bills/calendar` is reserved, not built. New collection `recurring_bills` and an optional `bill` link on `ledger_entries`. Tamil strings go through the approval register as in V1. Milestones B0 to B6 are in the requirements doc. ✅
33. **Backup zip format 2 (B5a, PR #52, merged 2026-12-06)** = the backup zip (decision 27) now has `manifest.json` `format_version` 2: a new file `recurring_bills.csv` (every recurring bill of the account, soft-deleted ones included, formula-safe, amounts in rupees from paise, due date in `APP_TZ`) and a `bill_id` column appended last in `ledger_entries.csv`, so the first five columns the CSV import reads are unchanged. The manifest counts gain `bills`. The Settings page counts are unchanged. Zips made before this are format 1 and have no bills. Restore stays a `pb_data` copy (`docs/process/backup-restore.md`). **Later formats:** format 3 (v1.4.0, decision 37) adds `tags.csv` and the `tags` and `tag_ids` columns, appended last in `ledger_entries.csv`; format 4 (v1.5.0, decision 41) adds `saved_filters.csv` and the `paid_due` column, appended last, and the manifest counts gain `tags` and `saved_filters`; format 5 (v1.8.0, NS-059) adds `projects.csv`, the `project` and `project_id` columns appended last in `ledger_entries.csv` and a `project_id` column appended last in `recurring_bills.csv`, and the manifest counts gain `projects`. Each format keeps the earlier columns in place and zips of an earlier format are not read back. ✅
34. **Deployment on the owner's two Macs (OOR-011, PR #61, merged 2026-12-07)** = `just deploy <staging|private> [ref]` (`scripts/deploy.sh`, `docs/process/deploy.md`). The MacBook is **staging** and ad-hoc testing (foreground, port 8190, any ref, placeholder credentials allowed with a warning); the iMac is **private prod** (`launchd` agent `local.oorangadi`, port 9090, an annotated `vX.Y.Z` tag in `origin/main` or `main`, real credentials required, exposed only through `tailscale serve`, never `tailscale funnel`). Each Mac has its own `~/prod-home/oorangadi/{app,data,env,run}` and `~/prod-home/_shared/{launchd,backups,logs}` (shared in layout with arivagam-lab; the script touches only Oorangadi's files); git origin is the only thing the two Macs share. A **machine guard** decides each Mac's role from `~/prod-home/_shared/machine-role` or the model (`iMac*` private, `MacBook*` staging) and refuses the other target, also in a dry run, with no override flag; test hooks work only for a plain folder under the system temp directory that is not the real prod home. The app always binds `127.0.0.1` (NFR-4 holds); `start.sh` runs it with a clean environment (`env -i`). Every deploy backs up `data/` first (verified copy, never auto-deleted); rollback is by hand (migrations only move forward). First-run credentials are used only while no user exists, so changing `env/.env` later does not change a password (`docs/process/deploy.md`, Credentials). Known limits, not yet verified behind `tailscale serve`: the shared sign-in limiter (one `127.0.0.1` bucket), cookies shared with other apps on the same tailnet hostname, the `Secure` flag via `X-Forwarded-Proto`, and the cross-origin check against the tailnet host. Agents never run `deploy private`, `launchctl` or `tailscale`. ✅
35. **Private prod URL: a Tailscale Service, no path prefix (OOR-012, owner decision 2026-12-07)** = on the iMac, Oorangadi is published as the Tailscale Service `svc:oorangadi` at `https://oorangadi.tail1a4155.ts.net/` (tailnet only, never funnel), proxying `127.0.0.1:9090`. Path URLs (`/oorangadi`) and a `BASE_PATH` setting are **not** built; Oorangadi stays a root-mounted app, and each app keeps its own browser origin. To host a Service the iMac carries the tag `tag:server`, which replaces its user identity (key expiry off; the tailnet policy is allow-all); setup is by hand in the Tailscale admin console and with `tailscale serve --service=svc:oorangadi --https=443 127.0.0.1:9090` (`docs/process/deploy.md`). The old `https://eialarasus-imac-1.tail1a4155.ts.net:10000` mount is retired, removed by the owner. Arivagam later moved to its own Service too (owner report, 2026-12-08; recorded in its own repo), and its old mounts on 443 and 8443 are gone. Verified by the owner on 2026-12-07: sign-in, Dashboard, Ledger, adding an expense and a receipt upload from a Mac and an iPad Mini; the session cookie is Secure, HttpOnly and SameSite=Lax. ✅
36. **Bill detail page and payment history (owner decision 2026-12-08, v1.2.0)** = `GET /bills/{id}` shows one bill and its payment history: the account's non-deleted ledger entries linked to the bill (`ledger_entries.bill`), newest first, 12 per page with Load more, plus the number of payments, the total paid (integer paise) and the last payment date over the whole set. It is read-only apart from the existing Mark paid and Skip actions; each Bills row gets a History link. **History only:** trashing a paying expense does not move the due date back, and an undo of a payment is not built (it would need a field on `ledger_entries` recording the due date paid, a migration and backup format 3, and is a later backlog item). Skips are not listed. Strings come from Tamil batch T18. It ships with OOR-015 (row button labels) as `v1.2.0`. Requirements: `V1X-RECURRING-BILLS.md` section 3.4. ✅
37. **Tags (owner decision 2026-12-08; first labelled v1.3.0, relabelled `v1.4.0` by decision 38)** = free-form tags on expenses, approved as proposed in `V1X-TAGS.md`. A tag is a per-account name (1 to 30 characters, unique ignoring capitals, no `;` or `,`); an expense has 0 to 5 of them (a multiple relation `ledger_entries.tags` to a new `tags` collection, stored by PocketBase as a JSON array). Tags are created on the fly when an entry is saved, in the same transaction; a Tags page under More lists, renames and deletes them (delete removes the tag from every entry, including trashed ones, and has no Undo; the confirmation states the count); rows show text chips; the Ledger gets a tag filter whose total and export link follow it. Quick add accepts `+tag` tokens (a tag starts with a letter) and only proposes; nothing is created until Save. There are no totals by tag (decision 49 supersedes only this sentence: from v1.8.0 Summary has a By tag card, labelled as non-additive) and no saved filters (a later item that needs a date range in the Ledger). CSV export and import carry an optional `tags` column; the backup zip becomes **format 3** (`tags.csv` plus `tags` and `tag_ids` columns appended last to `ledger_entries.csv`; decision 33 describes format 2). A Tags icon raises the icon cap from 20 to 21. Milestones G0 to G6 are in the requirements doc; the release is `v1.4.0`, after `v1.3.0`. ✅
38. **Receipts: downscale and a viewer modal (owner decision 2026-12-08, v1.3.0)** = approved as proposed in `V1X-RECEIPTS.md`. Photos (JPEG, PNG, WebP, GIF, decided by content) are accepted up to 25 MiB and processed by server code: refused above 40 million pixels, decoded, rotated by their EXIF orientation, transparency flattened on white, scaled down to at most 2000 px on the long edge (never up) and stored as a JPEG at quality 85, at most 5 MiB (one retry at quality 75). New image receipts carry no EXIF, so no GPS position is stored; this replaces the EXIF part of decision 25. PDF, HEIC, HEIF and AVIF keep the 5 MiB limit and are stored as uploaded; receipts stored earlier are not changed. The create and update body cap rises to 26 MiB. No cgo and no network; `golang.org/x/image` becomes a direct dependency and `disintegration/imaging` is not used. The Receipt links on the Ledger and Add rows and in the edit form open a modal `<dialog>` loaded from `GET /expenses/{id}/receipt/view` (an image in an `<img>`, a PDF in an `<iframe>`, plus Open in a new tab and Download links), instead of a new tab. There is no migration; the `receipt` field keeps its 5 MiB maximum. Milestones R0 to R5 are in the requirements doc. ✅
39. **CSS base: from Pico 2.1.1 to Blades (owner decision 2026-12-08, v1.3.0)** = Pico is archived upstream (decision 28); Blades is a maintained, MIT-licensed fork with the same `--pico-*` variables (version 3.1.4 when checked), and the owner chose to move to it. It is done last and on its own: a spike compares the candidate files with the vendored jade Pico (no merge), the owner picks the file (the Operator expects the Pico core fork), then one PR replaces the vendored file, moves the jade palette into `app.css` and updates `VENDOR.md` and the licence files, with no template change. The owner's visual pass at 1280 px and 390 px, light and dark, English, Tamil and bilingual, is the acceptance test; the PR is revert-safe. Adopting Blades features (compact mode, popover menus, the invoker modal) is a separate later decision. **File chosen (owner, 2026-12-08, after the spike):** the Pico core fork `pico.min.css` from `@sveti/blades@3.1.4` (71,584 bytes, SHA-256 `b73c43f4864c539f530abe0083b510dd4bccf15bee758a3fa4dc8bb64aef89a9`). It uses `light-dark()`, so the minimum browsers become Safari 17.5 on iPhone, iPad and Mac (was 15.4) and Chrome 123. The owner confirmed both of their devices run iOS 17.5 or newer. ✅
40. **Installed-app start page and the rupee prefix tint (owner decision 2026-12-08, built as OOR-021, PR #88)** = the web app manifest `start_url` is `/` (the Dashboard) instead of `/add`; `scope` stays `/`. The owner chose the Dashboard so a launch from the home screen shows Due soon, This month and Recent first; Add is one tap away in the nav. Sign-in already landed on `/`. A copy installed before this change may need removing and re-adding to pick up the new manifest. The same PR fixed the CSS variable behind the rupee prefix on the amount field: Pico 2.1.1 spelled it `--pico-card-sectionning-background-color` (double n) and Blades 3.1.4 spells it `--pico-card-sectioning-background-color`, so after decision 39 the prefix lost its background; `app.css` now uses the Blades spelling and the prefix has the card-section tint in light and dark. Ships in the next release (`v1.4.0`). ✅
41. **v1.5.0: Ledger date range and saved filters, undo a payment, Summary charts, self-test fix (owner decision 2026-12-09, approved as proposed)** = requirements are in `V1X-FILTERS-UNDO-CHARTS.md` (milestones F0 to F7, one release `v1.5.0`). The Ledger gets From and To dates (at most 3 years) that combine with category, tag and search, and the total, Load more and Export CSV follow them. Saved filters (up to 20 per account) store a period (This month, Last month, Last 30 days, Last 90 days, This year, or a fixed range), a category, a tag and a search text, are applied through ordinary query parameters, and fall back to All for a missing category or tag. Mark paid records the due date it paid in a new `ledger_entries.paid_due` field; Undo payment is offered only on a bill's most recent active payment that has `paid_due`, runs in one transaction (the expense goes to the Trash with its bill link and `paid_due` cleared, the due date goes back, a settled one-time bill is reactivated) and refuses when the bill has moved since. Payments made before `v1.5.0` cannot be undone. The Summary page gets one server-rendered SVG chart (Last 12 months), with no library or script and the amounts also as text; the existing category list already draws a bar for each category, so no second chart is added (amended 2026-12-09). One migration adds the `saved_filters` collection and `paid_due`; backup becomes format 4. The deploy self-test reads the expected tag from its own clone and, in test mode only, can use a free private port (OOR-014). ✅
42. **Parchment theme and a header theme switch (owner decision 2026-12-09)** = the app's colours change from the jade palette to Parchment, the default palette for every project of the owner (cream light, warm dark, orange accent; the values come from the owner's shared palette file and are copied into `internal/web/static/app.css`). The theme switch (Auto, Light, Dark; saved in `localStorage` as `oorangadi.theme`, applied before first paint) moves from Settings to an icon button in the header, after More. The Settings page loses its theme section. The brand icons and the manifest colours follow the new accent. Built as OOR-033, in v1.5.0. `just validate` gains a last step that checks the palette values against the shared file when the owner's `_my_works` link exists, and prints a skip message when it does not. ✅
43. **Split into a personal app and a separate shop app (owner decision 2026-12-10)** = this repository stays the personal spending app and is to be rebranded **Nidhi Seermai** (Wealth Flow). The shop is a new repository built from scratch in its own chat; it takes the **Oorangadi** (Local Shop) name. V2 Shop and V3 Multi-user Shop (sections 1.1 and 10) are no longer phases of this app, and its data is not shared with the shop. Nidhi Seermai keeps its stack: PocketBase as a Go framework, Go templates, htmx and Blades CSS. Push notifications, offline entry and an installed phone app are not requirements. Its UI is to be redesigned with the shelved Nidhi Seermai app (Vue, Supabase, Capacitor) as the reference for screens only, in a later requirements doc. The rename of the repository, the app, the iMac deploy (folders, `launchd` label, Tailscale Service) and the brand is planned and approved separately; until then the app, code and deploy keep the name Oorangadi. ✅
44. **v1.6.0: rebrand to Nidhi Seermai and minor fixes (owner decisions 2026-12-11)** = requirements are in `V1X-REBRAND.md`. The English name is Nidhi Seermai and the Tamil name நிதி சீர்மை; the sign-in page adds the subtitle Wealth Flow (செல்வ ஓட்டம்) above the unchanged tagline. The logo is direction A, three rising chevrons on `#bf5333`. New items use ids `NS-nnn` from NS-041; OOR-034 to OOR-040 keep theirs. The Go module, binary, session cookie, theme key (the old value is carried over), download names and forward-looking docs take the new name; history keeps Oorangadi. The iMac and MacBook deploys are renamed in the same release (`~/prod-home/nidhi-seermai`, `local.nidhi-seermai`, `svc:nidhi-seermai`) through a one-time move run by the owner. The release also carries OOR-036 (in-app confirmation dialog), OOR-037 (tag delete asks only when the tag is in use, changing TG-8), OOR-038 (Recent shows the last 10 added or edited, by `updated`, changing UI-DESIGN 5.1), OOR-034 (the flaky test) and OOR-040 (scheduled PocketBase backups; the off-machine copy is still open). No migration and no backup format change. ✅
45. **Parchment palette v2 in v1.6.0 (owner decision 2026-12-11)** = OOR-035 moves from v1.7.0 into v1.6.0 and is built before NS-042. `app.css` takes the two roles that the shared palette file added in version 2 (MH-013, owner decision 2026-12-09): `focus` for a solid focus ring (`#b44c2d` light, `#f4a261` dark) in place of the translucent accent, and `border_strong` for form-field borders (`#958676` light, `#766b60` dark); cards, the header and dividers keep `border`. The Parchment drift step of `just validate` then passes again. CSS only. ✅
46. **Recent: Add page 10, Dashboard stays 5 (owner decision 2026-12-12)** = refines OOR-038 in decision 44. The Recent list on the Add page shows the last 10 expenses added or edited, newest first, by `updated`. The Recent card on the Dashboard keeps its 5 rows and takes the same order (the last 5 added or edited). The rest of MF-3 stands: a tag delete does not change `updated`, a Trash restore counts as an edit, and the Ledger keeps sorting by expense date. ✅
47. **Off-machine backup copy: iCloud Drive (owner decision 2026-12-12)** = completes OOR-040 (MF-5). PocketBase's own scheduled backups (admin Settings, Backups; schedule set by the owner, keep 7) stay on the iMac in `data/backups`. A daily script copies the newest zip to an iCloud Drive folder, with a verified copy, 14 kept there, a status line in `just deploy-status`, and a loud failure when iCloud Drive is missing or the newest backup is older than 36 hours. `data/backups` is left out of the deploy and `rename-home` data copies. The app does not encrypt the zip; the owner accepts iCloud's standard protection. ✅
48. **v1.7.0: app shell and Ledger filters (owner direction 2026-12-13)** = requirements are in `V1X-SHELL.md` (milestones S0 to S3 and the release, one release `v1.7.0`). The top navigation is replaced by a sticky left column: logo and app name, the user block, then the page links in foldable groups (Overview, Money, Insights, Organise, Data), with a full mode (the default on a laptop) and an icon mode, and a slide-in column opened by a hamburger under 768 px. A slim top bar carries the toggle, the page title and the avatar, which opens a right-hand account panel (Settings, theme, Sign out); the More menu and the header theme menu go. A floating Add button (bottom right, a circle on phones and a labelled pill from 768 px; hidden on Add and Edit, behind dialogs and while a field has focus) replaces the Add button in the top bar. Every page gets a page header and card pattern. The Ledger (OOR-039) becomes range-first: From and To (default the 1st to the last day of the current month), Filter and Reset buttons, quick-picks that apply at once (This month, Last month, Last 2, 3 and 6 months, This year), Category, Tag and Search behind a collapsed More filters line, a Saved menu, a result header that names the filters with the entry count and total, and a date sort (newest first by default); Export CSV stays newest first and the Month select goes. Stack unchanged (decision 43); no new colours (the Parchment drift check stays); no `hx-boost`, command search or notifications in this release; the icon cap rises from 21 to 27 (the shell menu, panel-left, chevron-down and x, plus monitor, sun and moon for the theme buttons). The top bar carries each page's `<h1>` and the page body has no title (owner decision 2026-12-13). Proposed defaults (breakpoints, groups, panel instead of dropdown, wider content) stand unless the owner names a change when merging. ✅
49. **v1.8.0: Projects (owner request 2026-12-13)** = requirements are in `V1X-PROJECTS.md` (milestones S0, G0, NS-052 to NS-059 and the release P8, one release `v1.8.0`). A project is a named, bounded effort (a renovation, a wedding) with an optional start and end date (informational), an optional overall budget in paise and a status, Open or Closed. An expense has 0 or 1 project; a category says what was bought, a tag says what else is true, a project says which effort it belongs to. A Projects page under Organise, a project detail page (total, budget left or over, spending by category, latest entries), a Project field on Add and Edit, and a Ledger Project filter that saved filters keep. A closed project is hidden from the picker but kept on old entries; a project in use by an entry or a bill cannot be deleted, only closed. Three small items ride along: **totals by tag on Summary**, labelled as non-additive (this supersedes only the sentence "no totals by tag" in decision 37), a **default project on a recurring bill** that Mark paid pre-fills, and the **bill detail status badge** moved onto the Back link line. CSV gains a `project` column, the backup zip becomes format 5 (`projects.csv`, project columns appended last), the icon cap rises from 27 to 28, and every new string is a Tamil batch the owner approves (glossary term Project, then T32 and T33). Stack unchanged (decision 43); no new colours. Later releases are planned in outline only: v1.9.0 insight and fast capture, v2.0.0 trust and durability (`V1X-PROJECTS.md` section 9). Proposed defaults stand unless the owner names a change when merging. ✅
50. **v1.9.0: plan and see (owner direction 2026-12-14, recommended scope and all defaults)** = requirements are in `V1X-INSIGHT.md` (milestones S0, T35, T36, NS-061 to NS-067 and the release P9, one release `v1.9.0`). An optional **monthly budget per category** (integer paise, one current value, per calendar month in `Asia/Kolkata`, no rollover or history, display only, any category including Other, archived categories hidden) shows on the Categories page, as budget lines on Summary and as a Near or over budget block (80% or more, up to 3) on the Dashboard's This month card; over budget is stated in words. Summary gains a **By project** card whose rows plus a No project row add up to the month total. The Dashboard gains a fourth card, **Open projects**, after This month. Quick add accepts one `~project` token matched to the account's open projects (it only proposes; no match leaves the Project select on None with the check-this marker). A cross-account security test is added as a rider. This supersedes decision 32's "monthly budget per category moves to V2+" and "exactly three cards"; the backup zip becomes format 6 (`categories.csv` gains `monthly_budget_minor` last), updated by the build PR as for decision 33. Category aliases, the Ledger extensions (amount range, payment-method filter, more sort keys) and the quick-add sheet are held for a later release. No new colours, no new icon (the cap stays 28), no `hx-boost`. Every new string is a Tamil batch the owner approves (T35 and T36). Proposed defaults (the 80% threshold, the cap of 3, the card order) stand unless the owner names a change when merging. ✅

---

## 12. Open V1 Brainstorm Items
None. All items closed in decisions 11-17.

51. **v1.9.0 additions (owner request 2026-12-15, "all will go to v1.9.0")** = three items join decision 50's release, specified in `V1X-INSIGHT.md` sections 3.6 and 3.7: **NS-068 Duplicate an entry** (a Ledger row action that opens the Add form pre-filled from an earlier entry through `GET /add?from=<id>`; amount, note, category, payment method, tags and project are copied, the date is today, the receipt is never copied; Save writes a normal new entry; no migration); **NS-069 Tags field on Mark paid** (the field is absent on v1.8.0 and is added with the Add form's tag input; no migration, no new string); **NS-070 default tags on a bill** (optional, pre-fill Mark paid, editable there, never changed by Mark paid; one migration; the `tags` column of `recurring_bills.csv` is added last in backup format 6, a format 5 zip stays readable). Tamil batch T37 covers the new strings. Ordering: NS-069 then NS-070, and NS-070 after NS-061. Duplicate's "Save and add another" and an edit-page Duplicate are not in v1.9.0. Recurring entries stay out of scope (a bill is still only a reminder, decision 49 notes). ✅
52. **Form drafts (owner request 2026-12-16)** = NS-071 joins v1.9.0 (`V1X-INSIGHT.md` section 3.8): the Add form, the Add bill form and each Mark paid form keep unsaved values in the browser's `localStorage` between pages until the form is saved, cleared (Clear form button, or Esc as a proposed default) or the owner signs out; drafts older than 30 days are dropped; the receipt file, passwords and hidden fields are never stored; per browser, not synced; no server change and no migration. Tamil batch T38. ✅
53. **Consistent rows and a sticky Ledger header (owner request 2026-12-16)** = NS-072 and NS-073 join v1.9.0 (`V1X-INSIGHT.md` section 3.9): every list that shows an expense with its own date (Add Recent, Dashboard Recent, bill history) shows the date with the year through the existing `formatDateLong`, Recent stays a flat list in last added or edited order, and the row's accessible labels carry the year; the Ledger's applied-filter chips and result line stay under the sticky top bar, as one compact sideways-scrolling line on a phone. Two PRs (display, then layout), no Tamil, no migration. ✅
54. **v1.10.0 Refine (owner feedback on v1.9.0, 2026-12-17)** = `V1X-REFINE.md`. The owner chose one release, `v1.10.0`, with no v1.9.1 patch: Duplicate on the Add page's Recent list (NS-079); the year on the Ledger day headings, always shown (NS-080; cause confirmed from the owner's screenshot: `date.heading` has no year, so a 2025 to 2026 range repeats headings; Tamil in T40); the year on the Bills next due date (NS-081); Export CSV in the Ledger result header (NS-082); a Min and Max amount filter on the Ledger, inclusive, in rupees converted to paise, carried by saved filters, the CSV link and the Summary drill-down (NS-083, Tamil T40); the Ledger filter form keeps its values per browser **only when `/ledger` opens with no filter in the URL**, so the URL stays the source of truth (NS-084); Summary by date range with presets including the April to March financial year, defaulting to This month (NS-085, Tamil T41); **category budgets scale by the number of calendar months the range touches**, a partly covered month counting as a whole month (NS-086); and the already logged NS-075 and NS-076 (Tamil T39). Items that edit the Ledger filter form (NS-082, NS-083, NS-084) and the Summary template (NS-075, NS-085, NS-086) merge one at a time, in that order. NS-074 stays in v2.0.0. No migration is planned.
55. **Test accounts (owner request 2026-12-17)** = NS-077 and NS-078 in `V1X-REFINE.md` section 3.1 and `docs/process/test-accounts.md`. Each place the owner tries the app has a main account that is never seeded and a test account that is seeded: `just try` has `test-user-0@nidhi.invalid` (main) and `test-user-1@nidhi.invalid` (seeded), password `passpass`; staging and private keep `vteial@gmail.com` from `env/.env` as the main account and add `test-user-1@nidhi.invalid`, seeded after the deploy's health check. The test user has **its own account** (named "Test"), not a second login on the owner's ledger, created at startup only when `TEST_USER_EMAIL` and `TEST_USER_PASSWORD` are both set. Test emails use `.invalid` (the owner gave up `gmail.com` addresses to keep the existing rule and the `just validate` check). `passpass` is allowed on `just try` and staging only; on private the password comes from `env/.env` and the keys are optional. The seed skips an account that already has entries, so a redeploy never changes test data; `just test-reseed <staging|private>` wipes and re-seeds only the Test account, after a typed confirmation, and never runs as part of a deploy. Agents never run it against private. No Tamil.
56. **Test accounts split into three PRs (Operator, 2026-12-17)** = NS-077 (the account at startup, merged as #197), NS-078 (the try side: `.env.smoke`, `just try`, `smoke-seed.py`) and NS-087 (the deploy side: `deploy.sh`, `just test-reseed`, `deploy-selftest.sh`). Reason: `deploy.sh` also decides how private starts, agents may not run it against private, and staging ends with `exec`, so seeding there needs a changed start sequence. Its review should not share a PR with the try changes. The requirements TA-1 to TA-10 are unchanged; only the owner of each changes (`V1X-REFINE.md` section 7). No new string, no migration.
57. **Summary range: cap and chart (owner decisions 2026-12-17)** = `V1X-REFINE.md` section 3.9 (SR-4, SR-7, SR-9, SR-10), NS-085 and NS-086. (1) The Summary range cap is **3 years**, the same as the Ledger, and it reuses the approved `error.range.*` strings (the 5 years in SR-4 as first written is replaced). (2) A **single-month view** (This month, Last month, a `month=` link, or Custom dates that are exactly one calendar month) keeps today's Last 12 months chart and the month stepper; every other period gets a chart grouped by day (up to 31 days), by week (Monday to Sunday, up to 6 months) or by month (longer), with the period text in place of the stepper. The week, cut-off and bar-link choices stay PROPOSED defaults. The Tamil is batch T41. No migration.
58. **Saved filters carry the amount in their own PR (Operator, 2026-12-17)** = NS-088 and `V1X-REFINE.md` AM-7. AM-4 said a saved filter keeps the Min and Max amount, but `saved_filters` has explicit columns, so this needs a migration (two optional number fields) and backup format 7, which decision 54 did not plan. It is split from the amount filter (NS-083) so the filter PR carries no migration. NS-088 merges after NS-083 and before the v1.10.0 tag; until then a saved filter ignores an active amount filter, and `main` is not deployed in between. Backup format 7 adds the two columns to `saved_filters.csv` and is described in `docs/process/backup-restore.md`. No Tamil is expected.
59. **NS-088 as built (Operator, 2026-12-18; owner approval pending in this docs PR)** = `V1X-REFINE.md` AM-7 now records what shipped in `v1.10.0` (#216, tag at `beae3db`): the "until NS-088 merges" sentence is gone because NS-088 merged before the tag. A saved filter stores an amount greater than 0 and at most `money.MaxMinor`; a Min above the Max saves no amount; a bound that does not parse is dropped without an error, so a valid Max beside an invalid Min saves the Max only. `saved_filters.csv` in backup format 7 has no `project` column; adding it is NS-090 (later backup format, not scheduled). No other requirement changes.
60. **v1.11.0: account controls in the left column (owner request 2026-12-18, answered with a wireframe)** = `V1X-COLUMN-FOOTER.md`. The top-right avatar and the right-hand Account panel are removed. Settings, the theme control (an icon row of Auto, Light and Dark; one cycle button in the icon-only column), Sign out and the version and commit line are stacked in that order at the foot of the left column (NS-091). The user block at the top keeps the name with the email on a second line, and a user sets the name in a new card on Settings (NS-092, Tamil batch T42). This amends SH-3's note and SH-9 in `V1X-SHELL.md`. `v1.11.0` is planned; more items may join it.
61. **v1.11.0: the Trash card and Delete permanently (owner request 2026-12-18, answered one question at a time)** = `V1X-TRASH.md`. A Trash card has four rows: category and amount, details, project and tags, then the actions with Restore at the right (NS-093, no new string). NS-094 adds **Delete permanently** at the left of the actions row: an in-app confirmation, a new service method that deletes only a trashed entry of the signed-in account together with its receipt file, no undo. There is **no Empty trash button**. The note at the top of the page is reworded to "Items stay here until you delete them permanently." `FR-S3` said purge is manual or admin only; this adds a per-entry purge in the app and leaves the `purge-trash` command as it is. Tamil batch T43 (4 new rows, 1 changed English row) needs the owner's approval before NS-094 is briefed.
62. **v1.11.0: the same card for the Ledger, Recent and Bills (owner request 2026-12-18; the Operator measured both pages and the owner approved the recommended design)** = `V1X-ROW-CARDS.md`. The Ledger and the Add page's Recent list get the four-row card (category and amount; details; project, tags and the Receipt link; actions with Delete at the left and Edit and Duplicate at the right) (NS-096). Bills get a five-row card: name, badge and amount; details with the due text first; default project and tags; Delete at the left and Mark paid at the right; then Skip this cycle, History, Edit and Pause or Resume as small quiet buttons (NS-097). The card rules live once in shared CSS classes and the Trash card moves onto them. Buttons are at least 44 px high on a phone. No new string, no new icon, no Tamil batch.
63. **v1.11.0: the Summary range form like the Ledger's (owner request 2026-12-18; two wireframes, the owner chose the second and said the dropdown applies at once)** = `V1X-SUMMARY-FORM.md`. The Summary form card has From and To always visible, then Filter and Reset (the Ledger's `ledger_range_fields`), then the month stepper at the left and a period dropdown at the right. The stepper and the dropdown only fill From and To and apply the filter; the seven chips, the Custom disclosure and the "Show" button go. The stepper stays visible but greyed when the applied range is not one whole month. Below the form a divider and the heading "Applied filter" state the range that is really applied, then the data follows unchanged (NS-098). One new Tamil row (T44, "Applied filter"). This amends SR-1 in `V1X-REFINE.md`. The dropdown applies on change; the keyboard caveat is recorded in SF-10.
64. **Built-in calculator with a tape (owner request 2026-12-19; recorded for planning, not scheduled, to be re-reviewed when a release is planned)** = backlog NS-100 (phase 1) and NS-101 (phase 2). The need: entering an expense from a large shared receipt without leaving the app, for example paying a bill with a friend, receiving the friend's share in cash, and logging only the owner's part. Many similar sums will come up. **No library is vendored.** The Antigravity survey of options (2026-12-19) was weighed: `decimal.js`, `jsep`, `expr-eval-fork`, `mathjs`, small web-component repos, a server-side Go evaluator, and hosted widgets (Desmos, GeoGebra, SaaS builders). The hosted widgets break the CSP and the offline rule. `expr-eval` floats, `mathjs` size and the Shadow DOM repos each cost more than a 100-line parser of our own, which adds no entry to `VENDOR.md` and no licence file. **Phase 1 (NS-100):** a calculator button beside the amount field on the Add form, the edit form and quick-add opens a popover over the form; `Esc` closes it and the form keeps its values. The popover is a **tape**: each line is an expression with `+ - * / ( )` and `%`, `ans` is the previous result, `Enter` evaluates, and pasting several lines gives one tape line each. Arithmetic is exact: values are held as integer paise in `BigInt`, and rounding to 2 decimals (half up) happens only after `*`, `/` and `%`. No `eval` and no `new Function`. **Use in amount** writes the result into the amount field. **Add working to note** is an option that is **off by default** and, when ticked, appends the tape (for example `1240 - 620 = 620`) to the note. The calculator only proposes a number; the server re-parses the amount on Save as it does today, so the invariants (money in paise, the parser only proposes, only server code writes) are unchanged. Labels in English and Tamil, Parchment tokens in light and dark, no inline script or style (CSP), buttons at least 44 px high on a phone. New Tamil rows (batch T45) need the owner's approval before NS-100 is briefed. **Phase 2 (NS-101, separate item):** mark each tape line as mine, the friend's or shared half, and have the total show only the owner's share. **Future AI ask interface (owner note 2026-12-19):** a small "ask" box is planned later. The calculator is built so that it can serve it: the evaluator is one pure function in its own file with no DOM access (text in, paise or an error out), the tape is plain data, and nothing in the calculator calls the network. An AI mode may only propose an expression or a tape for the user to review and press **Use in amount**; it never writes to the database, and the calculator works with `AI_MODE=none`. The AI interface itself is not decided here and needs its own decision.
65. **A context pane, the third column on the right (owner request 2026-12-19; recorded for planning, not scheduled, to be re-reviewed when a release is planned)** = `V1X-CONTEXT-PANE.md`, backlog NS-102 to NS-104. The shell gets one content-agnostic slot at the right. From 1600 px (proposed; the first build measures real widths and the owner may lower it) it is an inline 22 rem third column that sticks below the top bar and scrolls on its own; under 1600 px the same element is a right drawer over a dimmed page (a full-width sheet under 480 px), with `inert`, Esc and focus return as the left drawer has. With nothing selected it takes no width. **NS-102:** select a Ledger entry (the card's category and amount line becomes a link) and the pane shows it in view mode (full note, project, tags, payment method, receipt, dates, and Delete, Edit and Duplicate); the selection is the URL parameter `entry=<id>` next to the filters, rendered on the server too, so reload, Back and no-JavaScript work; only the signed-in account's non-trashed entries show, anything else renders the page as if the parameter were absent. **NS-103:** Edit loads the same edit form into the pane, Save returns to view mode and updates the row in place, and the full-page `/expenses/{id}/edit` stays for no-JavaScript and deep links. **NS-104 (later):** the same for Bills and Projects. This **amends SH-8** (the 64 rem body cap stays while the pane is closed; the body flexes beside an open pane) **and SH-23** (the floating Add button stays in the body column and hides while the drawer is open). **Ask AI** is the intended later use of the slot but is **not built and not decided here**: it needs its own decision on keeping a conversation across page loads (`hx-boost` or `sessionStorage`); the AI only proposes and the user's Save writes; the app works with `AI_MODE=none`. No empty Ask AI tab is built. Consequence: on a very wide screen the blank sides remain until something is selected; what an idle pane could show is an open question in the doc. New Tamil strings (batch T46, to be drafted) need the owner's approval before NS-102 is briefed. No migration, no backup format change, no new JS library, no CSP change.
66. **Ask: questions about your own data, and Add by typing (owner request 2026-12-19; recorded for planning, not scheduled, to be re-reviewed when a release is planned)** = `V1X-ASK.md`, backlog NS-105 to NS-109. The owner chose both jobs (answering questions about the owner's own expenses, and helping enter one), a local model as enough for now, English first and Tamil after, and only the minimal must-have part in phase 1. **Phase 1 (NS-105, NS-106):** a new read-only `Asker` seam, separate from `AIParser`, with a **rules planner** (deterministic Go, English, no model, no network) that turns a question into a `QueryPlan` of kind `total` or `by_category` for a range (today, yesterday, this and last week, this and last month, last N days, this and last financial year, last 12 months, a named month) and optional category, project or tag filters; a plain-Go **executor** that runs it with the Summary queries, scoped by `account`, in integer paise, with the 3-year cap; and an **answer** that gives the number, a Used line stating exactly what was applied, and a proof link to the Summary or Ledger URL. A question that is not fully understood gets no number, only the unread words and three examples. It is a `GET /ask?q=` page that works without JavaScript and, once NS-102 exists, a view in the context pane; no conversation is kept and the question text is not stored or logged. **Add mode (NS-106):** the box has two explicit modes, Ask and Add, never guessed; Add sends the text through the existing quick-add parser and opens the pre-filled form, and the user's Save writes, as FR-AI3 says. `AI_MODE`: `rules` enables Ask, `none` hides it, and `local` and `cloud` behave like `none` until phase 2. The planner sees only the question, the names of the account's own categories, projects and tags, today and the time zone, never amounts or note text. **Later (outline only):** NS-107 Tamil questions and answers (batch T47, owner approval first); NS-108 a local model through Ollama proposes the same `QueryPlan` as strict JSON, validated by Go, with the rules planner as the fallback; NS-109 cloud bring-your-own-key, off by default, needing its own decision. No migration, no backup format change, no new JS library, no CSP change. Phase 1 uses English strings only; the Tamil UI shows English for them until T47 is approved.
67. **Release binaries for friends and family on Mac and Windows (owner decision 2026-12-19; recorded for planning, not scheduled, to be re-reviewed when a release is planned)** = `V1X-BINARIES.md`, backlog NS-110 to NS-112. The owner will share the app with friends and family, mostly on Mac and Windows, and chose **downloadable binaries on the GitHub Release** for now. **NS-110:** when the owner pushes a tag `v*`, a workflow requires the `gates` check on that commit and `AppVersion` equal to the tag, builds with `CGO_ENABLED=0` for `darwin/arm64`, `darwin/amd64` and `windows/amd64` (the Operator confirmed on 2026-12-19 that the app cross-compiles, at about 39 MB per binary against the 40 MB check), makes `.tar.gz` (macOS) and `.zip` (Windows) archives with `LICENSE`, `NOTICE`, a third-party notice, an env example and a guide, adds `SHA256SUMS` and a build attestation, smoke-tests each archive on a real macOS and Windows runner, and attaches everything to a **draft** Release that the owner publishes. A manual trigger is dry-run only and can never publish. No agent tags. This changes `docs/process/release.md` ("no release workflow") and the Gates paragraph in `AGENTS.md`. **NS-111:** the binary reads only environment variables today, which a friend who double-clicks cannot set, so it gains an optional `nidhi-seermai.env` next to the program (real environment wins, the file wins over defaults, a relative `PB_DATA_DIR` resolves against the file's folder, a clear message instead of a silent start with no way to sign in). Behaviour without the file is unchanged. **NS-112:** a one-page first-run and upgrade guide that states the unsigned-program warnings honestly (macOS right-click Open or `xattr`, Windows SmartScreen More info, Run anyway), the checksum step, backup, upgrade without downgrade, and the AGPL source notice. **Not in this decision, and deferred for all the owner's projects (Saranidhi, Arivagam and ArivagamLab, Sidhariyal Almanac and Nidhi Seermai) until all of them are finished:** signed and notarized installers (an Apple Developer ID, Windows signing, `.dmg`, `.pkg`, `.msi`), decided once for the four together. Also out: Homebrew, Scoop, winget, containers, Linux and Windows on ARM (one matrix line each, when someone asks), auto-update and any hosted service. No migration, no backup format change, no new JS library, no CSP change.
68. **Release plan for 1.x and 2.x, with NS-113 and NS-114 (owner decision 2026-12-19; a plan the owner re-reviews and may reorder when each release is planned)** = the "Release plan for 1.x and 2.x" section of `docs/process/backlog.md`. **Principles:** one theme per release with about 4 to 8 items built one at a time; the Tamil batch is drafted while the previous release is built; a change to the backup format or the data rules ships once, in 2.0.0 (backup format is 7 today); foundations before surfaces, so the `hx-boost` decision comes before the pane and Ask; the release friends first download has no migration and no format change. **Plan:** **v1.12.0 "Compact and calculate"**: NS-099, NS-089, NS-095 and the calculator NS-100 (NS-101 optional; Tamil T45). **v1.13.0 "Share it"**: NS-111, NS-110 and NS-112 (decision 67) and two **new items** added here for people who have no `just deploy`: **NS-113**, a verified copy of the data folder before a pending migration (the program refuses to migrate if the copy fails), and **NS-114**, a Change password card in Settings (today only the PocketBase admin screen can do it; Tamil T48). **v2.0.0 "Trust and durability"** (the major release; a new backup format, tighter REST rules and possibly `hx-boost` need a migration note): in-app restore, backup format 8 together with NS-090, password-protected backups, NS-074, the `hx-boost` decision (NS-049) and a hosted-data decision; it needs its own requirements doc and decisions first. **v2.1.0 "Context pane"**: NS-102 and NS-103 (T46). **v2.2.0 "Ask"**: NS-105 and NS-106, and NS-104 if there is room. **v2.3.0 "Ask in Tamil and a local model"**: NS-107 (T47) and NS-108. **Not planned yet:** an overall monthly budget, month-over-month on Summary, a Due soon count, income, split expenses and bulk edit, offline entry, NS-109, Linux, containers and package managers; a "Plan more" release 2.4 may follow. Signed installers wait until all four of the owner's projects are finished. **Open trade-offs the owner may flip:** restore (2.0.0) comes after sharing (1.13.0), covered meanwhile by NS-113 and the guide; the pane and Ask come after 2.0.0. No migration and no backup format change in this decision; requirements for NS-113 and NS-114 are BN-18 and BN-19 in `V1X-BINARIES.md`.
69. **v1.12.0 "Compact and calculate": the requirements (Operator, 2026-12-19, under decision 68; the choices below are defaults for the owner to veto when approving the docs PR)** = `V1X-COMPACT.md` and `V1X-CALCULATOR.md`, Tamil batch T45 and the term G90 proposed in `TAMIL-APPROVAL.md`. **Items:** NS-099 (card spacing and the left column footer, measured first), NS-089, NS-095, NS-100 and a new **NS-115**. **NS-089** shows only the date under the label "Next due date" on the bill detail page (the state stays in the badge), so **no string changes and no Tamil row**; the backlog's other option, a new label, would have needed one. **NS-099** has proposed targets (the left column fits 1280 x 800 without its own scroll; the Ledger plain card at 110 px or less on desktop; phone buttons stay at least 44 px) and the Bills "More" menu stays rejected unless the owner reopens it at the local check. **The calculator refines decision 64:** (1) the arithmetic runs **in Go on the server** (`internal/calc` and `POST /calc`), not in the browser, because the repo is Go only and `go test` cannot test browser JavaScript, so a browser parser would have no CI test; the same engine can later serve the Ask feature, which only proposes; the owner can veto this and fall back to the browser parser of decision 64; (2) the work is split: **NS-100** is the engine and route with no UI and ships alone, **NS-115** adds the button in every expense and bill amount field and the dialog; (3) each line is exact at six decimals and is **rounded half up to paise at the end of the line**, and that rounded value is the next line's `ans`; (4) the quick-add text box has no button, because it holds free text (the form it fills has one); the tape also takes a leading operator as "previous result" and `%` follows the phone-calculator rule (`950 + 18%` is 1,121.00). The calculator takes the 28th and last icon. **NS-101 is not in v1.12.0** and stays unscheduled. T45 has 14 rows and the term G90 (கணிப்பான், calculator), and NS-115 is not briefed until the owner approves them. No migration, no backup format change, no new JS library, no CSP change.
**Deferred to V1.1:** tags (planned for v1.4.0, decision 37), Smart Lists / saved filters, in-app restore (FK, receipt-file and merge/replace validation), client-side receipt downscale.

---

*End of V1 requirements draft.*

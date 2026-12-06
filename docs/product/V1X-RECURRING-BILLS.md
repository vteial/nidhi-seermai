[↑ Back to Docs Index](../README.md)

# Oorangadi V1.x — Recurring Bills and Dashboard (requirements, draft)

> Status: **draft for owner approval.** Owner decisions of 2026-12-06 (recorded in `docs/process/backlog.md`): recurring bills is the first V1.x item; monthly budget per category is V2+; nav option A; the Dashboard is the home page with three cards. Items marked **PROPOSED** were not decided by the owner and need a yes or an edit. Origin of the idea: the shelved Nidhi Seermai project (see backlog). The V1 spec `V1-REQUIREMENTS.md` stays authoritative for everything not changed here. Decisions in this doc move into spec §11 only when the owner approves them in a docs PR.

## 1. Goal

Never miss a regular payment (rent, internet, insurance, subscriptions), and see at a glance what is due. Paying a bill produces a normal ledger entry, so the ledger stays the only record of money.

## 2. Non-goals

- No push notifications, e-mail or SMS reminders (needs a cloud service; conflicts with local-first).
- No automatic posting of an entry when a due date passes. Only the owner's Save writes to the ledger (invariant: deterministic code writes only after the user's Save).
- No monthly budget per category (V2+).
- No sync, no multi-machine data (a later decision).
- No variable-amount estimation or bill splitting.

## 3. Functional requirements

### 3.1 Bills

- **RB-1 (MUST)** A bill has: name, amount (paise, may be edited at payment time), category (from the account's active categories), payment method (optional, same set as expenses), cycle, next due date, note (optional) and an active flag.
- **RB-2 (MUST, PROPOSED)** Cycles: monthly, quarterly, yearly and one-time. A one-time bill is settled and deactivated when paid.
- **RB-3 (MUST)** Add, edit, pause (inactive) and delete a bill. Delete is a soft delete with Undo, as for expenses. A bill is never deleted by paying it.
- **RB-4 (MUST)** Amounts are entered in rupees, stored as integer paise through `internal/money`. No floats.
- **RB-5 (MUST)** Every bill row and query is scoped by `account`.

### 3.2 Mark paid

- **RB-6 (MUST, PROPOSED)** "Mark paid" opens the Add form pre-filled from the bill (amount, category, payment method, note, date = today). The owner adjusts it and presses Save. Save writes a normal `ledger_entries` row (`direction=out`) and, in the same transaction, advances the bill's next due date by one cycle.
- **RB-7 (MUST)** Month-end rule: advancing a monthly bill from the 31st lands on the last day of the shorter month, then returns to the 31st the following month (the anchor day is kept, not drifted).
- **RB-8 (SHOULD)** The ledger entry keeps a link to the bill (`bill` reference) so payment history per bill can be listed. A bill deleted later does not remove its entries.
- **RB-9 (MUST)** If the Add form is abandoned, nothing changes: no entry, no date change.
- **RB-10 (MAY, PROPOSED)** "Skip this cycle" advances the date without an entry, for a bill not owed this cycle. It asks for confirmation.

### 3.3 Due and overdue

- **RB-11 (MUST)** A bill is **Overdue** when its next due date is before today (in `APP_TZ`), **Due soon** when it falls in the next 7 days (today included), otherwise **Upcoming**. Status shows as text plus colour, never colour alone.
- **RB-12 (MUST, PROPOSED)** Overdue bills are shown as a badge only. Missed cycles are not rolled forward and nothing is posted. Paying an overdue bill advances the date by one cycle from the old due date; if it is still in the past, it stays Overdue and the owner pays again or uses Skip.
- **RB-13 (SHOULD)** Cash-flow figures on the Bills page, in integer paise: total due in the next 30 days, and a normalized monthly total (quarterly / 3, yearly / 12, truncated).

## 4. Pages (placeholder plan)

Nav option A (owner decision): phone width fits four items, so the primary nav is **Dashboard, Add, Ledger, More**. Summary and Bills sit under More and are reached from the Dashboard cards. At 640px and wider, the same four links plus More stay (no layout fork).

| Route | Page | Status | Purpose |
|---|---|---|---|
| `/` | **Dashboard** (home; brand link goes here) | V1.x, new | Glance. Read-only cards, no data entry beyond shortcuts. |
| `/add` | Add | exists | Enter an expense (quick-add). Unchanged. |
| `/ledger` | Ledger | exists | Find and edit entries. Unchanged. |
| `/summary` | Summary | exists | Deep month view. Unchanged in V1.x; charts later. |
| `/bills` | **Bills** | V1.x, new | Full list: Overdue, Due soon, Upcoming, Paused. Add, edit, pause, delete, mark paid, skip. |
| `/bills/{id}` | Bill detail | V1.x, new | Edit form and payment history (RB-8). |
| `/bills/{id}/pay` | Mark paid | V1.x, new | Renders the Add form pre-filled (RB-6). |
| More menu | Summary, Bills, Categories, Trash, Import / Export, Backup, Settings, Sign out | updated | Summary and Bills are added to the menu. |
| `/bills/calendar` | Due calendar | reserved, later | Month grid of due and paid dates. Not built in V1.x. |

### 4.1 Dashboard cards (V1.x: exactly three)

| Card | Shows | Links to | Empty state |
|---|---|---|---|
| **Due soon** | Overdue and due-in-7-days bills, soonest first, max 5, each with a Mark paid button; "View all bills" link | `/bills` | "Nothing due in the next 7 days." with an Add a bill link when there are no bills at all |
| **This month** | The current month's total spent and the top 3 categories, with a link to the full month | `/summary` | "No expenses this month yet." with an Add an expense button |
| **Recent** | The last 5 entries (same row format as Add's Recent list) | `/ledger` | "No entries yet." |

- **DB-1 (MUST)** The Dashboard is read-only apart from the Mark paid buttons, which only open the pre-filled Add form (RB-6).
- **DB-2 (MUST)** Every card has an empty state and is usable at 390px in English, Tamil and bilingual mode (no clipping; no sideways scroll), in light and dark.
- **DB-3 (MUST)** Totals on the Dashboard use the same query as Summary (one source), so the two never disagree.
- **DB-4 (SHOULD)** The Dashboard loads without JavaScript beyond htmx. No chart library.
- **DB-5 (RESERVED, not built)** Later cards (budget bars, insights, V2 shop figures: today's sales, low stock, cash drawer) slot into the same page. The three V1.x cards keep their order.

## 5. Data model (proposed)

`recurring_bills` collection (new migration):

| Field | Type | Notes |
|---|---|---|
| `account` | relation, required | scope for every query |
| `name` | text, required | |
| `amount_minor` | number (int), required | paise, greater than 0 |
| `category` | relation to `categories`, required | |
| `payment_method` | select, optional | `cash`, `card`, `upi`, `other` |
| `cycle` | select, required | `monthly`, `quarterly`, `yearly`, `once` |
| `due_date` | date, required | next due date, stored as a day in `APP_TZ` |
| `anchor_day` | number | day of month to return to after short months (RB-7) |
| `note` | text, optional | |
| `active` | bool | false = paused or settled |
| `deleted_at` | date, optional | soft delete |

`ledger_entries` gains an optional `bill` relation (RB-8). Access rules mirror `ledger_entries`: owner account only, 404 for other accounts. Backup zip and CSV: `recurring_bills.csv` is added to the backup (the zip must stay a full record); CSV import and export of ledger entries are unchanged.

## 6. Other requirements

- **Tamil:** every new string is drafted by the Operator and approved by the owner as written before it enters `ta.json` (same register process as V1: `TAMIL-APPROVAL.md`). Bill and cycle names are user data and not translated.
- **Icons:** a Dashboard icon and a Bills icon from the existing Lucide set (copied once, same partial).
- **Smoke plan:** the PR that adds each page adds its rows to `docs/process/smoke-test.md`.
- **Spec:** the spec's route list and FR-UI10 (nav) are updated by the docs PR that approves this document, with new decisions in §11.

## 7. Milestones (proposed)

| Id | Item | Depends on |
|---|---|---|
| B0 | This document approved; spec route list, FR-UI10 and §11 updated | owner |
| B1 | `recurring_bills` collection, money and date logic (cycles, month-end), unit tests; no UI | B0 |
| B2 | Bills page: list, add, edit, pause, delete with Undo | B1 |
| B3 | Mark paid and Skip (pre-filled Add, transactional date advance, `bill` link) | B2 |
| B4 | Dashboard (three cards), nav change, Summary and Bills under More | B3 |
| B5 | Tamil strings approved and applied; backup includes `recurring_bills.csv`; smoke rows | B4 |
| B6 | `v1.1.0` release (the release steps in `docs/process/release.md`) | B5 |

Tags, saved filters and the archived-category Ledger filter follow as later V1.x items.

## 8. Open questions for the owner

1. RB-2: are quarterly, yearly and one-time cycles right, or monthly only for the first release?
2. RB-6: is Mark paid pre-filled for review (proposed), or should it save at once?
3. RB-10: is Skip this cycle wanted?
4. RB-12: is the badge-only overdue behaviour right?
5. Due-soon window: 7 days (proposed). Change it?
6. Version label: the owner says "V1.x"; the spec says "V1.1". Release as `v1.1.0` (proposed), with the spec labels updated to match.

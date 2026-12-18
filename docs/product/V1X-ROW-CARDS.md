[↑ Back to Docs Index](../README.md)

# Nidhi Seermai — The same card for the Ledger, Recent and Bills (v1.11.0, in planning)

**Status:** requirements for `v1.11.0`, with `V1X-COLUMN-FOOTER.md` and `V1X-TRASH.md`. Owner request 2026-12-18: after the four-row Trash card (NS-093, NS-094), the Ledger and Bills rows should follow the same pattern. The Operator measured both pages first (below) and the owner approved the recommended design, including the five-row Bills card. Recorded as spec decision 62 in `V1-REQUIREMENTS.md`.

## 1. What the pages do today (measured on `main` at `7a02124`, headless Chromium, seeded data)

- **Ledger and the Add page's Recent list** share one template (`expense_row`). Row 1 is category and amount. Row 2 holds the details on the left and up to four buttons (Receipt, Edit, Duplicate, Delete) on the right; under 480 px the buttons drop below the details. Project and tags come last, after the buttons. Buttons are 36 px high at 1280 px, 34 px at 768 px and 30 to 32 px at 390 px, below the 44 px tap target.
- **Bills** (`bill_row`): name and status badge at the left, amount at the right; one meta line (category, cycle, due text, payment, note); then up to six buttons (Mark paid, Skip this cycle, History, Edit, Pause or Resume, Delete) in one wrapping row. At 1280 px they fit on one line (139 px per card). At 390 px they take 2 lines in English (178 to 228 px per card) and 4 lines in Tamil (293 to 322 px per card). A card with a long note puts its buttons under the details while its neighbours keep them at the right, so one list mixes two layouts. Buttons are 30 to 32 px high on a phone. The list shows no project or tags, although a bill can have a default project and default tags.

## 2. Items

| Id | Item | Depends on |
|---|---|---|
| NS-096 | The four-row Ledger and Recent card, shared card classes, Trash moved onto them (RC-1 to RC-3, LR-1 to LR-6) | S0, NS-094 |
| NS-097 | The five-row Bills card (BR-1 to BR-8) | NS-096 |

No new string and no new icon in either item, so there is no Tamil batch. NS-096 and NS-097 both edit `app.css`, the smoke plan and the build plan, so they merge one at a time, NS-096 first.

## 3. Requirements

**Shared (NS-096)**

- **RC-1 (MUST)** The card structure is defined once in `app.css` under shared classes (suggested: `card-row-head`, `card-row-meta`, `card-row-labels`, `card-row-actions`). The Trash card moves onto them in NS-096 with no visual change (computed styles and measurements equal before and after), and its tests are updated. The rules of NS-093 and NS-094 (actions row never shares a line with the details; a long note wraps inside the details; no sideways scroll) hold for every page that uses them.
- **RC-2 (MUST)** On a phone (under 480 px) every button in a card's actions row is at least 44 px high and no button is narrower than its text needs; with two buttons they are equal halves.
- **RC-3 (MUST)** Delete and every secondary action use the quiet style (`secondary outline btn-compact`); a filled button is used only for the one main action of a card (Mark paid). Delete stays at the left end of the actions row on every card, away from the main action.

**Ledger and Recent (NS-096)**

- **LR-1 (MUST)** Four rows, top to bottom: (1) category at the left, amount at the right; (2) details, muted: the date where the page shows it, the note, the payment method; (3) project, tags and the **Receipt** link, only when the entry has any of them; (4) actions.
- **LR-2 (MUST)** The **Receipt** link moves from the actions to row 3, after the tags, as a small chip-style link with the existing text `expense.receipt_link` and the existing accessible name `expense.receipt_aria`. It keeps its behaviour: `href="/expenses/{id}/receipt"` with `hx-get` of `/expenses/{id}/receipt/view` into `#receipt-dialog-host`.
- **LR-3 (MUST)** Row 4: **Delete** at the left end (existing `expense.delete`, `expense.delete_aria`, `expense.delete_confirm`, `hx-delete`, same target and swap); **Edit** and, where shown today, **Duplicate** at the right end. From 480 px they are one line. Under 480 px Edit and Duplicate are equal halves on the first line and Delete is full width on the line below (all at least 44 px high). Where there is no Duplicate (it is shown today on the Ledger and the Add page's Recent list; keep that rule), Edit and Delete are equal halves.
- **LR-4 (MUST)** Everything that swaps a row stays as it is: edit in place, Undo after delete, the status line and total, Load more, Duplicate opening `/add?from={id}`. The row id `expense-row-{id}` stays.
- **LR-5 (MUST)** The Dashboard's Recent card, the Summary rows and the edit form are not changed.
- **LR-6 (MUST)** Checked at 1280, 768 and 390 px, English and Tamil, light and dark, with a long note, a long note with tags and a project, a receipt, no extras, and a long Tamil note; no sideways scroll.

**Bills (NS-097)**

- **BR-1 (MUST)** Five rows, top to bottom: (1) name and status badge at the left, amount at the right; (2) details, muted, in this order: the due text, category, cycle, payment method, note; (3) default project and default tags (the existing labels component), only when the bill has any; (4) the main actions; (5) the secondary actions.
- **BR-2 (MUST)** Row 4: **Delete** at the left end (existing text, aria and confirmation, same `hx-post`); **Mark paid** at the right end, filled, shown for an active bill exactly as today. A paused or settled bill has no Mark paid, so row 4 holds Delete alone at the left.
- **BR-3 (MUST)** Row 5 holds the other actions as small quiet buttons, in this order: **Skip this cycle** (only where it is offered today), **History**, **Edit**, **Pause** or **Resume** (as today). The row wraps; under 480 px each button is at least 44 px high.
- **BR-4 (MUST)** Behaviour is unchanged: Mark paid opens the pay form in the row (`hx-get /bills/{id}/pay`), Skip, Pause, Resume and Delete post as today with the same targets, and the page sections (Overdue, Due soon, Upcoming, Paused, Settled), badges, the cash-flow cards and the add form do not change. Autofocus after an action (`Focus`) keeps working.
- **BR-5 (MUST)** The row view gains the default tags as a list (it has only a joined string today) so the labels component can draw chips. No query is added beyond what the page loads now; if one is needed, the PR says so.
- **BR-6 (MUST)** No row mixes two layouts: a long note wraps inside row 2 and never moves the buttons.
- **BR-7 (MUST)** Checked at 1280, 768 and 390 px, English and Tamil, light and dark, with every state (overdue, due soon, upcoming, paused, settled, one-time), a long note, and default tags and project; no sideways scroll. The PR reports the card height per state at 390 px in English and Tamil, before and after.
- **BR-8 (NOT NOW)** A "More" menu for the secondary actions, showing the due date as a chip, grouping the page by month, and changing the Dashboard's Due soon block are not in this release.

## 4. Out of scope

The Dashboard cards, the bill detail page, the Summary rows, the project detail page, the Categories and Tags pages, and any change to wording.

## 5. Smoke rows (reserved)

NS-096: 558 to 561 (the Ledger card in four rows; the Receipt chip; the actions on a phone; the Add page's Recent list and Trash unchanged). NS-097: 562 to 566 (the five rows for an active, a paused and a settled bill; Mark paid; default tags and project; Tamil at 390 px). The build PRs add them.

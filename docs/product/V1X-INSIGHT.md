[↑ Back to Docs Index](../README.md)

# Nidhi Seermai v1.9.0 — Plan and see (requirements, draft)

> Path: `docs/product/V1X-INSIGHT.md` · Last verified: 2026-12-14
>
> Status: **owner direction of 2026-12-14** (spec decision 50): "use the recommendation and all defaults". Items marked **PROPOSED** are the Operator's defaults; the owner approves them by merging this docs PR or names the ones to change. The wireframes in section 9 are for the owner's approval before any UI item is briefed. This is the second of three planned releases: v1.8.0 Projects (released 2026-12-14), v1.9.0 this document, v2.0.0 trust and durability (outline in `V1X-PROJECTS.md` section 9).

## 1. Goal

See where the money goes against a plan, without leaving the pages the owner already uses. A monthly budget per category shows on the Categories page, Summary and the Dashboard. Summary gains a By project card that adds up. The Dashboard gains an open-projects card. Quick add can name a project. Every figure is text first, never colour alone.

## 2. Non-goals

- No change to money handling: budgets are integer paise (`monthly_budget_minor`), no floats.
- No alerts, notifications, emails or blocking. A budget is display only; an expense is never refused for being over budget.
- No rollover, no budget history, no per-month budget, no budget per tag or per payment method, no overall (all-category) budget.
- No category aliases, no Ledger extensions (amount range, payment-method filter, more sort keys) and no quick-add sheet. They stay in the backlog for a later release.
- No new colours (the Parchment drift check stays). No new framework, no `hx-boost`. No change to `scripts/` or `docs/process/deploy.md`.
- No invented Tamil: every new string is a batch the owner approves (T35 and T36).

## 3. Functional requirements

### 3.1 Monthly budget per category (NS-061 to NS-063)

- **CB-1 (MUST)** A category has an optional **monthly budget**, an integer count of paise greater than 0 and within the existing amount limit. No budget means no limit is shown. Entry uses the same rupee input and validation as an expense amount (`internal/money`). A blank field clears the budget; a zero or negative value is an error.
- **CB-2 (MUST, PROPOSED)** The budget is one current value per category, for each calendar month in `Asia/Kolkata`. It resets each month: no rollover, no carry-over, no history. Past months are shown against the current value (stated in the release notes). Any category can have one, including "Other".
- **CB-3 (MUST)** **Spent** for a category and month is the sum of `amount_minor` of that account's non-deleted entries in that category with `occurred_on` in that month (`direction` out). Entries in the Trash do not count.
- **CB-4 (MUST)** The **Categories page** shows each category's budget (or "No budget set") and lets the owner set, change or clear it with the Add and rename pattern of the page (the budget field beside the name in the add form, and an Edit action on a row). Archived categories keep their budget but it is not editable until restored. "Other" can have a budget; its rename and archive rules are unchanged.
- **CB-5 (MUST)** **Summary** (the month the stepper shows): under each category row that has a budget, one line of text "₹4,200 of ₹6,000" and "₹1,800 left" or "₹300 over budget", with a progress bar as decoration (`role="progressbar"` with values and a label; the bar caps at full). Categories without a budget look as they do now. The by-category list and its link to the Ledger do not change.
- **CB-6 (MUST, PROPOSED)** The **Dashboard This month card** gains a **Near or over budget** block under "Top categories": up to 3 categories whose spent is at least **80%** of their budget this calendar month, most used first, each as "Food: ₹4,200 of ₹6,000" (or "₹300 over budget"), linking to the Ledger for that category and month. The block is not rendered when no category is near or over budget or when no category has a budget.
- **CB-7 (MUST)** Over budget is stated in words ("₹300 over budget"), never by colour alone. The accessible name of each bar names the category and the figures.
- **CB-8 (MUST)** Archived categories are left out of the Summary and Dashboard budget lines. A category deleted is not possible (archive only), so no orphan budget exists.
- **CB-9 (MUST)** Data and portability: a new optional field `categories.monthly_budget_minor` (one migration). The backup zip becomes **format 6**: `categories.csv` gains `monthly_budget_minor` as its last column (empty when none), the manifest counts are unchanged, and the earlier columns do not move. The CSV import never creates or changes a budget. `just try-seed` gives three invented categories a budget (one under, one near, one over). `docs/process/backup-restore.md` is updated.
- **CB-10 (MUST)** Every budget read and write is scoped by `account`. A category id from another account returns the not-found message.

### 3.2 By project on Summary (NS-064)

- **SP-1 (MUST)** Summary gains a **By project** card for the month shown: each project that has non-deleted spending in that month (closed projects included), with its number of expenses and amount, largest first, each name linking to the project's detail page. A final row **No project** holds the month's spending that has no project, linking to `/ledger?project=none` with that month's From and To.
- **SP-2 (MUST)** Unlike By tag, an expense is in at most one project, so the rows add up to the month total. The card shows the month total once, from the existing figure, and a short line says the rows add up to it. Amounts come from SQL integer sums.
- **SP-3 (MUST)** A month with no spending shows the existing empty message (no By project card). A month with spending but no project shows only the No project row.
- **SP-4 (SHOULD)** The caption for screen readers names the month ("Spent by project, December 2026").

### 3.3 Open projects on the Dashboard (NS-065)

- **DP-1 (MUST, PROPOSED)** The Dashboard gains a fourth card, **Open projects**, after This month and before Recent (order: Due soon, This month, Open projects, Recent). This supersedes the "exactly three cards" sentence of decision 32.
- **DP-2 (MUST)** It lists up to 3 open projects: those with a budget first, most used (spent as a share of budget) first, then those without a budget by most recent expense. Each row shows the name (linking to the detail page), spent and, when it has a budget, "₹48,550 of ₹60,000" or "₹X over budget", and a **View all projects** link to `/projects`. Spent here is the project's total over all time, as on the Projects page.
- **DP-3 (MUST)** The card is not rendered when the account has no open project.

### 3.4 Quick-add project token (NS-066)

- **QP-1 (MUST, PROPOSED)** The rules parser accepts one `~project` token beside `#category ^date @payment +tag`: `250 tiles ~kitchen`. The token starts with a letter; letters, digits, `-` and `_` follow; `-` and `_` stand for a space. `~250` and a lone `~` are ordinary text, like `+250` for tags.
- **QP-2 (MUST)** Matching is against the account's **open** projects, ignoring capitals: the token (spaces for `-` and `_`) equals a project's full name, or is the beginning of exactly one open project's name at a word boundary (`~kitchen` finds "Kitchen refresh"). No match, more than one match, or a closed project's name leaves the Project select on None with the same "check this" marker the form uses for an unresolved category (`form.check_this`).
- **QP-3 (MUST)** The parser only proposes. It returns the project id and name; nothing is written until the owner's Save, and an unknown name never creates a project. A second `~token` stays in the note. With `AI_MODE=none` the parser is off, as today. `rules` mode makes no network call.
- **QP-4 (MUST)** The quick-add hint lists the token (`quickadd.hint`, a changed Tamil row in T36) and the placeholder is unchanged. The parser's `Input` gains the open projects (id and name); the Add page passes them as it passes categories and tags.

### 3.5 Cross-account security test (NS-067)

- **SX-1 (MUST)** A Go integration test creates two accounts, creates a category (with a budget), tag, project, bill, saved filter and entry in the first, and proves the second can neither read nor write any of them through the service layer and the HTTP handlers (not-found, not forbidden, no data in the body), including exports, the backup zip and the new Summary and Dashboard queries. No UI, no Tamil, no migration. It lands in `internal/ui` or `internal/ledger` beside the existing isolation tests.

### 3.6 Duplicate an entry (NS-068)

Owner request 2026-12-15, from back-filling expenses since 1 January 2026: repeated expenses such as a variable electricity bill should not be typed again.

- **DU-1 (MUST)** Each active Ledger row has a **Duplicate** action (a link, labelled with the row's name for screen readers, like the other row buttons). It opens the Add form pre-filled from that entry: amount, note, category, payment method, tags and project. The date is today. The receipt is never copied. **Since v1.10.0 (spec decision 54, NS-079; DR-1 to DR-3 in `V1X-REFINE.md`) the same link also shows on the Add page's Recent list; the Dashboard Recent list still has none.**
- **DU-2 (MUST)** Save writes a normal new entry through the existing create path. Nothing is written by opening the form, and the source entry is unchanged. There is no link between the two entries.
- **DU-3 (MUST)** The source is read through the account scope: another account's id, a missing id and a trashed entry show the blank Add form, with no data from the source and no error page. An archived category or a closed project is not pre-selected (the select stays empty, as for Mark paid with a closed project, BP-3).
- **DU-4 (SHOULD)** The amount field is selected on load so the owner types over it. A one-line hint on the form says the entry was copied from an earlier one.
- **DU-5 (MUST)** Route `GET /add?from=<entry id>`. No new collection, no migration, no backup change, no new icon (the cap stays 28; the action is text).
- **DU-6 (MAY, later)** A "Save and add another" button and a Duplicate action on the entry's edit page. Not in v1.9.0.

### 3.7 Tags on Mark paid, and default tags on a bill (NS-069, NS-070)

Owner request 2026-12-15: the Mark paid form shows no Tags field, and a bill cannot carry tags.

- **BT-1 (MUST, NS-069)** The Mark paid form (full page and inline) shows the same Tags field as the Add form, with the account's tag suggestions. Saving applies the tags to the new entry through the existing tag code path. No migration, no new string (the label and hint already exist). The pay form's tests cover a save with tags, with no tags, and with a tag that does not exist yet.
- **BT-2 (MUST, NS-070)** A bill gains optional **default tags**, set on the Add and Edit bill forms with the same tag input as the Add form. Mark paid pre-fills them into the Tags field; the owner can change them before Save. Changing them on Mark paid never changes the bill (as for the default project, BP-1).
- **BT-3 (MUST, NS-070)** Storage mirrors an entry's tags (the same relation to `tags`, scoped by account). Deleting a tag removes it from the bill's defaults; a tag that is deleted never reappears on Mark paid. The Bill detail page lists the default tags as text chips.
- **BT-4 (MUST, NS-070)** Backup format 6 (also changed by NS-061): `recurring_bills.csv` gains a `tags` column last, in the same form `ledger_entries.csv` uses; a format 5 zip stays readable and imports with no default tags. `just try-seed` adds default tags to one bill (the Internet bill).
- **BT-5 (MUST, NS-070)** Tamil: one label and one hint, drafted in T37 and approved by the owner as written.

### 3.8 Keep unsaved form values between pages (NS-071)

Owner request 2026-12-16: like a single-page app, keep what has been typed in a form while moving between Add, Ledger and Bills, until the owner clears it.

- **FD-1 (MUST)** A form opts in with `data-draft="<name>"`. While the owner types, the form's field values are saved in the browser (`localStorage`, key prefix `nidhi-seermai.draft.`), after a short pause. When a page with that form loads, saved values are put back into fields that are still empty or at their default. A value already in a field (an edit form, or Mark paid or Duplicate pre-fill) is never overwritten.
- **FD-2 (MUST)** Forms covered: the Add form with the quick-add box (`add`), the Add bill form (`bill-new`), and each Mark paid form (`bill-pay-<bill id>`, one draft per bill). Not covered: the entry edit form, sign-in, Settings, Data import, and all filters (Ledger filters live in the URL and Saved filters).
- **FD-3 (MUST)** Never saved: the receipt file, password fields, the CSRF token and hidden fields. A draft stores no data the form would not show.
- **FD-4 (MUST)** A draft is deleted when the form is saved successfully, when the owner presses **Clear form**, and when the owner signs out. A draft older than 30 days is ignored and deleted when read.
- **FD-5 (MUST)** When a draft is restored, one line above the form says so ("Your unsaved entry was restored.") with a **Clear form** button. Screen readers hear the line (`role="status"`).
- **FD-6 (PROPOSED)** Keyboard: **Esc**, pressed inside a covered form while no suggestion list or dialog is open, clears the form and its draft. The status line then reads "Form cleared." with an **Undo** link that puts the values back for as long as the page stays open. (Esc already closes the quick-add category list; the list takes the key first.)
- **FD-7 (MUST)** No server change, no migration, no new route, no backup change, no new icon. If `localStorage` is unavailable the forms work as today. The drafts are per browser and per device; they are not synced.
- **FD-8 (MUST)** Tamil: four strings in T38, approved by the owner as written.

### 3.9 Same row, same date everywhere; sticky Ledger header (NS-072, NS-073)

Owner request 2026-12-16: an expense should look the same on every page, with the year shown, and the Ledger's filter summary should stay in view while scrolling.

- **RC-1 (MUST, NS-072)** Every list that shows an expense row with its own date (the Add page's Recent, the Dashboard's Recent, the bill payment history and any other row built with `ShowDate`) shows the date **with the year** ("12 Dec 2026"), built by the existing `formatDateLong` from the existing `date.short` and `month.short.*` strings. No new string. The Ledger keeps its date headings (they already show the year) and its rows keep hiding the date.
- **RC-2 (MUST, NS-072)** Recent stays a **flat list in last added or edited order** (decision 46). It gets no date headings, because that order is not date order and headings would repeat or jump.
- **RC-3 (MUST, NS-072)** The row's accessible labels (`expense.edit_aria`, `expense.delete_aria`, `expense.receipt_aria`, `expense.undo_aria` and `trash.restore_aria`) use the date with the year too, on every page. Everything else in the row (category, amount, note, payment method, tags, project, actions) is the same template as now.
- **RC-4 (MUST, NS-072)** The date appears in the same place and style on every page that uses the row. Tests assert the year on Add, Dashboard and bill history, and no year-less date on a `ShowDate` row. Tamil and English are both checked in the Operator's render.
- **SH-1 (MUST, NS-073)** On the Ledger, the block that holds the applied-filter chips and the result line stays at the top of the viewport while the list scrolls, directly under the sticky top bar. It sticks only when a filter or range is applied or a result line shows; the filter form itself scrolls away as now.
- **SH-2 (MUST, NS-073)** On a phone the sticky block is one compact line: the result line and the chips on a single row that scrolls sideways, never wrapping to a tall block. Its height stays at or under 3.25 rem plus the top bar. Removing a chip still works from the sticky row.
- **SH-3 (MUST, NS-073)** Layout and CSS only: no new string, no new route, no JS beyond what exists, no change to filter behaviour. The `aria-live` result region keeps its meaning. Colours reuse the Parchment variables (the drift check stays green).
- **SH-4 (MUST)** NS-072 and NS-073 are separate PRs (behaviour and display apart from layout). The owner checks both visually with `just try` at 390, 768 and 1280 px, in both themes and in English and Tamil.

## 4. Pages

| Route | Page | Status |
|---|---|---|
| `/categories` | Categories: budget in the add form and rows | v1.9.0, changed |
| `POST /categories/{id}` (edit) | set or clear the budget | v1.9.0, changed |
| `/summary` | budget lines under categories; By project card | v1.9.0, changed |
| `/` | This month card: near or over budget; Open projects card | v1.9.0, changed |
| `/add` | quick add accepts `~project`; `?from=<id>` pre-fills from an earlier entry | v1.9.0, changed |
| `/ledger` | Duplicate action on each active row | v1.9.0, changed |
| `/bills/{id}/pay` | Tags field, pre-filled from the bill's default tags | v1.9.0, changed |
| `/bills`, `/bills/{id}` (add, edit, detail) | default tags | v1.9.0, changed |

No new route and no new icon (the icon set stays at 28).

## 5. Data model (proposed)

- New optional field on `categories`: `monthly_budget_minor`, a number (integer, minimum 1), empty when no budget. One migration. API rules unchanged (owner account only).
- No new collection. Budget status is computed on read from the existing `ledger_entries` (non-deleted, by `occurred_on` month and category); no stored totals.
- By project and Open projects are read-only queries over `ledger_entries` and `projects`.
- New optional relation on `recurring_bills`: default tags (NS-070), one migration, same shape as an entry's tags.
- Duplicate (NS-068) adds no field and no migration.
- No change to `amount_minor` or the Trash rules.

## 6. Other requirements

- **Tamil:** every new string is drafted by the Operator and approved by the owner as written. Existing terms are reused: Budget (G86, பட்ஜெட்), Project (G85, திட்டம்), Category (G18, வகை), "monthly" (மாதாந்திர, already approved in `bills.cashflow_monthly`). Texts that repeat an approved Projects string ("{spent} of {budget}", "{amount} left", "{amount} over budget", "Budget used: {spent} of {budget}", "No budget set", "Enter a budget greater than zero.") are drafted as separate keys with the same Tamil, so the owner can approve them at a glance. **T35** (category budget: Categories page, Summary lines, Dashboard block; about 18 rows). **T36** (By project card, Open projects card, quick-add hint as a changed row, about 14 rows). **T37** (Duplicate label, aria label and copied-from hint; default tags label and hint; about 5 rows).
- **Accessibility:** every bar is a labelled progressbar with figures in text; over budget is stated in words; the By project caption names the month; the Categories budget field has a label; row buttons name their row.
- **Smoke plan:** each PR adds its rows to `docs/process/smoke-test.md` (rows start at 381).
- **Seed:** CB-9; `just try-seed` also leaves enough project spending in the current month for the By project card.
- **Spec:** decision 50 records this document; it supersedes only (a) decision 32's "monthly budget per category moves to V2+" and "exactly three cards", and (b) the backup description of decision 33 (format 6, updated by the build PR as in NS-059).

## 7. Milestones (proposed; one item = one branch = one PR)

| Id | Item | Depends on |
|---|---|---|
| S0 | This document approved; spec decision 50; backlog and build-plan rows; owner approves the wireframes (section 9) | owner |
| T35 | Tamil batch for the category budget strings | S0 |
| T36 | Tamil batch for By project, Open projects and the quick-add hint | S0 |
| NS-061 | Data layer: `monthly_budget_minor` migration, service (set, clear, spent per month, near-or-over list), backup format 6, docs; no UI | S0 |
| NS-062 | Categories page: budget in the add form and rows, validation, seed; strings (T35) | NS-061, T35 |
| NS-063 | Budget lines on Summary and the Near or over budget block on the Dashboard; strings (T35) | NS-062 |
| NS-064 | By project card on Summary; strings (T36) | T36 |
| NS-065 | Open projects card on the Dashboard; strings (T36) | NS-064, T36 |
| NS-066 | Quick-add `~project` token and hint; strings (T36) | T36 |
| NS-067 | Cross-account security test | NS-061 |
| T37 | Tamil batch for Duplicate and the bill default tags strings | S0 |
| NS-068 | Duplicate an entry: Ledger row action, `/add?from=`, tests, smoke rows; strings (T37) | T37 |
| NS-069 | Tags field on the Mark paid form (full page and inline); no migration, no new string | S0 |
| T38 | Tamil batch for the form draft strings | S0 |
| NS-071 | Keep unsaved form values between pages (FD-1 to FD-8): `app.js`, `data-draft` on the covered forms, restore line, Clear form, Esc, clear on sign-out, tests | NS-068, NS-069, NS-070, T38 |
| NS-072 | Same row and date with the year on every list; Recent stays flat (RC-1 to RC-4); no new string | S0 |
| NS-073 | Sticky Ledger filter and result header, compact on a phone (SH-1 to SH-4); layout only | S0 |
| NS-070 | Default tags on a bill: migration, bill forms, Mark paid pre-fill, detail chips, backup format 6 column, seed; strings (T37) | NS-061, NS-069, T37 |
| P9 | `v1.9.0` release (the steps in `docs/process/release.md`); the owner tags and deploys | all above |

NS-061 merges alone before NS-062 and NS-063. NS-064, NS-066 and NS-067 touch different files and can build in parallel once their dependency is merged. NS-065 and NS-063 both edit the Dashboard template, so they merge one at a time. NS-069 and NS-070 both edit the bill and pay handlers, and NS-070 and NS-061 both edit the backup code, so NS-069 then NS-070 merge in that order, and NS-070 after NS-061. NS-068 edits the Ledger row template and the Add handler only, and can build in parallel. NS-072 and NS-073 touch the row template and the Ledger template and CSS, so they merge one at a time, NS-072 first. NS-071 edits `app.js` and the Add, bill and pay form templates, so it builds after NS-068, NS-069 and NS-070 have merged. Each milestone that adds strings waits for its Tamil batch.

## 8. Definition of Done (each milestone)

- `just validate` passes (gofmt, vet, tests, build, hygiene, the Parchment drift check).
- Tests per milestone: account isolation for every budget and project read; budget validation (blank, zero, negative, too large); spent counts only non-deleted entries of the month and category, in `Asia/Kolkata` at month edges; the 80% threshold and the cap of 3; archived categories left out; the By project rows plus No project equal the month total; the quick-add token cases (match, prefix, ambiguous, closed, digit, second token, `AI_MODE=none`); backup format 6 round trip and a format 5 zip still readable.
- The Operator measures in a clean worktree with a throwaway Chromium: the budget bar and over-budget text, the Summary and Dashboard layouts at 390, 768 and 1280 px in English and Tamil, both themes.
- Owner smoke rows for each UI milestone, checked with `just try`.

## 9. Wireframes (for the owner's approval)

### 9.1 Categories page

```
 Categories                                      [ page header: hint ]
 +--------------------------------------------------------------+
 | New category                                                  |
 | Category name [______________]  Monthly budget (optional) [____] [Add] |
 +--------------------------------------------------------------+
 | Your categories                                               |
 | Name        Monthly budget      Status    Actions             |
 | Food        ₹6,000              Active    [Edit] [Archive]    |
 | Transport   No budget set       Active    [Edit] [Archive]    |
 | Other       ₹2,000              Active    [Edit]              |
 | Old stuff   ₹1,000              Archived  [Restore]           |
 +--------------------------------------------------------------+
 Edit opens the row inline: [name] [budget (blank clears)] [Save] [Cancel]
```

### 9.2 Summary: category rows with a budget, and By project

```
 By category
 Food            ₹4,200   70%  [#######---]
   ₹4,200 of ₹6,000 · ₹1,800 left            <- only when a budget is set
 Transport       ₹2,300   38%  [####------]
 Rent            ₹9,000  ...
   ₹9,000 of ₹8,700 · ₹300 over budget       <- bar full, words say over
 --------------------------------------------------------------
 By project                                   (rows add up to the month total)
 Kitchen refresh      3 expenses     ₹3,500   -> project page
 Goa weekend          1 expense      ₹1,200   -> project page
 No project          22 expenses     ₹7,300   -> Ledger, project=none, this month
 Month total ₹12,000 (the rows above add up to it)
```

### 9.3 Dashboard

```
 +-- Due soon -------------+  +-- This month ---------------------+
 | ...                     |  | ₹12,000                            |
 |                         |  | Top categories: Food ₹4,200 ...    |
 |                         |  | Near or over budget                |
 |                         |  |  Rent: ₹9,000 of ₹8,700 (₹300 over)|
 |                         |  |  Food: ₹4,200 of ₹5,000            |
 +-------------------------+  +------------------------------------+
 +-- Open projects --------------------------------+  <- hidden if none
 | Kitchen refresh   ₹48,550 of ₹60,000            |
 | Mom's birthday    ₹3,500 (No budget set)        |
 | View all projects                               |
 +-------------------------------------------------+
 +-- Recent ---------------------------------------+
```

### 9.4 Quick add

```
 Quick add  [ 250 tiles ~kitchen #home                 ] [Fill the form]
 Enter fills the form below. Tokens: #category ^date @payment +tag ~project
 Form: Amount 250 · Category Home · Project Kitchen refresh · Note tiles
 (no match: Project stays None with "Check this: not sure")
```

### 9.5 Duplicate and Mark paid tags

```
 Ledger row:  12 Dec  Electricity  Utilities  ₹1,420   [Edit] [Duplicate] [Delete]
 Duplicate opens:  Add   (copied from an earlier entry)
   Amount [1,420]   <- selected        Date [today]
   Note [Electricity]  Category [Utilities]  Tags [home, bills]  Project [-]
 Mark paid (bill with default tags):
   Amount [____]  Date [today]  Category [Utilities]  Project [-]
   Tags [home, bills]  <- pre-filled from the bill, editable
```

## 10. Risks

- Budget lines and the By project card touch Summary and the Dashboard, which several pages link to. Mitigation: NS-061 ships alone; the Dashboard items merge one at a time.
- A budget is current-value only, so an old month can look "over" after the owner lowers the budget. Stated in the release notes (CB-2); history is a later idea.
- The `~` token could be mistyped into a note. Mitigation: only a letter after `~` counts, and the form shows exactly what was proposed.
- Reading By project as a full picture: the No project row and the total line keep it honest.

- Duplicate pre-fills the amount, so a hurried Save can repeat the old figure. Mitigation: the amount is selected on load and the hint says the entry was copied.
- Default tags on a bill could drift from how the owner tags that bill by hand. Mitigation: they only pre-fill and are editable on Mark paid.

## 11. Decisions (owner, 2026-12-14)

The owner chose the Operator's recommended scope and all defaults: the theme "plan and see" with the items above; category budgets per calendar month with no rollover, optional on any category, display only, archived categories hidden; the `~` token for projects; a fourth Dashboard card; a cross-account security test as a rider; category aliases, the Ledger extensions and the quick-add sheet held for a later release. The 80% threshold, the cap of 3 lines, and the card order are PROPOSED defaults that stand unless the owner names a change when merging. Recorded as spec decision 50.

**Addition 2026-12-15 (spec decision 51).** The owner asked for three more items in v1.9.0: Duplicate an entry (NS-068), the missing Tags field on Mark paid (NS-069, confirmed absent on the iMac running v1.8.0) and default tags on a bill (NS-070). Chosen: amount pre-filled and selected, date today, receipt never copied; default tags pre-fill Mark paid and are editable. Tamil batch T37.

**Addition 2026-12-16 (spec decision 52).** The owner asked to keep unsaved form values between pages (NS-071, `localStorage`, Tamil T38). Esc to clear the form is proposed (FD-6).

**Addition 2026-12-16 (spec decision 53).** The owner chose NS-072 (same row and date with the year everywhere, Recent as a flat list) and NS-073 (sticky Ledger filter and result header).

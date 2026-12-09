[↑ Back to Docs Index](../README.md)

# Oorangadi v1.5.0 — Date range and saved filters, undo a payment, Summary charts, self-test fix (requirements, draft)

> Status: **approved by the owner on 2026-12-09 as proposed** (spec decision 41; the four questions of section 8 are answered there). Items marked **PROPOSED** are the Operator's defaults, approved as written. Origin: the owner's request of 2026-12-09 to plan the v1.5.0 release from the backlog rows "Saved filters / Smart Lists", "Undo a payment", "Summary charts" and OOR-014. The V1 spec, `V1X-RECURRING-BILLS.md` and `V1X-TAGS.md` stay authoritative for everything not changed here.

## 1. Goal

Make the Ledger useful beyond one month at a time (a date range, and saved filters that combine month or range, category, tag and note search), let the owner reverse a bill payment made by mistake, show the Summary as pictures as well as numbers, and make the deploy self-test pass on both Macs.

## 2. Non-goals

- No totals by tag (still non-additive, see `V1X-TAGS.md` section 2).
- No undo of "Skip this cycle", and no undo of a payment made before v1.5.0 (section 3.3 explains why).
- No chart library, no JavaScript chart code, no network calls: charts are server-rendered SVG.
- No in-app restore, no budgets, no sharing of saved filters (one user, one account).
- No change to money handling: integer paise, scoped by `account`.

## 3. Functional requirements

### 3.1 Ledger date range (DR)

- **DR-1 (MUST)** The Ledger filter bar gains optional **From** and **To** dates (`YYYY-MM-DD`). With either filled, the Month select is ignored and the page shows entries with `occurred_on` between the two dates inclusive. An empty From means "from the first entry"; an empty To means "up to today's end". Invalid dates, or From after To, show a keyed error next to the field and keep what was typed; the list is not changed.
- **DR-2 (MUST)** Category, Tag and note search combine with the range exactly as they do with a month. "Total this filter", Load more (keyset paging) and the Export CSV link follow the range. The export file name carries the range.
- **DR-3 (MUST, PROPOSED)** The range is at most 3 years wide (1,096 days); a wider range shows the keyed error. The default view is unchanged: the current month, no range.
- **DR-4 (MUST)** The range query counts only non-deleted entries and is scoped by `account`.

### 3.2 Saved filters (SF)

- **SF-1 (MUST)** A saved filter has a name and stores: a period, an optional category, an optional tag and an optional note search text. Name: trimmed, 1 to 40 characters, unique per account ignoring capitals (same fold as categories and tags), no control characters.
- **SF-2 (MUST, PROPOSED)** The period is one of: a **named period** that moves with the calendar (This month, Last month, Last 30 days, Last 90 days, This year) or a **fixed range** (From and To dates). A saved month is not offered; "This month" and "Last month" cover it. Relative periods are resolved in `Asia/Kolkata` when the filter is applied.
- **SF-3 (MUST, PROPOSED)** At most 20 saved filters per account.
- **SF-4 (MUST)** Ledger: a **Save this filter** control next to Filter takes a name and a **Period** select, and saves the filter on screen: its category, tag and search text, and the period. The Period options are **As shown above** (the default), This month, Last month, Last 30 days, Last 90 days and This year. *As shown above* saves what the filter bar shows as a fixed range: the dates in From and To, or, when they are empty, the whole of the selected month. A named period moves with the calendar and ignores the dates on screen. A **Saved filters** list on the Ledger shows each name with its period (a named period, or the dates of a fixed range) and **Apply** and **Delete**. Apply resolves a named period to real dates and opens the Ledger with the saved values as ordinary query parameters (`from`, `to`, `category`, `tag`, `q`), so the address can be bookmarked and Export CSV works as usual. Delete asks for confirmation; no Undo (the filter holds no money).
- **SF-5 (MUST, PROPOSED)** Renaming is not offered (delete and save again). Saving with an existing name is an error, not an overwrite.
- **SF-6 (MUST)** If a saved filter's category or tag no longer exists (deleted tag, or category of another account), applying shows that part as "All" with no error and no leak, as `?tag=` does today (TG-9). An archived category still filters.
- **SF-7 (MUST)** Every saved-filter read and write is scoped by `account`; another account's id returns the usual not-found message.

### 3.3 Undo a payment (UP)

- **UP-1 (MUST)** Mark paid (the existing transaction) also records, on the new expense, the **due date it paid** in a new field `ledger_entries.paid_due` (a date). Existing entries have it empty.
- **UP-2 (MUST)** An **Undo payment** action appears beside a payment row on the bill detail page (`/bills/{id}`) only when all of these hold: the entry is active (not in the Trash), has `paid_due`, and is the bill's **most recent** payment, meaning the bill's current due date equals the date `Advance` gives from `paid_due`. Otherwise no button is shown, and a direct request is refused with the stale message ("the bill has moved since").
- **UP-3 (MUST)** Undo runs in one database transaction: the expense moves to the Trash (soft delete) and its `bill` and `paid_due` are cleared, and the bill's due date is set back to `paid_due` (reactivating a settled one-time bill). If any step fails, nothing changes. The action asks for confirmation that names the amount and date. It has no further Undo, but the expense is in the Trash and Restore brings it back as a plain expense not linked to the bill.
- **UP-4 (MUST)** Trashing a paying expense by hand still does **not** touch the bill (unchanged from v1.1.0). Undo payment is the explicit way to reverse one.
- **UP-5 (MUST)** Payments made before v1.5.0 cannot be undone (their paid date was not recorded). The history page does not show the button for them. This is a known limit in the release notes.
- **UP-6 (MUST)** Only the owner of the account can undo; the bill and the entry must both belong to the account (TG-9 pattern).

### 3.4 Summary charts (CH)

- **CH-1 (MUST)** The Summary page keeps its numbers and table exactly as today and adds one server-rendered SVG chart: **Last 12 months** (vertical bars of monthly totals ending at the selected month, a month with no entries shows an empty slot), placed under the total and above the category list. The By category view stays as it is: the existing list already draws a bar and a percentage for each category (see the amendment in section 8).
- **CH-2 (MUST)** Charts use the theme's CSS variables only (light and dark), no external library, no script, no network. Colour is never the only carrier: each bar has its amount as text, and the 12-month chart labels each month. At 390 px the charts stack and nothing scrolls sideways.
- **CH-3 (MUST)** Accessibility: the chart is `role="img"` with an `aria-label` that names it, and the same data stays available as text (the 12-month figures are listed in a visually quiet table for screen readers, with the caption and column headings of batch T28). Chart text uses the app's money format and, in Tamil mode, the approved Tamil labels.
- **CH-4 (MUST)** The 12-month query counts only direction `out` and non-deleted entries and is scoped by `account`; it runs as one grouped query, not twelve.
- **CH-5 (already built)** Each category row on Summary already links to the Ledger for that month and category; nothing to build.

### 3.5 Self-test fix (ST)

- **ST-1 (MUST)** Cause, read on 2026-12-09: on the MacBook (`MacBookPro17,1`) `scripts/deploy-selftest.sh` gives 85 passed and 1 failed. The one failure, "private default ref is the latest annotated tag on origin/main (v1.1.0)", compares against a hard-coded `v1.1.0`, but the latest tag is now `v1.4.0`. On the iMac the earlier run (69 passed, 6 failed) is explained, as far as I can tell without running it there, by port 9090 being held by the real prod app, which makes the private dry runs stop early; it also had the stale v1.1.0 expectation. I have not run the self-test on the iMac.
- **ST-2 (MUST, PROPOSED)** The test reads the expected tag from the clone it just made (the latest annotated tag on its `origin/main`), not from a constant. In test mode only (`OORANGADI_TEST_NO_EXEC`-style guard in `scripts/deploy.sh`), a private-port override lets the private dry runs use a free port, so a running prod app on 9090 no longer changes the result. Real deploys keep port 9090 and the same guards.
- **ST-3 (MUST)** The self-test still never touches `~/prod-home`, `launchctl` or `tailscale`; it keeps using a temp prod home and a stub binary.

## 4. Pages and routes (proposed)

| Route | Page | Status |
|---|---|---|
| `/ledger?from=&to=` | Ledger date range | changed |
| `POST /filters`, `POST /filters/{id}/delete` | save and delete a saved filter | new |
| `/ledger?saved=<id>` | apply a saved filter (redirects to the plain query) | new |
| `POST /bills/{id}/payments/{entry}/undo` | undo a payment | new |
| `/summary` | charts added | changed |

The nav does not change. No new icon is needed (**PROPOSED**: text buttons only, so the 21-icon cap stays).

## 5. Data model (proposed)

- New collection `saved_filters`: `account` (relation, required), `name` (text, required), `period` (select: `this_month`, `last_month`, `last_30`, `last_90`, `this_year`, `range`), `from_date` and `to_date` (text `YYYY-MM-DD`, used when `period = range`), `category` (text, optional: a category id), `tag` (text, optional: a tag id), `q` (text, optional), `created`. The category and tag are plain ids, not relations, so deleting a tag or archiving a category never touches a saved filter; applying one checks the ids against the account's own categories and tags (SF-6). Uniqueness is checked in the service with `foldName`, as for categories and tags. API rules mirror `ledger_entries`: owner account only.
- New field on `ledger_entries`: `paid_due` (text `YYYY-MM-DD`, optional, set only by Mark paid).
- One migration for both. **Backup format 4:** a new `saved_filters.csv` and `paid_due` appended last to `ledger_entries.csv` (the earlier columns do not move); the manifest counts gain `saved_filters`. `docs/process/backup-restore.md` and spec decision 33's description are updated by the build PR.
- CSV export and import are unchanged (five plus `tags` columns); `paid_due` and saved filters are not in the CSV.

## 6. Other requirements

- **Tamil:** every new string is drafted by the Operator and approved by the owner as written, in batches by milestone (8 strings for the range (T25) and 26 for saved filters (T26), 8 for undo, 6 for charts). New glossary terms to propose one at a time: **saved filter** and **range** (**PROPOSED** candidates to compare: சேமித்த வடிகட்டி, வரம்பு).
- **Accessibility:** form controls have labels; each saved-filter button names its row (the `aria-label` pattern of batches T15 to T17); confirmations name the item.
- **Smoke plan:** each PR adds its rows to `docs/process/smoke-test.md`. **Seed:** `just try-seed` adds two saved filters and one bill with two payments so Undo can be tried.
- **Spec:** a new decision 41 and the route list are updated by the docs PR that approves this document.

## 7. Milestones (proposed; one item = one branch = one PR)

| # | What | Needs |
|---|---|---|
| F0 | This document approved; spec decision 41; Tamil terms | owner |
| F1 | Ledger date range (DR-1 to DR-4); strings | F0 |
| F2 | `saved_filters` collection and service; Ledger Save, Apply, Delete (SF-1 to SF-7); strings | F1 |
| F3 | `paid_due` migration; Mark paid records it; Undo payment (UP-1 to UP-6); strings | F0 |
| F4 | Summary charts (CH-1 to CH-5); the 12-month query; strings | F0 |
| F5 | Backup format 4 (`saved_filters.csv`, `paid_due`), docs, seed, smoke rows | F2, F3 |
| F6 | Self-test fix (ST-1 to ST-3, OOR-014) | none |
| F7 | `v1.5.0` release (the steps in `docs/process/release.md`); the owner tags | F1 to F6 |

F1 then F2 are in order. F3, F4 and F6 touch different files and can build in parallel with F1 and F2. F2 and F3 both add a migration file; they must not share one, and the second to merge rebases. Each milestone that adds strings waits for its Tamil batch.

## 8. Decisions (owner, 2026-12-09)

The draft was approved as proposed, so every PROPOSED default stands, and the four questions were answered:

1. **Relative saved periods: yes.** This month, Last month, Last 30 days, Last 90 days and This year move with the calendar (SF-2).
2. **Undo is "Trash plus unlink"** (UP-3): the expense goes to the Trash with its bill link and `paid_due` cleared, and a later Restore gives a plain expense.
3. **Both charts** were approved first: By category and Last 12 months (CH-1). Amended below.
4. **One release:** F1 to F6 all ship as `v1.5.0` (F7).

Recorded as spec decision 41.

Clarified on 2026-12-09 while drafting the saved-filter strings: SF-2 offered relative periods but SF-4 had no way to pick one. SF-4 now has a Period select on the Save control, and the unused `none` period is gone from the data model. The Tamil terms were decided on 2026-12-09, one at a time: **saved filter** = சேமித்த வடிகட்டி (G83) and **date range** = தேதி வரம்பு (G84). The Tamil batches follow the milestones.

Amended on 2026-12-09 while drafting the chart strings: the Summary page already shows a bar and a percentage for every category and links each row to the Ledger, so a second category chart would repeat it. The owner chose **A, the trend chart only**: F4 builds Last 12 months (CH-1, CH-2, CH-3, CH-4) and CH-5 needs no work. The category list is unchanged.

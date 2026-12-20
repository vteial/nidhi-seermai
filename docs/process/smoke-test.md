[↑ Back to Docs Index](../README.md)

# Nidhi Seermai — Manual Smoke Plan

> A short checklist the owner runs **on demand**: before tagging a release, and after any milestone that changes UI or money behaviour. Automated gates (`just validate`) still run on every PR; this covers what only a human eye and hand can judge.
> Not the same as `just smoke`, which is an automated health check.

## How to run

From the **main checkout** (no cd into a worktree needed):

```sh
just try <PR number|branch|main>   # fetches, creates a sibling worktree, builds, starts server, seeds test-user-1
```

Once `/healthz` returns 200, `just try` automatically runs `scripts/smoke-seed.py --if-empty` against `test-user-1@nidhi.invalid` (never `test-user-0@nidhi.invalid`, which stays empty). That fills 61 recent invented expenses (3 soft-deleted) over the current month and the two before it plus financial-year history entries (`History: ...`, 4 per month from April of the previous financial year up to the month before `m2`, so 101–145 expenses from `seed_expenses` depending on the run month, plus 32 bill- and project-linked entries), 5 tags attached to ~40% of the recent entries (including 2 trashed entries and 27 active current-month `office` entries so Load more with a tag filter can be tested), 3 saved filters (`Office this month`, `Last 90 days`, `Trip <year>`), 12 invented bills (overdue, due soon, upcoming, one-time, paused, one soft-deleted), paid history linked to bills (14 for Phone to test Load more, 2 active and 1 trashed for Rent, with `paid_due` set on the newest active payment of Phone and of Rent so Undo payment can be tested), a settled one-time bill, an archived category with two entries, 3 projects (`Kitchen refresh`, `Goa weekend`, `Mom's birthday`), and 3 category budgets — so the Dashboard, Ledger, Summary, Bills page, Bill history, Undo payment, Mark paid, Skip, Projects, Budgets, the archived/tag/saved Ledger filters and the backup zip all have data.

In a second terminal, `just try-seed` is for flags (such as `--bills-only`, `--projects-only`, `--budgets-only`, or `--force`) or re-running the seed by hand against `test-user-1` (`TEST_USER_*` in `.env.smoke`):

```sh
just try-seed 8091 --force        # pass port first when giving flags (port defaults to 8091)
```

Already seeded expenses earlier? Add only the bill data with `just try-seed 8091 --bills-only` (or `python3 scripts/smoke-seed.py --base http://127.0.0.1:8091 --bills-only`). The script refuses to run twice (`--force` overrides, `--if-empty` exits 0 without writing) and refuses `--bills-only` if the account already has bills. You can pass any flag via `just` by giving the port first: `just try-seed 8091 --bills-only` or `just try-seed 8099 --bills-only --force`.

When done:

```sh
just try-clean <ref>               # removes that worktree and its test database
```

The server prints a banner with the URL, all accounts (`test-user-0` marked empty/not seeded, `test-user-1` marked seeded), worktree path, and cleanup command once seeding finishes. Ctrl+C stops the server cleanly. `just try-clean` deletes the test database (`pb_data`) along with the worktree.

Report back with "all fine" or the failing row numbers (a screenshot helps for visual rows).

## Test accounts

These credentials are **fake, invented, and committed intentionally** in `.env.smoke`. They work only on `127.0.0.1` (port 8091 by default) and must never be used for real data.

| Account | Email | Password | State after `just try` | Port |
|---------|-------|----------|------------------------|------|
| Main app user | `test-user-0@nidhi.invalid` | `passpass` | Empty, never seeded | 8091 |
| Test app user | `test-user-1@nidhi.invalid` | `passpass` | Seeded automatically | 8091 |
| Admin (PocketBase `/_/`) | `admin@example.invalid` | `passpass` | PocketBase superuser | 8091 |

`just try` (and `just try-seed`) fills `test-user-1` with 61 recent invented expenses spread over three months (current + previous two) plus 4 financial-year history entries per calendar month from 1 April of the previous financial year up to the month before `m2` (101–145 expenses from `seed_expenses` depending on the month, plus 32 bill- and project-linked entries), including entries that exercise Load more (>25 in one month, and >25 active `office`-tagged entries in the current month), lakh-sized amounts, unicode notes, notes containing `%` and `_`, 5 tags (`trip`, `office`, `reimbursable`, `kids`, `festival`) across ~40% of recent entries (some with two tags), and 3 saved filters (`Office this month`, `Last 90 days`, `Trip <year>`). Three expenses (two tagged) and one Rent payment are soft-deleted so the Trash view has rows (and Rent's History omits the trashed payment). The newest active payment of Phone and of Rent carries `paid_due` so Undo payment can be tried immediately. The Internet bill also gets two default tags (`office`, `reimbursable`) and the default project `Kitchen refresh`, which Mark paid pre-fills.

## Rules for this file

- Each row takes seconds, but the plan now has 243 rows and grows with each feature, so nobody runs all of it every time. Use **Which rows to run** below: the core set before every release, plus the rows new in that release.
- Every PR that changes behaviour adds or edits its rows in the same PR. Remove rows that no longer apply, and add the new row numbers to the release table below.
- A row names the step, the expected result and the requirement it covers.
- Rows marked **(M#)** appear once that milestone has merged. Row numbers never change once merged; new rows take the next number.

## Which rows to run

**Before every release, run the core set (26 rows) and the rows new in that release.** Run a feature's whole section when you change that feature or when a row in the core set fails.

| Release | Rows new in it |
|---|---|
| `v1.0.0` | 1 to 108 (rows 89 to 92 are the M7b hardening rows) |
| `v1.1.0` | 109 to 134 (Bills, Mark paid and Skip, the Dashboard and the new nav, the backup with bills) and 135 to 145 (deploy, run on the real Macs, not per release) |
| `v1.2.0` | 146 to 160 (row labels for screen readers, bill detail and payment history) |
| `v1.3.0` | 161 to 166 (downscale); 167 to 175 (modal); 176 to 180 (CSS base swap visual pass — also run the core set plus the Bills and Dashboard rows) |
| `v1.4.0` | 181 to 182 (installed-app start page and rupee prefix tint); 183 to 191 (Tags UI, G2); 192 to 196 (Ledger tag filter, G3); 197 to 202 (Quick add `+tag` token, G4); 203 to 210 (CSV tags, backup format 3 and seed, G5) |
| `v1.5.0` | 211 to 216 (Ledger date range, F1); 217 to 224 (Saved filters, F2); 225 to 232 (Undo a payment, F3); 233 to 239 (Summary chart: Last 12 months, F4); 240 to 243 (Backup format 4 and seed, F5); 244 to 249 (Parchment theme and header theme menu, OOR-033; rows 5, 53, 62, 81, 83, 176, 180 and 235 were reworded for it) |
| `v1.6.0` | 250 to 258 (Nidhi Seermai name, subtitle, theme carry-over, download names, manifest and fresh sign-in, NS-041; rows 54, 80, 91, 103, 104, 106, 140, 151, 214 and 245 were reworded for it); 259 to 264 (solid focus ring and stronger field borders, OOR-035; text-field focus ring, NS-044); 265 to 273 (in-app confirmation dialog and tag delete rule, OOR-036, OOR-037); 274 to 280 (Recent shows the last added or edited, 10 on Add and 5 on the Dashboard, OOR-038; row 132 reworded for it); 281 to 284 (static assets carry a content hash in their URL, NS-045); 285 to 288 (chevron logo and icons, NS-042; rows 62, 64 and 68 were reworded for it); 289 to 294 (scheduled PocketBase backups and the iCloud Drive copy, OOR-040) |
| `v1.7.0` | 295 to 314 (app shell, account panel and floating Add, NS-047); 315 to 322 (page header and cards, NS-048) |
| `v1.8.0` | 342 to 348 (Projects page under Organise, NS-053); 349 to 356 (Project field on Add/Edit, rows, Ledger Project filter and saved filters, NS-054); 357 to 361 (A bill's default project, NS-056); 362 to 364 (By tag card on Summary, NS-057); 365 to 370 (Project detail page, NS-055); 371 to 372 (Bill detail status badge on the Back link line, NS-058); 373 to 375 (CSV export project column, backup format 5 and seed, NS-059); 376 to 380 (CSV import project column and the Settings Projects count, NS-060) |
| `v1.9.0` | 381 to 383 (Category budget data layer and backup format 6, NS-061; no UI); 384 to 391 (Category budget on the Categories page, NS-062); 392 to 399 (By project card on Summary, NS-064); 400 to 407 (Tags on the Mark paid form, NS-069); 408 to 416 (Quick-add `~project` token, NS-066); 417 to 425 (Default tags on a bill, NS-070); 426 to 434 (Duplicate an entry, NS-068); 435 to 443 (Budget lines on Summary and the Dashboard, NS-063); 444 to 452 (Same row and date with the year everywhere, NS-072); 453 to 462 (Open projects card on the Dashboard, NS-065); 463 to 474 (Sticky Ledger filter and result header, NS-073); 475 to 490 (Keep unsaved form values between pages, NS-071) |
| `v1.10.0` | 491 to 497 (Test accounts on `just try`, NS-078); 498 to 505 (Test accounts on staging and private, `just test-reseed`, NS-087); 506 to 508 (Duplicate on Recent, NS-079); 509 to 511 (year on bill due dates, NS-081); 512 to 514 (tag delete text, NS-076); 515 to 516 (By tag overflow, NS-075); 517 to 519 (Export CSV in the result header, NS-082); 520 to 522 (year on Ledger day headings, NS-080); 523 to 527 (amount filter, NS-083); 528 to 533 (Summary date range, NS-085); 534 to 536 (Ledger filter draft, NS-084); 537 to 540 (scaled budgets and the range chart, NS-086); 541 to 543 (saved filters carry Min and Max amount, backup format 7, NS-088) |
| `v1.11.0` | 544 to 547 (Settings, theme, Sign out and version in the left column footer, NS-091; rows 295, 298, 300, 301, 302, 305, 307, 311, 314, 480 and 486 were reworded for it); 548 to 550 ("Your name" card on Settings, NS-092); 551 to 553 (four-row Trash card, NS-093); 554 to 557 (Delete permanently on the Trash card, NS-094); 558 to 561 (four-row Ledger and Recent card, NS-096; rows 146, 147, 428, 432, 433, 506 and 508 were reworded for it); 562 to 566 (five-row Bills card, NS-097; rows 111 and 417 were reworded for it); 567 to 571 (Summary range form like the Ledger's, NS-098; rows 528 to 533 and 537 to 540 were reworded for it) |
| `v1.12.0` | 572 to 576 (compact cards and left column footer, NS-099); 577 to 579 (the next due date shown once, NS-089); 580 to 589 (the calculator, NS-115) |
| v1.13.0 | 590 to 595 (PR A: touch tablet card buttons NS-116, the calculator announcement NS-117); 596 to 606 (PR B: the env file beside the program NS-111, the data copy before a migration NS-113); 607 to 614 (PR C: Change password NS-114); 615 to 617 (PR D: the first-run guide NS-112); 618 to 622 (PR E: the release workflow NS-110) |

**Core set:** 1, 2, 3 (sign-in), 12, 13 (add; edit, delete and Undo), 14 (Ledger filters), 17 (Summary), 20 (Trash and Restore), 25, 27 (quick add), 33 (receipt), 41, 43 (CSV export), 53, 54 (backup), 70, 73 (Tamil), 89, 91 (sign-in limit; sign-out revokes the session), 109 (Bills page), 118, 119 (Mark paid; month-end), 122 (Skip), 126 (Dashboard), 151, 152 (bill history).

**VoiceOver rows** (108, 146 to 150, 159, 175, 191, 239) need Safari with VoiceOver on (Cmd+F5). Run them when the labels or those pages change, not for every release.

**Deploy rows** (135 to 145) are for the owner's two Macs: run them after a change to `scripts/deploy.sh` or the first time on a new machine.

## Checks

### Access and shell (M1, M2b-1)

| # | Step | Expect | Covers |
|---|---|---|---|
| 1 | Open `/` signed out | Redirects to the login page | FR-21 |
| 2 | Sign in with a wrong password | Stays on login, clear message, no sign-in | FR-21 |
| 3 | Sign in with the app user | Lands on the Dashboard; nav shows Dashboard, Add, Ledger, More | FR-21, FR-UI10 |
| 4 | More menu | Settings and Sign out are readable and work | FR-UI10 |
| 5 | Header theme menu (the icon button after More): choose Auto, Light and Dark in turn; reload | Applies at once and persists | FR-UI9 |
| 6 | Narrow to about 390px | One column, nav on one row, no sideways scroll | FR-UI10 |
| 7 | Tab through login and nav | A visible focus ring on every control | accessibility |
| 8 | Sign out, then browser Back | Signed-in pages are not shown again | FR-21 |
| 9 | Open `/_/` | PocketBase admin sign-in works with `ADMIN_*` only | FR-20 |

### Expense CRUD and ledger (M2b-2)

| # | Step | Expect | Covers |
|---|---|---|---|
| 10 | Open `/add` on a fresh database | Amount field focused, today's date pre-filled, empty Recent message | FR-5, FR-UI5 |
| 11 | Submit `/add` with invalid amount (`12.345`) and blank category | Highlighted fields with error text next to each; entered values kept | FR-UI6, accessibility |
| 12 | Save an expense (`1.2k`, Food & Dining, UPI, note) | Form clears, "Saved" status with Undo appears, row appears under Recent as `₹1,200` | FR-1, FR-4, FR-UI7 |
| 13 | Open `/ledger`, edit an amount, delete the row, then click Undo | Inline edit, confirm prompt, and Undo each swap in place; "Total this filter" updates after each step without reloading | FR-2, FR-3, FR-13, FR-S1 |
| 14 | Filter `/ledger` by a range (From and To, or a quick-pick), then by Category, Tag and note Search under More filters | Matching rows update; the result header names the filters and "Total this filter" matches the sum of the filtered rows; no-match shows the empty state | FR-10, FR-11, FR-13, LF-9 |
| 15 | With >25 entries in a month, check `/ledger` and click Load more | First 25 shown while total covers all entries; Load more appends remaining rows then disappears | FR-9, FR-13 |
| 16 | Narrow `/add` and `/ledger` to ~390px in light and dark themes | Filters stack cleanly, amounts stay right-aligned, no sideways scroll | FR-UI9, FR-UI10 |

### Summary and trash (M3)

| # | Step | Expect | Covers |
|---|---|---|---|
| 17 | Open `/summary` for a month with multiple categories | "Total spent" and per-category amounts match `/ledger` for the same month; bars and percentages align | FR-13, FR-14 |
| 18 | Step back to the earliest month, then forward to the latest month | `<` disables at the earliest month with entries; `>` disables at the latest/current month | FR-13, accessibility |
| 19 | Click any category row on `/summary` | Opens `/ledger?month=...&category=...` filtered to that month and category | FR-10, FR-14 |
| 20 | Delete an expense, open More -> Trash, click Restore | Retention note shown; restored row vanishes with a status message and reappears on `/ledger` | FR-S2 |
| 21 | Step to an empty month on `/summary` | Empty month state appears with an Add an expense button | FR-UI5 |
| 22 | Narrow `/summary` and `/trash` to ~390px in light and dark themes | Summary rows and progress bars wrap cleanly; no sideways scroll | FR-UI9, FR-UI10 |
| 23 | After `just try-seed`, open `/summary` for the current month | Several categories listed with non-zero amounts; totals match `/ledger` for that month | FR-13, FR-14 |
| 24 | After `just try-seed`, open More → Trash | At least 3 rows shown with a retention note | FR-S2 |

### Quick-add (M4b)

| # | Step | Expect | Covers |
|---|---|---|---|
| 25 | On `/add`, type each of `250 lunch #food ^yesterday @cash`, `paid 1.2k rent via upi` and `coffee` in the quick-add box and press Enter (from v1.9.0 the box keeps what you typed when you leave the page, so press **Clear form** or Esc between phrases) | First: amount 250.00, Food & Dining, yesterday's date, Cash, note `lunch`. Second: amount 1200.00, Rent, today, UPI, note `rent`. Third: amount and category left blank | FR-AI1, FR-AI2, FR-AI7, FR-AI9 |
| 26 | Parse `coffee` in light and again in dark | Amount and category have a border and the text "Check this: not sure" (not colour alone); date and payment are not highlighted | FR-AI4, FR-UI2 |
| 27 | Parse `250 lunch #food ^yesterday @cash`, then press Enter twice | The first Enter fills the form and puts focus on Save; the second Enter saves | FR-UI4, FR-AI3 |
| 28 | After the Save in row 27 | Focus is back in the empty quick-add box; the "Saved" message with Undo shows; the new row is under Recent | FR-UI4 |
| 29 | Type `lunch #fo` in the quick-add box, then use Down and Enter; then try Esc, click and Tab | A list of up to 6 categories appears with a visible highlight; Enter inserts `#food ` and closes the list; Esc closes it; a click or Tab also accepts; with the list closed, Enter submits | FR-AI9 |
| 30 | Parse `taxi 80 last friday` | Amount 80.00 and the date of the last Friday before today; category left blank and highlighted | FR-AI7 |
| 31 | Narrow `/add` to about 390px in light and dark, with the suggestion list open and with a parsed form | Quick-add, list and highlights fit; no sideways scroll | FR-UI9, FR-UI10 |
| 32 | Set `AI_MODE` to `none`, `local` or `cloud` | The quick-add box is hidden and the plain form works. Covered by automated tests only; no manual check needed | FR-AI5, FR-UI3 |

### Receipts (M5)

| # | Step | Expect | Covers |
|---|---|---|---|
| 33 | On `/add`, fill the form, choose a small photo or PDF in "Receipt (optional)" and Save | "Saved" message; the Recent row shows a "Receipt" link | FR-A1, FR-A3 |
| 34 | Click the "Receipt" link; then sign out and open `/expenses/{id}/receipt` | The modal dialog shows the photo or PDF (and clicking Open in a new tab opens it); after signing out the address goes to the login page | FR-A2, NFR-4 |
| 35 | In `/ledger`, Edit that row, choose another file and Save | The row's link now opens the new file | FR-A2 |
| 36 | Edit the row, check "View receipt" opens the file, tick "Remove the receipt" and Save | The "Receipt" link disappears from the row | FR-A2 |
| 37 | On `/add`, try a PDF over 5 MB (or a photo over 25 MB), then a `.txt` file renamed to `.png` | A message under the file input ("over 5 MB", "over 25 MB" or "Use a photo ... or a PDF"), the field is highlighted, and the amount, date, category and note you typed are still there; nothing is saved | FR-A3, FR-UI6 |
| 38 | Delete a row that has a receipt, then Undo | The "Receipt" link is back; in More, Trash, trashed rows show no receipt link | FR-S1, FR-S2 |
| 39 | Narrow `/add`, `/ledger` and an open edit form to about 390px in light and dark | File input, hints and the "Receipt" link fit; no sideways scroll | FR-UI9, FR-UI10 |
| 40 | Use the camera on a phone | Not testable in V1: the phone camera needs HTTPS and cannot be tried on `127.0.0.1`; check it when the app is deployed over HTTPS (V2/V3) | FR-A3 |

### CSV import and export (M6a)
| # | Step | Expect | Covers |
|---|---|---|---|
| 41 | After `just try-seed`, open `/ledger`, pick a month and a category, click "Export CSV", then open the file in Excel, Numbers or Google Sheets | Opens without a prompt; Tamil text and the rupee amounts show correctly; columns are date, amount, category, payment_method, note, tags, project; the row count matches the ledger; amounts have two decimals | FR-16 |
| 42 | Change the month or category filter on `/ledger` and click "Export CSV" again | The file matches the new filter (the link follows the filter on screen) | FR-16, FR-10 |
| 43 | Open More -> Import / Export and click "Export everything" | The file has every active expense of every month; trashed entries are not in it | FR-16, FR-S1 |
| 44 | Run `just try-clean <branch>`, then `just try <branch>` again (a fresh database), create no entries, open Import / Export, choose the file from row 43 and click Preview | Preview shows all rows as New, no errors; the table lists the first 100 rows and scrolls inside its own box | FR-17 |
| 45 | Click "Confirm import", then compare `/ledger` and `/summary` with the first database | Same rows in the same order and the same totals for every month | FR-17, FR-13 |
| 46 | Import the same file a second time | Preview marks the rows as Duplicate; Confirm without the box ticked creates nothing ("Skipped duplicates" equals the row count); tick "Also import the rows marked as duplicates" only if you want copies | FR-17 |
| 47 | Edit a copy of the file: change one category to a name you do not have, one date to `31/02/2026`, one amount to `0`, then import it | Preview lists each bad row with its line number and the reason (text, not colour alone); Confirm still imports the valid rows and reports the skipped rows | FR-17 |
| 48 | Download the sample file from the Import / Export page and import it | Three rows are New and import | FR-17 |
| 49 | Add an expense with the note `=1+1`, export it, open the file in a text editor, then import it into a fresh database | The file shows `'=1+1`; the spreadsheet shows text, not a calculation; after import the note reads `=1+1` again | FR-16, FR-17 |
| 50 | Choose a file that is not a CSV, an empty file, and a file over 1 MB | Each shows a message above the form and creates nothing | FR-17 |
| 51 | Narrow `/data`, the preview and the result page to about 390px in light and dark | Counts wrap, the preview table scrolls inside its own box, no sideways scroll on the page | FR-UI9, FR-UI10 |
| 52 | Open the More menu | "Import / Export" sits between Settings and Trash and is marked current on its page | FR-16, FR-17 |
### Backup (M6b)
| # | Step | Expect | Covers |
|---|---|---|---|
| 53 | After `just try-seed`, open Settings | A Backup section below Language shows the counts (expenses, in the Trash, categories, tags, receipts) and a "Download backup" button | FR-B1 |
| 54 | Click "Download backup" and unzip the file | `nidhi-seermai-backup-<today>.zip` contains `ledger_entries.csv`, `categories.csv`, `tags.csv`, `recurring_bills.csv`, `saved_filters.csv`, `README.txt`, `manifest.json` and, if any entry has one, a `receipts/` folder | FR-B1 |
| 55 | Compare the counts in `manifest.json` with Settings, the Ledger (all months) and the Trash | Entries, in-trash and categories match; the entry count equals Ledger plus Trash | FR-B1, FR-S1 |
| 56 | Attach a receipt to an entry, download again, open the file from `receipts/<entry id>/` | It is the same picture or PDF as in the app | FR-A1, FR-B1 |
| 57 | In a terminal run `shasum -a 256` on that receipt and compare with the `sha256` for it in `manifest.json` | The two values are the same | FR-B1 |
| 58 | Delete an entry (it goes to the Trash), download again, open `ledger_entries.csv` | The row is still there with a `deleted_at` value | FR-S1, FR-B1 |
| 59 | Open `ledger_entries.csv` in a spreadsheet with an entry whose note has Tamil text, a comma or a leading `=` | Text reads correctly; the `=` note starts with a quote and is not calculated | FR-B1 |
| 60 | Search the unzipped files for your sign-in e-mail address | Not found anywhere (no users or passwords in a backup) | FR-B1, NFR-4 |
| 61 | Narrow Settings to about 390px in light and dark | The Backup section, counts and button fit; no sideways scroll | FR-UI9, FR-UI10 |
### Branding (OOR-002)
| # | Step | Expect | Covers |
|---|---|---|---|
| 62 | Open `/add` at 1280px and choose Light, Dark and Auto from the header theme menu | The logo (three rising chevrons) and the word "Nidhi Seermai" sit at the left of the header in every theme; the logo is orange (`#bf5333`) with three white chevrons, the lowest paler | OOR-002 |
| 63 | Narrow the window to 390px in light and dark | The logo shows, the word is hidden visually, the one-row nav fits, and the page does not scroll sideways | OOR-002, FR-UI9 |
| 64 | Look at the browser tab | It shows the three rising chevrons icon; the tab title is unchanged | OOR-002 |
| 65 | Sign out and open `/login` | The logo, the heading "Sign in" and the line "Every rupee, in its place." are centered above the form | OOR-002 |
| 66 | Open `/add` | A muted line under the heading reads "Type it. Check it. Save it." | OOR-002 |
| 67 | While signed out, open `/static/brand/manifest.webmanifest` and `/static/brand/icon-192.png` directly | Both load without a redirect to sign-in | OOR-002 |
| 68 | Install the app (Chrome: install icon in the address bar or menu "Install"; Safari: File, Add to Dock) | A standalone window opens on `/` (the Dashboard) with the three rising chevrons icon | OOR-002, OOR-021 |
| 69 | Read this note | Installing on a phone needs HTTPS and cannot be tested on 127.0.0.1. Offline mode is intentionally not provided (decision 23). | OOR-002 |
### Tamil UI (M7a)
| # | Step | Expect | Covers |
|---|---|---|---|
| 70 | Sign in, open Settings, under Language choose "Tamil" and click Save | You land on Settings and it is in Tamil. The Language box shows Tamil as chosen. | FR-UI8 |
| 71 | Open sign-in (sign out first), Add, Ledger, Summary, Trash, Settings and Import / Export | Every page is in Tamil: headings, nav, buttons, labels, footer. Digits are 0 to 9 and amounts read like `₹250.00`. | FR-UI8 |
| 72 | Reload the page, close the tab and open the app again, then sign out and look at the sign-in page | Still Tamil each time (the choice is stored on this device) | FR-UI8 |
| 73 | At 390px wide, in light and dark, walk through all seven pages | The top nav stays on one row; Tamil labels wrap instead of running off the screen; nothing is cut off in buttons, badges, inputs, table cells or the nav; no sideways scroll | FR-UI9, FR-UI10 |
| 74 | On Add, press Save with an invalid amount (for example `abc`) and with no category | Each field shows a Tamil message under it, and the summary above the form is in Tamil; the messages read correctly | FR-UI8 |
| 75 | Delete an expense on the Ledger | The confirmation question is in Tamil; after confirming, the status line reads correctly with the amount and category | FR-UI8 |
| 76 | In Import / Export choose a CSV with a bad category, a bad date and an amount of `0`, then Preview | The row errors are in Tamil with the line numbers; the preview table scrolls inside its own box | FR-17, FR-UI8 |
| 77 | Look at the quick-add box on Add | The example placeholder is English (`250 lunch #food ^yesterday @cash`) on purpose: the quick-add parser understands English only in V1. The label and hint around it are Tamil. | FR-AI1 |
| 78 | Open the Ledger and Summary and read the month and weekday names | Short Tamil month names in the month list, Tamil weekday and month in the day headings, and the day number as a Western digit | FR-UI8 |
| 79 | In Settings choose "English" and click Save | Every page is English again, as before | FR-UI8 |
| 80 | Open `/_/` (the PocketBase admin pages) while the app is in Tamil | The admin pages stay in English. Only the Nidhi Seermai app is translated. | FR-UI8 |
### Icons (OOR-004)
| # | Step | Expect | Covers |
|---|---|---|---|
| 81 | Open `/add` at 1280px and at 390px, in Light and Dark, in English and in Tamil | Dashboard, Add, Ledger and More each show a small icon before the text, in the text colour of the theme (orange accent for the active page). At 390px the top-row nav is text only (icons are hidden below 640px); the action buttons and the More menu items keep their icons. | OOR-004, FR-UI9 |
| 82 | Look for Save and Clear on `/add`; Edit, Delete and Export CSV on `/ledger`; Undo after a delete; Restore on Trash; Export everything and Preview on Import / Export; Confirm import on the preview; Save and Download backup on Settings | Each shows an icon next to its text label, never an icon alone. The text label is always there. | OOR-004 |
| 83 | Check the header theme button, then table cells, empty states, error messages and the logo | The header theme button has an icon and no visible text (its accessible name is the "Color theme" label). The cells, empty states, errors and logo have no extra icons. | OOR-004 |
| 84 | Switch to Tamil and narrow to 390px in light and dark; open Add, Ledger and Settings | Nothing is clipped, the nav is readable, and no page scrolls sideways. | OOR-004, FR-UI10 |
| 85 | Press Tab through the nav and the buttons on Add and Ledger | A visible focus ring shows on every icon button and link. | OOR-004, accessibility |
| 86 | With a screen reader (VoiceOver: Control+Option+Right Arrow) move over Save, Edit and the nav | It reads only the text label, not "image", "graphic" or an icon name. | OOR-004, accessibility |
| 87 | Open the browser console and the Network tab on `/add` in English | No console or CSP errors, and no request other than the page, its CSS, JS and brand files. | OOR-004, NFR-4 |
| 88 | Open More at 1280px and at 390px, in Light and Dark, in English and in Tamil | Settings (gear), Import / Export (two arrows), Trash (bin) and Sign out (arrow leaving a box) each show an icon to the left of the text, as in the top nav. Sign out looks like the links. The icons stay visible at 390px. | OOR-005, FR-UI9 |

### Hardening (M7b)

| # | Step | Expect | Covers |
|---|---|---|---|
| 89 | On `/login`, submit the wrong password 5 times, then submit a 6th time (wrong or right password) | Attempts 1–5 show "Invalid email or password."; attempt 6 is blocked (HTTP 429, no sign-in) and reads "Too many failed sign-in attempts. Try again in 15 min." (in Tamil mode, the Tamil text with the same number). | Hardening (M7b) |
| 90 | Wait 15 minutes (or restart the server to clear the in-memory limiter), then sign in with the right password | Sign-in succeeds, lands on `/` (the Dashboard), and clears the failed-attempt counter. | Hardening (M7b), FR-21 |
| 91 | Sign in, copy the `nidhi_seermai_session` cookie (from DevTools), click More → Sign out, press browser Back, and replay the copied cookie on `/ledger` | Back does not show cached signed-in pages (`Cache-Control: no-store`); replaying the old cookie redirects to `/login` because sign-out rotates the user's token key. | Hardening (M7b), FR-21 |
| 92 | Open `/healthz` while signed out | Returns HTTP 200 with `{"status":"ok"}`. | NFR-8 |

### Categories (M7c)
| # | Step | Expect | Covers |
|---|---|---|---|
| 93 | Open More → Categories. Type a new name (for example "Pets") in "Category name" and click Add | "Pets" appears in the list as Active with Edit and Archive buttons. A status line reads "Added category: Pets." and the cursor is back in the empty name field. | FR-7, decision 30 |
| 94 | Add "PETS" (other capitals), then add a name of 41 characters, then an empty name | Each shows a red message beside the field (already exists / 40 characters or fewer / enter a name), the field is marked invalid, and nothing is added. | FR-7, decision 30 |
| 95 | Click Edit on "Pets", change the name to "Pet care", click Save. Then click Edit again and Cancel | The row shows "Pet care" and the status line says "Renamed Pets to Pet care." Cancel closes the form with no change. | FR-7 |
| 96 | Look at the "Other" row | It has an Edit button (budget only, see the NS-062 rows) and no Archive button, and a note saying it is the default category and cannot be renamed or archived. | FR-6, decision 22 |
| 97 | Click Archive on "Pet care" and confirm the question. Open Add, open the Category list, then type `50 snack #pet` in quick-add | The row moves to the bottom as Archived with a Restore button. "Pet care" is not in the Add category list and quick-add does not pick it. | FR-7, decision 30 |
| 98 | Back on Categories, click Restore on "Pet care", then open Add | The row is Active again and "Pet care" is in the Add category list. | FR-7, decision 30 |
| 99 | Save an expense in "Pet care", archive "Pet care", then open the Ledger for that month | The expense is still listed with the category "Pet care". | decision 30 |
| 100 | Switch to Tamil, narrow to 390px and open Categories, in light and dark; try an add error and open Edit | All text is Tamil except category names. Nothing is clipped and the page does not scroll sideways. Buttons wrap onto a new line when needed. | FR-UI8, FR-UI10 |
| 101 | Use only the keyboard on Categories: Tab to the name field, type, press Enter; Tab to Edit, press Enter, Tab to Save | A visible focus ring shows on every control. After Add, focus is in the name field; after Save, focus is on that row's Edit button. | accessibility |
| 102 | Open More at 1280px and at 390px in English and in Tamil | "Categories" (tag icon) is listed directly after Settings, with its icon to the left of the text. | OOR-005, decision 29 |
| 108 | **VoiceOver, once per major release.** In Safari, turn VoiceOver on (Cmd+F5) and open More -> Categories. Do it twice: first at full width, then narrowed to 390px (Safari: Develop -> Enter Responsive Design Mode, or drag the window narrow; the layout changes at 640px). With the VoiceOver keys (Control+Option) move through the list: VO+Right and VO+Left across cells, VO+Down into the next row. Then open the Rotor (VO+U) and look for a Tables list. Do it in English, then once in Tamil. Turn VoiceOver off (Cmd+F5) when done | At both widths VoiceOver announces a table with its rows. For each row you can hear the name, then the status ("Active" or "Archived"), then the buttons. At full width it announces the column headings "Name" and "Status" as you move across the cells. At 390px the stacked rows still read as table rows (note it if VoiceOver reads them as plain text with no table or row; the CSS turns rows into a grid there, which some browsers read differently). Edit, Archive and Restore are announced as buttons or links. The "Other" row reads its note next to its Edit button. The status message after an action is read aloud (for example "Archived: Pet care."), and focus lands on a sensible control (the Edit button of the row you changed). Tamil text is spoken in Tamil, or you note which parts are not. Write down anything odd (a button that does not say which category it belongs to is worth noting, because the label is only "Edit" or "Archive") | M7c, FR-UI10, accessibility |

### Tamil app name (OOR-006)
| # | Step | Expect | Covers |
|---|---|---|---|
| 103 | Switch to Tamil in Settings. Look at the brand name beside the logo, the browser tab title on Add, Ledger, Summary, Settings, Trash, Import / Export, Categories and Sign in, and the footer | The brand name, every tab title and the footer show நிதி சீர்மை (with the page name before it, for example "சேர் — நிதி சீர்மை"), in the Tamil font. No page shows the Latin "Nidhi Seermai" in Tamil mode. | OOR-006, decision 21 |
| 104 | Switch back to English and look at the same places | The brand name, tab titles and footer read "Nidhi Seermai". The logo is unchanged. | OOR-006 |

### More menu alignment (OOR-007)
| # | Step | Expect | Covers |
|---|---|---|---|
| 105 | Open More at 1280px and at 390px, in Light and Dark, in English and in Tamil. Look at the right edge of Settings, Categories, Import / Export, Trash and Sign out | All five items end at the same right edge, with the icon to the left of each label. Sign out is not indented or left-aligned. Hovering Sign out highlights the full row width, like the links. | OOR-007, OOR-005 |
| 106 | Open the sign-in page and read its footer, then sign in and read the bottom of the left column, in English and in Tamil | The sign-in footer reads "Nidhi Seermai v1.12.0" in English and "நிதி சீர்மை v1.12.0" in Tamil. The column footer reads `v1.12.0 · <7 characters>` (the same commit as `just deploy-status`; in icon mode only `v1.12.0`); there is no footer at the bottom of signed-in pages. | Release, OOR-006, SH-26, SH-27 |

### Ledger filter and archived categories (OOR-008)
| # | Step | Expect | Covers |
|---|---|---|---|
| 107 | Archive a category that holds entries (More -> Categories). Open `/ledger` for the month with those entries, open the Category filter, choose the archived one. Check English, Tamil and bilingual mode, at 1280px and 390px, in Light and Dark | The archived category is listed after the active ones, as "Name (archived)" (Tamil: "Name (காப்பகத்தில்)"). Choosing it shows only its entries, "Total this filter" matches those rows, it stays selected after filtering, and Export CSV follows it. Add and Edit still list active categories only. No clipping or sideways scroll. | OOR-008, FR-10, FR-14 |

### Recurring bills (B2)

| # | Step | Expect | Covers |
|---|---|---|---|
| 109 | Open More on desktop and at ~390px in English and in Tamil; click Bills | "Bills" (receipt-rupee icon) appears in the More menu; `/bills` opens with the New bill form (due date = today, cycle = Monthly) and the empty state | RB-1, FR-UI10 |
| 110 | Submit New bill with a blank name, a 41-character name, and an amount of `0` | Highlighted fields with error text next to each; entered values kept; nothing added | RB-4, FR-UI6, accessibility |
| 111 | Add bills across overdue (yesterday), due soon (today and today+6), upcoming (today+7), and different cycles (monthly, quarterly, yearly, one-time) | Sections appear in order **Overdue**, **Due soon**, **Upcoming** (empty sections hidden); each row shows a text+colour badge, amount, due/overdue date, category and cycle label | RB-1, RB-2, RB-11 |
| 112 | Check the two cash-flow boxes above the sections | "Due in the next 30 days" matches active bills due today through today+29; "Monthly total of active bills" sums monthly + quarterly/3 + yearly/12 (integer truncated, excludes one-time and paused) | RB-13 |
| 113 | Click Edit on a bill, change its amount and due date to another section, Save; click Edit then Cancel on another | Row moves to the matching section with updated amount, cash-flow figures update, status line confirms; Cancel restores the row with no change | RB-3 |
| 114 | Click Pause on an active bill, then Resume on the paused bill | Pause moves the row to **Paused** and lowers cash-flow figures; Resume returns it to its active section and restores cash-flow figures | RB-3 |
| 115 | Click Delete on a bill and confirm; click Undo in the replaced row | Row turns into a "Deleted bill" banner with Undo and cash-flow updates; Undo restores the bill into its section | RB-3 |
| 116 | Switch to Tamil in Settings and narrow `/bills` to ~390px in light and dark | All headings, badges, cycle options, buttons, errors and cash-flow boxes show Tamil without English fallback or clipping; no sideways scroll | FR-UI8, FR-UI9, FR-UI10 |

### Backup and bills (B5a)

| # | Step | Expect | Covers |
|---|---|---|---|
| 117 | Add a bill and a paid entry for it and delete a second bill (or run `just try-seed`, which already seeds 13 bills including a deleted one and 18 linked entries), then on Settings download the backup zip and unzip it | `recurring_bills.csv` opens in a spreadsheet with the ₹ amounts as plain numbers (for example `1234.56`), and the deleted bill is present with `deleted_at` filled. `ledger_entries.csv` includes a `bill_id` column that holds the bill's id on the paid entry (followed by `tags`, `tag_ids`, `paid_due`, `project` and `project_id` since format 5). `manifest.json` shows `format_version` 6 (2 in v1.1.0, 3 in v1.4.0, 4 in v1.5.0 to v1.7.0, 5 in v1.8.0) and a `bills` count that matches the rows in `recurring_bills.csv`. From v1.9.0 `recurring_bills.csv` ends with `project_id` and then `tags` (empty unless the bill has default tags; row 423). | B5a, RB-8 |

### Bills: Mark paid and Skip (B3)

| # | Step | Expect | Covers |
|---|---|---|---|
| 118 | On `/bills`, click **Mark paid** on an active bill, edit the amount, keep today's date, click Save; open `/ledger` | Pay form pre-fills amount, category, payment method, note and today's date with no receipt input; after Save, `/ledger` lists one expense with the edited amount, `/bills` advances the due date by one cycle, and the status banner shows the paid amount and next due date | RB-6, RB-8 |
| 119 | Pay a monthly bill whose anchor/due date is the 31st of a month (e.g. Jan 31 → Feb → Mar) | After paying Jan 31, next due becomes Feb 28 (or Feb 29 in a leap year); paying again returns next due to Mar 31 without losing the 31st anchor | RB-7 |
| 120 | Open `/bills` with a bill overdue by 3+ months and pay it once | Next due advances by 1 cycle, stays in the **Overdue** section with the Overdue badge, and the status line reads "Paid: ..., Still overdue: next due ..." | RB-12 |
| 121 | Mark a one-time bill paid | Bill moves to the **Paused** section with the **Settled** badge (`bills.status_settled`), offers no **Resume**, **Mark paid**, or **Skip this cycle** buttons, and status reads "This bill is settled." | RB-2, RB-6 |
| 122 | On an active recurring bill, click **Skip this cycle** and confirm; check `/ledger` | Confirm prompt names the bill and the next due date; confirming advances the bill's due date, shows "Skipped: ...", and adds no ledger entry (one-time/paused/settled bills show no Skip button) | RB-10 |
| 123 | Open `/bills/{id}/pay` (or submit Pay/Skip) in two tabs or resubmit a stale form after the bill has been paid/skipped in another tab | Second submission is refused (HTTP 422) with "This bill changed since you opened it. Open it again.", and writes no duplicate entry or second date advance | RB-6, RB-9 |
| 124 | Open `/bills/{id}/pay` directly in the browser on an active bill whose category has since been archived, then click Cancel on another active bill's pay form | Standalone pay form opens; archived category shows no selection and Save shows the archived-category error so another category can be picked; Cancel returns to `/bills` with nothing written | RB-6, RB-9 |
| 125 | Switch to Tamil in Settings and test `/bills`, `/bills/{id}/pay`, Skip confirm, stale error, and status messages at ~390px in light and dark | All buttons (`Mark paid`, `Skip this cycle`), `aria-label`s, pay form headings/hints/labels, skip confirmation, and status/error lines render in Tamil without English fallback, clipping, or sideways scroll | FR-UI8, FR-UI9, FR-UI10 |

### Dashboard (B4)
| # | Step | Expect | Covers |
|---|---|---|---|
| 126 | Open `/` at 1280px and at 390px, in English and in Tamil. Open More | The top nav reads Dashboard, Add, Ledger, More (Tamil: முகப்பு, சேர், பதிவுகள், மேலும்), with the Dashboard link marked current. More lists, in order: Summary, Bills, Settings, Categories, Import / Export, Trash, Sign out. At 390px the four items fit on one row, icons are hidden in the top row, and nothing is clipped | FR-UI10, DB-2 |
| 127 | On a fresh database open `/` in English and in Tamil | Three cards in order (the Open projects card appears only once an open project exists): Due soon ("You have no bills yet." and an Add a bill button to `/bills`), This month ("No expenses this month yet." and an Add an expense button to `/add`), Recent ("No entries yet."). No form, no quick-add box | DB-2 |
| 128 | Add four active bills: one due yesterday, one due today, one due today+6 days and one due today+7 days. Open `/` | Due soon lists the first three, overdue first and then soonest, each with its amount, due text and a badge (Overdue or Due soon). The today+7 bill is not shown. A Paused bill, a Settled one-time bill and a deleted bill never appear. "View all bills" opens `/bills` | RB-11, DB-1 |
| 129 | With only the today+7 bill active, open `/` | Due soon reads "Nothing due in the next 7 days." with the View all bills link | DB-2 |
| 130 | On the Dashboard click Mark paid on a Due soon bill | The pre-filled pay form opens; nothing was saved by opening it. Save it, return to `/`: the bill moved to its next due date (or left the card if that is 7+ days away) | RB-6, DB-1 |
| 131 | Add expenses this month in four categories. Open `/` and then `/summary` | This month shows the same total as Summary and the three biggest categories with the same amounts; from v1.9.0 it also shows a Near or over budget block under them when a category with a budget has used at least 80% (rows 440 and 441). Clicking a category opens `/ledger` filtered to this month and that category. "View the full month" opens `/summary` | DB-3 |
| 132 | Add seven expenses on different dates. Open `/` | Recent shows the five last added or edited, newest first, in the same layout as Add's Recent list but with no Edit or Delete buttons. "View the ledger" opens `/ledger` | DB-1 |
| 133 | Open `/` at 390px in Tamil and in bilingual mode, in light and dark, with 5 due bills and long bill names | Badges, amounts, buttons and links wrap and nothing is clipped; no sideways scroll; badge text and colour are both readable | DB-2, FR-UI9 |
| 134 | Sign out, then sign in with the right password | Sign-in lands on the Dashboard. Signed out, opening `/` shows the sign-in page. Click the brand name in the header: it opens `/` | FR-21, FR-UI10 |

### Deploy (OOR-011)

Run by the owner on the real machines. Agents never run these.

| # | Step | Expect | Covers |
|---|---|---|---|
| 135 | On the MacBook run `just deploy private`. On the iMac run `just deploy staging` | Each refuses with exit code 2 and a message naming the machine, its role, how the role was decided and the command to run instead. No folder is created | OOR-011 guard |
| 136 | On each Mac run `just deploy-check` | Prints hostname, `hw.model`, role (MacBook `staging`, iMac `private`), the prod-home path, which target is allowed here and whether the app is running | OOR-011 |
| 137 | On the iMac run `just deploy private` for the first time | Builds the latest tag, creates `~/prod-home/nidhi-seermai/env/.env` (mode 600) and refuses to start while it still has `.invalid` or `change-me` values | OOR-011 |
| 138 | Edit `env/.env` with real credentials, run `just deploy private` again, then `just deploy-status` | The launchd agent starts, `/healthz` answers within 30 s, status shows the tag, the sha and "our binary" | OOR-011 |
| 139 | Do the Tailscale steps from `docs/process/deploy.md` by hand, then open the tailnet HTTPS URL on another device and sign in | The sign-in page loads and sign-in works. If it returns 403, the cross-origin check is the suspect: report it | OOR-011 (limit 3) |
| 140 | In DevTools open Application, Cookies for the tailnet URL | The `nidhi_seermai_session` cookie has the Secure flag. If not, `X-Forwarded-Proto` is not reaching the app: report it | OOR-011 (limit 3) |
| 141 | From a phone on the tailnet, add an expense and upload a receipt photo, then open it | The upload succeeds and the photo opens | OOR-011 |
| 142 | On the iMac run `just deploy private <same tag>` again | A new folder appears in `~/prod-home/_shared/backups/nidhi-seermai/`, the agent restarts, `/healthz` answers and the data is unchanged | OOR-011 |
| 143 | Roll back: run `just deploy private <previous tag>` (or follow the rollback steps in `docs/process/deploy.md`) | The older version runs and `just deploy-status` shows it. If the newer version had migrated the data, restore the backup first | OOR-011 |
| 144 | Run `just deploy-stop`, then `just deploy-status` | The agent is unloaded, `/healthz` has no answer and nothing listens on 9090. `just deploy private` starts it again | OOR-011 |
| 145 | On the MacBook run `just deploy staging` (it stays in the foreground), open `http://127.0.0.1:8190/healthz`, then press Ctrl+C | `/healthz` returns 200 and Ctrl+C stops the app | OOR-011 |

### Row labels for screen readers (OOR-015)

Run by the owner with VoiceOver on in Safari (Cmd+F5; turn off when done).

| # | Step | Expect | Covers |
|---|---|---|---|
| 146 | With VoiceOver on, open `/ledger` and Tab through the Receipt chip (on a row with a receipt) and the row buttons (Delete, Edit, Duplicate), first in English and then in Tamil | VoiceOver reads each button and chip with its row's amount, category and date with the year (e.g. "Edit ₹250 Food & Dining, 4 Dec 2026" / Tamil equivalent; before v1.9.0 the label had no year), not bare "Edit", "Duplicate" or "Delete"; two rows with the same amount and category on different days read different dates. The Ledger rows hide the date on screen, but the label still carries it | OOR-015, accessibility |
| 147 | On `/add`, Tab through the Recent list Receipt chip (if present) and row buttons (Delete, Edit, Duplicate) in English and Tamil; delete a row via htmx and Tab to the Undo button | Recent rows read the same row-specific Edit, Delete and Receipt labels; the deleted-row banner's Undo button reads "Undo delete: <amount> <category>, <date with year>" (and the Tamil equivalent); from v1.9.0 each label ends with the year, e.g. "4 Dec 2026" | OOR-015, accessibility |
| 148 | Open More → Trash and Tab through the Restore buttons in English and Tamil | Each Restore button reads "Restore <amount> <category>, <date>" (and the Tamil equivalent) | OOR-015, accessibility |
| 149 | Open More → Categories and Tab through Edit, Archive, and (after archiving a category) Restore in English and Tamil; check the "Other" row | Edit, Archive and Restore each name their category ("Edit <name>", "Archive <name>", "Restore <name>" and Tamil equivalents); "Other" has an Edit button but no Archive button | OOR-015, accessibility |
| 150 | Check `/ledger`, `/add`, `/trash` and `/categories` at 390px in Light and Dark themes (English and Tamil) | Visible button text (`Edit`, `Duplicate`, `Delete`, `Undo`, `Receipt`, `Restore`, `Archive` and approved Tamil words), icons and layout are unchanged, with no clipping or sideways scroll. From v1.9.0 the row date shows the year on `/add` and `/trash` (rows 444 and 448); the button text is unchanged | OOR-015, FR-UI9, FR-UI10 |

### Bill detail and payment history (OOR-016)

| # | Step | Expect | Covers |
|---|---|---|---|
| 151 | On `/bills`, click **History** on a bill with no payments (for example Gym) | Opens `/bills/{id}` with page title `<name> — Nidhi Seermai`, Back to Bills link, bill facts and badge, Payments recorded `0`, Total paid `₹0`, no Last paid card, and "No payments recorded yet." | RB-14, RB-15, RB-17, RB-18 |
| 152 | Pay a recurring bill twice with different amounts through **Mark paid**, then open its **History** | Both payments appear newest first in read-only Ledger row style (no Edit/Delete/Receipt/Undo); Payments recorded reads `2`, Total paid equals the sum, and Last paid shows the newer payment date | RB-15, RB-16, RB-17 |
| 153 | Edit one of those paying expenses in `/ledger` (change the amount), then reopen `/bills/{id}` | The row shows the updated amount and Total paid reflects the new sum | RB-16, RB-17 |
| 154 | Delete one of those paying expenses into Trash, reopen `/bills/{id}`, then Restore it from Trash and reopen `/bills/{id}` (with `just try-seed`, Rent already has 2 active payments and 1 trashed `Rent paid` entry in Trash you can Restore to see 3) | While in Trash, the row is omitted and Payments recorded / Total paid drop (and Last paid updates if it was the newest); after Restore, the row and totals return | RB-16, RB-17, RB-20 |
| 155 | Pay a one-time bill once and open its **History**; also open a paused bill's **History** | The paid one-time bill shows the **Settled** badge, its payment row and summary, and no Mark paid or Skip buttons; the paused bill shows **Paused** and no Mark paid or Skip buttons | RB-14, RB-15, RB-19 |
| 156 | On an active recurring bill's `/bills/{id}`, click **Skip this cycle** and confirm (first check Cancel/dismiss does nothing) | Confirmation asks the same question with the next due date; confirming advances the due date, shows "Skipped: ...", stays on `/bills/{id}`, and adds no history row | RB-19, non-goal |
| 157 | Seed with `just try-seed`, open **Phone**'s History (`/bills/{id}`) and click **Load more** | First 12 rows load while Payments recorded (`14`), Total paid (`₹6,986`) and Last paid cover all 14 payments; clicking Load more appends the remaining 2 rows in place and disappears | RB-17, RB-18 |
| 158 | Check `/bills/{id}` in English, Tamil and bilingual mode at 1280px and 390px in Light and Dark themes | Facts, summary cards, badges, buttons and history rows fit cleanly with no English fallback on Tamil labels, no clipping and no sideways scroll | RB-15, FR-UI8, FR-UI9, FR-UI10 |
| 159 | On `/bills` with VoiceOver on in Safari, Tab through the **History** links (active, paused and settled rows) in English and Tamil | VoiceOver reads "Payment history: <name>" (Tamil: `செலுத்தியவற்றின் வரலாறு: <name>`) while visible text stays "History" / `வரலாறு` | RB-19, accessibility |
| 160 | Open `/bills/<deleted-bill-id>`, `/bills/unknown999`, or another account's bill id | Answers 404 with "That bill was not found." (`error.bill.not_found`) and reveals neither the bill name nor any payments | RB-14, RB-20 |

### Receipt downscale (OOR-018)

| # | Step | Expect | Covers |
|---|---|---|---|
| 161 | On `/add`, check the receipt hint text, upload a large phone photo (e.g. 4000x3000 / 8-15 MB JPEG or PNG), and also replace a receipt on Edit with a large photo | Hint reads "Photo up to 25 MB (resized automatically) or PDF up to 5 MB." (Tamil equivalent in `ta`); upload succeeds and saves quickly; opening `/expenses/{id}/receipt` shows a JPEG with longer side 2000 px and well under 5 MB | RC-1, RC-2, RC-3, RC-6, RC-7 |
| 162 | Upload a PNG that has transparent areas (for example a screenshot badge or cutout on transparent background) | Stored receipt renders transparent areas filled with solid white, not black | RC-2 |
| 163 | Upload a portrait photo saved sideways with an EXIF Orientation tag (e.g. an iPhone portrait photo) | Stored receipt opens right-side up with portrait proportions (width and height swapped as needed) | RC-2 |
| 164 | Try uploading a ~30 MB photo/file on `/add` and on an existing row's Edit form | Refused with "That file is over 25 MB. Choose a smaller file." (`error.receipt.over_max` with `25`); typed fields stay filled, nothing is written, and on Edit the old receipt stays intact | RC-1, RC-6, RC-7 |
| 165 | Try uploading a PDF over 5 MB (and verify a PDF under 5 MB succeeds) | Over-5 MB PDF is refused with "That file is over 5 MB. Choose a smaller file." (`error.receipt.over_max` with `5`); under-5 MB PDF saves unchanged as a `.pdf` | RC-1, RC-7 |
| 166 | Download a stored photo receipt (`?download=1` or from a downloaded backup zip) and inspect its metadata (for example Preview Inspector or `exiftool`) and `manifest.json` | File extension is `.jpg`; EXIF camera and GPS tags are absent; `receipts/<id>/<name>.jpg` in the backup zip has the exact byte size and SHA-256 recorded in `manifest.json` | RC-5, RC-9 |

### Receipt viewer modal (OOR-019)

| # | Step | Expect | Covers |
|---|---|---|---|
| 167 | On `/ledger` and on `/add` under Recent, click **Receipt** on an entry with a photo receipt | Modal dialog opens on the same page with heading "Receipt: `<amount>` `<category>`, `<date>`", Close button, fitted photo, "Open in a new tab", and "Download"; page behind does not scroll | RV-1, RV-2, RV-3 |
| 168 | Edit an entry with a receipt (via `/ledger` Edit or `/expenses/{id}/edit`) and click **View receipt** | Same modal opens on top of the page; closing it leaves typed form edits untouched | RV-1, RV-3 |
| 169 | Open the modal three times and dismiss once by **Close**, once by **Esc**, and once by clicking outside the box | Each method closes and removes the dialog, re-enables page scroll, and returns focus to the clicked Receipt link; opening again fetches a fresh dialog | RV-3 |
| 170 | Click **Receipt** on a PDF entry | Modal displays the PDF inside an inline frame (no download prompt; on iPhone Safari at least the first page shows, and footer links remain visible) | RV-2, RV-4, RV-6 |
| 171 | Inside an open modal click **Open in a new tab**, then in another modal click **Download** | "Open in a new tab" opens `/expenses/{id}/receipt` in a new tab; "Download" downloads `receipt-<date>.<ext>` without leaving the page | RV-2, RV-6 |
| 172 | Turn off JavaScript (or middle-click a **Receipt** link), then with JavaScript on try Ctrl-click or Cmd-click on a **Receipt** link | With JavaScript off or on middle-click, `/expenses/{id}/receipt` opens directly (same tab with JS off, new tab on middle-click); with JavaScript on, Ctrl-click or Cmd-click opens the modal (the vendored htmx only skips modifier clicks on boosted links), and **Open in a new tab** inside the modal is the way to a tab | RV-1 |
| 173 | On `/ledger` delete the receipt-bearing expense in another tab (or remove its receipt) and click the stale **Receipt** link | Navigates cleanly to `/expenses/{id}/receipt` showing the 404 "That expense was not found." message (not an empty modal or silent failure) | RV-2 |
| 174 | Open photo and PDF modals in English, Tamil and bilingual mode at ~390 px in light and dark themes (and check Trash and Dashboard) | Heading, Close button, image/PDF height (`70vh`), and "Open in a new tab" / "Download" buttons wrap cleanly with no English fallback on Tamil labels, no clipping, and no sideways scroll; Trash and Dashboard still show no receipt links | RV-4, RV-7, RV-8, FR-UI8, FR-UI9, FR-UI10 |
| 175 | With VoiceOver on in Safari (desktop or iPhone), open the modal and Tab through all controls (Close, Open in a new tab, Download); check image alt and PDF frame title | Dialog is announced with heading "Receipt: `<amount>` `<category>`, `<date>`" (Tamil equivalent in `ta`); photo reads same alt text; PDF frame reads "Receipt file" (`ரசீது கோப்பு`); all controls work by keyboard and Escape returns focus to the opener link | RV-3, RV-5, accessibility |

### CSS base swap (OOR-020)

| # | Step | Expect | Covers |
|---|---|---|---|
| 176 | Visually inspect the core smoke set plus Dashboard (`/`), Bills (`/bills`), Bill history (`/bills/{id}`), Categories (`/categories`), Settings (`/settings`) and Login (`/login`) at 1280 px and 390 px, in light and dark themes | Parchment colours (cream or warm dark background, orange accent), typography, spacing and layout match Pico 2.1.1 (cards and modals have tighter shadows; secondary outline focus rings are solid; rupee prefix tint fixed in OOR-021); no clipping or sideways scroll | CB-2, CB-5, FR-UI9, FR-UI10 |
| 177 | Open the **More** menu on `/` at 1280 px and 390 px, in light and dark, English and Tamil | The More trigger sits level inside the header (no upward 8 px shift), and every dropdown item including **Sign out** aligns cleanly to the right edge with no clipping | CB-5, OOR-005, OOR-007 |
| 178 | Open the receipt modal (photo and PDF) on `/ledger` and `/add` at 1280 px and 390 px, in light and dark | Modal card, heading, Close button, media height (`70vh`), Open in a new tab / Download buttons and Escape focus return work cleanly with no clipping | CB-5, RV-2, RV-3 |
| 179 | Check English, Tamil and bilingual mode (Tamil UI with English bill, category and note names) across the core set, Dashboard, Bills, Bill history, receipt modal and Login at 1280 px and 390 px, in light and dark | Noto Sans Tamil font, line height, badges, row buttons and headings wrap cleanly with no English fallback on Tamil labels, no clipping and no sideways scroll | CB-5, FR-UI8, FR-UI10 |
| 180 | From the header theme menu, test the theme control against the opposite OS appearance (OS Dark with Light selected; OS Light with Dark selected; Auto following the OS) across `/`, `/add`, `/ledger` and `/login` on Chrome (123+, macOS) and Safari (17.5+, Mac, iPhone and iPad) | Theme control forces light and dark against the OS setting in every browser (`data-theme` overrides OS preference cleanly and Auto follows it) | CB-4, CB-5, FR-UI9 |

### Installed-app start page and amount prefix (OOR-021)

| # | Step | Expect | Covers |
|---|---|---|---|
| 181 | Install the app to the home screen (or Dock) and launch it (note: an already-installed copy may need removing and re-adding to pick up the new manifest) | Launching the installed app opens `/` (the Dashboard), not `/add` | OOR-021, decision 40 |
| 182 | Open `/add` and also open an inline Edit form on `/ledger` (or `/expenses/{id}/edit`), in light mode and in dark mode | The `₹` prefix beside the amount field has a light tint in light mode and a dark tint in dark mode, matching the field border | OOR-021, decision 40, FR-UI9 |

### Tags UI (OOR-023 / G2)

| # | Step | Expect | Covers |
|---|---|---|---|
| 183 | Open **More** at 1280 px and 390 px (English and Tamil) and click **Tags** (`/tags`) on a fresh account | "Tags" (Lucide `tags` icon, distinct from Categories' `tag` icon) sits directly below Categories in More; `/tags` shows the New tag form and "No tags yet. Add one here, or type tags when you add an expense." (`tags.empty`) | TG-8, OOR-023 |
| 184 | On `/tags`, add `Trip`, then submit `TRIP`, a 31-character name, `a, b`, `a;b`, and a blank name | `Trip` appears with Expenses count `0` and status "Added tag: Trip."; each invalid submit shows its error beside the field (`error.tag.duplicate`, `error.tag.too_long`, `error.tag.invalid_char`, `error.tag.required`), marks it invalid, keeps what was typed, and adds nothing | TG-1, TG-8 |
| 185 | On `/tags`, click **Rename** on `Trip`, try a duplicate name (`Office`) and Save, then **Cancel**; click Rename again, change to `Work trip` and **Save** | Duplicate error stays inline next to the field and keeps the typed value; Cancel closes with no change; Save updates the name with status "Renamed Trip to Work trip.", and linked expenses show `Work trip` | TG-1, TG-8 |
| 186 | Open `/add`, check the **Tags** field (`form.tags_label`, hint, placeholder, suggestions list), save an expense with `  Alpha , Work trip , alpha  `, then try saving with 6 distinct tags and again with a 31-character tag | Valid save trims whitespace, deduplicates `alpha`, creates `Alpha` on the fly in the same transaction, adds `Alpha` to suggestions, and shows chips; 6-tag and 31-char errors show next to Tags, keep what was typed, and write neither an expense nor any new tag | TG-2, TG-3 |
| 187 | In `/ledger` click **Edit** on a tagged expense (and also test `/expenses/{id}/edit`), check the pre-filled Tags field, update tags (then Edit again and clear Tags to empty) and Save | Tags field is pre-filled with comma-separated names and suggestions; updating swaps the row's chips; clearing removes all chip markup | TG-2, TG-3 |
| 188 | Inspect a tagged row and an untagged row across **Ledger** (`/ledger`), **Add → Recent** (`/add`), **Dashboard → Recent** (`/`), and **More → Trash** (`/trash`); then Restore the trashed entry | Tagged rows show plain-text pill chips on all four lists (Trash keeps tags; restoring keeps them); untagged rows show no chip markup; Bill history rows show no tags | TG-4, TG-5 |
| 189 | With `Trip` on 2 active expenses and 1 trashed expense, open `/tags`, check the count and click **Delete**; confirm the prompt and check `/ledger` and `/trash` | Expenses column reads `2` (non-deleted count); confirmation reads "Delete Trip? It will be removed from 2 expense(s)."; confirming deletes `Trip` with no Undo, leaves all 3 expenses intact without `Trip`, and restoring the trashed expense does not bring `Trip` back | TG-5, TG-8, decision 37 |
| 190 | Switch to Tamil in Settings and check **More** (with dropdown open), `/tags` (list, add error, inline rename), `/add`, `/ledger` (inline Edit and chips), `/`, and `/trash` at 1280 px and 390 px in light and dark themes | `குறிச்சொற்கள்` fits in More without clipping; `/tags` column headings (`பெயர்`, `செலவுகள்`) align above names and counts at 390 px; chips, hints, errors and confirmations render in Tamil with zero English fallback and zero sideways scroll | FR-UI8, FR-UI9, FR-UI10 |
| 191 | **VoiceOver, once per major release.** With VoiceOver on in Safari (desktop or iPhone), inspect `/tags` buttons, the `/add` Tags suggestions list, and tagged rows on `/ledger` in English and Tamil | Rename reads "Rename `<name>`" (`tags.rename_aria`), Delete reads "Delete `<name>`" (`tags.delete_aria`), the `<datalist>` is labelled "Your tags" (`form.tags_suggestions`), and each row's chip list announces "Tags: `<names>`" (`expense.tags_aria`) | TG-8, accessibility |

### Ledger tag filter (OOR-024 / G3)

| # | Step | Expect | Covers |
|---|---|---|---|
| 192 | On `/ledger`, open the **Tag** select (`All` and your tags listed by name), pick one tag, and click **Filter**; then combine with **Month**, **Category**, and **Search** (and test a filter with no matching rows) | Only active entries with that tag show; **Total this filter** equals their sum; Month, Category, Tag, and Search keep their selected values; an unmatched filter shows `No expenses match this filter.` (`ledger.empty`) and `₹0` | TG-6 |
| 193 | With a tag filter active (and combined with Category/Search), click **Export CSV**; also verify a soft-deleted (Trash) expense with that tag is excluded | The **Export CSV** link carries `tag=<id>` (with month/category/query); the downloaded CSV holds only the matching non-deleted entries and omits Trash entries | TG-6, TG-7 |
| 194 | With >25 active expenses sharing one tag in one month, filter `/ledger` by that tag and click **Load more** | Page 1 shows 25 rows while **Total this filter** covers all matching active entries; clicking **Load more** appends the remaining rows in place and disappears | TG-7 |
| 195 | Open `/ledger?tag=<id>` (and `/export.csv?tag=<id>`) with a deleted tag id or an unknown/other-account tag id | No error and no foreign tag names or entries appear; the **Tag** select shows `All`, `/ledger` shows all active entries for the month, and **Export CSV** exports all entries for the filter | TG-6, TG-9 |
| 196 | Switch to Tamil in Settings and check `/ledger` with a tag selected (filter bar, Total, Export CSV link, empty state, and Load more) at 1280 px and 390 px in light and dark themes | Label reads `குறிச்சொல்` and first option `அனைத்தும்` with zero English fallback on UI labels; Month, Category, and Tag sit cleanly on row 1 with Search and Filter aligned below at 1280 px, and all controls stack cleanly at 390 px with no clipping or sideways scroll | TG-6, FR-UI8, FR-UI9, FR-UI10 |

### Quick add `+tag` token (OOR-025 / G4)

| # | Step | Expect | Covers |
|---|---|---|---|
| 197 | On `/add`, enter `250 taxi +office +trip` in the quick-add box and press Enter; check More → Tags in another tab before clicking Save, then click Save | Amount `250.00`, Note `taxi`, Tags field pre-filled with `office, trip`, and neither field highlighted; before Save, More → Tags shows no new tags created; after Save, both tags exist and the entry shows `office` and `trip` chips | TG-10, FR-AI2, FR-AI3 |
| 198 | With an existing tag `Office`, enter `250 taxi +OFFICE` in the quick-add box and press Enter | Tags field is pre-filled with the stored spelling `Office`, not `OFFICE` | TG-10, TG-1 |
| 199 | Enter `+500 lunch` in the quick-add box and press Enter | A leading `+` on a number is read as an amount as before (`500.00`, Note `lunch`) and is not a tag, so the Tags field stays blank | TG-10 |
| 200 | Enter `250 taxi +a +b +c +d +e +f` in the quick-add box and press Enter | Tags field holds `a, b, c, d, e` (the first five) and Note holds `taxi +f` | TG-10, TG-2 |
| 201 | Check `/add`'s quick-add hint line in English and in Tamil at 1280 px and 390 px in light and dark themes | Hint reads `Enter fills the form below. Tokens: #category ^date @payment +tag ~project` in English and `Enter விசையை அழுத்தினால் கீழே உள்ள படிவம் நிரம்பும். குறியீடுகள்: #category ^date @payment +tag ~project` in Tamil, with no clipping or sideways scroll | TG-10, FR-UI8, FR-UI9, FR-UI10 |
| 202 | Set `AI_MODE=none` (rules parser off) and open `/add` / submit `/parse` with `+office +trip` | Quick-add box stays hidden, `/parse` leaves the Tags field empty and writes nothing, and the manual Tags field works unchanged. Covered by automated tests only; no manual check needed | TG-10, FR-AI5 |

### CSV tags, backup format 3 and seed (OOR-026 / G5)

| # | Step | Expect | Covers |
|---|---|---|---|
| 203 | On `/ledger` (and `/data` "Export everything"), click Export CSV for entries with multiple tags, no tags, and a tag starting with `=` | The 6th column `tags` holds sorted tag names joined by `; `, empty for untagged rows, and a leading `'` on `=`-starting tags; the first five columns and tag-filtered export work as before | TG-11 |
| 204 | On `/data`, download `/import-sample.csv`, upload it for Preview, then Confirm import | Sample file has 6 columns including `tags` (one row has `office; trip`); preview lists Tags column and `New tags this import will create: 2`; Confirm creates 3 rows and 2 tags | TG-11 |
| 205 | Preview a CSV with a `tags` column mixing existing tags (different capitals), new tags, duplicate tags in one row (`trip; TRIP`), and a duplicate expense row; check More → Tags before Confirm, then Confirm | Preview shows the Tags column and `New tags this import will create: {n}` (duplicates folded, existing tags matched); More → Tags shows nothing created before Confirm; Confirm creates unknown tags in the same transaction; result page shows `Tags created: {n}`; duplicate detection still ignores tags | TG-11, TG-1, TG-2 |
| 206 | Upload a five-column CSV (`date,amount,category,payment_method,note` with no `tags` column) and Confirm | Previews and imports unchanged with empty Tags cells, no `New tags` line, and `Tags created: 0` | TG-11 |
| 207 | Preview a CSV containing one valid row plus rows with 6 distinct tags, a 31-character tag, and a comma inside a tag (`"a, b"`), then Confirm | Each bad row is marked Error with field `Tags` and the matching reason (`at most 5 tags`, `longer than 30 characters`, `character that is not allowed`); Confirm imports only the valid row and creates no tags from the error rows | TG-11, TG-1, TG-2 |
| 208 | On `/settings`, check the Backup card and download the backup zip; unzip and inspect `tags.csv`, `ledger_entries.csv`, `README.txt`, and `manifest.json` | Settings text mentions categories and tags as CSV files and shows `Tags: {n}`; zip includes `tags.csv` (`id,name,created`, ordered by name then id), `ledger_entries.csv` with `tags`, `tag_ids`, and `paid_due` at the end (trashed entries keep their tags), updated `README.txt`, and `manifest.json` with `format_version` 6 (3 in v1.4.0, 4 in v1.5.0 to v1.7.0, 5 in v1.8.0), `counts.tags`, and valid SHA-256 checksums | TG-12 |
| 209 | Switch to Tamil in Settings and inspect `/data` (hints, preview with `New tags` and tag errors, result with `Tags created`) and `/settings` Backup at 1280 px and 390 px in light and dark themes | All new strings and counts render in Tamil with zero English fallback on UI labels, badges wrap, preview table scrolls inside its own box, and no page scrolls sideways | TG-11, TG-12, FR-UI8, FR-UI9, FR-UI10 |
| 210 | On a fresh database run `just try-seed`, then check `/tags`, `/ledger` filtered by `office` (click Load more), `/trash`, and the downloaded backup zip | 5 tags (`trip`, `office`, `reimbursable`, `kids`, `festival`), ~40% of entries tagged (some with 2 tags), 2 trashed entries tagged, 27 active current-month `office` entries so Load more loads page 2, and `tags.csv` has 5 rows | OOR-026, TG-7, TG-12 |

### Ledger date range (OOR-028 / F1)

| # | Step | Expect | Covers |
|---|---|---|---|
| 211 | On `/ledger`, open a link with only `?from=` and one with only `?to=` (typed in the address bar), then set both **From** and **To** in the form across multiple months (including entries on the exact From and To dates) and click **Filter** | The one-sided links keep the open-ended meaning (From only: from that date on; To only: up to that date) and the header reads `From <date>` or `Up to <date>`; both set shows entries from From to To inclusive; the page has no Month select and `month` is not needed | DR-1, LF-5 |
| 212 | Combine a date range with **Category**, **Tag**, and **Search** (`q`) under **More filters**; check **Total this filter** | Only active expenses (`direction=out`, not in Trash) matching every active criterion appear; **Total this filter** equals the sum across the whole range, not only the first page | DR-2, DR-4 |
| 213 | With >25 active expenses in a multi-month date range, filter `/ledger` by that range and click **Load more** | Page 1 shows 25 rows while **Total this filter** covers the whole range; the Load more URL carries `from`/`to`; clicking Load more appends remaining rows across month boundaries with no duplicates or missing rows, then disappears | DR-2 |
| 214 | With a range active (test both ends, From only, and To only), check and click **Export CSV** | The **Export CSV** link carries `from`/`to` (plus any category, tag, search); the downloaded file has only non-deleted expenses of your account in the range and is named `nidhi-seermai-<from>-to-<to>-<today>.csv` (or `nidhi-seermai-from-<from>-<today>.csv` / `nidhi-seermai-to-<to>-<today>.csv` for an open end) | DR-2, DR-4 |
| 215 | Submit each invalid range through the form or the address bar: malformed From (`2026-02-30`), malformed To (`bad`), From after To, and a range of 1,097 days (over 3 years); also check a 1,096-day range (e.g. `2023-01-01` to `2025-12-31`), both with JS on and JS off | Each of the four invalid cases shows its keyed error under From and To, keeps what was typed, and keeps the previous valid Ledger result on screen (never empty, never 500); the 1,096-day range is accepted. Empty From or To with the form is row 332 | DR-1, DR-3 |
| 216 | Retired (OOR-039): replaced by row 341 (Tamil Ledger at 390 px and 1440 px) | The Date range legend and the range hint are gone; the Tamil labels and errors are checked in rows 331, 332 and 341 | DR-1 |

### Saved filters (OOR-029 / F2)

| # | Step | Expect | Covers |
|---|---|---|---|
| 217 | On `/ledger`, open **Saved** and save a filter with **As shown above** (once on the default range, once after an old `?month=` link, and once with From/To filled) plus Category, Tag, and Search | The month saves as that month's first-to-last date range; From/To saves the fixed range on screen; the filter appears in the Saved list with `Filter saved: <name>.` and the range dates | SF-1, SF-2, SF-4 |
| 218 | In the **Saved** menu save one filter for each named period (**This month**, **Last month**, **Last 30 days**, **Last 90 days**, **This year**), even with dates filled in From/To | Named periods ignore the dates on screen and list with their named period label (`This month`, `Last month`, `Last 30 days`, `Last 90 days`, `This year`) | SF-2, SF-4 |
| 219 | In the **Saved** menu click **Apply** on the **As shown above** filter and on each named-period filter | Redirects to `/ledger` with ordinary `from`, `to`, `category`, `tag`, `q` query parameters; the **From** and **To** inputs are filled with the resolved dates (in `Asia/Kolkata` for named periods) and matching expenses appear | SF-2, SF-4 |
| 220 | Click **Export CSV** from an applied saved filter | Downloads CSV matching the applied filter's resolved date range, category, tag, and search text (non-deleted entries only) | SF-4, DR-2 |
| 221 | Save a filter with a tag and an archived category, delete that tag on the Tags page, then open **Saved** and click **Apply** on the saved filter | Tag resets to **All** with no error and no leak, while the archived category stays selected and filters its entries | SF-6 |
| 222 | In the **Saved** menu try to save a filter with an empty name, a 41-character name, a duplicate name with different capitals, and a 21st filter (with JS on and JS off) | Each shows its keyed error next to **Filter name** (`aria-invalid="true"`), keeps the typed name and chosen Period, and saves nothing | SF-1, SF-3, SF-5 |
| 223 | In the **Saved** menu click **Delete** on a saved filter (dismiss the confirmation first, then confirm) | Confirmation asks `Delete the saved filter <name>?`; dismissing keeps the filter, confirming removes it and shows `Filter deleted: <name>.` | SF-4 |
| 224 | Switch to Tamil in Settings and inspect `/ledger` with the **Saved** menu open (Save form, error, empty state, and Saved list) at 1280 px and 390 px in light and dark themes; check cross-account isolation | All labels, period options, buttons, confirmations, and statuses render in Tamil with zero clipping or sideways scroll; a second account cannot see, apply, or delete the first account's filter (covered by automated tests `TestSavedFilterAccountIsolation`, `TestSavedFilterDeleteAndAccountIsolation`, and `TestF2SavedFiltersAPIRules`; no manual check needed) | SF-7, FR-UI8, FR-UI9, FR-UI10 |

### Undo a payment (OOR-030 / F3)

| # | Step | Expect | Covers |
|---|---|---|---|
| 225 | Use **Mark paid** in the UI on a monthly bill, open its **History** (`/bills/{id}`), click **Undo payment** and check the prompt, then confirm | Confirmation names the amount, the payment date with the year (from v1.9.0; the due date it goes back to stays short); confirming shows `Payment undone: <name>. Due <date> again.`, moves the due date back, refreshes summary count/total/last paid, removes the row from history, and moves the expense to the Trash with no bill link | UP-1, UP-2, UP-3 |
| 226 | Use **Mark paid** twice in the UI on a monthly bill and open `/bills/{id}`; then undo the newest payment | Only the newest payment row shows **Undo payment**; after undoing it, the due date goes back one cycle and the previous payment row now shows **Undo payment** | UP-2, UP-3 |
| 227 | Use **Mark paid** once in the UI on a monthly bill, then click **Skip this cycle**; open `/bills/{id}` and also submit a stale Undo request (from a tab opened before Skip) | Skipping advances the due date so the **Undo payment** button is gone; a direct stale request is refused (HTTP 422) with `This bill changed since you opened it. Open it again.` (`bills.stale`) and changes nothing | UP-2 |
| 228 | Use **Mark paid** in the UI on a one-time bill (it becomes `Settled`), open `/bills/{id}`, click **Undo payment** and confirm | The one-time bill becomes active again with its original due date, **Mark paid** reappears, and history is empty | UP-2, UP-3 |
| 229 | After `just try-seed`, open a seeded bill with existing payments (for example Phone or Rent) and inspect rows 2–14 on Phone / row 2 on Rent | Older seeded payments (without `paid_due`) show no **Undo payment** button (only the newest active payment row on Phone and on Rent has it) | UP-5 |
| 230 | Open **More → Trash** (`/trash`), click **Restore** on the undone expense, then check `/ledger` and `/bills/{id}` | The restored expense appears on `/ledger` as a plain unlinked expense; it does not reappear in `/bills/{id}` history and does not change the bill's due date | UP-3 |
| 231 | On `/ledger`, delete a bill-linked paying expense by hand (without using Undo payment), then check `/bills/{id}` | The expense moves to Trash and leaves `/bills/{id}` history, while the bill's due date stays unchanged | UP-4 |
| 232 | Switch to Tamil in Settings and inspect `/bills/{id}` (row with **Undo payment**, confirmation prompt, status banner, and stale refusal) at 1280 px and 390 px, in light and dark themes; check cross-account isolation | Button (`செலுத்தியதைச் செயல்தவிர்`), confirmation, status, and stale message render in Tamil with zero English fallback, no clipping, and no sideways scroll; another account receives 404 (covered by automated tests; no manual check needed) | UP-6, FR-UI8, FR-UI9, FR-UI10 |

### Summary chart: Last 12 months (OOR-031 / F4)

| # | Step | Expect | Covers |
|---|---|---|---|
| 233 | Open `/summary` with expenses across multiple months (e.g. after `just try-seed`) | Under **Total spent** and above **By category**, **Last 12 months** shows a 12-slot SVG bar chart ending at the selected month, with proportional bar heights (the largest fills the height), year labels on the first bar and January, and no sideways scroll | CH-1, CH-2 |
| 234 | Step to an earlier month using `<` and compare the chart window | The 12-month window shifts to end at the newly selected month, and the selected month's bar and non-colour marker move to the rightmost slot | CH-1, CH-2 |
| 235 | Check the selected month's bar, hover a bar, and inspect a month in the window with ₹0 expenses | The selected bar uses the primary orange accent colour plus bold label and baseline mark (colour is not the only carrier); hovering a slot shows its month and formatted amount; a zero-expense month shows an empty slot with no bar | CH-1, CH-2 |
| 236 | Step to an empty month inside a non-zero 12-month window, and also open `/summary` on a fresh database (all 12 months zero) | An empty month inside a non-zero window shows the chart (empty slot for that month) above the empty state; when all 12 months are zero, neither the chart nor the **Last 12 months** heading appears and the empty state stays as before | CH-1 |
| 237 | Click a bar (or month slot) within the account's range, and try clicking a zero month before the account's earliest month | Clicking an in-range month opens `/summary?month=YYYY-MM` for that month; months outside the account's earliest-to-latest range are not links | CH-1 |
| 238 | Switch to Tamil in Settings and inspect `/summary` at 1280 px and 390 px in light and dark themes | Heading (`கடந்த 12 மாதங்கள்`) and short Tamil month names (`ஜன` to `டிச`) render in theme colours with no clipping, no overlapping labels, and no sideways scroll | CH-2, CH-3, FR-UI8, FR-UI9, FR-UI10 |
| 239 | **VoiceOver, once per major release.** With VoiceOver on in Safari (English and Tamil), inspect the chart on `/summary` | VoiceOver announces the chart's `aria-label` (`Bar chart of the total spent in each of the last 12 months, up to <month>` / Tamil equivalent) and reads the visually hidden table (`Total spent by month`, headings `Month` and `Total spent`, 12 rows with formatted amounts) | CH-3, accessibility |

### Backup format 4 and seed (OOR-032 / F5)

| # | Step | Expect | Covers |
|---|---|---|---|
| 240 | After `just try-seed`, open `/ledger`, open the **Saved** menu and check the list; click **Apply** on `Office this month` | Three seeded saved filters (`Office this month`, `Last 90 days`, `Trip <year>`) appear; applying `Office this month` filters to the 27 active current-month `office` entries and shows **Load more** | SF-2, SF-4 |
| 241 | After `just try-seed`, open **Phone**'s History (`/bills/{id}`), click **Undo payment** on the newest payment row and confirm, then check `/bills/{id}` and `/trash` | Only the newest active Phone payment shows **Undo payment** (the older 13 do not); confirming moves the payment to Trash (unlinked, no `paid_due`), moves Phone's due date back one cycle, and drops Payments recorded to `13` (Rent's newest active payment also has **Undo payment**) | UP-2, UP-3 |
| 242 | After `just try-seed`, open Settings → **Download backup**, unzip the file, and inspect `saved_filters.csv` and `ledger_entries.csv` | `saved_filters.csv` has header `id,name,period,from_date,to_date,category,tag,q,created` and the 3 seeded filters ordered case-insensitively by name (plain `category`/`tag` ids, RFC 3339 `created`); `ledger_entries.csv` has `paid_due` (followed by `project` and `project_id` since v1.8.0), filled (`YYYY-MM-DD`) on the newest active Phone and Rent payments and empty on older, trashed and unlinked rows | Backup format 4 |
| 243 | Inspect `manifest.json` and `README.txt` in the unzipped backup, and run `shasum -a 256` on `saved_filters.csv` | `manifest.json` shows `format_version` `6` (`5` in v1.8.0, `4` in v1.5.0 to v1.7.0), `counts.saved_filters` equal to the data rows in `saved_filters.csv`, and `saved_filters.csv` in `files` with matching byte size and SHA-256; `README.txt` mentions `saved_filters.csv` and `paid_due` | Backup format 4 |

### Parchment theme and header theme menu (OOR-033)

| # | Step | Expect | Covers |
|---|---|---|---|
| 244 | In the header, open the theme button (icon only, after More), then open More; then open the theme button again; press Escape; click outside | Opening one menu closes the other; Escape and a click outside close the open menu; the items are Auto, Light and Dark, the current one is bold with a check mark; Settings has no theme section | Decision 42, FR-UI9 |
| 245 | Choose Dark, reload, open a second page; then choose Auto | The choice applies at once, survives reload and other pages (saved on this device as `nidhi-seermai.theme`); Auto follows the OS again | Decision 42, FR-UI9 |
| 246 | Choose Dark, then reload `/`, `/add` and `/ledger` several times; repeat with Auto on a dark OS | No light flash before the page paints | Decision 42 |
| 247 | Check `/`, `/add`, `/ledger`, `/summary`, `/bills` and `/settings` in light and dark | Page background is cream (light) or warm dark; buttons and the active nav item are orange (`#bf5333`); links are `#b44c2d` in light and `#f4a261` in dark; no green anywhere; text is readable | Decision 42 |
| 248 | After a quick add that leaves a field unsure, open `/add` in light and dark | The "check this" field outline and hint are clearly different from the orange buttons and links | FR-AI4, FR-UI2 |
| 249 | At 360 px, in English and in Tamil, look at the header on `/add`; if you use the installed app, remove it and add it again | Brand, three links, More and the theme button sit on one line with nothing hidden or wrapped; the reinstalled app shows the orange icon and theme colour | Decision 42 |
### Nidhi Seermai identity (NS-041)
| # | Step | Expect | Covers |
|---|---|---|---|
| 250 | Sign out and open `/login` in English at 1280 px | Above the heading, "Nidhi Seermai" in bold and "Wealth Flow" smaller and muted; the logo, the heading and the tagline "Every rupee, in its place." are still there; the tab title reads "Sign in — Nidhi Seermai" | RB-1, RB-2 |
| 251 | Switch to Tamil in Settings, sign out and open `/login` at 1280 px and 360 px | "நிதி சீர்மை" in bold and "செல்வ ஓட்டம்" smaller and muted above the heading, then the Tamil tagline; the tab title reads "உள்நுழை — நிதி சீர்மை"; nothing overflows at 360 px | RB-1, RB-2 |
| 252 | Sign in and, in English, read the header brand, the footer and the tab title of `/`, `/ledger` and `/settings` | The header brand reads "Nidhi Seermai" (at 360 px only the logo shows, as before); the footer reads "Nidhi Seermai v1.5.0"; titles read "<Page> — Nidhi Seermai" | RB-1 |
| 253 | Repeat row 252 in Tamil | Footer "நிதி சீர்மை v1.5.0"; titles "<page> — நிதி சீர்மை"; no Latin "Nidhi Seermai" | RB-1 |
| 254 | Before the upgrade, choose Dark on the old version (it stores `oorangadi.theme`). Open the new version in the same browser, with DevTools → Application → Local Storage open | The first paint is dark with no light flash; `nidhi-seermai.theme` reads `dark` and `oorangadi.theme` is gone. Repeat with Light | RB-5 |
| 255 | In DevTools set `oorangadi.theme` to `blue`, reload | The page follows the OS; the old key is removed and `nidhi-seermai.theme` is not created | RB-5 |
| 256 | Download the backup, the Ledger CSV and the import sample CSV | The files are named `nidhi-seermai-backup-<today>.zip`, `nidhi-seermai-<scope>-<today>.csv` and `nidhi-seermai-import-sample.csv`; in the zip, `manifest.json` has `"app": "nidhi-seermai"` and `format_version` 6 (5 in v1.8.0, 4 in v1.6.0 and v1.7.0), and `README.txt` starts with "Nidhi Seermai backup" | RB-6 |
| 257 | Open the installed-app manifest (`/static/brand/manifest.webmanifest`) | `name` and `short_name` are "Nidhi Seermai"; `description` is "Wealth Flow. Every rupee, in its place."; the icons are unchanged | RB-1, RB-2 |
| 258 | After upgrading from v1.5.0 with a browser that was signed in, reload any page | Redirects to the sign-in page once (the old cookie is not read); after signing in, the cookie is `nidhi_seermai_session` and the data is unchanged | RB-4 |

### Palette v2: focus ring and field borders (OOR-035)
| # | Step | Expect | Covers |
|---|---|---|---|
| 259 | In light, open `/add` and press Tab through the fields and buttons, then the same on `/ledger` (filters, a row's Edit button) | Every focused control shows a solid dark-orange ring, clearly visible on the cream and white surfaces; no faint translucent halo | MF-6, decision 45 |
| 260 | Switch to Dark with the theme button and repeat row 259; then set the theme to System with the OS in dark and repeat | The ring is solid light orange on the dark surfaces in both cases | MF-6, decision 45 |
| 261 | In light, look at `/add`: the amount input with its rupee prefix, the category and date fields, the quick-add box and its suggestion list; and the `/ledger` filter selects | Each field has a visible grey-brown border (stronger than the card edges); the rupee prefix and the suggestion list outline match the input borders | MF-6, decision 45 |
| 262 | Repeat row 261 in Dark; also check that cards, the header divider and the Summary chart gridlines keep the soft border | Field borders are a lighter grey-brown against the dark surface; cards, the header divider and gridlines are unchanged and softer than the field borders | MF-6, decision 45 |
| 263 | In light, open `/add` and Tab into the amount, the category select, the date field and the quick-add box; then Tab into a `/ledger` filter select | Each shows a solid dark-orange 2px ring; the rupee prefix box and the amount input look joined, with no clipped ring | MF-6, decision 45 |
| 264 | Repeat row 263 in Dark, then in System with the OS in dark | The ring is solid light orange, 2px, in both cases | MF-6, decision 45 |
| 265 | In English, light theme, delete an expense from `/ledger` and again from the Recent list on `/add` | A styled dialog (not the browser's own box) shows "Delete this expense?" with Cancel and Delete. Cancel keeps the expense; Delete removes it | MF-1, MF-2, decision 44 |
| 266 | Repeat row 265 in Dark, then in System with the OS in dark | The dialog uses the dark surfaces and the same buttons; text is readable | MF-1, MF-2, decision 44 |
| 267 | Switch to Tamil only and open the expense Delete dialog | The message, the Cancel button (ரத்துசெய்) and the action button (நீக்கு) are all Tamil | MF-1, MF-2, decision 44 |
| 268 | With the keyboard, Tab to an expense Delete button and press Enter | The dialog opens with focus on Cancel. Tab does not reach the page behind it. Escape closes it, the expense is kept and focus is back on the Delete button | MF-1, MF-2, decision 44 |
| 269 | Open the Delete dialog, then click outside it on the dimmed page. Repeat at a 390 px wide window | The click closes the dialog and keeps the expense. At 390 px the dialog fits the screen and both buttons are easy to tap | MF-1, MF-2, decision 44 |
| 270 | On `/bills` and a bill's detail page use Skip this cycle; use Delete on `/bills`; on a bill's History use Undo payment | Each opens the dialog with its own message and its own action label (Skip this cycle, Delete, Undo payment). Cancel keeps things as they were; confirming does what it did before | MF-1, MF-2, decision 44 |
| 271 | Delete a saved filter on `/ledger` and Archive a category on `/categories` | Each opens the dialog with its own message and action label (Delete, Archive). Cancel keeps the item; confirming works as before | MF-1, MF-2, decision 44 |
| 272 | On `/tags` add a tag and delete it at once; then delete a tag used by 1 or more expenses | The unused tag is removed with no dialog. The used tag opens the dialog naming the count; Cancel keeps it; confirming removes the tag and the expenses stay | MF-1, MF-2, decision 44 |
| 273 | While doing rows 265 to 272, watch for the browser's own confirm box | It never appears | MF-1, MF-2, decision 44 |
| 274 | After `just try-seed`, open `/add` and `/` | Recent on `/add` shows 10 rows. The Recent card on `/` shows 5 rows. Both list the same newest rows first | MF-3, decision 46 |
| 275 | Add an expense dated last month | It is at the top of Recent on `/add` and at the top of the Recent card on `/`. In `/ledger` it sits under last month; the Ledger order is still by expense date | MF-3, decision 46 |
| 276 | Edit an older expense (change the note) and Save | It moves to the top of Recent. Its position in `/ledger` is unchanged | MF-3, decision 46 |
| 277 | Delete an expense, check that it left Recent, open `/trash` and Restore it | It leaves Recent when deleted and returns to the top of Recent after Restore | MF-3, decision 46 |
| 278 | On `/tags` delete a tag used by several expenses (confirm the dialog) | Recent does not reorder, and those expenses no longer show the tag (the ones in Trash lose it too) | MF-3, decision 46 |
| 279 | On `/bills` mark a bill paid, then on its History use Undo payment | The new payment is at the top of Recent. After Undo payment it is no longer in Recent | MF-3, decision 46 |
| 280 | On a fresh database add 1 to 4 expenses, then open `/add` and `/` | Recent shows all of them on both pages, newest first, with no blank rows | MF-3, decision 46 |
| 281 | Open any page, then View Source (or DevTools, Network) | The pico, app CSS, theme-init, htmx and app script URLs end in `?v=` plus 12 hex characters. The favicon, icons, manifest and images keep their plain URLs | NS-045 |
| 282 | In DevTools, Network, reload a page normally twice | On the second load `app.js?v=...` is served from the cache (disk cache) with no request to the server. A hard reload still fetches it | NS-045 |
| 283 | After a deploy that changes `app.js` or `app.css` (check at the v1.6.0 deploy or any staging deploy that changes them), reload normally with no hard reload | The page already runs the new file: the `?v=` value changed and the new URL was requested | NS-045 |
| 284 | Open `/add`, use the quick-add box, open a confirmation dialog (for example delete an expense) and open the theme menu | The quick-add box works (`quickadd.js` loads with its `?v=` URL), the confirmation dialog is the in-app one, and the theme menu changes the theme | NS-045 |
| 285 | Open `/login` and `/add` in Light and Dark | The header and sign-in logo is three white rising chevrons on an orange rounded square (the lowest chevron paler), with the word "Nidhi Seermai" beside the header logo | NS-042 |
| 286 | Hard reload first (brand files are cached for up to an hour), then look at the browser tab in a light and a dark tab | The favicon is the chevron mark and readable at tab size | NS-042 |
| 287 | Install the app, or open `/static/brand/icon-192.png` and `/static/brand/icon-maskable-512.png` directly | The icon is the chevron mark; the maskable one has orange to the edges and the chevrons well inside the corners | NS-042 |
| 288 | Look at the home-screen icon of an already installed app on a phone or tablet | It may still show the old icon until the app is removed and added again (the old icon is cached). Note it; do not fail the row for it | NS-042 |
| 289 | MacBook staging after the merge: stop staging, run `just deploy-backup`, then open the new `~/prod-home/_shared/backups/nidhi-seermai/pb_data-...-manual` folder | The command ends with "verified; data/backups left out". The new folder has `data.db` and the other data files but **no `backups` folder**. The live `data/backups` (if it has zips) is unchanged | OOR-040 |
| 290 | iMac: in the admin screen `/_/`, Settings, Backups, set Cron `30 5 * * *` and Max backups to keep `7` (S3 off), save, then press "Backup now" once | A zip appears in `~/prod-home/nidhi-seermai/data/backups` (named `pb_backup_...zip`) | OOR-040 |
| 291 | iMac: `just deploy private <tag>`, then `bash scripts/deploy.sh offsite-install --dry-run` and `bash scripts/deploy.sh offsite-install`. Do the printed hand steps (symlink, `launchctl bootstrap`). Run `bash ~/prod-home/nidhi-seermai/app/scripts/offsite-backup.sh` once by hand in Terminal and choose Allow on the macOS iCloud Drive prompt | The zip appears in the iCloud Drive folder "Nidhi Seermai Backups" (no `.partial` file left). `just deploy-status` shows `offsite: ok <time> <file> <12 hex> <bytes>`. Running the script again says "nothing to copy" and stays `ok` | OOR-040 |
| 292 | iMac, the next day after 11:30 | A new `@auto_pb_backup_...zip` is in `data/backups` (at most 7 there), the same file is in the iCloud folder, there are at most 14 `*pb_backup_*.zip` files in the iCloud folder, and `just deploy-status` shows `offsite: ok` with an age under a day | OOR-040 |
| 293 | iMac, on a test basis: turn iCloud Drive off for this user (System Settings, Apple ID, iCloud, Drive; choose to keep a copy if macOS asks), run `bash ~/prod-home/nidhi-seermai/app/scripts/offsite-backup.sh` by hand, then turn iCloud Drive back on. Renaming only the leaf folder `Nidhi Seermai Backups` is not a failure test: the script makes it again | While iCloud Drive is off the script fails loudly: its output and `run/OFFSITE` say `FAILED ...` (for example "iCloud Drive is not set up for this user"), and `just deploy-status` shows that line. After turning iCloud Drive on again, a run by hand gives `ok` | OOR-040 |
| 294 | MacBook staging: restore test with a backup zip, following "Restore from a backup zip" in `docs/process/backup-restore.md` (stop staging, move `data` aside, unzip into a new `data`, `run/start.sh`) | Staging starts, you sign in, and the entries, Trash and a receipt are as before the restore. `data.aside` is kept until you are sure, then deleted | OOR-040 |

### App shell and floating Add (NS-047)

Rows 88, 177 and 190 and the OOR-033 section name the More menu and the header theme button. Since v1.7.0 those controls live in the left column (and since v1.11.0 at the foot of the column).

| # | Step | Expect | Covers |
|---|---|---|---|
| 295 | At 1280 px, signed in, open `/ledger` in English, light theme, with no saved column choice (clear `nidhi-seermai.nav` in DevTools, Application, Local Storage) | A left column about 17 rem wide stays in place while the page scrolls. From the top: logo and "Nidhi Seermai" (a link to the Dashboard), your initials, name and email, then the groups Overview, Money, Insights, Organise, Data with their links, and at the foot Settings, the theme row, Sign out and the version. Ledger has a tinted background and a bar on its left edge. The top bar shows only the toggle and "Ledger" (no initials button) | SH-1 to SH-3, SH-5, SH-8, SH-9, CF-1, CF-7 |
| 296 | Press the toggle in the top bar (tooltip "Collapse menu"), then reload. Then narrow the window to 900 px with no saved choice (clear `nidhi-seermai.nav` first) | The column shrinks to about 4.5 rem: icons only, thin dividers instead of group headings, no page flash on reload. Hover over an icon shows its name as a tooltip. At 900 px with no saved choice the column starts in icon mode, and the toggle (tooltip "Expand menu") switches it to full | SH-6, SH-7 |
| 297 | Fold Money and Data in full mode, reload, then switch to icon mode and back to full mode | Folded groups stay folded after the reload. In icon mode every link is visible even for a folded group, and going back to full mode folds them again. Open `/ledger`: Money opens (it holds the current page) even if you had folded it | SH-4, SH-6 |
| 298 | At 390 px open any page | No column on screen; the top bar shows only a hamburger on the left and the page name (no initials button). Press Tab: focus goes to the hamburger, not to links inside the hidden column | SH-7, SH-9, SH-11, CF-7 |
| 299 | At 390 px press the hamburger (tooltip "Open menu"), then press Esc; open it again and tap the dimmed area; open it again and press the close button; open it again and tap a link | The column slides in over a dimmed page and focus moves into it; the page behind does not react to Tab or taps. Esc, the dimmed area and the close button each close it and return focus to the hamburger. Tapping a link closes it and opens that page. With "reduce motion" on in the OS the slide is instant | SH-7, SH-11, SH-12 |
| 300 | Look at the top bar and the foot of the column at 1280 px (including on `/settings`) | The top bar shows only the toggle and the title (no initials button or right-hand panel); the column footer shows Settings, the theme row (Auto, Light, Dark), Sign out and the version, and on `/settings` the Settings link in the footer is highlighted | CF-1, CF-2, CF-7 |
| 301 | In the column footer's theme row choose Dark, then Light, then Auto; reload after each | The page changes at once, the pressed button is highlighted, and the choice survives the reload (Auto follows the OS). The header has no More menu and no theme button any more | CF-3 |
| 302 | Press Sign out in the column footer | You are signed out and land on `/login`, as before | CF-5 |
| 303 | Open `/`, `/ledger`, `/bills`, `/summary` and `/settings` at 1280 px and at 390 px | A round orange Add button (a plus) sits at the bottom right at 390 px; at 1280 px it is a pill with the plus and "Add". The last row, Load more and every form button can be scrolled clear of it. It opens `/add` | SH-21, SH-22 |
| 304 | Open `/add` and then an expense's Edit page (and make a save error on each) | No floating Add button on Add or on Edit, including after an error | SH-21 |
| 305 | At 390 px open the column, the Delete dialog on `/ledger` and a receipt, one at a time | The floating Add button is hidden while each is open and returns when it closes. It never sits above a dialog | SH-23, SH-24 |
| 306 | On a phone or at 390 px, tap the amount field on `/add`, a Ledger filter select and a text field (so the keyboard is up) | The floating Add button disappears while a field has focus and returns when focus leaves. Print preview of a page does not show it | SH-23 |
| 307 | Switch to Tamil and check every page's column and top bar at 390 px (drawer open), 768 px and 1280 px | Group names, links and the toggle names are Tamil and wrap onto two lines instead of clipping; nothing overlaps or scrolls sideways; the user block, the column footer and the floating Add label are readable | SH-13 |
| 308 | In Dark (and with the OS in dark and the theme on Auto) look at the column at 1280 px, the active link and a hovered link | The column is a dark surface, the active link has a clearly visible tint and a bar on its left edge, and group headings stay readable | SH-5 |
| 309 | Open `/`, `/add`, `/ledger`, `/bills`, `/summary`, `/categories`, `/tags`, `/data`, `/trash` and `/settings` at 1440 px, one after another | The page title starts at the same left edge on every page and content is up to 64 rem wide (there is no wider Ledger or Summary). Intro paragraphs and hints stop at a readable line length. The column is about 323 px wide with no scrollbar inside it at 900 px window height | SH-8 |
| 310 | Open the installed app on a phone and look at the bottom right | The floating Add button sits above the home indicator (not under it) and the column slide-in covers the status bar area without a gap | SH-21 |
| 311 | Inspect the column footer's theme row at 1440 px and at 390 px (drawer open), in English and Tamil, in light and dark | Auto, Light and Dark sit in one row of three equal icon buttons (monitor, sun, moon) with tooltips and accessible names in the active language, and the pressed button has a solid fill that stays clearly distinct in both light and dark | CF-3, CF-8 |
| 312 | Open `/ledger`, `/bills/<id>` of a bill with a very long name, and `/add` at 390 px in Tamil | The top bar shows the page's own heading on one line and cuts a long one with an ellipsis; hovering shows the full text. The page body has no second title | SH-10 |
| 313 | At 390 px open the column and press Tab repeatedly | Focus stays inside the column (close button, brand, links); it never reaches the skip link, the top bar or the page behind | SH-7, SH-11 |
| 314 | Turn JavaScript off in the browser and open `/ledger` | The column footer shows Settings and Sign out, the theme controls are hidden (the system theme applies), and Settings and Sign out work | CF-8 |

### Page header and cards (NS-048)

| # | Step | Expect | Covers |
|---|---|---|---|
| 315 | Open `/add`, `/bills`, `/categories`, `/tags` and `/trash` at 1440 px, light theme | Each page starts with one grey line of description (and no title below the top bar), then cards: Add has Quick add, the expense form and Recent; Bills has New bill and the bill lists; Categories and Tags have a new-item card and a list card; Trash has one list card. The space between every pair of cards looks the same on all five pages | SH-17, SH-18 |
| 316 | Open `/`, `/data`, `/settings` and an expense's Edit page at 1440 px | No description line. Dashboard shows its cards (Due soon, This month, Recent; Open projects too when an open project exists); Data and Settings show their two cards; Edit shows the one form card. The spacing between cards matches the pages in row 315 | SH-18 |
| 317 | Open `/summary` at 1440 px and at 390 px | The month stepper (previous, month, next) is at the top right at 1440 px and sits on its own line at the top at 390 px; below it Total spent, Last 12 months and By category are separate cards. An empty month shows one card with the empty message and the Add button | SH-17, SH-18 |
| 318 | Open a bill's History page (`/bills/<id>`) at 1440 px, 1000 px and 390 px | "Back to Bills" is the first line. At 1440 px the bill facts card and the two small totals are on the left and Payment history is on the right; at 1000 px and 390 px everything is one column. The Mark paid and Skip buttons still work | SH-19 |
| 319 | Open `/bills` and press Mark paid on a bill, then use Skip this cycle and add a new bill | Each action updates the list in place as before, and the bill cards keep the same spacing afterwards | SH-20 |
| 320 | At 390 px open `/bills`, `/summary`, `/add`, `/categories`, `/tags` and `/trash` in English | Header lines wrap, nothing scrolls sideways, the floating Add button does not cover a card button, and the gap between cards is the same on every page | SH-17, SH-18 |
| 321 | Switch to Tamil and open `/bills` and `/summary` at 390 px | Tamil descriptions and card headings wrap without clipping; the month stepper stays usable | SH-13, SH-17 |
| 322 | Repeat rows 315 to 317 in Dark | Cards are the dark card surface with the same spacing; text is readable; no card looks double-bordered | SH-18 |
### Column footer (NS-051)
| # | Step | Expect | Covers |
|---|---|---|---|
| 323 | Open `/`, `/add`, `/ledger`, `/bills`, `/summary`, `/categories`, `/tags`, `/data`, `/trash` and `/settings` at 1440 px, scroll to the bottom | No footer line at the bottom of any page, and no "Signed in as" text anywhere | SH-26 |
| 324 | On staging (`just deploy staging`) look at the bottom of the left column; run `just deploy-status` | The column footer reads the version and a 7-character commit, for example `v1.6.0 · 3d7184b`; the sha in `just deploy-status` starts with the same 7 characters; hovering shows the full commit | SH-27 |
| 325 | Switch the column to icon mode (the toggle in the top bar) | The footer shows only the version, centred and not cut off; the commit is hidden | SH-27 |
| 326 | Make the window short (about 500 px high) in full mode and in icon mode | The links scroll inside the column; the brand and user block stay on top and the footer stays at the bottom without covering a link | SH-27 |
| 327 | Sign out and open `/login` (English and Tamil) | The sign-in page still shows its footer line with the app name and version, and no column | SH-26 |

### Range-first Ledger (OOR-039)

| # | Step | Expect | Covers |
|---|---|---|---|
| 328 | Open `/ledger` with no query (staging or `just try`) | From is the 1st and To the last day of the current month; the pressed pick is This month; the header reads `1 Dec 2026 to 31 Dec 2026 · N expenses · Total this filter: ...`; no Month select | LF-1, LF-9 |
| 329 | Click each quick-pick in turn: Last month, Last 2 months, Last 3 months, Last 6 months, This year, This month | Each click is one page load; From and To fill with the dates in the wireframe meaning (last month ends on its own last day, the others on the last day of this month, This year is 1 Jan to 31 Dec); the clicked pick is pressed | LF-3 |
| 330 | Set From and To by hand, press Filter, then press Reset | Filter applies the range (URL carries `from`, `to`, `sort`, `f=1`); Reset goes to `/ledger` with the default range, no category, tag or search, and newest first | LF-1, LF-2 |
| 331 | Type From after To and press Filter | The error "The From date must not be after the To date." shows under the fields; the previous results stay; the page status is not a blank page | LF-4 |
| 332 | Clear only From (keep To) and press Filter; then open `/ledger?from=2026-11-15` | The first shows "Enter a From date." and keeps the previous results; the second (no form marker) still works as an open-ended From | LF-4, LF-5 |
| 333 | Pick a category and a tag, press Filter | More filters opens by itself and reads More filters (2); two chips show in the sticky header block under the card (from v1.9.0 the block also holds the result line and the sort link; rows 463 to 472); the header names the category and #tag | LF-6, LF-9 |
| 334 | Click the x on one chip | Only that filter drops; the range, sort and the other chip stay | LF-6 |
| 335 | Click Newest first (it flips to Oldest first); click Load more; flip again | Oldest first starts on the earliest date, Load more continues in the same direction with no repeated or missing row; flipping keeps range and filters | LF-10 |
| 336 | Read the header with one entry, with a search text, and with a category and tag | One entry reads "1 expense"; the search shows as `Search: text`; parts are joined with ` · ` in the order range, category, #tag, search, count, total | LF-9 |
| 337 | With a sort of Oldest first, click Export CSV | The file lists the newest entry first; the filter (range, category, tag, search) is applied | LF-11 |
| 338 | Open Saved; save a filter with period As shown above; apply it; delete it (confirm dialog) | The saved filter stores the From and To on screen; apply returns to that range; delete asks first; the Saved list is not a separate block | LF-7 |
| 339 | Open an old link `/ledger?month=<previous month as YYYY-MM>&category=&tag=&from=&to=&q=` (for example `month=2026-11` in December 2026), then a Summary category link | Both show the whole month in From and To (for the example, 1 to 30 Nov) and filter as before | LF-5 |
| 340 | At 390 px open `/ledger` (default, More filters open, Saved open) in English | No sideways scroll of the page; From and To side by side; quick-picks scroll inside their row; Filter and Reset under them; header and sort control wrap cleanly; no bottom sheet | LF-8 |
| 341 | Repeat row 340 in Tamil at 390 px and 1440 px; also see the sort control and chips | All labels are Tamil (quick-picks, More filters, Saved, header, sort); no overlap or cut-off text at either width. From v1.9.0 at 390 px the header block is one line that scrolls sideways (row 470) | LF-8, T31 |

### Projects page (NS-053)

| # | Step | Expect | Covers |
|---|---|---|---|
| 342 | Open Organise → Projects (`/projects`) on a fresh account | Nav shows Projects under Organise (with folder icon); page shows description, New project form card (name, budget with `₹` prefix, optional start and end dates), and Your projects card with empty state "No projects yet. Add one here." | PJ-13 |
| 343 | Add a project with name, start date, end date and budget; then add one with name only; then submit empty name, start after end, and budget `0` | Valid projects save and appear Open before Closed, ordered by name; errors highlight fields and keep entered text | PJ-1, PJ-2, PJ-3, PJ-13 |
| 344 | Click Edit on a project, change name and budget, Save; click Edit then Cancel | Inline form pre-fills name, dates and budget; Save updates row; Cancel discards edits | PJ-13 |
| 345 | Click Close on an Open project, then Reopen on a Closed project | Status flips Open ↔ Closed, row moves between Open and Closed groups, past entries and budget stay intact | PJ-4, PJ-13 |
| 346 | Click Delete on an unused project and confirm in the in-app dialog | In-app dialog names the project; confirming deletes it with a status line | PJ-5 |
| 347 | Click Delete on a project used by an expense (active or trashed) or a bill and confirm | Deletion is refused (422), status shows the in-use error, row shows "Used by expenses or bills. Close it instead of deleting." and focuses Close | PJ-5 |
| 348 | Check projects under budget, at budget, over budget and with no budget at 390 px, 768 px and 1280 px in English and Tamil | Progress text appears above the bar; over-budget states the amount over in words (not colour alone) and the bar caps at 100%; no budget shows "No budget set"; no sideways scroll or clipped Tamil labels | PJ-14 |

### Project field, rows and Ledger filter (NS-054)

| # | Step | Expect | Covers |
|---|---|---|---|
| 349 | Create an open project and a second project, then close the second one. Open `/add` and check the Project select | "None" is first, followed by open projects in name order; the closed project is not listed | PJ-7, PJ-8 |
| 350 | Add an expense linked to an open project (with tags), then open `/add`, `/`, `/ledger` and (after soft-deleting one) `/trash` | The project name appears as plain text beside the tag chips on Ledger rows, Add Recent, Dashboard Recent and Trash, with an accessible `Project: <name>` label | PJ-9 |
| 351 | Add an expense to a project, close that project on `/projects`, then click Edit on that expense (inline on `/ledger` and standalone `/expenses/<id>/edit`) | The Project select shows `<name> (closed)` selected so saving edits to amount or note keeps the closed project; switching to None or an open project saves cleanly | PJ-8 |
| 352 | On `/ledger`, open More filters and filter by the open project, then by the closed project, then by "No project" | More filters counts the active project filter; a removable chip and the result header name it (or "No project"); Export CSV downloads only matching rows (7 columns since v1.8.0: the last is `project`) | PJ-11 |
| 353 | Combine the Project filter with date range, Category, Tag and Search, and paginate >25 matching rows with Load more (newest first and oldest first) | `More filters (4)` shows; Load more appends remaining matching rows in sort order with no missing or duplicate entries; total covers the whole filtered set | PJ-11 |
| 354 | Save a Ledger filter that includes a project (and one with "No project"), apply both, then delete the project (after removing its entries) and apply the first saved filter again | Both round-trip with their project filter intact; after deleting the project, applying its saved filter falls back to All without error | PJ-11, PJ-12 |
| 355 | Open an old `/ledger?month=<YYYY-MM>` link and apply a saved filter created before NS-054 (without a project) | Both open and filter as before with Project = All | PJ-12 |
| 356 | Check `/add`, `/ledger` (More filters open, chip visible, inline Edit of closed project), `/trash` and `/` at 390 px, 768 px and 1280 px in English and Tamil (light and dark) | Plain project text, More filters grid and selects wrap cleanly without clipping or sideways scroll; the chips wrap cleanly at 768 px and 1280 px, and from v1.9.0 at 390 px they sit in the one-line sticky header block that scrolls sideways (row 470) | PJ-7 to PJ-11 |

### A bill's default project (NS-056)

| # | Step | Expect | Covers |
|---|---|---|---|
| 357 | On `/bills`, add a bill with an open project chosen in the Project select, then open its detail page | The select lists None first, then open projects only, with the hint under it; the detail page shows "Project: <name>". A bill with no project shows no project line | BP-1, BP-2 |
| 358 | Click Mark paid on that bill | The Project select is pre-filled with the bill's project; change it to another project and Save: the new expense carries the changed project | BP-1 |
| 359 | Click Undo payment on the detail page after Mark paid | The payment is undone; the trashed entry keeps its own project | BP-2 |
| 360 | Close the bill's project on `/projects`, then Edit the bill and click Mark paid | Edit shows `<name> (closed)` selected; Mark paid opens with Project = None and no extra message | BP-3 |
| 361 | Try to delete the project while a bill uses it | Deletion is refused with the in-use error; Close still works | BP-3, PJ-5 |
| 362 | Add two expenses in one month, one tagged `Trip` and `Gift`, one tagged `Trip` only, plus one untagged; open `/summary` for that month | The By tag card lists Trip (2 expenses) and Gift (1), largest amount first; untagged spending is not listed; the note says the rows do not add up to the month's total; the month total above is unchanged | TT-1, TT-2 |
| 363 | Click the Trip row | Opens `/ledger` filtered to Trip with From and To set to the first and last day of the month | TT-3 |
| 364 | Step to a month with no tagged expenses | The By tag card shows "No tagged expenses in {month}." | TT-1 |

### Project detail page (NS-055)

| # | Step | Expect | Covers |
|---|---|---|---|
| 365 | On `/projects`, click a project's name (with budget, both dates, and expenses in multiple categories) | Opens `/projects/<id>` with page title `<name> — Nidhi Seermai`, Back to Projects link and status badge, Edit/Close/Delete in the page header, total spent, entry count (`Entries: N`), dates, budget progress bar and text, Spending by category (largest first, only categories with spending, Share bar and `%`), and Latest entries | PJ-15 |
| 366 | Click a category row on `/projects/<id>`, then go back and click "View all in the Ledger" | Category link opens `/ledger` filtered to that project, category and date range; "View all in the Ledger" opens `/ledger` filtered to that project with the project's start–end range (or up to the 3-year limit when dates are unset) | PJ-15 |
| 367 | Open `/projects/<id>` for a newly created project with no expenses (or only trashed expenses) | Shows `Entries: 0`, `₹0`, no By category card, and "No expenses in this project yet." with the "View all in the Ledger" link | PJ-15 |
| 368 | On `/projects/<id>`, click Edit, change name/dates/budget and Save; then click Close, then Reopen | Inline edit updates the top-bar heading, page title, overview card and Ledger link range; Close/Reopen flips the badge and button in place | PJ-4, PJ-15 |
| 369 | On `/projects/<id>`, click Delete on an unused project and confirm; then repeat on an in-use project | Unused project deletes and redirects to `/projects`; in-use project refuses (422), shows the in-use error banner, and offers Close instead of Delete | PJ-5, PJ-15 |
| 370 | Check `/projects/<id>` at 390 px, 768 px, 1024 px and 1280 px in English and Tamil (light and dark) | One column below 1024 px and two columns from 1024 px; Back link + status badge, header buttons, category table and latest entries wrap cleanly with no clipping or sideways scroll | PJ-15, FR-UI9, FR-UI10 |

### Bill detail status badge (NS-058)

| # | Step | Expect | Covers |
|---|---|---|---|
| 371 | Open `/bills/<id>` for a bill in each of the five statuses (Overdue, Due soon, Upcoming, Paused, Settled) at 390 px, 768 px and 1280 px, in English and Tamil, in Light and Dark | The Back to Bills link and status badge share the first line (link first, badge at the end of the line from 640 px and on the same row at 390 px where it fits; wrapping cleanly under the link in Tamil when it does not fit); nothing clips, no sideways scroll, no floating badge row underneath, and the two-column layout from 1024 px is unchanged | BD-1, SH-17, SH-19 |
| 372 | On an active bill's `/bills/<id>`, mark it paid (or skip a cycle) and reopen `/bills/<id>`, then click **Undo payment** and confirm | After Mark paid or Skip, the status badge on the Back link line updates to the new status (`Upcoming` or `Settled`); after Undo payment (htmx swap), the badge reverts to the previous status (`Overdue` or `Due soon`), with exactly one Back link and one status badge on the page | BD-1 |

### CSV export project column, backup format 5 and seed (NS-059)

| # | Step | Expect | Covers |
|---|---|---|---|
| 373 | After `just try-seed`, open `/ledger`, filter by the open project with the budget, click **Export CSV** and open the file in a spreadsheet; then export the whole Ledger | The file has seven columns, the last named `project`; every row of the filtered export shows that project's name, the whole-Ledger export shows the project name on project entries and an empty cell on the others; the first six columns are as before. Importing the file on `/data` since NS-060 reads the project column (row 376 to 379) | PJ-17 |
| 374 | On Settings, download the backup zip, unzip it, open `projects.csv`, the first and last columns of `ledger_entries.csv` and `recurring_bills.csv`, and `manifest.json`, then run `shasum -a 256 check/projects.csv` | `projects.csv` has header `id,name,start,end,budget_minor,status,created` and every project including the closed one (`status` `closed`, `budget_minor` in paise or empty); `ledger_entries.csv` ends with `project` (the name) and `project_id`, and a trashed entry keeps its project; `recurring_bills.csv` ends with `project_id` (from v1.9.0 `project_id` is followed by the `tags` column, row 423); `manifest.json` shows `format_version` 6 (5 in v1.8.0), `counts.projects` equal to the data rows of `projects.csv`, and `projects.csv` in `files` with a matching size and SHA-256; `README.txt` lists `projects.csv` | PJ-18 |
| 375 | On a fresh throwaway server run `just try-seed`, then open `/projects`, the budgeted project's detail page and the bill that has a default project (Edit) | `/projects` lists three projects (one open with a budget showing spent and an over or under text, one closed, one open without a budget); the budgeted one has about 8 expenses in at least 4 categories, some tagged; the bill's Edit form shows the budgeted project as its default. Run `just try-seed <port> --projects-only` against a database seeded before projects existed and the same data appears; run it again and it refuses unless `--force` | PJ-19, BP-1 |

### CSV import reads the project column (NS-060)
| # | Step | Expect | Covers |
|---|---|---|---|
| 376 | On `/data`, import a seven-column file (invented data) with rows naming an existing open project (try other capitals), a project that does not exist yet (twice, in different capitals) and a blank project cell, then read the preview in English and Tamil | The hint list ends with the project hint; the table has a **Project** column after Tags showing the account's spelling for the existing project and the first spelling for the new one; a line "New projects this import will create: 1" shows once; `/projects` is unchanged (nothing is written in preview) | PJ-17, PJ-1 |
| 377 | Confirm the import from row 376 | The result lists "Projects created: 1"; `/projects` lists the new project as open with no dates and no budget; `/ledger` shows the imported entries with their project (filter by the project to check); the existing project got its entries and is otherwise unchanged | PJ-17 |
| 378 | Close a project, then import a file with one row naming it (other capitals) and one row without a project, in English and then Tamil | Preview shows an error row "Project: This project is closed." (Tamil text in Tamil); on Confirm only the other row is created, the closed project is not reopened and has no new entries; a name longer than 60 characters shows the project-too-long error | PJ-8, PJ-17 |
| 379 | Export the whole Ledger on an account with projects, then import that file into a fresh account (or after clearing the data) and confirm | The projects come back (open, no dates, no budget), the entries link to them, and a second export from the new account matches the first | PJ-17 |
| 380 | Open `/settings` in English and Tamil | The backup counts list shows "Projects: n" after Tags, with n equal to the number of projects on `/projects`; the contents sentence above the list is unchanged | PJ-18 |

### Category budget data layer and backup format 6 (NS-061)

There is no screen for a category budget in this PR, so these rows only check the backup zip and that nothing else changed. A category budget can only be set from NS-062 on; until then every `monthly_budget_minor` cell is empty. From v1.9.0 `manifest.json` shows `format_version` 6, so rows 117, 208, 243, 256 and 374 expect 6 instead of 5.

| # | Step | Expect | Covers |
|---|---|---|---|
| 381 | On Settings, download the backup zip, unzip it into a folder `check`, and open `categories.csv` in a spreadsheet or text editor | The header is `id,name,archived,created,monthly_budget_minor`; the first four columns are as before; every data row has an empty last cell (not `0`), archived categories included | CB-9 |
| 382 | Open `manifest.json` and `README.txt` from the same zip, then run `shasum -a 256 check/categories.csv` | `manifest.json` shows `format_version` 6, the same counts as before (`categories` equals the data rows of `categories.csv`) and `categories.csv` in `files` with a matching size and SHA-256; `README.txt` ends with "Manifest format version: 6" and describes `monthly_budget_minor` | CB-9 |
| 383 | On a database that already has data (the iMac or MacBook copy, or `just try-seed`), start the new build and open `/categories`, `/summary`, `/dashboard` and `/ledger` | The migration applies at start with no error; the pages look and behave as in v1.8.0, with no budget text anywhere | CB-1, CB-9 |

### Category budget on the Categories page (NS-062)

Run `just try`, then `just try-seed` on a fresh database. The seed gives three categories a budget (about 50%, 85% and 115% of this month's spending in each; the script prints their names and amounts).

| # | Step | Expect | Covers |
|---|---|---|---|
| 384 | Open `/categories`. Add a category "Pets" with the budget `2500`, then add "Birds" with the budget field blank | The list has a "Monthly budget" column between Name and Status. "Pets" shows ₹2,500 and "Birds" shows "No budget set" in muted text. The status line reads "Added category: ..." and the cursor is back in the name field. The hint "Leave blank for no limit. It applies to every month." sits under the budget field | CB-1, CB-4 |
| 385 | Add a category with the budget `abc`, then `0`, `-5` and `1.234` (one at a time) | Each time the budget field is outlined and the text "Enter a budget greater than zero, or leave it blank." appears under it; the typed name and budget stay; no category is created. Turn JavaScript off and repeat once: the full page shows the same error | CB-1, CB-10 |
| 386 | Click Edit on "Pets". Change the budget to `3000` and Save. Edit again, clear the budget field and Save | The row opens with the name and a budget field pre-filled with 2500. After the first Save the status line reads "Budget for Pets: ₹3,000 a month." and the row shows ₹3,000. After the second it reads "Budget removed for Pets." and the row shows "No budget set". Change the name and the budget together: both status lines appear one after the other | CB-1, CB-4 |
| 387 | Click Edit on "Other", set a budget and Save; then clear it | The edit row has the budget field only (no name field) and keeps the note that Other cannot be renamed or archived. The budget saves and clears with the same status lines. Other still has no Archive button | CB-4 |
| 388 | Archive a category that has a budget, then look at its row | The budget is still shown. There is no Edit button, only Restore, and the note "Restore this category to change its budget." After Restore, Edit is back and the budget is unchanged | CB-4, CB-8 |
| 389 | Switch to Tamil and open `/categories` at 390 px, in light and dark; open Edit and try a bad budget | All text is Tamil except category names. Nothing is clipped, the page does not scroll sideways (the table may scroll inside its own box at 768 px), and the error text sits beside the budget field | FR-UI8, FR-UI10 |
| 390 | Use only the keyboard: Tab to the budget field in the add form, type, press Enter; Tab to Edit, press Enter, change the budget, press Tab to Save, Enter; open Edit again and use Cancel. With VoiceOver on, move to the budget fields | A visible focus ring shows on every control. After Save, focus is on that row's Edit button. VoiceOver reads the label "Monthly budget (optional)" with the hint, and in the edit row "Monthly budget for <name>"; an invalid field is announced as invalid with its error text | accessibility |
| 391 | After `just try-seed`, download the backup zip from Settings, unzip it and open `categories.csv` | `manifest.json` shows `format_version` 6. The last column `monthly_budget_minor` has exactly three non-empty cells (whole rupees in paise, for example `1914100`) and the other cells are empty. Set a budget in the UI and download again: the new cell is filled | CB-9 |

### By project card on Summary (NS-064)

Run `just try`, then `just try-seed` on a fresh database. The seed puts two project expenses on today (Kitchen refresh and Mom's birthday), so the current month always shows two projects; Goa weekend (closed) is in an earlier month.

| # | Step | Expect | Covers |
|---|---|---|---|
| 392 | Open `/summary` for the current month and look between By category and By tag | A "By project" card sits after By category and before By tag. The table has the columns Project, Expenses and Amount, with Kitchen refresh (at least the ₹1,200 expense dated today; more expenses and a larger amount appear later in the month), Mom's birthday (1 expense, ₹3,500) and "No project" last. The two project rows are ordered largest amount first, so Mom's birthday can sit above Kitchen refresh early in the month. Under the table a muted note says each expense is in at most one project, then "Month total:" shows the same figure as the total at the top of the page. The row amounts add up to that total | SP-1, SP-2 |
| 393 | Step back with the month arrows to the month that has Goa weekend expenses (the closed project, 3 expenses, ₹13,300 in total; the seed dates them about 116 to 118 days back, so on some days they split across two adjacent months) | Goa weekend is listed even though the project is closed, with all 3 expenses in one month or split across two. The rows plus "No project" still add up to the month total | SP-1, SP-2 |
| 394 | In the current month, click "No project", then compare the Ledger's "Total this filter" with the No project row | The Ledger opens with the project filter set to "No project" and From and To set to the first and last day of that month. Its total and number of entries equal the No project row | SP-1 |
| 395 | Click a project name, for example Kitchen refresh | The project's detail page `/projects/<id>` opens | SP-1 |
| 396 | On a fresh database with no expenses at all (before `just try-seed`), open `/summary` | The existing empty message and the Add expense button show, and there is no By project card | SP-3 |
| 397 | On a database with no projects (for example a fresh `just try`), add one expense and open `/summary` | The By project card shows only the "No project" row, linking to the Ledger for that month, and the month total line | SP-3 |
| 398 | Switch to Tamil and open `/summary` at 390 px in light, then in dark | The card heading, column headings, "திட்டம் இல்லை" row, note and month total line are in Tamil and match the register. Nothing is clipped and the page does not scroll sideways | SP-1, SP-2 |
| 399 | Use only the keyboard: Tab through the By project rows. With VoiceOver on, move to the table and then to each name link | A visible focus ring moves through each project link and the No project link in row order. VoiceOver announces the caption "Spent by project, <month>" when entering the table, reads each name as a row header, and reads the links as "View project <name>" and "View expenses with no project in the Ledger" | SP-4 |

### Tags on the Mark paid form (NS-069)

Run `just try`, then `just try-seed` on a fresh database, so the account already has tags and bills. Use the Tags field exactly as on the Add page: separate names with commas, up to 5. From NS-070 the seed gives the Internet bill two default tags, so use any other bill (for example Phone) in rows 400 to 407; the Internet bill's Mark paid form opens with its tags filled in (rows 417 to 425).

| # | Step | Expect | Covers |
|---|---|---|---|
| 400 | Open `/bills` and click **Mark paid** on a bill with no default tags, such as Phone (the form opens inline in the row) | The form shows a Tags field between Note and Project, empty, with the placeholder and the hint "Separate with commas. Up to 5." Clicking into it offers your existing tags as suggestions. Nothing is saved by opening the form | BT-1 |
| 401 | Type two tags, for example `Utilities, Home`, and click Save; open `/ledger` and open `/` (Add page) | The status line is the usual paid line and the bill moves to its next due date. The new expense on the Ledger and in Add's Recent carries both tags | BT-1 |
| 402 | Mark another bill paid with a tag that does not exist yet, for example `Brand New`; open `/tags` | `Brand New` is listed with 1 expense, and the Mark paid Tags suggestions now include it | BT-1 |
| 403 | Mark a bill paid with six tags, for example `a, b, c, d, e, f`, and click Save | The form stays open (inline), the error "Use 5 tags or fewer on one expense." shows beside the Tags field, and the amount, note and the six tags you typed are still there. The bill's due date did not move and no expense was added on the Ledger | BT-1 |
| 404 | Open `/bills/<id>/pay` directly, then from the Dashboard click **Mark paid** on a Due soon bill; save once with a tag and once with a tag containing a semicolon | The full-page form has the same Tags field in the same place. With a valid tag it saves and returns to `/bills`; with a semicolon the page shows the invalid-character error beside the field with your text kept | BT-1 |
| 405 | Open Mark paid on one bill, type a tag but do not save, click Cancel, then open Mark paid on a different bill | Both forms list the same tag suggestions, and the second form's Tags field is empty (use two bills with no default tags) | BT-1 |
| 406 | Switch to Tamil and open the Mark paid form (inline and `/bills/<id>/pay`) at 390 px in light, then in dark. Trigger the six tags error | The label, placeholder, hint and error are in Tamil and match the Add page. The field fits the form width, nothing is clipped, and the page does not scroll sideways | BT-1 |
| 407 | Use only the keyboard to reach the Tags field and type. With VoiceOver on, move to the field and then trigger the six tags error | Tab reaches the field between Note and Project with a visible focus ring. VoiceOver reads the label "Tags" and then the hint; after the error it also reads the error text and says the field is invalid | BT-1 |

### Quick-add ~project token (NS-066)

Run `just try`, then `just try-seed` on a fresh database, so the account has the open project Kitchen refresh, the closed project Goa weekend and other projects. Type in the quick-add box on `/add` and press Enter. The quick-add box only proposes: nothing is saved until you press Save.

| # | Step | Expect | Covers |
|---|---|---|---|
| 408 | On `/add`, type `250 tiles ~kitchen` and press Enter | Amount `250.00`, Note `tiles`, and the Project select shows Kitchen refresh. The Project select has no "Check this: not sure" marker. The `~kitchen` text is gone from the Note | QP-1, QP-2 |
| 409 | Type `250 lunch #food ^yesterday @cash ~kit` and press Enter | The Project select stays on None and shows the "Check this: not sure" marker with the amber outline. The cursor lands on the Project select, because nothing else is in doubt | QP-2 |
| 410 | Type `250 tiles ~Kitchen_refresh`, then `250 tiles ~kitchen-refresh`, each followed by Enter | Both pre-select Kitchen refresh: capitals are ignored and a dash or underscore stands for a space. Also type `250 gift ~mom`: it pre-selects Mom's birthday (a seed project with an apostrophe), because punctuation in a project name counts as a space | QP-1, QP-2 |
| 411 | Type `250 fuel ~goa-weekend` (the name of the closed project) and press Enter | The Project select stays on None with the marker. A closed project is never proposed and its name is not in the select | QP-2 |
| 412 | Type `250 tiles ~250` and then `250 tiles ~` and press Enter each time | No project is proposed and no project marker shows. The text behaves as it did before this change: `~250` is read as an amount, and a lone `~` stays in the Note | QP-1 |
| 413 | Type `250 tiles ~kitchen ~goa` and press Enter | Kitchen refresh is selected and the Note reads `tiles ~goa`: only the first `~token` is used and the second stays in the Note | QP-3 |
| 414 | Type `250 tiles ~kitchen` and press Enter, then reload `/add` without pressing Save. Repeat, this time press Save, then open `/ledger` and `/projects` | After the reload no expense and no project change exists. After Save the Ledger row shows the project Kitchen refresh and the Projects page total for Kitchen refresh rises by 250 | QP-3 |
| 415 | Switch to Tamil and open `/add` at 390 px in light, then in dark. Check the hint under the quick-add box, then type `250 lunch #food ^yesterday @cash ~kit` and press Enter | The hint reads `Enter விசையை அழுத்தினால் கீழே உள்ள படிவம் நிரம்பும். குறியீடுகள்: #category ^date @payment +tag ~project`. The Project marker is in Tamil. Nothing is clipped and the page does not scroll sideways | QP-4 |
| 416 | Use only the keyboard: type `250 tiles ~kitchen`, press Enter, then Tab through the form to the Project select. With VoiceOver on, do the same with `~kit` | Enter fills the form and Tab reaches the Project select with a visible focus ring. With `~kit` the Project select takes the focus and VoiceOver reads the label, "Check this: not sure" and that the field is invalid | QP-2, QP-4 |

### Default tags on a bill (NS-070)

Run `just try`, then `just try-seed` on a fresh database, so the account has tags and the Internet bill already carries the default tags `office` and `reimbursable`. A bill's default tags are typed in the same Tags field as on the Add page: names separated by commas, up to 5. Mark paid only pre-fills them; it never changes the bill.

| # | Step | Expect | Covers |
|---|---|---|---|
| 417 | On `/bills`, add a bill with the tags `Home, Utilities`, then click Edit on it and open its detail page `/bills/<id>` | The Tags field sits between Note and Project, labelled "Default tags (optional)", with the hint "Mark paid fills these tags into the expense form." and your existing tags as suggestions. Edit opens with `Home, Utilities` in the field, in alphabetical order. The detail page shows one line "Tags: Home, Utilities" beside the Project line. A bill with no tags shows no Tags line; from NS-097, a Bills list row shows default tag chips in row 3 when the bill has any | BT-2, BT-3, BR-1 |
| 418 | Click **Mark paid** on the Internet bill (inline), then open `/bills/<id>/pay` for it directly, then click **Mark paid** on it from the Dashboard (Due soon) | All three forms open with `office, reimbursable` already in the Tags field. A bill without default tags opens with an empty field as before. Nothing is saved by opening the form | BT-2 |
| 419 | On the Internet bill's Mark paid form change the tags to `personal` and click Save; open `/ledger` and then Edit the Internet bill | The new expense carries only `personal`. The bill still has `office, reimbursable` in its Edit form and on its detail page, and it moved to its next due date | BT-2 |
| 420 | Add a bill with six tags, for example `a, b, c, d, e, f`, then repeat with a 31-character tag and with `bad;name` | The form stays open with the error beside the Tags field ("Use 5 tags or fewer on one expense." or the matching message), every typed value is kept, no bill is added, and `/tags` shows no new tag. Do the same on a bill's Edit form: nothing changes | BT-2 |
| 421 | Open `/tags` and delete `reimbursable`, then open the Internet bill's Edit form, its detail page and its Mark paid form | The bill no longer has `reimbursable` anywhere, its other fields and its place on `/bills` are unchanged, and Mark paid opens with only `office`. The deleted tag is not suggested | BT-3 |
| 422 | Edit the Internet bill, empty the Tags field and Save, then open Mark paid on it and its detail page | The bill has no default tags: Mark paid opens with an empty Tags field and the detail page shows no Tags line. Typing a name that is new on a bill's Edit form creates the tag only when the bill saves | BT-2 |
| 423 | On Settings, download the backup zip, unzip it into `check`, open `recurring_bills.csv`, and run `shasum -a 256 check/recurring_bills.csv`; open `manifest.json` | The header ends `project_id,tags`. A bill with default tags has their names joined by `; ` in the last cell (for example `office; reimbursable`), a bill without has an empty cell, and a deleted bill keeps its tags. A tag name starting with `=` shows a leading `'`. `manifest.json` shows `format_version` 6 and the SHA-256 in `files` matches | BT-4 |
| 424 | Switch to Tamil and open `/bills` (Add and Edit), `/bills/<id>` and the Internet bill's Mark paid form at 390 px in light, then in dark. Trigger the six tags error | The label, hint, placeholder, detail line and error are in Tamil with no English fallback. The field fits the form width, nothing is clipped, the page does not scroll sideways, and the Add and Edit forms do not repeat an element id | BT-5 |
| 425 | Use only the keyboard to Tab from Note to the Tags field on the Add and Edit forms and type. With VoiceOver on, move to the field and then trigger the six tags error | Tab reaches the field between Note and Project with a visible focus ring. VoiceOver reads the label, then the hint; after the error it also reads the error text and says the field is invalid | BT-2 |

### Duplicate an entry (NS-068)

Run `just try`, then `just try-seed` on a fresh database, so the Ledger has many rows, a row with a receipt, a Mark paid payment, an archived category and a closed project. **Duplicate** on a Ledger row opens the Add form filled in from that row. Opening it writes nothing and never changes the row; Save writes a normal new entry. The receipt, the bill link and the paid-due date are never copied.

| # | Step | Expect | Covers |
|---|---|---|---|
| 426 | On `/ledger`, click **Duplicate** on a row dated in the past that has a note, tags, a payment method, a project and a category | `/add?from=<id>` opens. The amount, note, category, payment method, tags and project are filled in as on the row, the date is today (not the row's date), and the line "Copied from an earlier expense. Check the amount and the date, then save." shows above the fields. The amount field has the cursor and its text is selected, so typing replaces it. The quick-add box is empty and does not hold the cursor. Nothing shows "Check this: not sure". Reload `/ledger` and `/tags`: nothing was added | DU-1, DU-3, DU-4 |
| 427 | On the form from row 426, type a new amount and press Save. Open `/ledger` | A new row appears with the new amount and today's date. The original row is unchanged (amount, date, note, tags, project) and has no link to the new one. The form returns to a blank Add form with no hint | DU-2, DU-3 |
| 428 | Duplicate a row that has a receipt, then Save | The form shows no receipt link and no "Remove receipt" box, and the file field is empty. After Save the new row has no Receipt chip. The original row keeps its receipt | DU-3 |
| 429 | On a bill's History (`/bills/<id>`), note the payments. On `/ledger`, Duplicate the row made by Mark paid and Save | The form has no bill field. The new row is a plain expense: it has no bill link, and the bill's History, its next due date and its payment count are unchanged | DU-3 |
| 430 | Archive a category and close a project that a row uses (on `/categories` and `/projects`), then Duplicate that row | The Category select stays on its placeholder and the Project select stays on None. The archived category and the closed project are not in the lists. No "Check this: not sure" marker shows. The other fields are filled in | DU-3, DU-5 |
| 431 | On `/ledger`, hover **Duplicate** on a row and note its address `/add?from=<id>`, then delete that row. Type the same address in the address bar. Then try `/add?from=abc` and `/add?from=` | Each opens the plain blank Add form with today's date: no hint, no error text, no data from the deleted row, and the typed id is not shown anywhere on the page. The page is not a 404 | DU-5 |
| 432 | Check that **Duplicate** shows on Ledger rows only: on `/ledger`, after Load more, after saving an Edit, after Cancel on an Edit and after Undo on a deleted row; and that it does not show on `/trash`, the Recent list on `/add`, the Dashboard Recent card, a project's page or a bill's History | The button appears in the first group of places, at the right after Edit (with Delete at the left), as text only with no icon, and in none of the second group | DU-1 |
| 433 | Switch to Tamil and open `/ledger` and a Duplicate form (`/add?from=<id>`) at 390 px in light, then in dark. Use a row with a receipt so the Receipt chip and all three row buttons show | The button reads `நகலெடு` and the hint reads `முந்தைய செலவிலிருந்து நகலெடுக்கப்பட்டது. தொகையையும் தேதியையும் சரிபார்த்துச் சேமிக்கவும்.` Edit and Duplicate sit as equal halves above full-width Delete without clipping or sideways scroll, and the hint wraps within the card. Text is readable in both themes | DU-1, DU-4, FR-UI9 |
| 434 | Use only the keyboard: Tab to **Duplicate** on a row, press Enter, then type a new amount and press Enter or Tab to Save. With VoiceOver on, Tab to the button on a row, in English and in Tamil | Duplicate has a visible focus ring and Enter opens the form with the amount selected, so the typed text replaces it. VoiceOver reads "Duplicate ₹250 Food & Dining, 4 Dec 2026" (and the Tamil equivalent), not a bare "Duplicate"; two rows with the same amount and category on different days read different dates | DU-1, DU-4, accessibility |

### Budget lines on Summary and the Dashboard (NS-063)

Run `just try`, then `just try-seed` on a fresh database. The seed gives three categories a budget (about 50%, 85% and 115% of this month's spending in each; the script prints their names and amounts). A budget line is display only: nothing blocks or alerts. A budgeted category with no spending in the month has no row on Summary, so it has no line either.

| # | Step | Expect | Covers |
|---|---|---|---|
| 435 | Open `/summary` for the current month | Under each of the three budgeted category rows (inside the same card, below the row) a small text line and a thin bar. The ~50% one reads "₹X of ₹Y · ₹Z left", the ~85% one also reads "left", and the ~115% one reads "₹X of ₹Y · ₹Z over budget" with "over budget" in words (red as well). The bars never pass full; the over one is full. Categories without a budget have no line. The existing share bar and percent on every row look as before, and clicking a row still opens `/ledger` for that month and category | CB-5, CB-7, CB-8 |
| 436 | Click the previous-month arrow on Summary | The same three categories show that month's spending against the same (current) budget; a category with no spending that month has no row and no line | CB-2, CB-5 |
| 437 | Pick a budgeted category and a month in which it has no expenses, and open `/summary` for that month | No row and no budget line for it | CB-5 |
| 438 | On `/categories` archive one budgeted category, then open `/summary` | Its row (it still has spending) shows no budget line; the other two keep theirs. Restore it and the line returns | CB-8 |
| 439 | On `/categories` set a budget equal to a category's spending this month (for example the exact figure on `/summary`), then clear it | With the exact figure the line reads "₹X of ₹X · ₹0 left" (not over budget) and the bar is full. After clearing, the line is gone | CB-5, CB-7 |
| 440 | Open `/` (Dashboard) | In the This month card, below Top categories and above "View the full month", a "Near or over budget" block lists two lines (the ~85% and ~115% categories), most used first: "Name: ₹X of ₹Y" and "Name: ₹Z over budget". Each line opens `/ledger` for this month and that category. The other cards are unchanged | CB-6, CB-7 |
| 441 | On `/categories` raise the budgets of the two listed categories so each is below 80% of this month's spending, then open `/` | No "Near or over budget" heading and no empty list; the rest of the This month card is unchanged. Set a budget so spending is exactly 80% of it and the line appears again | CB-6 |
| 442 | Switch to Tamil and open `/summary` (current and previous month) and `/` at 390 px in light, then in dark | The lines read "₹Y-இல் ₹X · ₹Z மீதம்" and "பட்ஜெட்டை விட ₹Z அதிகம்"; the heading reads "பட்ஜெட்டுக்கு அருகில் அல்லது மேல்". Text wraps within the card with no clipping or sideways scroll, the bars stay thin, and the text and the red over-budget words are readable in both themes | CB-5, CB-6, FR-UI9 |
| 443 | Use only the keyboard: Tab through `/` to the Near or over budget lines and press Enter. With VoiceOver on, move to a budget bar on `/summary` and to a Dashboard line | Each Dashboard line has a visible focus ring and Enter opens the Ledger for that category and month. VoiceOver reads each bar as "Category: ₹X of ₹Y" (Tamil: "Category: ₹Y-இல் ₹X"), and reads a Dashboard line as "View Category expenses this month in the Ledger". Over budget is stated in words in the text, not by colour alone | CB-7, accessibility |

### Same row and date with the year everywhere (NS-072)

Run `just try`, then `just try-seed` on a fresh database. From v1.9.0 every list that shows an expense with its own date shows the long form with the year (for example `12 Dec 2026`), also for the current year, and every row button's accessible label uses the same long date. This is display only: Recent keeps its order and stays a flat list, the Ledger keeps its date headings, and status messages and the Trash "Deleted on" date stay short.

| # | Step | Expect | Covers |
|---|---|---|---|
| 444 | Open `/add` and read the Recent list. Edit one row (change the note) and save, then add a new expense | Every row's date reads day, month and year (`4 Dec 2026`), also for a date in this year. The list is flat with no date headings. The row you edited or added is first, whatever its date; the order is last added or edited first, not date order | RC-1, RC-2 |
| 445 | Open `/` (Dashboard) and read the Recent card | Each row's date has the year, in the same place and style as on `/add` (first item of the muted line, then the note and payment method, separated by " · "). The card is flat, with no headings and no buttons | RC-1, RC-4 |
| 446 | Open a bill's History (`/bills/<id>`) for a bill with payments, for example Phone after `just try-seed` | Each payment row's date has the year. The due date texts above (next due, "Due <date>") stay short; the Undo payment prompt names the payment date with the year and the due date it goes back to without | RC-1 |
| 447 | Open a project's page (`/projects/<id>`) with entries, for example the open project with 8 expenses | Latest entries rows show the date with the year, same place and style as `/add` | RC-1, RC-4 |
| 448 | Open `/trash` with a deleted entry | The entry's own date has the year. The "Deleted on <date>" part has no year and reads as before | RC-1 |
| 449 | Open `/ledger`. Check the date headings and a row, then inspect or listen to the row's Edit, Duplicate and Delete labels (VoiceOver, or inspect the `aria-label` in the browser). Do the same after Edit, Cancel and Delete then Undo on a row | The headings are unchanged (they already show the year) and the row still hides its date. Each label ends with the date and year, e.g. "Edit ₹250 Food & Dining, 4 Dec 2026". The labels keep the year after every swap | RC-3 |
| 450 | On `/add`, click **Receipt** on a row that has a receipt | The dialog title reads "Receipt: <amount> <category>, <date with year>" and the image's alt text is the same. Close returns to the row | RC-3 |
| 451 | Switch to Tamil and open `/add`, `/`, a bill's History, a project page, `/trash` and `/ledger` at 390 px in light, then in dark | Dates read with the Tamil month and the year (`4 டிச 2026`). The longer date wraps inside its row without clipping or sideways scroll, in particular in the narrow Dashboard Recent card. No English text appears | RC-1, RC-4 |
| 452 | Use only the keyboard: Tab to the row buttons on `/add`, `/trash` and a bill's History. With VoiceOver on, listen to each, in English and in Tamil | Focus rings are visible and nothing else moved. VoiceOver reads each button with the amount, category and the date with the year; two rows with the same amount and category on different days still read differently | RC-3, accessibility |

### Open projects card on the Dashboard (NS-065)

Run `just try`, then `just try-seed` on a fresh database. The seed has Kitchen refresh (open, budget 60,000, about 81% used), Mom's birthday (open, no budget, one expense) and Goa weekend (closed). The card is display only and reads the same figures as the Projects page.

| # | Step | Expect | Covers |
|---|---|---|---|
| 453 | Open `/` (Dashboard) | Four cards in order: Due soon, This month, Open projects, Recent. Open projects lists "Kitchen refresh: ₹X of ₹60,000" then "Mom's birthday: ₹Y (No budget set)", and not Goa weekend. "View all projects" is below the lines | DP-1, DP-2 |
| 454 | Click each project line, then go back | Each line opens that project's page `/projects/<id>`. The visible line is the link text | DP-1 |
| 455 | Click "View all projects" | `/projects` opens | DP-1 |
| 456 | On `/projects` lower Kitchen refresh's budget below its spending (for example to 1,000), then open `/` | The line reads "Kitchen refresh: ₹X over budget" with X = spending minus budget. Spending exactly equal to the budget reads "of", not "over". The order is still Kitchen refresh first | DP-2 |
| 457 | On `/projects` give Mom's birthday a budget above its spending and add two more open projects, one with a budget used more than Kitchen refresh and one without a budget with a newer expense. Open `/` | Only three lines show: budgeted projects first, most used first, then projects without a budget, latest expense first. The fourth project is not shown | DP-2 |
| 458 | Add an open project with no expenses and no budget, close the other open projects, and open `/` | The new project shows "Name: ₹0 (No budget set)". With a budget it reads "Name: ₹0 of ₹B" | DP-2 |
| 459 | Close every open project, then open `/` | The Open projects card is gone; the other three cards are unchanged. Reopen one and the card returns | DP-3 |
| 460 | Create a project named `R<b>&D` with a budget and an expense and open `/` | The name shows as plain text `R<b>&D` in its line, without markup effects | DP-1 |
| 461 | Switch to Tamil and open `/` at 390 px in light, then in dark | Heading "திறந்த திட்டங்கள்", lines such as "Kitchen refresh: ₹60,000-இல் ₹X", "பட்ஜெட்டை விட ... அதிகம்" and "(பட்ஜெட் அமைக்கப்படவில்லை)", and "அனைத்துத் திட்டங்களையும் பார்". Long lines wrap inside the card without clipping or sideways scroll. No English text appears. Also look at 768 px and 1280 px | DP-1, DP-2 |
| 462 | Use only the keyboard: Tab through `/` to the project lines and "View all projects" and press Enter. With VoiceOver on, move to a project line | Each line and the link shows a visible focus ring. VoiceOver reads the visible line text (it starts with the project name) and "View all projects" as a link | DP-1, accessibility |

## Sticky Ledger header (NS-073)

Run `just try`, then `just try-seed` on a fresh database. From v1.9.0 the chips, the result line (range, filters, count, total) and the sort link stay under the top bar while the Ledger list scrolls. The filter card scrolls away as before. Layout only: the filters, chips, sort, total and Load more behave as before.

| # | Step | Expect | Covers |
|---|---|---|---|
| 463 | Open `/ledger`, apply a range, then a category and a tag under More filters, and scroll down a long way (use the Saved filter Office this month too) | The block with the chips, the result line and the sort link stays directly under the top bar and never goes behind it. Rows slide under it without showing through. The filter card scrolls away | SH-1 |
| 464 | Scroll to the end of the list and below it | The block ends with the list and does not stay over the footer or anything below the list | SH-1 |
| 465 | While scrolled, click the x on a chip in the block | Only that filter drops (as in row 334); the page reloads with the block still sticky | SH-1 |
| 466 | While scrolled with a tag or category filter, edit one row (change the amount) and delete another, then Undo | The total and count in the block change right away and stay in view | SH-1 |
| 467 | Search for text that matches nothing, then scroll | The block shows the result line with 0 expenses and the empty message is under it. Only one block shows | SH-1 |
| 468 | With more than 25 rows, press Load more and keep scrolling | Rows are added and there is still only one block | SH-1 |
| 469 | On a wide window add every extra filter (category, tag, project, search) and narrow the window to 768 px | The block may use several lines but never covers more than about a third of the screen height; if it is taller it scrolls inside itself | SH-3 |
| 470 | At 390 px in English and then in Tamil with a category, a tag, a project and a long search applied, look at the block and swipe it sideways | The block is one line, 3.25rem high at most, in the order result line, chips, sort link. It scrolls sideways; the sort link stays at the right end; every x can be tapped; the page itself never scrolls sideways | SH-2 |
| 471 | Scroll down 1500 px, press Tab through the first 12 row buttons and then Shift+Tab back up, at 390 px and 1280 px | The button in focus is never hidden under the top bar or the block, and its focus ring shows in full | SH-4, accessibility |
| 472 | Check rows 463 to 470 in light and in dark | The block has the page background (no see-through) and a thin line under it in both themes | SH-1 |
| 473 | Open the print preview of `/ledger` | The block is not fixed to the top and prints once, in normal flow | SH-1 |
| 474 | With VoiceOver on, open `/ledger` with chips and move through the page in English and Tamil | It reads the chips, then the result line (with the count and total), then the rows. After you edit or delete a row, the new total is announced politely | SH-1, accessibility |

### Form drafts (NS-071)

Run `just try`, then `just try-seed` on a fresh database. From v1.9.0 the Add form (with the quick-add box), the Add bill form and each Mark paid form keep what you typed in this browser while you visit other pages, until you save, press **Clear form**, press Esc or sign out. Drafts live in the browser's local storage on this device only; nothing is sent to the server, and another browser or device never sees them. Use the Tamil rows with the language set in Settings.

| # | Step | Expect | Covers |
|---|---|---|---|
| 475 | On `/add` type an amount, a note and a tag but do not save. Open `/ledger`, then come back to `/add` | The three values are back. A line above the form reads "Your unsaved entry was restored." with a **Clear form** button. The cursor did not jump to another field | FD-1, FD-5 |
| 476 | On `/add` type only `coffee 40` in the quick-add box, open `/ledger` and come back. Press Enter, then choose a category and Save. Open `/add` again | The text is back in the box with the restored line. Enter fills the form as before and the text stays in the box. After Save, the next `/add` has nothing restored | FD-4 |
| 477 | On `/add` leave the amount empty, type a note and press Save. Then enter an amount, pick a category and Save | The error shows with your note still in place. After the good Save the form is empty and a later visit to `/add` restores nothing | FD-4 |
| 478 | Type in the Add form, reload the page, press **Clear form**. Reload. Then type an amount and press the form's own **Clear** link | The form goes back to blank and the line reads "Form cleared." with **Undo**. After the reload and after **Clear**, nothing is restored | FD-4, FD-5 |
| 479 | Type an amount and a note in the amount field, press Esc. Press **Undo**. Press Esc again, then type a character. Next, on a blank Add form press Esc | Esc clears both boxes and shows "Form cleared." with **Undo**; Undo brings the values back; typing after a clear removes the Undo link. Esc on a blank form does nothing | FD-6 |
| 480 | Type `coffee 30 #fo` in the quick-add box so the category list opens and press Esc. Press Esc again | The first Esc only closes the list and the form keeps its values. The second Esc clears the form. With a confirm dialog open, Esc closes the dialog and does not clear the form | FD-6 |
| 481 | On `/bills` type a name, an amount and a note in Add bill, open `/ledger` and come back. Pick a category and a due date and Save | The typed values and the restored line are back. After Save the form is empty and a later visit restores nothing | FD-1, FD-2, FD-4 |
| 482 | After `just try-seed` open Mark paid on Internet (`/bills/<id>/pay`, then also from the `/bills` list). Change the note, the amount and the tags, leave, and come back | The note you typed is back (with the restored line). The amount, category, payment method, project, date and tags stay as the bill supplies them (tags `office, reimbursable`), even though you changed them. Open Mark paid on Phone: its form shows nothing from Internet | FD-1, FD-2 |
| 483 | Type a note in Mark paid for two different bills. Save the first | Each bill brings back its own note. Saving the first clears only its draft; the other still comes back. Save with an empty amount on the full page: the error shows and the note stays | FD-2, FD-4 |
| 484 | On `/ledger` press **Duplicate** on a row and type in the form and the quick-add box. Open `/add` | Nothing typed there is kept, and `/add` shows nothing restored. A draft you left on `/add` earlier is not shown on the Duplicate form either | FD-1, FD-2 |
| 485 | Type in the entry Edit form, the bill Edit form, Settings, Categories, Tags, Projects, a Ledger filter and the sign-in form, then leave and return | None of them is restored: no restored line, no saved values | FD-2 |
| 486 | Leave drafts on `/add` and `/bills`, then sign out from the column footer and sign in again | Neither form restores anything. Signing out removes all drafts, also those of another account used in the same browser | FD-4, CF-5 |
| 487 | Type in `/add` in one browser, then open `/add` in another browser, a private window or another device | The other one shows an empty form. Wait 30 days or ask the Operator to change the date of a draft by hand: an older draft is ignored and removed | FD-4, FD-7 |
| 488 | At 390 px in Tamil, in light and in dark, restore a draft and then press **Clear form** | The line reads "சேமிக்கப்படாத உங்கள் பதிவு மீட்டெடுக்கப்பட்டது." with "படிவத்தை அழி", then "படிவம் அழிக்கப்பட்டது." with "செயல்தவிர்". The text wraps with no clipping and the page does not scroll sideways | FD-8, T38 |
| 489 | Use only the keyboard: Tab to **Clear form** and press Enter, then Tab to **Undo** and press Enter. With VoiceOver on, restore a draft and clear it | Both buttons are reachable and show a focus ring. VoiceOver reads the restored line and the "Form cleared." line. (Announcement of a line that appears after the page loads is not checked by an automated test) | FD-5, FD-6, accessibility |
| 490 | On `/add` set the date to a past day, type an amount, go to `/ledger` and back | The amount AND the past date return, with the restored line. Leave the date at today and type only an amount: the amount returns and the date stays today. Do the same with the due date on `/bills` (Add bill) and the payment date on a Mark paid form: a changed date returns, and the bill's amount, category and tags stay as the bill supplies them | FD-1 |

### Test accounts on `just try` (NS-078)

Run `just try <ref> [port]` on a fresh ref/worktree. It starts both accounts (`test-user-0@nidhi.invalid` empty, `test-user-1@nidhi.invalid` seeded automatically after `/healthz` answers 200).

| # | Step | Expect | Covers |
|---|---|---|---|
| 491 | Run `just try <ref> [port]` on a fresh worktree and read the terminal output | Seeding runs after `/healthz` returns 200, and the banner shows both accounts (`test-user-0@nidhi.invalid` marked "empty, not seeded", `test-user-1@nidhi.invalid` marked "seeded") | TA-4, TA-5 |
| 492 | Sign in at `http://127.0.0.1:<port>/` as `test-user-0@nidhi.invalid` / `passpass`, then open Dashboard and `/ledger` | Dashboard shows the empty-account cards (no bills, no expenses this month, no recent entries) and `/ledger` has 0 entries | TA-4, TA-5 |
| 493 | Sign out, sign in as `test-user-1@nidhi.invalid` / `passpass`, then open `/ledger` and `/summary` | `/ledger` and `/summary` show the seeded entries, and Summary's Last 12 months chart has bars in several months back into the financial-year history | TA-4, TA-8 |
| 494 | While signed in as `test-user-1`, open More -> Import / Export and click "Export everything"; then sign in as `test-user-0` and export everything | `test-user-1`'s CSV contains all active seeded expenses (and none of `test-user-0`'s); `test-user-0`'s CSV has only the header (and any entry added to `test-user-0`), never `test-user-1`'s data | TA-3, TA-4 |
| 495 | Stop the server, run `just try <ref> [port]` a second time on the same ref/worktree | Output prints `already seeded: nothing written (--if-empty)` and exits the seeder cleanly; the entry count in `test-user-1` is unchanged | TA-5 |
| 496 | Press Ctrl+C in the `just try` terminal, then run `lsof -ti tcp:<port>` | The server stops cleanly and `lsof -ti tcp:<port>` prints nothing | TA-5 |
| 497 | While `just try <ref> <port>` is running, run `just try-seed <port> --force` in a second shell | `just try-seed` targets `test-user-1@nidhi.invalid` by default and seeds again because `--force` was passed | TA-5 |

### Test accounts on staging and private (NS-087)

Run by the owner on the MacBook (`staging`) and iMac (`private`). Agents never run `just deploy private` or `just test-reseed private`.

| # | Step | Expect | Covers |
|---|---|---|---|
| 498 | MacBook: run `just deploy staging` for the first time (or after clearing `env/.env` / `data/`) and read the output | `env/.env` gets `TEST_USER_EMAIL=test-user-1@nidhi.invalid` and `TEST_USER_PASSWORD=passpass`, `/healthz` answers 200, and the output prints `test account: seeded test-user-1@nidhi.invalid` | TA-6 |
| 499 | Sign in to staging (`http://127.0.0.1:8190/`) as `test-user-1@nidhi.invalid` / `passpass`, then open `/ledger`, `/summary` and `/bills` | Ledger, Summary and Bills all show the seeded test data | TA-6, TA-8 |
| 500 | Sign out of staging and sign in as the main user (`USER_EMAIL` from `env/.env`) | Empty or only the owner's own entries; none of the seeded test entries appear | TA-3, TA-6 |
| 501 | Stop staging (`Ctrl+C` or `just deploy-stop`) and run `just deploy staging` a second time | Output prints `test account: already seeded test-user-1@nidhi.invalid` and test entry counts do not double | TA-7 |
| 502 | While staging is running, add a test entry to the main user (`USER_EMAIL`), then run `just test-reseed staging`: first type a wrong word, then run again and type `staging` | The wrong word prints `Aborted. Nothing was changed.` and exits 1; typing `staging` wipes and re-seeds only `test-user-1@nidhi.invalid` (without taking a backup) and leaves the main user's entries untouched | TA-9 |
| 503 | iMac: run `just deploy private` without `TEST_USER_*` in `env/.env` | No test account is created or seeded, and step 9 prints the one-line hint pointing to `docs/process/test-accounts.md` | TA-6 |
| 504 | iMac: add `TEST_USER_EMAIL=test-user-1@nidhi.invalid` and `TEST_USER_PASSWORD=passpass` to `env/.env` and run `just deploy private`; then replace `passpass` with a real password (at least 8 characters) and run `just deploy private` again | With `passpass` the deploy refuses before stopping the app; with a real password the deploy succeeds, seeds `test-user-1@nidhi.invalid`, and signing in as `test-user-1@nidhi.invalid` works | TA-6, decision 55 |
| 505 | iMac: after the next scheduled backup, sign in as the main user (`USER_EMAIL` from `env/.env`), download the Settings backup zip, and inspect its CSVs | The Settings backup zip contains only the main user's own entries and categories, with nothing from `test-user-1@nidhi.invalid` | §9 Risks |

### Duplicate on the Add page's Recent list (NS-079)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded). From v1.10.0 the Recent list on `/add` carries the same **Duplicate** link as the Ledger.

| # | Step | Expect | Covers |
|---|---|---|---|
| 506 | Open `/add` and inspect the Recent rows, then click **Duplicate** on one | Every Recent row shows **Duplicate** at the right after Edit (with Delete at the left); clicking it opens `/add?from=<id>` with the form pre-filled (amount selected, date today), and the Recent list below still carries **Duplicate** on every row | DR-1 |
| 507 | On `/add`, add a new expense; then on the Recent list click **Edit** and **Save** on a row, and **Edit** then **Cancel** on another (also try Delete then Undo) | The new Recent row shows **Duplicate** at once (the "Saved:" banner does not); Edit then Save, Edit then Cancel, and Delete then Undo keep **Duplicate** on the row (the Undo banner has none) | DR-1 |
| 508 | Open `/` (Dashboard) and inspect the Recent card; then switch to Tamil and open `/add` at 390 px in light and dark | Dashboard Recent rows do NOT show **Duplicate**; on `/add` at 390 px in English and Tamil, Edit and Duplicate sit as equal halves above full-width Delete without clipping or sideways scroll | DR-1, DR-2 |

### Year on the Bills due dates (NS-081)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded). From v1.10.0 every bill due date, next due date and last paid date shows its 4-digit year in English and Tamil.

| # | Step | Expect | Covers |
|---|---|---|---|
| 509 | Open `/bills` and check an upcoming, a due-soon, an overdue and a paused bill row, including a bill due next January | Every row shows its due date with the 4-digit year (`Due <day> <month> <year>` / `Overdue since <day> <month> <year>`); a bill due next January shows next year | YD-1 |
| 510 | Click **Skip** on a recurring bill, read the confirmation dialog and confirm; then click **Mark paid** on a bill and save | The Skip confirmation, the Skipped status line and the Mark paid status line (including "Still overdue") all show the next due date with the 4-digit year | YD-1 |
| 511 | Open `/bills/<id>` (check the due date, Last paid, and Undo payment confirmation / status) and `/` (Dashboard Due block); then switch to Tamil and check `/bills` and `/bills/<id>` at 390 px | Both pages show the 4-digit year on due dates and Last paid (and both dates in Undo payment confirmation); at 390 px in English and Tamil the lines wrap cleanly with no sideways scroll | YD-1, YD-2 |

### Tag delete confirmation with bills (NS-076)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded). The seed puts `office` and `reimbursable` on the Internet bill and also on expenses, so add a fresh bill-only tag on `/bills` (for example on Phone) and an unused tag on `/tags` to test all four cases.

| # | Step | Expect | Covers |
|---|---|---|---|
| 512 | On `/tags`, click **Delete** on a tag used on expenses only (for example `trip`), then click **Cancel** | Confirmation dialog asks the old expense-only question (`Delete <name>? It will be removed from <n> expense(s).`), mentioning nothing about bills; Cancel keeps the tag | NS-076 |
| 513 | Give a bill a default tag used by no expense (for example add `phone-only` to Phone on `/bills`), then on `/tags` click **Delete** on it, read the dialog, confirm, and open that bill's detail page (`/bills/<id>`) | Confirmation dialog asks `Delete <name>? It will be removed from the default tags of <N> bill(s).`; after confirming, the tag is deleted and the bill's detail page no longer lists it | NS-076 |
| 514 | On `/tags`, click **Delete** on a tag used on both expenses and bills (for example `reimbursable`), read the dialog and cancel; click **Delete** on a tag used on neither expenses nor bills; then switch to Tamil and repeat checks for expenses-only, bills-only and both | The both-used tag asks the combined question (`Delete <name>? It will be removed from <n> expense(s) and from the default tags of <b> bill(s).`); the unused tag deletes without asking; in Tamil all three questions render in Tamil with no English fallback | NS-076, T39 |

### By tag table at 390 px (NS-075)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded) and add a few more tags (including a long tag name and a Tamil-script tag with lakh-sized amounts) so the month has 8+ tags.

| # | Step | Expect | Covers |
|---|---|---|---|
| 515 | Open `/summary` at 390 px in English with several long tag names | The page does not scroll sideways; tag names wrap inside the card, and counts and amounts stay readable | SR-8 |
| 516 | Switch to Tamil and check `/summary` at 390 px in light and dark, then resize to 1024 px and 1280 px | No sideways scroll in light or dark; column headings and lakh-sized amounts are readable without clipping; desktop width looks unchanged | SR-8, FR-UI9 |

### Export CSV in the Ledger result header (NS-082)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded). On a phone the Export CSV button shows only its icon; its accessible name is still "Export CSV".

| # | Step | Expect | Covers |
|---|---|---|---|
| 517 | Open `/ledger` | Export CSV is in the result line area (beside Sort), not above the filter form; it exports the filter on screen | EX-1, EX-2 |
| 518 | Change the filter (month, category, search) and export again; then pick a month with no entries and export | The file matches the filter on screen; the empty month gives a header-only file | EX-2 |
| 519 | At 390 px in English and Tamil, in light and dark, open `/ledger` with a filter chip active and scroll the list | The sticky header is still one line, Export CSV and Sort stay reachable, the page does not scroll sideways, and the header stays pinned while the list scrolls | EX-3, SH-1 to SH-4 |

### Year on the Ledger day headings (NS-080)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded). From v1.10.0 every Ledger day heading carries the entry's own year, whatever the filter.

| # | Step | Expect | Covers |
|---|---|---|---|
| 520 | Open `/ledger` with the year range This year, or a range over two years | Every day heading shows the year, for example `Sat 10 Jan 2026` | YR-1, YR-2 |
| 521 | Pick a range over 2025 and 2026 (for example From 2025-01-01 To 2026-12-31) and look for the same calendar date in both years | The same date shows as two headings with different years, in date order (newest first, or oldest first after flipping Sort) | YR-1, YR-2 |
| 522 | Switch to Tamil and open `/ledger` at 390 px in light and dark; scroll to the end of the page and click **Load more** | Headings show the year, do not wrap badly and do not scroll the page sideways; Load more keeps headings correct, with no duplicate heading for a same-day continuation | YR-3, YR-4, T40 |
### Amount filter on the Ledger (NS-083)
Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded). From v1.10.0 the Ledger **More filters** block has **Min amount** and **Max amount**, both inclusive, typed in rupees (`250`, `1,250`, `1.2k`, `99.50`). Saved filters do not keep the amount yet (NS-088).
| # | Step | Expect | Covers |
|---|---|---|---|
| 523 | Open `/ledger` and More filters: set Min 500 only; then Max 5000 only; then both; then Min = Max | Each shows the right rows and one chip with the right wording (at least, at most, a range, a range with the same amount twice); the count in "More filters (n)" counts the two fields as one | AM-1, AM-4 |
| 524 | Find an expense of exactly the Min and one of exactly the Max; also add 99.99 and 100.00 and set Min 100 | Exactly-Min and exactly-Max expenses are included; 99.99 is out and 100.00 is in | AM-1, AM-2 |
| 525 | Type `abc`, `0`, `-5`, `5,,5` in Min, then Min 900 with Max 100; repeat in Tamil | Each shows the right message beside its field (Min above Max beside Min), the field is outlined, the list is the one without the bad bound and never silently empty | AM-3 |
| 526 | With the filter on: flip Sort, pick a quick range, click Load more, click Export CSV, click the chip's x | Sort, quick range, Load more and Export CSV keep the filter; the chip's x drops both bounds; the exported file matches the list and the total | AM-4, AM-5, EX-2 |
| 527 | Delete an expense from a filtered list and press Undo; then at 390 px in English and Tamil look at the sticky header | The total and count stay right after the delete and after Undo; the header stays one line and the page does not scroll sideways | AM-4 |

### Summary by date range (NS-085)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded across the current and previous financial years). From v1.10.0 Summary has seven period presets (including Custom From and To). Scaled budgets and the range-aware chart arrive in NS-086.

| # | Step | Expect | Covers |
|---|---|---|---|
| 528 | Open `/summary` (default This month), then choose **Last month** from the **Period** dropdown | Default Summary has the form card (From, To, Filter, Reset, stepper, Period dropdown), the **Applied filter** heading with `This month · {from} to {to}`, Last 12 months chart and category budget lines; Last month applies at once with the same single-month layout | SR-1, SR-7, SR-10, SF-1, SF-4, SF-6 |
| 529 | Choose **This financial year**, **Last financial year**, **Last 12 months**, and **Last 3 months** in turn from the **Period** dropdown | Each applies at once, updates From and To, shows the preset name and long dates under **Applied filter**, greys out the stepper with an en dash, and shows period wording on the cards | SR-1, SR-2, SR-10, SF-3, SF-4, SF-6 |
| 530 | Type From and To for a multi-month span and press **Filter**; then type From and To equal to the first and last day of one calendar month and press **Filter** | Multi-month dates select **Custom** in the dropdown, grey out the stepper, and show the period view; dates equal to one calendar month keep **Custom** selected when they match no preset, activate the stepper, and bring back the single-month chart and budget lines | SR-1, SR-3, SR-10, SF-1, SF-3, SF-4, SF-6 |
| 531 | With From and To always visible, test From after To, a span over 3 years, and an empty From or To via **Filter**; repeat in Tamil | Each shows the Ledger's existing `error.range.*` message beside the fields (in Tamil too), highlights the invalid field(s), and keeps the default This month result and **Applied filter** line below | SR-4, SF-1, SF-6 |
| 532 | On a multi-month period (for example This financial year), click a category, a project and a tag row | The Ledger opens with the same `from` and `to` dates and the same total as the Summary row | SR-6, SF-7 |
| 533 | At 390 px in English and Tamil, light and dark, check the default view, This financial year, Last 12 months and a typed custom range | From and To sit side by side, **Filter** and **Reset** are equal halves, the stepper and dropdown fit cleanly, every control is at least 44 px tall, and nothing scrolls sideways | SR-1, SF-2, SF-9, FR-UI8, FR-UI9, FR-UI10 |

### Ledger filter draft (NS-084)

Run `just try` (signed in as `test-user-1@nidhi.invalid`). Plain `/ledger` restores and applies the last filter draft in the browser; any URL that already carries a filter ignores the draft and mirrors itself.

| # | Step | Expect | Covers |
|---|---|---|---|
| 534 | Set a filter (category, Min amount, a search word), go to `/add` and come back through the sidebar Ledger link; then type `abc` in **Min amount** (keeping the other filters), leave to `/add` and come back | First return applies the full filter (`/ledger?f=1&...`) with the "restored" line, matching chips and matching total; after typing `abc` in Min, leaving and returning opens `/ledger` with no error and the other filters still applied | LD-1, LD-3, LD-4 |
| 535 | Click **Clear form**, then click **Undo**, then click **Reset**, and press `Esc` in the search box | **Clear form** returns to the default This month list with "Form cleared." and **Undo**; **Undo** brings the filter back; the **Reset** link clears it for good; `Esc` in the search box does nothing | LD-1, LD-4, LD-5 |
| 536 | Open a bookmarked or shared `/ledger` link with a filter, then sign out and sign in again; check once in Tamil at 390 px | The bookmarked link always shows exactly what it says; after sign-out and sign-in nothing is restored; at 390 px in Tamil the restored bar and form wrap cleanly with no sideways scroll | LD-2, LD-4, FR-UI8, FR-UI9, FR-UI10 |

### Scaled budgets and the range chart on Summary (NS-086)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which has 21 months of seeded data and three category budgets).

| # | Step | Expect | Covers |
|---|---|---|---|
| 537 | Open `/summary` and choose **This financial year** from the **Period** dropdown | A category with a budget shows `of ₹X (budget for 12 months)` with the left or over text, and the note about scaling appears once under By category | SR-5, SF-4 |
| 538 | Apply a 20-day custom range via **Filter**, then choose **Last 3 months**, then **This financial year** | 20-day custom range shows **By day**, Last 3 months shows **By week**, This financial year shows **By month**; the headings, bar counts and hover names are right | SR-7, SF-1, SF-4 |
| 539 | Click a day bar, a week bar and a month bar | Each goes to `/summary?month=...` (full calendar month) or `/ledger?from=...&to=...` (day, week, or clipped month) for its own dates and the totals agree | SR-7, SF-7 |
| 540 | At 390 px in English and Tamil, light and dark, inspect the day, week, month charts and the default month view | No sideways scroll, chart labels do not overlap, the budget text is readable; the default month view shows the updated form card and **Applied filter** section | SR-5, SR-7, SR-10, SF-6, FR-UI8, FR-UI9, FR-UI10 |

### Saved filters carry the Min and Max amount (NS-088)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded).

| # | Step | Expect | Covers |
|---|---|---|---|
| 541 | On the Ledger set Min amount 500 and Max amount 5000, save a filter named "Mid spend" (As shown above), then change the Ledger to something else and click Apply on it | The Ledger shows the amount chip "₹500 to ₹5000" (text as the app prints it), matching rows and total; the old saved filters without an amount still apply as before | AM-7 |
| 542 | Open the saved-filters list in Tamil | Each saved filter with an amount shows the Tamil amount chip text next to its period, nothing extra for the others, no overflow at 390 px | AM-7 |
| 543 | Download Backup now, open `saved_filters.csv` and `manifest.json` | `format_version` 7 and the last two columns `min_amount_minor` and `max_amount_minor` (`50000` and `500000` for "Mid spend", empty for the others) | AM-7 |

### Settings, theme, Sign out and version in the column footer (NS-091)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded).

| # | Step | Expect | Covers |
|---|---|---|---|
| 544 | At 1280 px read the foot of the left column and the top bar | Settings, three theme icons, Sign out, then `v1.x.y · commit` in that order, pinned while a long page scrolls; the top bar shows only the toggle and the title (no initials avatar, no panel) | CF-1, CF-2, CF-6, CF-7 |
| 545 | Click Auto, Light, Dark in the icon row, reload, then press Sign out | The theme applies at once and persists, the pressed icon matches; Sign out lands on `/login` | CF-3, CF-5 |
| 546 | Switch the column to icons only (the toggle, and again at about 800 px) | Settings, one cycle button and Sign out show as icons with tooltips and the version alone; the cycle button goes Auto, Light, Dark, Auto and matches the row after you switch back | CF-4, CF-6 |
| 547 | At 390 px, English and Tamil, open the drawer on a short window | The footer is visible, the nav scrolls on its own, Settings opens `/settings`, and nothing overflows sideways | CF-1, CF-8 |

### "Your name" card on Settings (NS-092)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded).

| # | Step | Expect | Covers |
|---|---|---|---|
| 548 | On Settings set the name, then Save | The status "Name saved." shows, and the left column shows the name with the email under it and matching initials, in English and Tamil | CF-9, CF-10, CF-11 |
| 549 | Clear the field and Save | The status "Name saved." shows and the left column shows the email again with initials from the email | CF-10, CF-11 |
| 550 | Post 61 characters to the name field | The error shows beside the field and nothing changes in the left column | CF-10 |

### Four-row Trash card (NS-093)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded).

| # | Step | Expect | Covers |
|---|---|---|---|
| 551 | Open Trash with entries that have tags and without (1280 px and 768 px, light and dark) | Each card shows four rows in order: category and amount, details, project and tags (only when present), then actions with Restore at the right | TC-1, TC-3, TC-4, TC-5, TC-6 |
| 552 | At 390 px, English and Tamil (light and dark), view a card with a long note | The details wrap cleanly inside row 2, the action buttons sit in row 4 as equal halves and are at least 44 px tall, and nothing scrolls sideways | TC-2, TC-6 |
| 553 | Press Restore on cards down to the last one | Each restored card disappears with the status banner; restoring the last card shows "Trash is empty." | TC-3, TC-4 |

### Delete permanently on the Trash card (NS-094)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded).

| # | Step | Expect | Covers |
|---|---|---|---|
| 554 | Open Trash | Each card shows **Delete permanently** at the left and **Restore** at the right; the retention note reads "Items stay here until you delete them permanently." | TP-1, TP-6 |
| 555 | Press **Delete permanently** on a card and choose **Cancel**; press it again and confirm | Cancel leaves the card in Trash; confirming removes the card with the status line, and the entry is not in the Ledger, the Trash or a new backup zip | TP-2, TP-3, TP-4, TP-5, TP-7, TP-8, TP-9 |
| 556 | Delete the last card permanently and confirm | The card goes with the status line and the page shows "Trash is empty." | TP-5 |
| 557 | At 390 px in Tamil, view a Trash card | The two buttons are equal halves of the row, at least 44 px tall, and easy to tap with no sideways scroll | TP-1, TP-8 |

### Four-row Ledger and Recent card (NS-096)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded).

| # | Step | Expect | Covers |
|---|---|---|---|
| 558 | Open `/ledger` and read the four rows of a card with tags and a project (1280 px and 768 px, light and dark) | Row 1 shows category at the left and amount at the right; row 2 shows the muted details (wrapping cleanly on a long note, never sharing a line with actions); row 3 shows project and tags; row 4 shows **Delete** at the left end and **Edit** and **Duplicate** at the right end on one line | RC-1, RC-3, LR-1, LR-3, LR-6 |
| 559 | On `/ledger`, inspect an entry with a receipt (including one with only a receipt) and click **Receipt** | The **Receipt** chip sits in row 3 (after any tags, never in row 4 actions); clicking it opens the receipt viewer modal | LR-1, LR-2, LR-4 |
| 560 | At 390 px in English and Tamil (light and dark), view `/ledger` cards including long notes | **Edit** and **Duplicate** sit as equal halves on the first line of row 4 and **Delete** is full width on the line below, all at least 44 px tall; nothing clips or scrolls sideways | RC-2, LR-3, LR-6 |
| 561 | Open `/add` (Recent list), `/trash` and `/` (Dashboard Recent) | The Add page's Recent list shows the same four-row card (and Edit/Save, Delete/Undo, Duplicate and Receipt keep working); Trash (with no Receipt chip) and Dashboard Recent look as before | RC-1, LR-4, LR-5 |

### Five-row Bills card (NS-097)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded).

| # | Step | Expect | Covers |
|---|---|---|---|
| 562 | Open `/bills` and read an active recurring bill card (and an active one-time bill card) at 1280 px and 768 px, light and dark | Five rows in order: (1) name and status badge at the left, amount at the right; (2) muted details: due text, category, cycle, payment method, note (wrapping cleanly on a long note without moving buttons); (3) default project and tags only when present; (4) **Delete** at the left and filled **Mark paid** at the right; (5) small quiet buttons in order: **Skip this cycle** (recurring only, absent on one-time), **History**, **Edit**, **Pause** | RC-1, RC-3, BR-1, BR-2, BR-3, BR-6 |
| 563 | On `/bills`, inspect a paused bill and a settled one-time bill | Row 4 holds **Delete** alone at the left with no **Mark paid**; row 5 has no **Skip this cycle** and ends with **Resume** on a paused bill (with its icon and focus after Pause) or **Edit** on a settled bill | BR-2, BR-3, BR-4 |
| 564 | On `/bills`, inspect a bill with default tags and a default project (for example Internet after `just try-seed`) | Row 3 shows the project name and each default tag as a chip under the details row; bills with neither omit row 3 | BR-1, BR-5 |
| 565 | On `/bills`, use **Mark paid** (save a payment), **Skip this cycle** (cancel, then confirm), **Pause**, **Resume**, **History**, **Edit** and **Delete** (cancel, then confirm and Undo) | **Mark paid** opens the pay form inline and saves the entry while advancing the due date; **Skip** asks for confirmation and advances the due date without adding an entry; **Pause**, **Resume**, **History**, **Edit** and **Delete**/Undo work as before and update sections and cash-flow totals; Dashboard Due soon and the bill detail page are unchanged | BR-4, BR-8 |
| 566 | At 390 px in Tamil (light and dark), view `/bills` across every state including a long note and default tags plus a project | Every card keeps the same five-row layout (a long note never moves buttons); row 5 wraps cleanly; every button is at least 44 px tall and easy to tap; no sideways scroll | RC-2, BR-3, BR-6, BR-7 |

### Summary range form like the Ledger's (NS-098)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded across the current and previous financial years).

| # | Step | Expect | Covers |
|---|---|---|---|
| 567 | Open `/summary` at 1280 px and 768 px; check the form rows, enter valid dates and press **Filter**, then press **Reset** | Row 1 shows **From** and **To** always visible, beside **Filter** and **Reset** (no chips, no Custom disclosure, no Show button, no draft bar); **Filter** submits `/summary?f=1&from=..&to=..`; **Reset** returns to `/summary` (This month) | SF-1, SF-2, SF-5, SF-8 |
| 568 | Choose each of the six presets from the **Period** dropdown in turn | Each preset applies at once without pressing **Filter**; **From** and **To** update to the preset's dates; the selected option matches the applied range; **Custom** appears only when the applied dates match no preset; with JavaScript disabled the dropdown is hidden while From, To, Filter, Reset and the stepper links still work | SF-4, SF-10 |
| 569 | Use the month stepper `<` and `>` to walk back two months and forward again, then choose **This financial year** and check the form card height | On a single whole month the stepper is active (with no "Month" word in front; next disabled at current month, previous at earliest month with data). On a longer or partial range it stays visible, greyed (`aria-disabled="true"`, no links, en dash) and the form card keeps the same height | SF-2, SF-3, SF-9 |
| 570 | Below the form card, read the divider, **Applied filter** heading and range line; type new dates into **From** and **To** without pressing **Filter** | **Applied filter** shows `{preset} · {from} to {to}` (long dates with year) for a preset or `{from} to {to}` alone for a custom range; typing dates without pressing **Filter** never changes this section; pressing **Filter** updates it | SF-6, SF-7 |
| 571 | At 390 px in Tamil (light and dark), inspect `/summary` for This month, This financial year and a custom range | **From** and **To** sit side by side, **Filter** and **Reset** are equal halves, the stepper and dropdown sit cleanly on row 3 (dropdown full width below if needed), every control is at least 44 px tall, and nothing scrolls sideways | SF-1, SF-2, SF-9 |

### Compact cards and column footer (NS-099)

Run `just try` (signed in as `test-user-1@nidhi.invalid`, which is seeded).

| # | Step | Expect | Covers |
|---|---|---|---|
| 572 | At 1280 x 800 in English, use full mode and icon mode and inspect the left column below the link list | The link list does not scroll, and Settings, theme controls or cycle button, Sign out and version/footer remain visible and usable in both modes | CT-2 |
| 573 | At 1280 px and 390 px in English, open Ledger, Add Recent, Bills and Trash | Cards are compact without changing row order or action positions; card heights are recorded as measured and remain usable at both widths | CT-1, CT-3 |
| 574 | With a coarse pointer at 768 px and 390 px, inspect footer items and card buttons | The footer items stay at least 44 px tall and the card buttons are unchanged from main | CT-2, CT-3 |
| 575 | At 390 px in Tamil, open Ledger, Add Recent, Bills and Trash | Tamil text wraps cleanly, no sideways scroll appears, and row/action structure remains unchanged | CT-3 |
| 576 | Inspect the compact cards and left column in light and dark | Compact spacing and footer visibility remain correct in both themes; no overlap or unintended contrast change appears | CT-2, CT-3 |

### The next due date shown once (NS-089)

| # | Step | Expect | Covers |
|---|---|---|---|
| 577 | after just try and just try-seed, open the detail page of an overdue, a due soon, an upcoming and a paused bill, and the settled bill, in English | Under "Next due date", only the date with the year (for example "1 Jan 2027") appears; the words Due, Overdue or since do not appear, and the badge at the top shows the state | BD-1 |
| 578 | Open the same pages in Tamil at about 390 px in light and dark | Only the date appears under the label; "செலுத்த வேண்டிய தேதி:" and "முதல் தாமதம்" do not appear next to it; the badge shows the Tamil state; no sideways scroll | BD-1 |
| 579 | On /bills and on the Dashboard bills card, check recurring bill text; on a recurring bill detail page press Skip this cycle | List and Dashboard text remains "Due ..." or "Overdue since ..." (Tamil likewise); after Skip, the date under the label changes to the next bare date with no "Due" | BD-2, BD-3 |

### The calculator (NS-115)

| # | Step | Expect | Covers |
|---|---|---|---|
| 580 | Open `/add` in English and press the calculator icon button inside the **Amount** field | One calculator dialog opens with heading **Calculator**, an empty tape, the **Calculation** input focused, **Calculate**, hint text, **Add the calculation to the note** unchecked, **Clear**, **Use in amount** disabled and **Close** | CA-1, CA-2, CA-3, CA-15 |
| 581 | In the dialog, type `1240` and press Enter, then type `- 620` and press Enter, then type `+ 18%` and press Enter | Three tape lines appear in order with results `1,240.00`, `620.00` and `731.60`; the input clears and stays focused after each line | CA-15, CA-20 |
| 582 | With a result already on the tape, submit `1 +`, `1/0` and `1000000000` in turn | The three error messages appear on the tape (`Check the calculation.`, `Cannot divide by zero.`, `The result is too large.`); earlier tape lines and the previous `ans` remain; **Use in amount** stays disabled | CA-10, CA-15 |
| 583 | Calculate `1240` then `- 620`, press **Use in amount**, wait a moment and reload `/add` | The dialog closes, **Amount** holds `620.00` and receives focus, and after reloading `/add` the form draft restores `620.00` | CA-16 |
| 584 | Calculate `5 - 5` and then `5 - 10` | Both lines stay on the tape showing `0.00` with `Amount must be greater than zero.` and `-5.00` with `Amount must be positive.`; **Use in amount** stays disabled for both | CA-16 |
| 585 | With **Note** containing text, calculate `1240` then `- 620`; press **Use in amount** with the tick box off, then reopen with it on; finally put 490 characters into **Note** and press **Use in amount** with the tick box on | With the tick box off **Note** is unchanged; with it on the working (`1240 = 1240.00 ; - 620 = 620.00`) is appended after ` ; ` (or a new line in a multiline box); when the combined note would pass 500 characters the dialog stays open, shows the note-too-long message and changes neither **Amount** nor **Note** | CA-17 |
| 586 | Put a value in **Amount**, open the dialog, calculate a line, and dismiss with Esc, a click on the backdrop and **Close** in turn | **Amount** stays unchanged on all three dismissals and focus returns to the calculator icon button | CA-3 |
| 587 | Check `/expenses/<id>/edit`, inline Edit on `/ledger`, `/bills` (Add bill, Edit bill, Mark paid), `/ledger` filter (Min and Max), `/categories` budgets, `/projects` budgets and the quick-add box on `/add` | The calculator button appears on Add, Edit page, inline Edit, Add bill, Edit bill and Mark paid, and is absent on the Ledger filter, budgets and quick-add box | CA-1, CA-2 |
| 588 | Using only the keyboard: focus the calculator button on `/add`, press Enter, type a calculation, press Enter, Tab to **Use in amount** and press Enter | The dialog opens, calculates, enables **Use in amount**, inserts the result, closes and moves focus to **Amount** without using a pointer | CA-19 |
| 589 | Switch to Tamil at about 390 px width in light and dark, open the calculator from `/add` and calculate two lines; also check `/add` with JavaScript disabled | The dialog opens as a full-width bottom sheet with all Tamil labels, readable contrast in light and dark, buttons at least 44 px tall and no sideways scroll; with JavaScript disabled the calculator button is hidden | CA-2, CA-3, CA-19 |

### Touch tablet card buttons and the calculator announcement (NS-116, NS-117)

| # | Step | Expect | Covers |
|---|---|---|---|
| 590 | Open Ledger, Bills, Trash and Add Recent on a touch tablet (iPad or touch emulation, about 768 px) | Every card button (Delete, Edit, Duplicate, Mark paid, History, Skip, Pause, Restore) is about a finger high (44 px) | TB-1, TB-2 |
| 591 | Open the same pages with a mouse at about 768 px | The buttons keep the compact size they had in v1.12.0 | TB-3 |
| 592 | Check about 390 px and about 1280 px, with and without touch; check the Bills card in English and Tamil at 768 touch | No visible change at 390 px or 1280 px; the Bills card in English and Tamil at 768 touch has no sideways scroll and row 5 wraps cleanly | TB-3, TB-4 |
| 593 | Turn VoiceOver on in Safari, open the calculator on `/add`, calculate a line, press **Use in amount**, and listen | "Amount set to ..." is read after the dialog closes; if it is not read, record that | AS-1, AS-5 |
| 594 | Repeat row 593 in Tamil at about 390 px | The Tamil announcement is read after the dialog closes; if it is not read, record that | AS-1, AS-4, AS-5 |
| 595 | After **Use in amount** on `/add`, inspect the page and open `/login` signed out | Nothing new is visible on the page, the layout does not jump, and focus is in the Amount field; the sign-in page has no calculator or announcement | AS-2, AS-3, AS-5 |

### Env file beside the program and data copy before a migration (NS-111, NS-113)

| # | Step | Expect | Covers |
|---|---|---|---|
| 596 | Copy `bin/nidhi-seermai` (from `just build`) to an empty folder and run it with no environment file and no first-run variables | One plain message names `nidhi-seermai.env` and the keys to set (`USER_EMAIL`, `USER_PASSWORD`, `ADMIN_EMAIL`, `ADMIN_PASSWORD`); the program exits non-zero and nothing listens | BN-13 |
| 597 | Copy `nidhi-seermai.env.example` to `nidhi-seermai.env` beside it, set an e-mail ending in `.invalid` and a password of at least 8 characters, and start it from a different folder | It starts, you can sign in, and the data folder is created beside the program, not in the folder you started from | BN-10, BN-11, BN-12 |
| 598 | With `PORT=8099` in `nidhi-seermai.env`, start it with `PORT=8123` in the environment; then start without the environment variable | It listens on `8123` when the environment variable is set (environment wins), and on `8099` without it | BN-11 |
| 599 | Save `nidhi-seermai.env` with Windows line endings (CRLF) and a UTF-8 byte order mark | It starts and the values are used | BN-10 |
| 600 | Put a misspelt key, `export PORT=1` and a line with no `=` in `nidhi-seermai.env` | One warning per line names the key (never a value); the program still starts | BN-10 |
| 601 | Run `just run` and `just smoke` with no `nidhi-seermai.env` beside `bin/nidhi-seermai` | Both still work as before | BN-11 |
| 602 | Make a data folder with an older release (`v1.9.0`), stop it, and start this branch on the same folder | A sibling folder named like `pb_data-backup-<UTC time>-before-<migration>` appears, the app starts, and your data is there | BN-18, BN-18a, BN-18b, BN-18c |
| 603 | Start this branch on the same data folder again | No new backup folder appears | BN-18b |
| 604 | Start this branch on another `v1.9.0` data folder with `DATA_COPY=off` | No backup folder appears and the app starts | BN-18d |
| 605 | Make the parent folder read-only and start this branch on a `v1.9.0` data folder | The program refuses to start, the message names the target folder and the reason, and the data is unchanged (start `v1.9.0` on it to confirm) | BN-18c |
| 606 | Run `bash scripts/deploy-selftest.sh` and check `run/start.sh` after the next real deploy | The self-test passes and `run/start.sh` under your prod home contains `DATA_COPY=off` | BN-18d |

### Change password in Settings (NS-114)

| # | Step | Expect | Covers |
|---|---|---|---|
| 607 | Open `/settings` in English and Tamil at about 390 and 1280 px, light and dark | Settings shows the Change password card below Your name and above Language; the three fields are masked and the button is at least 44 px high on a phone | BN-19 |
| 608 | Type a wrong current password and submit | The error appears under the first field and nothing changes; sign out and in with the old password still works | BN-19a |
| 609 | Use a new password of 7 characters, then two different new passwords, then a very long one (more than 71 characters) | Each shows its own error under its own field and nothing changes | BN-19a |
| 610 | Change the password for real | You land on the sign-in page with the notice in English and in Tamil; the old password is refused and the new one works | BN-19b |
| 611 | Sign in on a second browser or private window first, then change the password in the first | The second window goes to the sign-in page on its next click | BN-19b |
| 612 | Enter five wrong current passwords in a row, then try the right password | The lockout message shows and even the right password is refused until the time shown (sign-in uses the same limit); restart the app to clear it if you do not want to wait | BN-19a |
| 613 | Start an entry on `/add` without saving, change the password, then sign in again | The draft is gone | BN-19b |
| 614 | On a `just try` Test account, change its password | Only that account changes; the Personal account's password still works | BN-19c |

### First-run and upgrade guide (NS-112)

| # | Step | Expect | Covers |
|---|---|---|---|
| 615 | Read `packaging/START-HERE.txt` on a Mac, then follow it literally with a copy of the program in a new folder (no repo, no `just`) | Every command works as written and you reach the sign-in page at `http://127.0.0.1:8090` | BN-14, BN-16, BN-17 |
| 616 | Simulate a download with `xattr -w com.apple.quarantine "0081;00000000;Safari;" <program>`, try to start it, then use the guide's unblock step (System Settings > Open Anyway on macOS 15 and later, or the `xattr -dr` command) | It starts after the unblock step; note which macOS version you used | BN-15 |
| 617 | Ask a friend (or use a Windows PC) to follow the guide on Windows: the SmartScreen steps, starting from PowerShell, signing in | Every step works cleanly; write down every place they got stuck | BN-14, BN-15, BN-16 |

### Release workflow with Mac and Windows archives (NS-110)

| # | Step | Expect | Covers |
|---|---|---|---|
| 618 | After this PR is merged, start the workflow by hand (GitHub > Actions > Release > Run workflow on `main`) | `check`, `build` and `smoke` are green for all three systems, `publish` does not run, and no Release is created or changed | BN-5, BN-6, BN-7 |
| 619 | Download the macOS archive for your Mac from that run and unpack it | One folder with the program, `LICENSE`, `NOTICE`, `THIRD-PARTY-NOTICES.txt`, `nidhi-seermai.env.example`, `START-HERE.txt` and `SOURCE.txt`; the program is executable; no `pb_data` and no env file | BN-2, BN-3 |
| 620 | Follow `START-HERE.txt` with that archive (row 615's steps) | It starts and the login page shows the version in the file name | BN-1, BN-14 |
| 621 | After the real tag (the release PR's steps), check the Actions run and the GitHub Release | The workflow starts by itself and ends green; a DRAFT pre-release Release appears with three archives, `SHA256SUMS` and the notes; `shasum -a 256` of a downloaded archive matches its `SHA256SUMS` line; `gh attestation verify <archive> --repo vteial/nidhi-seermai` succeeds | BN-1, BN-4, BN-5, BN-6 |
| 622 | Publish the draft (clear pre-release only if a Windows friend has tried it), then run `just release-verify vX.Y.Z` | It passes and reports the four assets | BN-8 |

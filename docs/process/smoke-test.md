[↑ Back to Docs Index](../README.md)

# Oorangadi — Manual Smoke Plan

> A short checklist the owner runs **on demand**: before tagging a release, and after any milestone that changes UI or money behaviour. Automated gates (`just validate`) still run on every PR; this covers what only a human eye and hand can judge.
> Not the same as `just smoke`, which is an automated health check.

## How to run

From the **main checkout** (no cd into a worktree needed):

```sh
just try <PR number|branch|main>   # fetches, creates a sibling worktree, builds, starts server
```

In a second terminal (optional — fills ~30 invented expenses so the Ledger, Load more, and Trash views have rows):

```sh
just try-seed                      # uses port 8091 by default; pass port=NNNN to match a custom port
```

When done:

```sh
just try-clean <ref>               # removes that worktree and its test database
```

The server prints a banner with the URL, credentials, worktree path, and cleanup command before starting. Ctrl+C stops it. `just try-clean` deletes the test database (`pb_data`) along with the worktree.

Report back with "all fine" or the failing row numbers (a screenshot helps for visual rows).

## Test accounts

These credentials are **fake, invented, and committed intentionally** in `.env.smoke`. They work only on `127.0.0.1` (port 8091 by default) and must never be used for real data.

| Account | Email | Password | Port |
|---------|-------|----------|------|
| App user | `user@example.invalid` | `smoke-user-pass-1` | 8091 |
| Admin (PocketBase `/_/`) | `admin@example.invalid` | `smoke-admin-pass-1` | 8091 |

`just try-seed` fills about 30 invented expenses spread over three months (current + previous two), including entries that exercise Load more (>25 in one month), lakh-sized amounts, unicode notes, and notes containing `%` and `_`. Three entries are soft-deleted so the Trash view has rows.

## Rules for this file

- Keep it short: about 25 rows at most. Each row takes seconds.
- Every PR that changes behaviour adds or edits its rows in the same PR. Remove rows that no longer apply.
- A row names the step, the expected result and the requirement it covers.
- Rows marked **(M#)** appear once that milestone has merged.

## Checks

### Access and shell (M1, M2b-1)

| # | Step | Expect | Covers |
|---|---|---|---|
| 1 | Open `/` signed out | Redirects to the login page | FR-21 |
| 2 | Sign in with a wrong password | Stays on login, clear message, no sign-in | FR-21 |
| 3 | Sign in with the app user | Lands on Add; nav shows Add, Ledger, Summary, More | FR-21, FR-UI10 |
| 4 | More menu | Settings and Sign out are readable and work | FR-UI10 |
| 5 | Settings: switch theme Auto, Light, Dark; reload | Applies at once and persists | FR-UI9 |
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
| 14 | Filter `/ledger` by month, category, and note search | Matching rows update, "Total this filter" matches sum of filtered rows; no-match shows empty state | FR-10, FR-11, FR-13 |
| 15 | With >25 entries in a month, check `/ledger` and click Load more | First 25 shown while total covers all entries; Load more appends remaining rows then disappears | FR-9, FR-13 |
| 16 | Narrow `/add` and `/ledger` to ~390px in light and dark themes | Filters stack cleanly, amounts stay right-aligned, no sideways scroll | FR-UI9, FR-UI10 |

### Later milestones (rows are added by their PRs)

- Summary totals, trash view and restore (M3).
- Quick-add parsing (M4).
- Receipts (M5).
- CSV export/import and backup zip (M6).
- Tamil UI (M7a).

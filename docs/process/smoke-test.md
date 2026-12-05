[↑ Back to Docs Index](../README.md)

# Oorangadi — Manual Smoke Plan

> A short checklist the owner runs **on demand**: before tagging a release, and after any milestone that changes UI or money behaviour. Automated gates (`just validate`) still run on every PR; this covers what only a human eye and hand can judge.
> Not the same as `just smoke`, which is an automated health check.

## How to run

```
git fetch origin
git worktree add ../oorangadi-smoke origin/main     # or origin/<branch> to test a PR
cd ../oorangadi-smoke
just setup        # first time only; creates .env from .env.example
just run          # http://127.0.0.1:8090/
```

Sign in with `USER_EMAIL` / `USER_PASSWORD` from the worktree's `.env`. Admin UI: `/_/` with `ADMIN_*`. When finished: stop the server (Ctrl+C), then `git worktree remove --force ../oorangadi-smoke`.

Report back with "all fine" or the failing row numbers (a screenshot helps for visual rows).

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

### Later milestones (rows are added by their PRs)

- Add and edit expenses, amounts and categories (M2b-2).
- Ledger filters and paging, summary totals, trash and restore (M3).
- Quick-add parsing (M4).
- Receipts (M5).
- CSV export/import and backup zip (M6).
- Tamil UI (M7a).

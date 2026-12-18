[↑ Back to Docs Index](../README.md)

# Nidhi Seermai v1.10.0 — Refine and test accounts (requirements, draft)

> Path: `docs/product/V1X-REFINE.md` · Last verified: 2026-12-17
>
> Status: **owner direction of 2026-12-17** (spec decisions 54 and 55). The owner used v1.9.0 on the iMac and sent seven feedback items and a request for two seeded test accounts. Every choice below was confirmed by the owner one question at a time. Items marked **PROPOSED** are the Operator's defaults; the owner approves them by merging this docs PR or names the ones to change.

## 1. Goal

Fix what the owner found while using v1.9.0, add the two features the owner asked for (an amount filter on the Ledger, a date range on Summary), and give the owner two test accounts so a PR, staging and private can each be tried with and without seeded data.

All of it ships in one release, `v1.10.0`, with no v1.9.1 patch (owner choice, 2026-12-17), so the owner can exercise every item in order.

## 2. Non-goals

- NS-074 (relation ownership checks) stays in v2.0.0.
- No in-app restore, no encrypted backups, no `hx-boost`; those are the v2.0.0 outline.
- No second real user and no sharing between accounts. The test account is a separate account, not a second login on the owner's ledger.
- No automatic data refresh on deploy (TA-9).

## 3. Functional requirements

### 3.1 Test accounts (NS-077, NS-078, NS-087)

The app has one account today. `internal/seed/seed.go` creates the "Personal" account and one app user from `USER_EMAIL` and `USER_PASSWORD`, only while no user exists. A second login in that account would share the owner's data, so the test user gets **its own account**. Every query is already scoped by `account`, and the NS-067 test covers a second account.

| Id | Requirement |
|---|---|
| TA-1 | Two optional environment keys, `TEST_USER_EMAIL` and `TEST_USER_PASSWORD`. When both are set, startup idempotently ensures a separate account named "Test", its app user and its default categories. When either is unset, nothing happens. Passwords need 8 characters or more, as for `USER_PASSWORD`. |
| TA-2 | The Test account has its own `type`, so `ensurePersonalAccount` (first account of type `personal`) and every other lookup of "the" personal account keep returning the owner's account. **PROPOSED:** type `test`; the Executor confirms the select values in the `accounts` migration and adds one if needed (the only possible schema change in this release). |
| TA-3 | The startup code never reads, writes or deletes anything outside the Test account. A test proves that signing in as the Test user shows none of the Personal account's data, and the reverse. |
| TA-4 | Accounts and emails, all `.invalid` (decision 55): `just try` creates `test-user-0@nidhi.invalid` (the main user, **not seeded**) and `test-user-1@nidhi.invalid` (the Test account, **seeded**). `.env.smoke` replaces `user@example.invalid` with `test-user-0@nidhi.invalid`. |
| TA-5 | `just try` seeds `test-user-1` automatically after the server answers `/healthz`, by running `scripts/smoke-seed.py` with `--user-email` and `--user-password`. It never seeds `test-user-0`. `just try-seed` keeps working by hand, and now defaults to `test-user-1`. |
| TA-6 | Staging and private: `vteial@gmail.com` is the main user, created from `env/.env` as today and **not seeded**. `test-user-1@nidhi.invalid` is created from `TEST_USER_EMAIL` and `TEST_USER_PASSWORD` in `env/.env` and seeded after the deploy's health check. Staging uses the password `passpass`. Private takes the password from `env/.env` (never committed, mode 600); the private deploy skips the test account when the keys are absent. |
| TA-7 | The deploy seeding treats "this account already has entries" as **skip, not error**, so a redeploy never changes the test data and never fails. |
| TA-8 | The seed covers at least one full financial year (April to March) of invented data, so the Summary range (SR-1 to SR-6) has months to show. Dates are relative to the day the seed runs. |
| TA-9 | A command `just test-reseed <staging\|private>` wipes **only** the Test account's ledger data and seeds it again. It asks for a typed confirmation (the target name), refuses on the wrong machine like `deploy`, and prints the account email it will touch. It never runs as part of a deploy. Agents never run it against private; they test it with `NIDHI_SEERMAI_PROD_HOME` set to a temp folder and `--dry-run` or `scripts/deploy-selftest.sh`. |
| TA-10 | The test account appears in `docs/process/test-accounts.md` (table of what is created where), `docs/process/deploy.md` and the smoke plan's first rows. Smoke rows that name `user@example.invalid` are updated in the same PR. |

### 3.2 Duplicate on the Recent list (NS-079)

Today Duplicate shows on Ledger rows only (`ShowDuplicate` is set by `onLedgerPage`). The owner wants it on the Add page's Recent list, where repeat entries start.

| Id | Requirement |
|---|---|
| DR-1 | Each row in Add's Recent list gets the same Duplicate link as a Ledger row, to `/add?from=<id>`, with the same accessible label. No new behaviour on the target page. |
| DR-2 | The Dashboard's Recent list is left as it is unless the owner asks (**PROPOSED**). |
| DR-3 | No new string, no migration. |

### 3.3 Year on the Ledger day headings (NS-080)

Spec decision 53 (RC-1 to RC-4) made every row that shows its own date carry the year. The owner reported (screenshot, 2026-12-17) that the Ledger list shows "Sat 10 Jan" with no year, and asked what happens with a range from 2025 to 2026.

**Cause (confirmed in code).** The Ledger groups rows under a day heading built by `formatDateHeading` (`internal/ui/expenses.go`) from the `date.heading` string, `{weekday} {day} {month}`, in `en.json` and `ta.json`. The rows have no date of their own, so decision 53 never reached the headings. Over a range that crosses a year boundary the list shows the same heading twice (for example "Sat 10 Jan" for 2025 and for 2026) with nothing to tell them apart.

| Id | Requirement |
|---|---|
| YR-1 | The day heading **always** shows the year, for example "Sat 10 Jan 2026" (owner choice, 2026-12-17), in every view: any range, This month, Load more rows. The format never depends on the filter. |
| YR-2 | The year comes from the entry's own date (`occurred_on`), not from the filter, and in Tamil the year follows the same position the Tamil date strings already use. `date.heading` gains a `{year}` parameter in `en.json` and `ta.json`; the Tamil wording is part of batch T40. |
| YR-3 | A test builds a list over 2025 and 2026 and checks that each heading carries its own year, in English and Tamil. |
| YR-4 | At 390 px the heading stays on one line or wraps without overflowing the page, in English and in Tamil. The owner checks it by eye. |

### 3.4 Year on the next due date in Bills (NS-081)

| Id | Requirement |
|---|---|
| YD-1 | The next due date shows with the year wherever Bills shows it: the list, the overdue and due-soon blocks, the detail page. The code uses `formatDateShort` at `internal/ui/bills.go` for the next due date today; it changes to the long format. |
| YD-2 | No new string. |

### 3.5 Tag delete text (NS-076)

As recorded in the backlog: the `/tags` delete confirmation also mentions removal from every bill's default tags. Tamil batch T39.

### 3.6 Export CSV in the results header (NS-082)

| Id | Requirement |
|---|---|
| EX-1 | The Export CSV button moves from the top of the filter form to the Ledger's result header, next to the result line. |
| EX-2 | It still exports exactly the current filter (`ExportURL`), including the amount filter once NS-083 lands. |
| EX-3 | Layout only; no string, no migration. On a phone the header stays one compact line (SH-1 to SH-4 from decision 53). The owner checks it by eye. |

### 3.7 Amount filter on the Ledger (NS-083)

There is no amount filter today. The date range already uses `from` and `to`.

| Id | Requirement |
|---|---|
| AM-1 | Two optional fields, **Min amount** and **Max amount**, both inclusive. One field gives "greater than or equal" or "less than or equal"; both give a range. Query parameters `min` and `max`. |
| AM-2 | The owner types rupees, as in the Add form. The server converts to paise with the money package and compares `amount_minor` as integers. No floats anywhere. The query stays scoped by `account`. |
| AM-3 | A Min greater than Max, or a value that is not a valid amount, shows a validation message beside the field and does not run the query as an empty result. |
| AM-4 | The filter appears as a chip in the applied-filter line and sticky header (NS-073), is carried by the Export CSV link, and is passed on by the Summary drill-down links (SR-6). |
| AM-5 | Load more keeps the filter (the cursor already carries the other filters). |
| AM-6 | Tamil batch T40 (labels, chip text, the two validation messages). The owner approves each string before the build. |
| AM-7 | **Saved filters carry the amount (NS-088, a separate PR after NS-083).** A saved filter stores the optional Min and Max (integer paise) and applies them; the saved-filters list shows them with the T40 chip wording. This needs two optional number fields on `saved_filters` (a migration) and a new backup format (7) that adds the two columns to `saved_filters.csv`. **As built (NS-088, #216, v1.10.0, decision 59):** a saved amount is greater than 0 and at most `money.MaxMinor`, and a Min above the Max saves no amount at all; a bound that does not parse is dropped without an error, so a valid Max beside an invalid Min saves the Max only. Earlier saved filters have no amount and apply as before. `saved_filters.csv` still has no `project` column (NS-090, not scheduled). No new string was needed. |

### 3.8 Ledger filter draft (NS-084)

Decision 52 (FD-1 to FD-8) keeps unsaved values only in the Add, Add bill and Mark paid forms. The Ledger filter form has no `data-draft`, which is why the owner sees the values lost while paging.

| Id | Requirement |
|---|---|
| LD-1 | The Ledger filter form keeps its values per browser, using the same draft mechanism, restore line, Clear form button and undo as the covered forms, and a draft name of its own. |
| LD-2 | **The URL is the source of truth.** A draft is applied **only** when `/ledger` is opened with no filter in the URL. A link with any filter (a bookmark, a saved filter, a Summary drill-down, Load more) always shows exactly what it says, and never reads the draft. |
| LD-3 | The draft covers every filter field, including Min amount and Max amount (AM-1), which is why NS-084 builds after NS-083. |
| LD-4 | Applying the filter (the form submit) keeps the draft; Clear form and sign-out remove it, as in FD-5. |
| LD-5 | Reuses the existing draft strings; any new string joins T40. |

### 3.9 Summary by date range (NS-075, NS-085, NS-086)

Summary shows one month through a stepper and a trend chart of the last 12 months. The owner wants it redefined by a date range.

| Id | Requirement |
|---|---|
| SR-1 | A From and To control with presets: This month, Last month, Last 3 months, This financial year (April to March), Last financial year, Last 12 months, Custom. The default stays **This month** (**PROPOSED**), so the page opens as it does today. **Amended by decision 63 (v1.11.0): From and To are always visible with Filter and Reset, the stepper and a period dropdown replace the chips and the Custom disclosure, and an "Applied filter" heading starts the results (`V1X-SUMMARY-FORM.md`).** |
| SR-2 | Total, the category rows, By project and By tag all follow the range and still add up to the total. |
| SR-3 | The range is in the URL (`from`, `to`, with a `range=<preset>` hint), so it can be bookmarked and shared. The old `month=` link keeps working and means that month's first to last day. |
| SR-4 | A From after To, a missing or invalid date, or a range over **3 years** shows the Ledger's existing validation messages (`error.range.*`, including "A date range can be at most 3 years.") and keeps the previous result. The cap is the same as the Ledger's (owner decision 2026-12-17, decision 57); no new string. |
| SR-5 | **Budgets scale by the months in the range** (decision 54). The budget line shows spend against the monthly budget multiplied by the number of calendar months the range touches, labelled "Budget for N months". A partly covered month counts as a whole month; a budget has no history, so it applies to the whole range. A single month looks exactly as it does today. |
| SR-6 | A category, project or tag row links to the Ledger with the same `from` and `to`, so the drill-down matches the page. Once NS-083 has landed it also passes `min` and `max` when they are set. |
| SR-7 | **A single-month view keeps today's chart** (owner decision 2026-12-17, decision 57): the Last 12 months bars ending with the selected month, each bar linking to that month, and the month stepper. Every **other period** shows a chart grouped by day when it is at most 31 days, by week (Monday to Sunday) up to 6 months, and by month beyond that (cut-offs **PROPOSED**). A month bar links to the Summary for that month; a day or week bar links to the Ledger for that day or week (**PROPOSED**). It uses the existing chart partial and stays a text-first, accessible chart with a hidden table. |
| SR-8 | NS-075 (By tag overflows sideways at 390 px) is fixed first, on its own, because the same table is in the range work. CSS only, no string. |
| SR-9 | Tamil batch T41 (23 rows, drafted 2026-12-17: presets, period wording, scaled budgets, the range chart; proposed term G89, financial year = நிதியாண்டு). The range errors are the Ledger's approved strings. The owner approves each string before the build. |
| SR-10 | **A single-month view** is a period that is exactly one calendar month: This month, Last month, a `month=` link, or Custom dates that are the first and last day of one month. It shows the month stepper, the Last 12 months chart (SR-7) and the one-month wording. Any other period replaces the stepper with the period text ("{from} to {to}", long dates) under the label Period, uses the period wording of T41 and, for budgets, SR-5. |

## 4. Pages

| Page | Change | Release |
|---|---|---|
| `/add` | Duplicate on Recent | v1.10.0 |
| `/ledger` | year on the day headings, Export CSV in the result header, Min and Max amount, filter draft | v1.10.0 |
| `/bills`, `/bills/<id>` | next due date with the year | v1.10.0 |
| `/tags` | delete text | v1.10.0 |
| `/summary` | date range and presets, scaled budgets, range-aware chart, By tag overflow fix | v1.10.0 |
| deploy and `just` recipes | test accounts, seeding, `test-reseed` | v1.10.0 |

## 5. Data model

The release has two migrations: a new `type` value for the Test account (TA-2, NS-077) and, in NS-088 only, two optional number fields (`min_amount_minor`, `max_amount_minor`) on `saved_filters`, with backup format 7 (AM-7). The Test account type did not change the backup format; format 7 comes from NS-088 alone. A backup taken on a machine with a Test account contains the Test account's data (see Risks).

## 6. Other requirements

- Money stays integer paise; the amount filter and the budget scaling use integers only (decision 54).
- Every query stays scoped by `account`. The amount filter and the Summary range add no cross-account path, and each PR adds a case to the NS-067 style test where it touches a query.
- The app still works with `AI_MODE=none`.
- UI changes need the owner's local check (`just run`, or `just try <PR>` with the new accounts).
- Test emails use `.invalid` (decision 55), enforced by `just validate`.

## 7. Milestones (proposed; one item = one branch = one PR)

| Id | Item | Depends on |
|---|---|---|
| S0 | This document, spec decisions 54 and 55, `docs/process/test-accounts.md`, backlog and build-plan rows; the owner approves | owner |
| NS-077 | Test account at startup (TA-1 to TA-3), tests | S0 |
| NS-078 | The try side: `.env.smoke`, `just try` starts both accounts and seeds `test-user-1`, `just try-seed` defaults to it, `smoke-seed.py` gains `--if-empty` and a financial-year history (TA-4, TA-5, TA-8), smoke rows and the try docs (TA-10, try part) | NS-077 |
| NS-087 | The deploy side: `deploy.sh` passes `TEST_USER_*` and seeds `test-user-1` after the health check on staging and private (TA-6, TA-7), `just test-reseed` (TA-9), `deploy-selftest.sh` cases, deploy docs (TA-10, deploy part) | NS-078 |
| NS-079 | Duplicate on Recent (DR-1 to DR-3) | S0 |
| NS-080 | Year on the Ledger day headings (YR-1 to YR-4) | T40 |
| NS-081 | Year on the next due date (YD-1, YD-2) | S0 |
| T39 | Tamil batch for the tag delete text | S0 |
| NS-076 | Tag delete text | T39 |
| NS-082 | Export CSV in the result header (EX-1 to EX-3) | S0 |
| T40 | Tamil batch for the amount filter and the `date.heading` string with the year | S0 |
| NS-083 | Amount filter (AM-1 to AM-6) | NS-082, T40 |
| NS-084 | Ledger filter draft (LD-1 to LD-5) | NS-083 |
| NS-088 | Saved filters carry the Min and Max amount: migration, backup format 7, saved-filters list and apply (AM-7) | NS-083 |
| NS-075 | By tag table overflow (SR-8) | S0 |
| T41 | Tamil batch for the Summary range | S0 |
| NS-085 | Summary date range, presets, range-aware cards, drill-down links (SR-1 to SR-4, SR-6) | NS-075, NS-083, T41 |
| NS-086 | Scaled budgets and the range-aware chart (SR-5, SR-7) | NS-085 |
| P10 | `v1.10.0` release (the steps in `docs/process/release.md`); the owner tags and deploys | all above |

Merge order and parallel work:

- NS-077 merges before NS-078, and NS-078 before NS-087 (NS-087 uses the `--if-empty` flag and the history seed from NS-078). The split is spec decision 56: `deploy.sh` is the one script agents cannot run against private, so its change gets its own review. NS-079, NS-080, NS-081, NS-076 and NS-075 touch different files and may build in parallel with them.
- NS-082, NS-083 and NS-084 all edit the Ledger filter form and `ExportURL`, so they merge **one at a time, in that order**. NS-088 edits the saved-filter code and the backup, and merges after NS-083 (before or after NS-084, but one at a time with it).
- NS-075, NS-085 and NS-086 all edit the Summary template, so they merge one at a time, in that order.
- While the release tag is pending, nothing merges to `main`.

## 8. Definition of Done (each milestone)

`just gates` and `just validate` pass; the PR body carries the full report (files by area, each deliverable with its check, tests, validate tail, screenshots, not verified, deviations); the Operator reviews READY in a clean worktree; for UI changes the owner replies "all fine" after a local check; the PR adds or edits its rows in `docs/process/smoke-test.md`; the PR ticks its milestone in `docs/process/build-plan.md`.

## 9. Risks

- **Test data on the private machine.** The Test account lives in the same PocketBase database as the owner's real ledger. Its entries are in every whole-database copy: the verified copy each deploy takes, PocketBase's scheduled backups and the offsite iCloud copy. They are not in the Settings backup zip, which `internal/ledger/backup.go` scopes to the signed-in account (every query filters on `account`), so the owner's own zip never carries test data. They are invented, but they are there. Mitigation: the key is optional on private and omitted until the owner wants it; the password comes from `env/.env`; `just test-reseed` only ever touches the Test account.
- **A weak password on a real machine.** `passpass` is allowed on `just try` and staging only (decision 55). On private the password is in `env/.env`.
- **Stale seed data.** The seed dates are relative to the day it ran and do not refresh on a redeploy (TA-7). The owner uses `just test-reseed` when the data feels old.
- **Summary range changes a page the owner uses daily.** The default stays This month, `month=` links keep working, and the page is built in two PRs (NS-085, NS-086), each reviewed on its own.
- **Heading width.** The year makes the Ledger day heading longer, most of all in Tamil on a phone (YR-4).
- **Account type change.** A new `type` value is the only possible schema change. The Executor must show that no lookup of the personal account sees the Test account (TA-3).

## 10. Decisions (owner, 2026-12-17)

Recorded as spec decisions 54 and 55 in `V1-REQUIREMENTS.md` section 11.

---

*This document is a draft until the owner merges the docs PR that adds it.*

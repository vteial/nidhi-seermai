[↑ Back to Docs Index](../README.md)

# Nidhi Seermai — Compact cards, the due date wording and test hygiene (released in v1.12.0)

**Status:** built and released in `v1.12.0` (NS-099 as #251, NS-089 as #255, NS-095 as #249); requirements for `v1.12.0`, with `V1X-CALCULATOR.md`. Three small items from the backlog, written up so each can be briefed. Recorded in spec decision 69. No migration, no backup format change, no new string and no new icon in these three items (the calculator's strings are batch T45 in `V1X-CALCULATOR.md`).

## 1. Items

| Id | Item | Depends on |
|---|---|---|
| NS-099 | Trim card spacing and the left column footer height (CT-1 to CT-6) | S0 |
| NS-089 | The bill detail page shows the next due date once (BD-1 to BD-3) | S0 |
| NS-095 | Test hygiene: a flaky test and a missing assertion (TH-1, TH-2) | S0 |

NS-099 edits `app.css` and the smoke plan, so it merges first. NS-089 and NS-095 touch Go templates and tests only and can follow in any order. The calculator items (NS-100, NS-115) come after them; NS-115 also edits `app.css`.

## 2. NS-099, trim card spacing and footer height

**Found:** after NS-096 and NS-097 the Ledger plain card grew from 97 to 133 px at 1280 and from 116 to 178 px at 390; the Bills card from 139 to 178 px at 1280 and from 178 to 251 px at 390 (English). The left column footer (NS-091) is about 178 px tall, so the menu scrolls on a screen about 800 px high. These numbers are from the Operator's measurement on 2026-12-18; the build repeats them before changing anything.

- **CT-1 (MUST)** First step of the PR: measure the **before** values with a throwaway Chromium at 1280 and 390 px, English, light, for the Ledger plain card, the Ledger card with a Receipt chip and tags, the Bills card, the Trash card, and the left column footer height, and at 1280 x 800 whether the left column scrolls. The numbers go in the PR body in a table with an **after** column.
- **CT-2 (MUST)** Desktop footer: the footer items shrink from 52 px to about 40 px (a pointer target, not a finger one) so the whole column, links and footer, fits at **1280 x 800 in full mode without its own scroll** (the footer about 140 px or less). In the icon mode the footer still fits. On a phone the drawer keeps its 44 px targets.
- **CT-3 (MUST)** Card spacing: the gaps between a card's rows and the card padding are reduced on desktop (at 768 px and wider) so the Ledger plain card at 1280 comes back near its `v1.10.0` height. **Proposed target:** 110 px or less (it was 97 before and 133 now), the Bills card 150 px or less. The Executor reports the achieved numbers; the owner decides at the local check whether they are enough.
- **CT-4 (MUST)** On a phone (under 640 px) every button stays **at least 44 px high** and keeps its meaning; only gaps and padding between rows may shrink. The measured phone numbers are reported but have no target.
- **CT-5 (MUST)** The card structure of decisions 61 and 62 does not change: the same rows in the same order, Delete at the left and the main action at the right, no new menu. The Bills "More" menu was rejected in decision 62; it is reopened **only** if the owner says at the local check that trimming is not enough.
- **CT-6 (MUST)** Display only: no change to a Go file, a template's text or a string. Checked at 1280, 768 and 390 px, English and Tamil, light and dark, with no sideways scroll, and the Parchment drift check passes. Smoke rows are added or edited in the same PR (`docs/process/smoke-test.md`).

## 3. NS-089, the next due date once

**Found** in the NS-081 review: the bill detail page puts the row text under the label, so English reads "Next due date: Due 1 Jan 2027" and the Tamil repeats the phrase the same way. The cause is in `internal/ui/bills.go`: `toBillRowView` builds `DueText` with `bills.due_on` ("Due {date}"), `bills.overdue_since` or `bills.due_on` again for paused and settled bills, and `partials/bill_detail.html` prints `DueText` under the label `bills.due_date_label`.

- **BD-1 (MUST)** The detail page prints **only the date** (the long form with the year that `formatDateLong` already gives, for example `1 Jan 2027`) under the label **Next due date**. The bill's state ("Overdue", "Due soon", "Paused", "Settled") stays in the badge at the top of the page, so nothing the page said is lost.
- **BD-2 (MUST)** The row view gets one new field with the long date (for example `DueDateText`); `DueText` and the Bills list, the overdue and due-soon blocks and the Dashboard are unchanged. **No string changes**: `bills.due_date_label`, `bills.due_on` and `bills.overdue_since` keep their approved English and Tamil. This is why NS-089 has no Tamil batch. (The other way to fix it, changing the label, would need a changed English and Tamil row.)
- **BD-3 (MUST)** Tests: the detail page for an upcoming, due soon, overdue, paused and settled bill shows the bare date in English and in Tamil and does not contain the words "Due" or "செலுத்த வேண்டிய தேதி:" next to the date; the list page still shows `bills.due_on` text.

## 4. NS-095, test hygiene

**Found** in the NS-091 and NS-093 reviews:

- **TH-1 (MUST)** `TestDuplicateInvalidSourcesGiveBlankForm` fails when a random record id in the page (the draft scope is the account id) happens to contain `555`, because the test forbids that text anywhere in the body. The test looks only at the form's field values instead. It is proven by a synthetic test that feeds the amount-input check ids containing `555` and `777` (it must pass) and an amount of `555.00` or `777.00` (it must fail), plus `go test -count=20` on the real test; running the whole app 1,000 times is not practical.
- **TH-2 (MUST)** The NS-093 review asked for an assertion that the Trash card's details row has the `muted` class; add it.
- No product code changes, no template change, no string.

## 5. Definition of Done for the three items

`just validate` or the four gates pass in CI; each PR body has the numbered deliverables, the files by area, the test list, the validate tail, the before and after table (NS-099), and what was not verified. The owner's local check (`just try`) is required for NS-099 and NS-089 (UI), and the smoke rows for both are added in the same PRs.

[↑ Back to Docs Index](../README.md)

# Nidhi Seermai v1.8.0 — Projects (requirements, draft)

> Path: `docs/product/V1X-PROJECTS.md` · Last verified: 2026-12-13
>
> Status: **owner request of 2026-12-13** (spec decision 49). Items marked **PROPOSED** are the Operator's defaults; the owner approves them by merging this docs PR or names the ones to change. This is the first of three planned releases: v1.8.0 Projects (this document), v1.9.0 insight and fast capture, v2.0.0 trust and durability (section 9 lists them; they are not requirements yet).

## 1. Goal

Let the owner group expenses into a bounded effort (a renovation, a wedding, a laptop purchase) and see that effort as a whole: how much was spent, how much of the budget is left, and what the money went to by category. A category says what was bought, a tag says what else is true about it, and a project says which bigger effort it belongs to.

| | Category | Tag | Project |
|---|---|---|---|
| Per expense | exactly 1 | 0 to 5 | 0 or 1 |
| Meaning | type of spend | a label or flag | a larger effort |
| Own data | name, archived | name | name, dates, budget, status |
| Totals add up | yes | no, an entry counts once per tag | yes, an entry is in one project |

## 2. Non-goals

- No change to money handling. Amounts stay integer paise (`amount_minor`); the budget is paise too. No floats.
- No change to the Trash rules: the Trash keeps an entry's project like it keeps its tags and category.
- No project hierarchy, sub-projects, colours, icons or ordering.
- No per-project members, sharing or permissions. The app is single-account.
- No quick-add token for projects and no project in the CSV import preview rules beyond TG-11's pattern (v1.9.0 adds the token).
- No new colours (the Parchment drift check stays). No new framework, no `hx-boost`. No change to `scripts/` or `docs/process/deploy.md`.
- No invented Tamil: every new string is a batch the owner approves (T32 and, for the small items, T33).

## 3. Functional requirements

### 3.1 Projects

- **PJ-1 (MUST)** A project belongs to an account and has: a name, an optional start date, an optional end date, an optional budget in paise, and a status, **Open** or **Closed**. The name is trimmed, 1 to 60 characters, may not contain control characters, and is unique per account ignoring capitals (`foldName`, as for categories and tags).
- **PJ-2 (MUST)** Dates are informational. An entry dated outside a project's dates is still allowed; nothing is blocked or warned about it. A start date after the end date is a validation error.
- **PJ-3 (MUST, PROPOSED)** One overall budget per project, optional. Budget entry uses the same rupee input and validation as an expense amount (`internal/money`), greater than 0 and within the existing amount limit. No budget per category inside a project (a v1.9.0 question).
- **PJ-4 (MUST)** Close and Reopen change the status only. A closed project keeps all its entries and stays visible on the Projects page and on the Ledger filter.
- **PJ-5 (MUST)** Delete is allowed only for a project that no entry (including trashed ones) and no bill uses. Otherwise the page says it is in use and offers Close instead, the same way Categories offers Archive. Delete asks for the in-app confirmation dialog.
- **PJ-6 (MUST)** Every project query and write is scoped by `account`. A project id from another account returns the not-found message.

### 3.2 Entries

- **PJ-7 (MUST)** An expense has 0 or 1 project. The Add and Edit forms have one **Project** select ("None" first, then the account's open projects, names in order). The server verifies the project belongs to the entry's account.
- **PJ-8 (MUST, PROPOSED)** Closed projects are hidden from the picker, but an entry that already has a closed project keeps it and the select shows it (so Edit never silently clears it). A closed project cannot be chosen for a new link.
- **PJ-9 (MUST)** Rows show the project name as plain text (not colour alone) beside the tag chips on the Ledger, the Add page's Recent list, the Trash and the Dashboard's Recent card.
- **PJ-10 (MUST)** Soft delete and restore keep the project. The project's spent total counts only non-deleted entries.

### 3.3 Finding entries

- **PJ-11 (MUST)** The Ledger gains a **Project** filter in More filters (one project or "All", plus "No project"), combining with the date range, Category, Tag and Search. It counts in the "More filters (n)" number and shows as a removable chip. The result header names it, the total and the Export CSV link follow it, and it works with keyset paging and Load more. Saved filters store it; a saved filter whose project no longer exists falls back to All, like a missing category or tag.
- **PJ-12 (MUST)** Old links and saved filters without a project keep working unchanged.

### 3.4 Projects page and detail

- **PJ-13 (MUST)** A **Projects** page under Organise (route `/projects`) lists the account's projects: name, status, dates, spent, budget and a progress bar, with Open first and Closed after, then by name. It offers add, rename and edit, close and reopen, and delete (PJ-5), following the Categories and Tags pattern (page header with the primary action, cards, the row buttons named by `aria-label`).
- **PJ-14 (MUST)** Budget progress is text first: "₹3.2 lakh of ₹5 lakh". The bar is decoration with `role="progressbar"`, values and a label. Over budget shows the amount over in words ("₹40,000 over"), not colour alone, and the bar caps at full.
- **PJ-15 (MUST)** A **project detail** page (`/projects/{id}`) shows, in cards like Bill detail (two columns from 1024 px): the total spent, the budget and what is left or over, the entry count, the date range, spending by category (name, amount, share, only categories with spending, largest first), and the project's latest entries with a link "View all in Ledger" (`/ledger?project=<id>` with the range from the project's dates when both exist, otherwise the whole of time up to the 3-year limit of decision 41). Edit, Close or Reopen and Delete sit in the page header.
- **PJ-16 (SHOULD)** The Dashboard gains no project card in v1.8.0. A later release may show open projects against budget.

### 3.5 Data portability

- **PJ-17 (SHOULD)** CSV export gains a seventh column `project` (the name). The import accepts the existing five- and six-column files unchanged. When `project` is present, an unknown project name is created, Open, with no dates or budget, when the owner confirms the import; a bad name rejects that row with a row error, like other fields. The preview shows the project.
- **PJ-18 (MUST)** The backup zip becomes **format 5**: a new `projects.csv` (`id,name,start,end,budget_minor,status,created`); `project` and `project_id` columns appended last to `ledger_entries.csv`; a `project_id` column appended last to the recurring bills file; the manifest counts gain `projects`. The earlier columns do not move. `docs/process/backup-restore.md` and decision 33's description are updated by the build PR.
- **PJ-19 (MUST)** `just try-seed` adds invented projects (one open with a budget and about 8 entries across categories, one closed, one with no budget), with `.invalid` emails and no real data.

## 4. The three small items

### 4.1 Totals by tag on Summary (NS-057)

- **TT-1 (MUST)** Summary gains a **By tag** card for the month shown: each tag used by a non-deleted entry that month, with the number of entries and the amount, largest first. An entry with two tags appears under both.
- **TT-2 (MUST)** The card says in one line that an entry counts under each of its tags, so the rows do not add up to the month total. It shows the month total once, from the existing figure, never a sum of the rows. Untagged spending is not listed.
- **TT-3 (MUST)** Each row links to the Ledger filtered by that tag and the month's From and To. Money comes from SQL integer sums; no floats.
- **TT-4** This **changes the non-goal of decision 37** ("no totals by tag"). Decision 49 supersedes only that sentence, because the by-tag total is now stated as non-additive and labelled so.

### 4.2 A bill's default project (NS-056)

- **BP-1 (MUST)** A recurring bill has an optional **project** (the same Project select on the bill form, open projects only, by PJ-8's rule for a closed one). Mark paid pre-fills the Add form's Project from the bill, with the date, amount, category and payment method it already pre-fills (RB-6). The owner can change it before Save.
- **BP-2 (MUST)** Nothing else changes. Skip, Undo payment and the stale check behave as in v1.5.0. Undo keeps the entry's own project. The bill detail page shows the project name when the bill has one.
- **BP-3 (MUST)** Deleting a project is refused while a bill uses it (PJ-5). Closing a project does not clear a bill's project, but a closed project is not pre-filled: Mark paid then leaves Project as None and the Add form says nothing extra.

### 4.3 Bill detail status badge (NS-058)

- **BD-1 (MUST)** On the bill detail page the status badge (Overdue, Due soon, Upcoming, Paused, Settled) moves onto the same line as the Back to Bills link, instead of floating alone under the top-bar title. CSS and template markup only; no new string, no new icon, the badge text and classes are unchanged. Checked at 390 px, 768 px and 1280 px in English and Tamil, and the line wraps instead of clipping.

## 5. Pages

| Route | Page | Status |
|---|---|---|
| `/projects` | **Projects** (Organise): list, add | v1.8.0, new |
| `/projects/{id}` | Project detail | v1.8.0, new |
| `/projects/{id}/edit`, `POST /projects/{id}` | rename and edit | v1.8.0, new |
| `POST /projects/{id}/close`, `/reopen`, `/delete` | status and delete | v1.8.0, new |
| `/ledger?project=<id>` | Ledger Project filter | v1.8.0, changed |
| `/add`, `/ledger` edit | Project field | v1.8.0, changed |
| `/bills` forms | Project field on a bill | v1.8.0, changed |
| `/summary` | By tag card | v1.8.0, changed |

The nav changes by one link: Projects joins Organise (Categories, Tags, Projects). **Icons:** the set is at its 27 cap; a Projects icon raises it to **28** (**PROPOSED**: Lucide `folder`), updated in `icons_test.go`.

## 6. Data model (proposed)

- New collection `projects`: `account` (relation, required), `name` (text, required), `start` (date, optional), `end` (date, optional), `budget_minor` (number, optional, integer paise), `status` (select `open` or `closed`, default `open`), `created`. Name uniqueness is checked in the service with `foldName` and indexed on `(account, name)`.
- New field `ledger_entries.project`: a relation to `projects`, single, optional, no cascade delete.
- New field `recurring_bills.project`: a relation to `projects`, single, optional, no cascade delete.
- API rules mirror `ledger_entries`: owner account only.
- One migration. The by-project and by-tag queries use indexed integer sums on non-deleted entries. The by-tag query uses the existing `json_each(le.tags)` form proved in G1.
- No change to `amount_minor`, accounts or the Trash rules.

## 7. Other requirements

- **Tamil:** every new string is drafted by the Operator and approved by the owner as written. The new glossary term is **Project**; the owner decides glossary terms one at a time with a comparison table, so I propose it on its own before the batch. Batch T32 covers the Projects page, form, detail, filter, chips, errors and nav label (about 45 strings). Batch T33 covers the By tag card and the bill project field (about 10 strings).
- **Accessibility:** chips and the project name are text; every field has a label; each row button names its row; the progress bar is a labelled `progressbar` with the figures in text; over budget is stated in words; the delete dialog names the project.
- **Smoke plan:** each PR adds its rows to `docs/process/smoke-test.md`.
- **Seed:** PJ-19.
- **Spec:** the route list, the backup description (decision 33), decision 37's by-tag sentence and a new decision 49 are updated by the docs PR that approves this document.

## 8. Milestones (proposed; one item = one branch = one PR)

| Id | Item | Depends on |
|---|---|---|
| S0 | This document approved; spec decision 49; backlog and build-plan rows | owner |
| G0 | Glossary term "Project" and Tamil batch T32 approved | S0 |
| NS-052 | Data layer: `projects` collection, `ledger_entries.project`, `recurring_bills.project`, migration, ledger service (create, rename, close and reopen, delete rule, spent totals, entry validation), `ListFilter` project filter; tests (account isolation, Trash, paging, uniqueness, closed project rule); no UI | S0 |
| NS-053 | Projects page under Organise, nav link, icon cap 28, strings | NS-052, G0 |
| NS-054 | Project field on Add and Edit; project text on rows; Ledger Project filter, chip, header, export and saved filters | NS-053 |
| NS-055 | Project detail page (PJ-15) | NS-054 |
| NS-056 | A bill's default project (BP-1 to BP-3); strings (T33) | NS-054 |
| NS-057 | Totals by tag on Summary (TT-1 to TT-4); strings (T33) | NS-052 |
| NS-058 | Bill detail badge on the Back link line (BD-1); markup and CSS only | none |
| NS-059 | CSV export and import project column, backup format 5, seed, smoke rows, docs | NS-054, NS-056 |
| P8 | `v1.8.0` release (the steps in `docs/process/release.md`); the owner tags and deploys | all above |

NS-052 merges alone before the others. **Split of NS-059 (2026-12-14):** the CSV import half of PJ-17 needs new import strings that T32 and T33 do not cover, so NS-059 ships the export column, backup format 5, seed and docs, and a new NS-060 ships the import after a Tamil batch T34. Both stay in v1.8.0. NS-057 and NS-058 touch different files from the project items and can build in parallel once their dependency is merged. Each milestone that adds strings waits for its Tamil batch. Holds: the iMac must first move to v1.7.0, and no PR touching `scripts/` or `docs/process/deploy.md` merges before that.

## 9. Later releases (planning only, not requirements)

**v1.9.0, insight and fast capture:** monthly budget per category with progress on the Dashboard and Summary; Summary by project and project in the charts; a quick-add token for projects (for example `~name`) and category aliases; Ledger extensions from LF-13 (amount range, payment-method filter, more sort keys); optionally the quick-add sheet from the floating Add button (SH-25), which needs a wireframe first. **v2.0.0, trust and durability:** in-app restore from a backup zip (overwrite or merge decision, format-aware, old formats tested); password-protected backups; `hx-boost` (NS-049) decided after the shell has been used; Smart Lists beyond filters; a decision, not a build, on hosted data. Each gets its own requirements doc and decision when the owner starts it.

## 10. Definition of Done (each milestone)

- `just validate` passes (gofmt, vet, tests, build, hygiene, the Parchment drift check).
- Tests per milestone: account isolation for every project read and write; the unique-name rule; start after end; the closed-project picker rule; the delete refusal for entries, trashed entries and bills; spent totals ignoring trashed entries; the Ledger filter with paging and "No project"; old links and saved filters unchanged; Mark paid pre-fill; the by-tag card never summing its rows; backup format 5 round trip and a format 4 zip still readable.
- The Operator measures in a clean worktree with a throwaway Chromium: the progress bar and over-budget text, the project detail two-column layout, the badge line at three widths in English and Tamil, and Tamil at 390 px.
- Owner smoke rows are added for each UI milestone and checked with `just try`.

## 11. Risks

- A project touches Add, Edit, the Ledger, bills, CSV and backup, so a regression is likely. Mitigation: NS-052 ships alone with tests and no UI; backup format 5 keeps earlier columns in place.
- Two overlapping ideas (tags and projects). Mitigation: the table in section 1 and the Tags page and Project page descriptions say what each is for.
- A closed project on old entries: PJ-8 keeps Edit from silently clearing it.
- Reading the by-tag card as additive. Mitigation: TT-2 states it and shows no row sum.

## 12. Decisions (owner, 2026-12-13)

The owner asked for the Projects feature, approved the Operator's defaults, and added the three small items (totals by tag, a bill's default project, the bill detail badge) to v1.8.0. Every PROPOSED default stands unless named when merging: one overall optional budget per project (PJ-3); closed projects hidden from the picker but kept on old entries (PJ-8); delete only when unused, otherwise Close (PJ-5); informational dates (PJ-2); icon cap 28 (section 5); the by-tag card labelled as non-additive (TT-2); Projects in Organise. Recorded as spec decision 49.

# Oorangadi V1 — Build Plan

Source of truth for requirements: `docs/product/V1-REQUIREMENTS.md`. Process: `AGENTS.md`. One milestone = one PR; tick the box in that PR.

## Milestones

### [x] M0 — Skeleton
- Go module, PocketBase as a framework, `embed.FS`, env config (§6), `GET /healthz`.
- `justfile` (`build`, `run`, `test`, `gates`), `.github/workflows/ci.yml` running `just gates`, `.env.example`, README run steps.
- **Done when:** the binary starts at `127.0.0.1:8090`, `/healthz` returns 200, CI is green.

### [x] M1 — Data and auth
- Collections: `accounts`, `categories`, `ledger_entries` (§5), including `payment_method` and `deleted_at`.
- Schema in Go migrations. Idempotent first-run seed: one `personal` account, the local user (from `USER_EMAIL`/`USER_PASSWORD`, linked via `users.account`), the PocketBase superuser (from `ADMIN_*`), 10 categories (FR-6).
- Signups off, API rules scoped to the account (FR-18, FR-19, FR-20). Backend only: the login page, session cookie and route guard (FR-21) are in M2b.
- **Done when:** unauthenticated requests are refused (tested); a second seed run changes nothing.

### [x] M2a — Amount utilities
- One normaliser (`1250`, `1,250`, `1.2k`, `250.50` to paise) and one formatter (lakh/crore, drop `.00` in lists). FR-4, FR-UI6, FR-UI7.
- **Done when:** a table-driven test suite passes, including rejection of negative, zero and more than 2 decimals.

### [x] M2b — Expense CRUD UI
- Login and logout pages, session cookie (HttpOnly, SameSite=Lax) and a route guard so every app page except `/healthz`, `/login` and static files requires sign-in (FR-21).
- App shell and styling per `docs/product/UI-DESIGN.md`: vendored Pico CSS, `app.css`, vendored htmx, top nav, theme toggle (FR-UI9, FR-UI10).
- i18n layer from the first template: `internal/i18n`, `en.json`, `T` template function, missing-key test (FR-UI8). No hard-coded UI strings.
- Form, create, edit, soft-delete (FR-1..5, FR-S1), list at 25/page with "Load more", month and category filter (FR-9, FR-10).
- **Done when:** the owner's local check passes in light and dark themes and on a phone-width window; money is stored as paise; the i18n test passes.
- **Depends on:** M1, M2a.

### [x] M3 — Summary and trash
- Monthly total, per-category totals, trash view with restore (FR-13, FR-14, FR-S2, FR-S3 doc).
- **Done when:** totals cover the whole filter, not the visible page (tested).
- **Depends on:** M2b.

### [x] M4a — Rules parser package
- Pure-Go `internal/parser` package: `AIParser` interface, `rules` and `none` modes, `New(mode)` constructor. Amount (via `money.Parse`), date (relative/absolute/ISO), category keyword and token matching, payment keywords, explicit tokens `#category ^date @payment`, note cleaning, `ConfidencePct`, `Attention` slice (FR-AI1..AI9, NFR-9, NFR-10).
- **Done when:** the table-driven suite (60+ cases + property + fuzz) passes, coverage ≥ 90%, and the package-boundary test confirms no DB, HTTP, clock, or forbidden import access.
- **Depends on:** M2a (money.Parse).

### [x] M4b — Quick-add UI wiring
- Quick-add box on `/add`, `POST /parse` returning the pre-filled form fragment with highlighted fields (`.needs-attention`), `AI_MODE` wiring where `local` and `cloud` fall back to `none` with a logged warning, saving `ai_source_text` and `ai_confidence` through the existing create path (FR-AI8), no DB write from `/parse`, smoke rows.
- **Done when:** `AI_MODE=none` still gives a working empty form; `AI_MODE=rules` pre-fills; highlighted fields visible; the boundary check still passes.
- **Depends on:** M4a, M2b.

### [x] M5 — Receipts
- File field, 5 MB and type limits, `capture` input, view, replace, remove (FR-A1..A3).
- **Done when:** upload and download work; oversize and wrong-type uploads are rejected (tested).
- **Depends on:** M2b.

### [x] M6a — CSV export and import
- One CSV format (`date,amount,category,payment_method,note`, UTF-8 with BOM, CRLF, spreadsheet formula prefix) in `internal/ledger/csv.go`. `GET /export.csv` streams the ledger filter (month, category, search) or everything in keyset batches; `/data` page "Import / Export"; `POST /import` previews (counts, first 100 rows, every error row, duplicate hints, 1 MiB and 2000-row limits) and writes nothing; `POST /import/confirm` re-validates the whole file and creates the rows in one transaction; `/import-sample.csv` (FR-16, FR-17).
- **Done when:** export then import round-trips with no diff and the preview writes nothing (tested).
- **Depends on:** M2b, M5.

### [x] M6b — Backup zip
- Settings -> Backup downloads `oorangadi-backup-<date>.zip` containing `ledger_entries.csv`, `categories.csv`, `receipts/` and a manifest with the schema version, reusing the M6a writer (FR-B1).
- **Done when:** the zip downloads, opens, and its CSV files and receipts match the database (tested).
- **Depends on:** M6a, M5.

### [x] M7a — Tamil UI
- Operator drafts `docs/product/TAMIL-APPROVAL.md` (key, English, proposed Tamil, status). The owner approves each row as written or edits it. Only approved rows enter `ta.json`, copied verbatim (checked by script).
- Language setting (cookie `lang`), `<html lang>`, vendored Noto Sans Tamil subset used when `lang=ta`, layout check at phone width in Tamil.
- **Done when:** `ta.json` has every `en.json` key and matches the approval register; the owner's local check in Tamil passes.
- **Depends on:** M2b..M6 (all UI strings exist).

### [x] M7 — Hardening and release
- The hardening items (CSRF, secure cookies, login rate limit, sign-out revocation, `launchd` doc, backup/restore runbook), the Categories page (FR-7) and the NFR checklist are done. The owner tags v1.0.0.
- **Done when:** NFR-1..10 are each checked off in the PR description, and `git tag v1.0.0` is made by the owner.
- **Depends on:** all, including M7a.

## V1.x — Recurring Bills and Dashboard

Source of truth: `docs/product/V1X-RECURRING-BILLS.md` (decision 32).

| Done | Id | Item | Depends on |
|---|---|---|---|
| [x] | B0 | This document approved; spec route list, FR-UI10 and §11 updated | owner |
| [x] | B1 | `recurring_bills` collection, money and date logic (cycles, month-end), unit tests; no UI | B0 |
| [x] | B2 | Bills page: list, add, edit, pause, delete with Undo | B1 |
| [x] | B3 | Mark paid and Skip (pre-filled Add, transactional date advance, `bill` link) | B2 |
| [x] | B4 | Dashboard (three cards), nav change, Summary and Bills under More | B3 |
| [x] | B5 | Tamil strings approved and applied; backup includes `recurring_bills.csv`; smoke rows | B4 |
| [x] | B6 | `v1.1.0` release (the release steps in `docs/process/release.md`) | B5 |

## v1.2.0 — Row labels and bill history

Source of truth: `docs/product/V1X-RECURRING-BILLS.md` sections 3.4 and 7.1 (decision 36).

| Done | Id | Item | Depends on |
|---|---|---|---|
| [x] | H0 | Plan, spec decision 36 and Tamil batch T18 approved | owner |
| [x] | OOR-015 | Row button labels on the Ledger, Trash and Categories pages (Tamil batch T17) | T17 |
| [x] | OOR-016 | Bill detail page and payment history (RB-14 to RB-20) | H0, OOR-015 |
| [x] | H1 | `v1.2.0` release (the release steps in `docs/process/release.md`; the tag is the owner's step) | OOR-015, OOR-016 |

## v1.3.0 — Receipts and the CSS base

Source of truth: `docs/product/V1X-RECEIPTS.md` (decisions 38 and 39).

| Done | Id | Item | Depends on |
|---|---|---|---|
| [x] | R0 | Requirements approved (done 2026-12-08); Tamil batch T19 approved | owner |
| [x] | R1 | OOR-018: receipt downscale (photos to at most 2000 px JPEG, EXIF removed, 25 MiB upload) | R0 |
| [x] | R2 | OOR-019: receipt viewer modal (Tamil batch T20 first) | R1 |
| [x] | R3 | OOR-020 spike: Blades file comparison report (no merge; the owner chose `pico.min.css` on 2026-12-08, PR #80) | R0 |
| [x] | R4 | OOR-020: CSS swap from Pico 2.1.1 to Blades; the owner's visual pass | R2, R3 |
| [x] | R5 | `v1.3.0` release (the release steps in `docs/process/release.md`; the tag is the owner's step) | R1, R2, R4 |

## v1.4.0 — Tags

Source of truth: `docs/product/V1X-TAGS.md` (decision 37). Nothing is built.

| Done | Id | Item | Depends on |
|---|---|---|---|
| [x] | G0a | Requirements approved (2026-12-08; spec decision 37; relabelled v1.4.0) | owner |
| [x] | G0b | The Tamil glossary term "Tag" and the Tamil batch for G2 approved (the owner decides glossary terms one at a time) | owner |
| [x] | G1 | `tags` collection and `ledger_entries.tags` migration; ledger service for tags; by-tag query; no UI (no strings, so it does not wait for G0b) | G0a |
| [x] | G2 | Tags page; Tags field on Add and Edit; chips on the row lists; icon | G1, G0b |
| [x] | G3 | Ledger tag filter; total and export link follow it | G2 |
| [x] | G4 | Quick add `+tag` token | G2 |
| [x] | G5 | CSV export and import tags column; backup format 3; seed; smoke rows | G3 |
| [x] | OOR-021 | Installed-app `start_url` set to `/` (Dashboard) and `--pico-card-sectioning-background-color` typo fixed for the rupee prefix (decision 40) | owner |
| [x] | G6 | `v1.4.0` release (the release steps in `docs/process/release.md`; the tag is the owner's step) | G3, G4, G5 |
| [x] | OOR-022 | `Service.Trash` selects `le.bill` so `Entry.BillID` is filled on trashed entries | — |

## v1.5.0 — Date range and saved filters, undo a payment, charts

Source of truth: `docs/product/V1X-FILTERS-UNDO-CHARTS.md` (decision 41). Nothing is built.

| Done | Id | Item | Depends on |
|---|---|---|---|
| [x] | F0a | Requirements approved (2026-12-09; spec decision 41) | owner |
| [x] | F0b | The Tamil terms "saved filter" (G83) and "date range" (G84) approved 2026-12-09 | owner |
| [x] | F1 | Ledger date range (From and To; total, Load more and export follow) | F0a, F0b |
| [x] | F2 | `saved_filters` collection and service; Ledger Save, Apply and Delete | F1 |
| [x] | F3 | `paid_due` migration; Mark paid records it; Undo payment | F0a, F0b |
| [x] | F4 | Summary chart: Last 12 months (the category list already has bars) | F0a, F0b |
| [x] | F5 | Backup format 4 (`saved_filters.csv`, `paid_due`), docs, seed, smoke rows | F2, F3 |
| [x] | F6 | Deploy self-test fix (OOR-014) | — |
| [x] | P1 | Parchment theme and header theme switch (OOR-033; spec decision 42) | F0a |
| [x] | F7 | `v1.5.0` release (the steps in `docs/process/release.md`; the owner tags) | F1 to F6, P1 |

## v1.6.0 — Rebrand to Nidhi Seermai and minor fixes

Source of truth: `docs/product/V1X-REBRAND.md` (decision 44). NS-041 goes first; the others rebase onto it.

| Done | Id | Item | Depends on |
|---|---|---|---|
| [x] | P0 | Requirements and owner decisions (2026-12-11; spec decision 44); Tamil batch T29 | owner |
| [x] | NS-041 | Code and in-app identity: name, subtitle, module path, binary, cookie, theme key, download names, docs (RB-1 to RB-9) | P0 |
| [x] | OOR-035 | Parchment palette v2: solid focus ring and field borders at 3:1 or more (MF-6, decision 45) | NS-041 |
| [x] | NS-044 | Text fields use the solid focus ring: `--pico-form-element-focus-color` set to `--pico-primary-focus` and a 2px ring (follow-up to OOR-035, decision 45) | OOR-035 |
| [x] | NS-042 | Logo A (rising chevrons) and the five PNGs (RB-10 to RB-12) | NS-041 |
| [x] | NS-043 | Deploy rename and the one-time `rename-home` move (RB-13 to RB-16) | NS-041 |
| [x] | OOR-036, OOR-037 | In-app confirmation dialog; tag delete asks only when in use (MF-1, MF-2) | NS-041 |
| [x] | OOR-038, OOR-034 | Recent shows the last 10 added or edited on Add (Dashboard keeps 5, same order); the flaky test (MF-3, MF-4, decision 46) | NS-041 |
| [x] | OOR-040 | Scheduled PocketBase backups and the daily iCloud Drive copy (MF-5, decision 47) | NS-043 |
| [x] | NS-045 | Static assets carry a content hash in their URL (`?v=<hash>`) so a browser never runs old JS or CSS against new pages | NS-041 |
| [x] | P6 | `v1.6.0` release (the steps in `docs/process/release.md`; the owner tags, moves both Macs and deploys) | all above |

## v1.7.0 — App shell and Ledger filters

Source of truth: `docs/product/V1X-SHELL.md` (decision 48). NS-047 merges alone before the others; each later PR rebases on the new layout.

| Done | Id | Item | Depends on |
|---|---|---|---|
| [x] | S0 | Requirements and owner direction (2026-12-13; spec decision 48), backlog rows NS-047 to NS-049 | owner |
| [x] | T30 | Tamil batch for the shell strings (owner approves each string) | S0 |
| [x] | NS-047 | S1: sticky left column with foldable groups, full and icon modes, slide-in column under 768 px, top bar, account panel, floating Add button, icon cap 27 (SH-1 to SH-16, SH-21 to SH-24) | S0, T30 |
| [x] | NS-048 | S2: page header (description and primary action, no title; the top bar carries the h1) and card pattern on all pages (SH-17 to SH-20) | NS-047 |
| [x] | NS-050 | Account panel: the three theme buttons in one row (owner request 2026-12-13) | NS-047 |
| [x] | NS-051 | Page footer out; app version and 7-character commit id in the column footer (SH-26, SH-27); `footer.signed_in_as` retired | NS-048 |
| [x] | WF-L | Detailed Ledger filter wireframe, approved by the owner before OOR-039 is briefed | S0 |
| [x] | T31 | Tamil batch for the filter strings | S0 |
| [x] | OOR-039 | S3: range-first Ledger (From and To, quick-picks, Reset, More filters, Saved menu, result header, sort by date; LF-1 to LF-13) | NS-048, T31 |
| [x] | P7 | `v1.7.0` release (the steps in `docs/process/release.md`; the owner tags and deploys) | all above |

## v1.8.0 — Projects

Source of truth: `docs/product/V1X-PROJECTS.md` (decision 49). NS-052 merges alone before the others. The iMac runs v1.7.0 (2026-12-13), so the hold on `scripts/` and `docs/process/deploy.md` is lifted. NS-052 to NS-060 are merged (#158 to #168). The release PR (P8) prepares `v1.8.0`; the release is complete when the owner tags it.

| Done | Id | Item | Depends on |
|---|---|---|---|
| [x] | S0 | Requirements and owner request (2026-12-13; spec decision 49), backlog rows NS-052 to NS-059 | owner |
| [x] | G0 | Glossary term "Project" (G85) and Tamil batches T32 and T33 (owner approved 2026-12-13) | S0 |
| [x] | NS-052 | Data layer: `projects` collection, `project` on entries and bills, service, filter; no UI | S0 |
| [x] | NS-053 | Projects page under Organise, nav link, icon cap 28 | NS-052, G0 |
| [x] | NS-054 | Project field on Add and Edit, rows, Ledger Project filter and saved filters | NS-053 |
| [x] | NS-055 | Project detail page | NS-054 |
| [x] | NS-056 | A bill's default project; Mark paid pre-fills it (Tamil T33) | NS-054 |
| [x] | NS-057 | Totals by tag on Summary, labelled non-additive (Tamil T33) | NS-052 |
| [x] | NS-058 | Bill detail status badge on the Back link line | none |
| [x] | NS-059 | CSV export `project` column, backup format 5 (`projects.csv`, project columns), seed, docs, smoke rows (no new Tamil) | NS-054, NS-056 |
| [x] | T34 | Tamil batch for the CSV import project column (hint, column heading, row errors, preview and result lines) | NS-059 |
| [x] | NS-060 | CSV import reads the `project` column (PJ-17); unknown names are created on Confirm | NS-059, T34 |
| [x] | P8 | `v1.8.0` release (the steps in `docs/process/release.md`; the owner tags and deploys) | all above |

## v1.9.0 — Plan and see

Source of truth: `docs/product/V1X-INSIGHT.md` (decision 50). NS-061 merges alone before NS-062 and NS-063; NS-063 and NS-065 both edit the Dashboard template, so they merge one at a time. All items are merged (NS-061 to NS-073, #175 to #190, with the NS-071 fix #189). The release PR (P9) prepares `v1.9.0`; the release is complete when the owner tags it.

| Done | Id | Item | Depends on |
|---|---|---|---|
| [x] | S0 | Requirements and owner direction (2026-12-14; spec decision 50), backlog rows NS-061 to NS-070 (decision 51 added NS-068 to NS-070); the owner approves the wireframes (section 9) | owner |
| [x] | T35 | Tamil batch for the category budget strings (owner approves each string) | S0 |
| [x] | T36 | Tamil batch for By project, Open projects and the quick-add hint | S0 |
| [x] | NS-061 | Data layer: `monthly_budget_minor` migration, service, backup format 6, docs; no UI | S0 |
| [x] | NS-062 | Categories page: budget in the add form and rows, validation, seed | NS-061, T35 |
| [x] | NS-063 | Budget lines on Summary and the Near or over budget block on the Dashboard | NS-062 |
| [x] | NS-064 | By project card on Summary | T36 |
| [x] | NS-065 | Open projects card on the Dashboard | NS-064, T36 |
| [x] | NS-066 | Quick-add `~project` token and hint | T36 |
| [x] | NS-067 | Cross-account security test | NS-061 |
| [x] | T37 | Tamil batch for Duplicate and the bill default tags strings | S0 |
| [x] | NS-068 | Duplicate an entry: Ledger row action and `/add?from=` (DU-1 to DU-5) | T37 |
| [x] | NS-069 | Tags field on the Mark paid form (BT-1); no migration, no new string | S0 |
| [x] | T38 | Tamil batch for the form draft strings | S0 |
| [x] | NS-071 | Keep unsaved form values between pages (FD-1 to FD-8) | NS-068, NS-069, NS-070, T38 |
| [x] | NS-072 | Same row and date with the year on every list; Recent stays flat (RC-1 to RC-4) | S0 |
| [x] | NS-073 | Sticky Ledger filter and result header, compact on a phone (SH-1 to SH-4) | S0 |
| [x] | NS-070 | Default tags on a bill: migration, forms, Mark paid pre-fill, backup format 6 column, seed (BT-2 to BT-5) | NS-061, NS-069, T37 |
| [x] | P9 | `v1.9.0` release (the steps in `docs/process/release.md`; the owner tags and deploys) | all above |

## v1.10.0 — Refine and test accounts

Source of truth: `docs/product/V1X-REFINE.md` (decisions 54 to 58). NS-077 merges before NS-078, and NS-078 before NS-087. NS-082, NS-083 and NS-084 all edit the Ledger filter form and `ExportURL`, so they merge one at a time in that order. NS-075, NS-085 and NS-086 all edit the Summary template, so they merge one at a time in that order. NS-079, NS-080, NS-081 and NS-076 touch other files and may build in parallel. The Tamil batches T39 to T41 are approved by the owner before the PRs that use them are built. All items are merged (NS-075 to NS-088, #197 and #199 to #216). The release PR (P10) prepares `v1.10.0`; the release is complete when the owner tags it.

| Done | Id | Item | Depends on |
|---|---|---|---|
| [x] | S0 | Requirements, spec decisions 54 and 55, `docs/process/test-accounts.md`, backlog rows; the owner approves | owner |
| [x] | NS-077 | Test account at startup (`TEST_USER_*`, its own account, TA-1 to TA-3) | S0 |
| [x] | NS-078 | The try side: `.env.smoke`, `just try` seeds `test-user-1`, `just try-seed` default, `smoke-seed.py` `--if-empty` and financial-year history, smoke rows (TA-4, TA-5, TA-8, TA-10 try part) | NS-077 |
| [x] | NS-087 | The deploy side: `deploy.sh` seeds `test-user-1` on staging and private, `just test-reseed`, `deploy-selftest.sh` cases, deploy docs (TA-6, TA-7, TA-9, TA-10 deploy part) | NS-078 |
| [x] | NS-079 | Duplicate on the Add page's Recent list (DR-1 to DR-3) | S0 |
| [x] | NS-080 | Year on the Ledger day headings, cause confirmed 2026-12-17 (YR-1 to YR-4) | T40 |
| [x] | NS-081 | Year on the Bills next due date (YD-1, YD-2) | S0 |
| [x] | T39 | Tamil batch for the tag delete text | S0 |
| [x] | NS-076 | Tag delete text | T39 |
| [x] | NS-082 | Export CSV in the Ledger result header (EX-1 to EX-3) | S0 |
| [x] | T40 | Tamil batch for the amount filter and the `date.heading` string with the year | S0 |
| [x] | NS-083 | Amount filter, Min and Max (AM-1 to AM-6) | NS-082, T40 |
| [x] | NS-084 | Ledger filter draft, only on plain `/ledger` (LD-1 to LD-5) | NS-083 |
| [x] | NS-088 | Saved filters carry the Min and Max amount: migration, backup format 7 (AM-7) | NS-083 |
| [x] | NS-075 | By tag table overflow at 390 px (SR-8) | S0 |
| [x] | T41 | Tamil batch for the Summary range | S0 |
| [x] | NS-085 | Summary date range, presets, range-aware cards, drill-down (SR-1 to SR-4, SR-6) | NS-075, NS-083, T41 |
| [x] | NS-086 | Budgets scaled by the months in the range, range-aware chart (SR-5, SR-7) | NS-085 |
| [x] | P10 | `v1.10.0` release (the steps in `docs/process/release.md`; the owner tags and deploys) | all above |

## v1.11.0 — Account controls, cards and the Summary form

Source of truth: `docs/product/V1X-COLUMN-FOOTER.md` (decision 60), `docs/product/V1X-TRASH.md` (decision 61), `docs/product/V1X-ROW-CARDS.md` (decision 62) and `docs/product/V1X-SUMMARY-FORM.md` (decision 63). NS-091 and NS-092 both edit `en.json` and `ta.json`, so they merged one at a time, NS-091 first; NS-093, NS-094, NS-096, NS-097 and NS-098 merged in order. Tamil batches T42 to T44 are approved by the owner and built. All items are merged (NS-091 to NS-094, NS-096 to NS-098, #226 to #228, #230, #232, #235 and #236). The release PR (P11) prepares `v1.11.0`; the release is complete when the owner tags it.

| Done | Id | Item | Depends on |
|---|---|---|---|
| [x] | NS-091 | Settings, theme, Sign out and version stacked at the foot of the left column; avatar button and Account panel removed (CF-1 to CF-8) | S0 |
| [x] | T42 | Tamil batch for the Settings "Your name" card (approved 2026-12-18, 5 rows) | S0 |
| [x] | NS-092 | "Your name" card on Settings (CF-9 to CF-11) | NS-091, T42 |
| [x] | NS-093 | The four-row Trash card, Restore at the right of the last row (TC-1 to TC-6) | S0, NS-091 |
| [x] | T43 | Tamil batch for Delete permanently (approved 2026-12-18, 4 new rows and 1 changed English row) | S0 |
| [x] | NS-094 | Delete permanently on each Trash card (TP-1 to TP-9) | NS-093, T43 |
| [x] | NS-096 | The four-row Ledger and Recent card, shared card classes, Trash moved onto them (RC-1 to RC-3, LR-1 to LR-6) | S0, NS-094 |
| [x] | NS-097 | The five-row Bills card (BR-1 to BR-8) | NS-096 |
| [x] | T44 | Tamil batch for the Summary "Applied filter" heading (approved 2026-12-18, 1 row) | S0 |
| [x] | NS-098 | The Summary range form and the "Applied filter" section (SF-1 to SF-10) | S0, T44, NS-097 |
| [x] | P11 | `v1.11.0` release (the steps in `docs/process/release.md`; the owner tags and deploys) | all above |

## v1.12.0 — Compact and calculate

Source of truth: `docs/product/V1X-COMPACT.md` (NS-099, NS-089, NS-095) and `docs/product/V1X-CALCULATOR.md` (NS-100, NS-115), spec decisions 64, 68 and 69. NS-099 merges first because it edits `app.css`; NS-089 and NS-095 follow in any order; NS-100 ships alone with no UI; NS-115 merges last and also edits `app.css`. Tamil batch T45 (14 rows) and the term G90 are proposed and need the owner's approval before NS-115 is briefed. No migration, backup format stays 7.

| Done | Id | Item | Depends on |
|---|---|---|---|
| [x] | NS-099 | Trim card spacing and the left column footer, measured first (CT-1 to CT-6) | S0 |
| [x] | NS-089 | The bill detail page shows the next due date once, no string change (BD-1 to BD-3) | S0 |
| [x] | NS-095 | Test hygiene: the `555` flake and the `muted` assertion (TH-1, TH-2) | S0 |
| [x] | NS-100 | The calculator engine and `POST /calc`, no UI (CA-4 to CA-14, CA-18) | S0 |
| [x] | T45 | Tamil batch for the calculator (14 rows) and the term G90, to be approved | S0 |
| [x] | NS-115 | The calculator button and dialog on the amount fields (CA-1 to CA-3, CA-15 to CA-17, CA-19) | NS-100, T45 |
| [x] | P12 | `v1.12.0` release (the steps in `docs/process/release.md`; the owner tags and deploys) | all above |

## v1.13.0 — Share it

Source of truth: `docs/product/V1X-BINARIES.md` (NS-111, NS-113, NS-114, NS-112, NS-110; section 5b refines them) and `docs/product/V1X-TOUCH-A11Y.md` (NS-116, NS-117), spec decisions 67, 68 and 70. Small items are combined: PR A = NS-116 + NS-117, PR B = NS-111 + NS-113 (NS-111 first), PR C = NS-114, PR D = NS-112, PR E = NS-110. PR A, PR B and PR C share no source file and may run in parallel (only PR C edits `en.json` and `ta.json`); they merge one at a time because they share the smoke plan and this file. PR D waits for B and C; PR E waits for D. Tamil batch T48 (11 rows) is proposed and needs the owner's approval before PR C is briefed. Smoke rows reserved from 590: PR A 590 to 595, PR B 596 to 606, PR C 607 to 614, PR D 615 to 617, PR E 618 to 622. No migration, backup format stays 7; the binary stays under 40 MB, so no PR adds a dependency.

| Done | Id | Item | Depends on |
|---|---|---|---|
| [ ] | T48 | Tamil batch for Change password (11 rows), to be approved | S0 |
| [ ] | NS-116 + NS-117 | PR A: card buttons at least 44 px on touch tablets (TB-1 to TB-6) and the calculator announcement (AS-1 to AS-5) | S0 |
| [ ] | NS-111 + NS-113 | PR B: `nidhi-seermai.env` beside the program (BN-10 to BN-13) and a verified copy of the data folder before a migration (BN-18, BN-18a to BN-18e) | S0 |
| [ ] | NS-114 | PR C: Change password in Settings (BN-19, BN-19a to BN-19d) | T48 |
| [ ] | NS-112 | PR D: `START-HERE.txt` and `docs/process/install.md` (BN-14 to BN-17) | PR B, PR C |
| [ ] | NS-110 | PR E: the tag-triggered release workflow with Mac and Windows archives (BN-1 to BN-9), a dry run before any real tag | PR B, PR D |
| [ ] | P13 | `v1.13.0` release (the steps in `docs/process/release.md`; the owner tags and deploys; the first Release with binaries is a pre-release) | all above |

## Sequencing

```
M0 -> M1 -> M2a -> M2b -> +-- M3 ----+
                          +-- M4a --+
                          +-- M4a -> M4b --+-> M6 -> M7a -> M7
                          +-- M5 ----------+
```

M3, M4 and M5 are independent and may run in parallel on separate branches. Merge in dependency order; later branches rebase, never force-push over another branch. Each parallel PR must touch only its own packages and templates, and shared files (router, layout) only by additive lines.

## Test and CI note (proposed spec §13)

- Go unit tests beside the code; table-driven for the normaliser, formatter and parser.
- Handler tests use PocketBase's test app with invented data.
- CI: one workflow, `just gates`, on every PR and on pushes to `main`.
- No e2e browser suite in V1; the owner's local check covers rendering.

## Out of scope for V1

Tags, Smart Lists, in-app restore, client-side receipt downscale (deferred to V1.1); all shop features (V2); multi-user (V3).

[← Back to Root](../README.md)

# Nidhi Seermai — Documentation Index

All project documentation, **grouped by purpose**. Start here, then jump to what you need.

> **Stage:** V1 released as `v1.0.0`; V1.x as `v1.1.0` (recurring bills and the Dashboard), `v1.2.0` (bill history, screen-reader labels, the deploy tooling) `v1.3.0` (receipt photos resized on upload, a receipt viewer dialog, the Blades CSS base), `v1.4.0` (tags), `v1.5.0` (Ledger date range and saved filters, undo a payment, a Summary trend chart, backup format 4, the Parchment theme), `v1.6.0` (the rename to Nidhi Seermai, a new logo, an in-app confirmation dialog, Recent by last added or edited, versioned asset URLs, scheduled backups with an iCloud Drive copy) `v1.7.0` (the app shell with a left column, top bar and account panel, a floating Add button, one page header and card layout, and a range-first Ledger with quick-picks and a date sort) `v1.8.0` (Projects with a budget and a detail page, a Ledger Project filter, totals by tag on Summary, a default project for a bill, CSV and backup format 5 with projects), `v1.9.0` (a monthly budget per category, By project and Open projects cards, a quick-add `~project` token, Duplicate an entry, default tags on a bill, form drafts kept between pages, the year on every row date, a sticky Ledger header, backup format 6), `v1.10.0` (separate empty and seeded Test accounts, Duplicate on Add's Recent list, the year on Ledger day headings and Bills due dates, Export CSV in the Ledger result header, a Min and Max amount filter carried by saved filters, the Ledger filter draft, Summary by date range with scaled budgets and a day/week/month chart, By tag overflow and tag delete wording fixes, backup format 7), `v1.11.0` (Settings, theme icons, Sign out and version at the foot of the left column with the Account panel removed, Your name on Settings, the four-row Trash card and Delete permanently, the four-row Ledger and Recent card with the Receipt chip, the five-row Bills card, and the Summary range form with an Applied filter section), `v1.12.0` (compact Ledger, Recent and Bills cards and a shorter left column footer, the next due date shown once on the bill detail page, and a calculator with a tape on the amount fields, with the arithmetic in Go), and `v1.13.0` (an optional `nidhi-seermai.env` file beside the program, a verified copy of the data folder before a migration, a Change password card in Settings, a first-run guide, and a release workflow that builds Mac and Windows archives for friends and family; touch tablets get 44 px card buttons and the calculator announces the amount it sets). The authoritative artifact is the V1
> requirements spec under `product/` (plus `product/V1X-RECURRING-BILLS.md`); the build order is `process/build-plan.md`.

---

## 📦 product/ — what we're building
| Doc | Purpose |
|-----|---------|
| [product/V1-REQUIREMENTS.md](product/V1-REQUIREMENTS.md) | **The authoritative V1 spec.** Full functional + non-functional requirements, data model, roadmap seams. Decisions locked in §11. **Start here.** |
| [product/UI-DESIGN.md](product/UI-DESIGN.md) | V1 UI design: Pico CSS, theme, layout, wireframes, i18n (English first, Tamil last). |
| [product/V1X-RECURRING-BILLS.md](product/V1X-RECURRING-BILLS.md) | V1.x draft: recurring bills, Dashboard home, nav change, milestones B0 to B6. Approved 2026-12-06 (spec decision 32). |
| [product/V1X-TAGS.md](product/V1X-TAGS.md) | v1.4.0 draft: free-form tags on expenses, the Tags page, Ledger tag filter, quick-add `+tag`, backup format 3, milestones G0a, G0b and G1 to G6. Approved 2026-12-08 (spec decision 37). |
| [product/V1X-FILTERS-UNDO-CHARTS.md](product/V1X-FILTERS-UNDO-CHARTS.md) | v1.5.0 draft: Ledger date range and saved filters, undo a payment, Summary charts, the deploy self-test fix (OOR-014); milestones F0 to F7. Approved 2026-12-09 (spec decision 41). |
| [product/V1X-REBRAND.md](product/V1X-REBRAND.md) | v1.6.0: rebrand to Nidhi Seermai (name, Tamil name, subtitle, logo, code and deploy rename) and minor fixes (OOR-034, OOR-036 to OOR-038, OOR-040). Owner decisions 2026-12-11 (spec decision 44). |
| [product/V1X-INSIGHT.md](product/V1X-INSIGHT.md) | v1.9.0: plan and see (a monthly budget per category on the Categories page, Summary and Dashboard; a By project card on Summary; an Open projects card on the Dashboard; a quick-add `~project` token; a cross-account security test; outline of what is held). Owner direction 2026-12-14 (spec decision 50). |
| [product/V1X-REFINE.md](product/V1X-REFINE.md) | v1.10.0: refine and test accounts (Duplicate on Recent, year on the Ledger and Bills dates, Export CSV in the result header, a Min and Max amount filter, the Ledger filter draft, Summary by date range with scaled budgets, and a seeded test account on try, staging and private). Owner decisions 2026-12-17 (spec decisions 54 and 55). |
| [product/V1X-COLUMN-FOOTER.md](product/V1X-COLUMN-FOOTER.md) | v1.11.0: account controls in the left column (Settings, an icon row for the theme, Sign out and the version stacked at its foot; the avatar button and Account panel removed) and a "Your name" card on Settings. |
| [product/V1X-TRASH.md](product/V1X-TRASH.md) | v1.11.0: the four-row Trash card with Restore in the last row, and Delete permanently on each card (no Empty trash button). |
| [product/V1X-ROW-CARDS.md](product/V1X-ROW-CARDS.md) | v1.11.0: the same card for the Ledger, Add Recent and Bills (four rows for an expense, five for a bill; Delete at the left, the main action at the right; 44 px buttons on a phone). |
| [product/V1X-SUMMARY-FORM.md](product/V1X-SUMMARY-FORM.md) | v1.11.0: the Summary range form like the Ledger's (From and To always visible, Filter and Reset, a stepper and a period dropdown that apply at once, an Applied filter heading above the data). |
| [product/V1X-CONTEXT-PANE.md](product/V1X-CONTEXT-PANE.md) | Not scheduled: a third column on the right (a right drawer under 1600 px) that shows a selected Ledger entry in view and edit mode, and later can hold Ask AI (decision 65, NS-102 to NS-104). |
| [product/V1X-COMPACT.md](product/V1X-COMPACT.md) | v1.12.0: trim card spacing and the left column footer (NS-099), the next due date shown once on the bill detail page (NS-089) and test hygiene (NS-095). |
| [product/V1X-CALCULATOR.md](product/V1X-CALCULATOR.md) | v1.12.0: the calculator with a tape on every amount field; the arithmetic runs in Go on the server (NS-100 engine and route, NS-115 button and dialog). |
| [product/V1X-TOUCH-A11Y.md](product/V1X-TOUCH-A11Y.md) | v1.13.0: card buttons at least 44 px on touch tablets (NS-116) and the calculator's "Amount set to ..." announcement outside the dialog (NS-117), built in one PR. |
| [product/V1X-ASK.md](product/V1X-ASK.md) | Not scheduled: Ask, a small read-only box for questions about your own expenses (rules-based and English first, a local model and Tamil later) plus an Add mode that reuses quick-add (decision 66, NS-105 to NS-109). |
| [product/V1X-BINARIES.md](product/V1X-BINARIES.md) | v1.13.0: downloadable Mac and Windows binaries on the GitHub Release for friends and family (a tag-triggered workflow, an optional env file, a first-run guide); signed installers deferred for all projects (decision 67, NS-110 to NS-112). |
| [product/V1X-PROJECTS.md](product/V1X-PROJECTS.md) | v1.8.0: Projects (a bounded effort with optional dates and budget, a Projects page and detail page, a Ledger Project filter), totals by tag on Summary, a bill's default project, the bill detail badge fix; outline of v1.9.0 and v2.0.0. Owner request 2026-12-13 (spec decision 49). |
| [product/V1X-SHELL.md](product/V1X-SHELL.md) | v1.7.0: the app shell (sticky left column with grouped links, full and icon modes, account panel, page pattern) and the Ledger filter bar with chips (OOR-039). Owner direction 2026-12-13 (spec decision 48). |
| [product/V1X-RECEIPTS.md](product/V1X-RECEIPTS.md) | v1.3.0 draft: receipt photo downscale on upload, the receipt viewer modal, the move from Pico to Blades CSS, milestones R0 to R5. Approved 2026-12-08 (spec decisions 38 and 39). |
| [product/TAMIL-APPROVAL.md](product/TAMIL-APPROVAL.md) | The Tamil UI approval register (M7a): glossary and every UI string with its proposed Tamil. The owner approves each row; nothing is used until approved. |

## 🏗️ architecture/ — the technical *how*
| Doc | Purpose |
|-----|---------|
| _(to come)_ | Technical architecture, data-model detail, API contract — extracted from the spec when build starts. |

## 🧭 decisions/ — the *why* (ADR narrative)
| Doc | Purpose |
|-----|---------|
| [decisions/decision-log.md](decisions/decision-log.md) | Append-only ADR narrative (problem → options → decision → outcome). The terse signed-off list lives in the spec's §11; this is the reasoning behind the non-obvious ones. |

## 🛠️ process/ — how we build & ship
| Doc | Purpose |
|-----|---------|
| [process/backlog.md](process/backlog.md) | Candidate/future work + explicitly-deferred (non-V1) items + future versions. |
| [process/smoke-test.md](process/smoke-test.md) | The owner's short manual smoke checklist, run on demand; PRs that change behaviour update its rows. |
| [process/backup-restore.md](process/backup-restore.md) | How to back up (copy `pb_data`, or the Settings zip), verify a zip, and restore by hand. M7 reviews it. |
| [process/test-accounts.md](process/test-accounts.md) | The main (empty) and test (seeded) accounts on `just try`, staging and private, how they are seeded and refreshed. Planned for v1.10.0. |
| [process/release.md](process/release.md) | How a version is cut: release PR, `just release-check`, the owner tags, `just release-verify`. |
| [process/resume-archive.md](process/resume-archive.md) | The long `RESUME.md` as it stood on 2026-12-19, kept verbatim as history (per-release working notes, milestone tables, old open items) when `RESUME.md` was cut down to what an agent needs to resume. |
| [process/brief-template.md](process/brief-template.md) | The Executor brief format (Formatted plus Raw in one block, numbered deliverables with acceptance checks, file allow-list, PR body requirements) and the Operator's pre-flight and review checklists, for any Operator or Executor surface. |
| [releases/v1.0.0.md](releases/v1.0.0.md) | Release notes for v1.0.0: what is in it, how to run it, known limits. |
| [releases/v1.1.0.md](releases/v1.1.0.md) | Release notes for v1.1.0: recurring bills, the Dashboard, backup format 2, known limits. |
| [releases/v1.2.0.md](releases/v1.2.0.md) | Release notes for v1.2.0: bill detail and payment history, row labels, deploy tooling, known limits. |
| [releases/v1.3.0.md](releases/v1.3.0.md) | Release notes for v1.3.0: receipt photos resized on upload, the receipt viewer dialog, the Blades CSS base, the new browser minimum, known limits. |
| [releases/v1.4.0.md](releases/v1.4.0.md) | Release notes for v1.4.0: tags on expenses, the Tags page, the Ledger tag filter, quick add `+tag`, CSV and backup with tags (backup format 3), the database migration, known limits. |
| [releases/v1.5.0.md](releases/v1.5.0.md) | Release notes for v1.5.0: Ledger date range and saved filters, undo a payment, the Summary trend chart, backup format 4, the Parchment theme and the header theme menu, two migrations, known limits. |
| [releases/v1.6.0.md](releases/v1.6.0.md) | Release notes for v1.6.0: the rename to Nidhi Seermai and the new logo, the in-app confirmation dialog, Recent by last added or edited, visible focus rings, versioned asset URLs, scheduled backups and the iCloud Drive copy, the one-time deploy rename, known limits. |
| [releases/v1.7.0.md](releases/v1.7.0.md) | Release notes for v1.7.0: the left column, top bar and account panel, the floating Add button, the page header and card layout, the range-first Ledger (From and To, quick-picks, Reset, More filters, Saved menu, result line, date sort), the column footer with version and commit, Tamil batches T30 and T31, upgrading (the iMac goes from v1.5.0 straight to v1.7.0), known limits. |
| [releases/v1.8.0.md](releases/v1.8.0.md) | Release notes for v1.8.0: Projects (page, budget progress, detail page), the Project field and Ledger Project filter, a bill's default project, totals by tag on Summary, the bill detail badge, CSV export and import project column, backup format 5, two migrations, Tamil terms G85 to G87 and batches T32 to T34, upgrading (the iMac is already on v1.7.0, no rename-home), known limits. |
| [releases/v1.9.0.md](releases/v1.9.0.md) | Release notes for v1.9.0: plan and see (a monthly budget per category on the Categories page, Summary and Dashboard; By project and Open projects cards; the quick-add `~project` token; Duplicate an entry; Tags on Mark paid and default tags on a bill; form drafts kept between pages; the year on every row date; a sticky Ledger header; a cross-account security test), two migrations, backup format 6, Tamil batches T35 to T38 and term G88, upgrading (both Macs are on names already, no rename-home), known limits. |
| [releases/v1.10.0.md](releases/v1.10.0.md) | Release notes for v1.10.0: refine and test accounts (separate empty and seeded Test accounts on `just try`, staging and private, `just test-reseed`; Duplicate on Add's Recent list; the year on Ledger day headings and Bills due dates; Export CSV in the Ledger result header; Min and Max amount filter carried by saved filters; Ledger filter draft; Summary by date range with scaled budgets and a day/week/month chart; By tag overflow and tag delete wording fixes), two migrations, backup format 7, Tamil batches T39 to T41 and term G89, upgrading (Test account keys, no rename-home), known limits. |
| [releases/v1.11.0.md](releases/v1.11.0.md) | Release notes for v1.11.0: account controls, cards and the Summary form (Settings, theme icons, Sign out and version at the foot of the left column; Your name on Settings; four-row Trash card and Delete permanently; four-row Ledger and Recent card with Receipt chip; five-row Bills card; Summary range form like the Ledger's with Applied filter), no migration, backup format 7, 27 icons, Tamil batches T42 to T44, upgrading (no rename-home), known limits. |
| [releases/v1.12.0.md](releases/v1.12.0.md) | Release notes for v1.12.0: compact and calculate (compact Ledger, Recent and Bills cards and a shorter left column footer; the next due date shown once on the bill detail page; a calculator with a tape on the amount fields, with the arithmetic in Go; test hygiene; Tamil T45; no migration, backup format 7). |
| [releases/v1.13.0.md](releases/v1.13.0.md) | Release notes for v1.13.0: share it (the first Release with Mac and Windows archives; an optional `nidhi-seermai.env` beside the program; a verified copy of the data folder before a migration; Change password in Settings; the first-run guide; 44 px card buttons on touch tablets; the calculator announcement; Tamil T48; no migration, backup format 7). |
| [process/deploy.md](process/deploy.md) | Run Nidhi Seermai on your own Macs: staging on the MacBook, private prod on the iMac, the machine guard, backups, rollback, Tailscale steps and known limits. |
| [process/install.md](process/install.md) | The first-run and upgrade guide for downloaded binaries (the same text shipped as `START-HERE.txt` in each archive). |
| [process/build-plan.md](process/build-plan.md) | The V1 milestone plan (M0 to M7) with Definitions of Done and sequencing. Ticked inside each milestone's PR. |
| [AGENTS.md](../AGENTS.md) | Roles, process, gates and invariants for agents and humans (repo root). |
| [RESUME.md](../RESUME.md) | Cross-machine session/decision state — the "resume here" pointer (repo root). |

## 🔬 research/ — exploratory notes
| Doc | Purpose |
|-----|---------|
| _(to come)_ | Spikes, prototypes, comparisons captured during build. |

---

**Related (repo root):** [`README.md`](../README.md) (project overview) · [`RESUME.md`](../RESUME.md) (decision state).

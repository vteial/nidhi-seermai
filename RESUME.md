# Nidhi Seermai — Resume / Decision State

> This file carries the project context across machines. KiroCrew memory is
> per-machine and does NOT sync; this committed file is the source of truth for
> "what we decided and why". To resume in a fresh KiroCrew chat, open this repo,
> `set_project` to it, and say "resume the Nidhi Seermai project". (Until v1.6.0 this app was called Oorangadi; the repo was renamed to `vteial/nidhi-seermai` on 2026-12-11.)

Last updated: 2026-12-20. **`v1.12.0` "Compact and calculate" is released and runs on both Macs** (release PR #262, tag `v1.12.0` at `6202725`; `just release-verify` passed; `just deploy-status` reads `ref=v1.12.0 sha=6202725` on the MacBook and the iMac). `main` accepts PRs; no release tag is pending. The next release is `v1.13.0` "Share it": its requirements and plan are in the S0 docs PR (spec decision 70). The owner is also trying **Kiro Bot as a second Operator** and **VS Code with GitHub Copilot as an extra Executor** (`AGENTS.md`, Roles; one Operator per item).

> This file was cut down on 2026-12-19 so any agent surface can read it in full. The earlier long text (per-release working notes, the milestone tables, old open items) is kept verbatim in `docs/process/resume-archive.md`.

## Where we are

Every release since V1 is tagged by the owner and runs on both Macs. Release notes are in `docs/releases/`, the build order and every milestone are in `docs/process/build-plan.md`, and the decisions are in `docs/product/V1-REQUIREMENTS.md` section 11.

| Release | Theme | Tag | Spec decisions and requirements |
|---|---|---|---|
| `v1.0.0` | V1: expenses, categories, Ledger, Summary, Trash, rules parser and quick-add, CSV, backup, Tamil UI | `7b4e671` | decisions 1 to 31 |
| `v1.1.0` | Recurring bills and the Dashboard | `2502a77` | 32, 33; `V1X-RECURRING-BILLS.md` |
| `v1.2.0` | Bill detail with payment history, row button labels, deploy tooling | `be4d791` | 36 (deploy: 34, 35) |
| `v1.3.0` | Receipt downscale, the receipt dialog, the Blades CSS base | `7a3320c` | 38, 39; `V1X-RECEIPTS.md` |
| `v1.4.0` | Tags | `c2732ed` | 37, 40; `V1X-TAGS.md` |
| `v1.5.0` | Ledger date range, saved filters, undo a payment, Summary trend chart, Parchment theme | `ee9ffea` | 41, 42; `V1X-FILTERS-UNDO-CHARTS.md` |
| `v1.6.0` | Rename to Nidhi Seermai, new logo, scheduled backups with an iCloud copy | `58b71b2` | 44, 45, 47; `V1X-REBRAND.md` |
| `v1.7.0` | App shell: left column, top bar, floating Add, page header, range-first Ledger | `e18e19f` | 48; `V1X-SHELL.md` |
| `v1.8.0` | Projects | `7814c5e` | 49; `V1X-PROJECTS.md` |
| `v1.9.0` | Plan and see: category budgets, By project, Duplicate, form drafts, backup format 6 | `f096589` | 50 to 53; `V1X-INSIGHT.md` |
| `v1.10.0` | Refine and test accounts: Summary by date range, amount filter, backup format 7 | `beae3db` | 54 to 59; `V1X-REFINE.md` |
| `v1.11.0` | Account controls in the left column, the four-row cards, the Summary range form | `7d0b52f` | 60 to 63; `V1X-COLUMN-FOOTER.md`, `V1X-TRASH.md`, `V1X-ROW-CARDS.md`, `V1X-SUMMARY-FORM.md` |
| `v1.12.0` | Compact and calculate: compact cards, the due date once, the calculator with a tape | `6202725` | 64, 68, 69; `V1X-COMPACT.md`, `V1X-CALCULATOR.md` |

Backup format is **7**. Icons: 28 of a cap of 28 (the calculator took the last). Tamil register: 665 rows, all approved (641 active, 13 retired; T45 is built; T48 is approved and not yet built). The Tamil register, the glossary and the rule that an agent never invents Tamil are in `docs/product/TAMIL-APPROVAL.md`. Boundaries between versions are in the plan below.

## The plan (spec decision 68; the owner re-reviews it at each release and may reorder)

| Release | Theme | Items |
|---|---|---|
| `v1.12.0` | Compact and calculate | NS-099 card spacing and footer, NS-089 due date once, NS-095 test hygiene, NS-100 calculator engine and `POST /calc`, NS-115 calculator button and dialog |
| `v1.13.0` | Share it | PR A NS-116 + NS-117 (tablet buttons, calculator announcement); PR B NS-111 + NS-113 (env file, data copy before a migration); PR C NS-114 (change password); PR D NS-112 (guide); PR E NS-110 (release workflow with Mac and Windows binaries); then P13 |
| `v2.0.0` | Trust and durability | in-app restore, backup format 8 with NS-090, password-protected backups, NS-074, the `hx-boost` decision (needs its own requirements first) |
| `v2.1.0` | Context pane | NS-102 view, NS-103 edit (decision 65, `V1X-CONTEXT-PANE.md`) |
| `v2.2.0` | Ask | NS-105, NS-106, NS-104 if there is room (decision 66, `V1X-ASK.md`) |
| `v2.3.0` | Ask in Tamil and a local model | NS-107 (T47), NS-108 |

Recorded but not planned: NS-101 (mine or friend's marking on the tape), NS-109 (cloud key), an overall monthly budget, month-over-month, a Due soon count, income, split expenses and bulk edit, offline entry, Linux and containers. Signed installers wait until all four of the owner's projects (Saranidhi, Arivagam and ArivagamLab, Sidhariyal Almanac, Nidhi Seermai) are finished (decision 67, `V1X-BINARIES.md`). Every item has a backlog row in `docs/process/backlog.md`.

## Strategy

Owner decision 2026-12-10 (spec decision 43): **this app is personal spending only**, to be rebranded **Nidhi Seermai** (Wealth Flow). The shop is a **separate app in a new repository**, built from scratch in its own chat, and it takes the **Oorangadi** (Local Shop) name. The two apps share no data. Until the rename is planned and done, this repo, the app and the iMac deploy keep the name Oorangadi.

Earlier strategy (kept as history): V1 was the foundation of a shop product, with V2 Shop and V3 Multi-user Shop as later phases of this app.

## Roadmap

- **This app (Nidhi Seermai):** personal, single-user, private on the iMac. Next: the rename plan, then a UI/UX redesign with the shelved Nidhi Seermai app as the screen reference, in a requirements doc.
- **Oorangadi (shop):** a new repository and its own requirements; not tracked here.

## Stack (locked)

- **V1:** PocketBase as a Go framework + Go handlers + htmx, vendored Pico CSS (v2.1.1, archived upstream, kept) and htmx. One binary, SQLite, behind login. English first, Tamil last.
- **Kept (decision 43):** Go templates, htmx and Blades CSS stay for Nidhi Seermai; no Svelte move, and push notifications, offline entry and a phone app are not requirements. (The old V2 plan to retire htmx belonged to the shop, which is now a separate repo.)
- **Supabase dropped.**

## Platform seams baked into V1

1. **Owner = `account`/org**, not a person. Every query is scoped by account.
2. **Money table = generic `ledger_entries` with `direction` (in/out).** V1 writes only `out`.
3. **`AIParser` seam** — `AI_MODE = rules (default) | none`; `local` and `cloud` behave like `none` in V1.
4. **Money is integer paise** through `internal/money`; no floats.

## How we work (full detail in `AGENTS.md`)

- **Roles:** Operator = Kiro Crew (specs, briefs, PR review, tidy); Executor = Antigravity Cloud, with Kiro IDE while its quota is out; the owner holds the merge gate and tags releases. No agent merges or pushes `main`; `main` is protected and requires the `gates` check.
- **One item = one branch = one PR.** Briefs live in chat only. Review verdict is `READY` or a numbered fix list, in chat.
- **Gates:** `just validate` (gofmt, vet, tests, build, hygiene). CI runs the same four plain commands.
- **Owner smoke test, on demand:** `just try <PR|branch|main>`, then `just try-seed` in a second terminal, then `just try-clean <ref>`. Rows are in `docs/process/smoke-test.md`; `just try` starts two fake local accounts, `test-user-0@nidhi.invalid` (empty) and `test-user-1@nidhi.invalid` (seeded automatically), password `passpass`, plus `admin@example.invalid`, port 8091. Staging gets `test-user-1` too, and private only when its `env/.env` has the `TEST_USER_*` keys (`docs/process/test-accounts.md`).
- **Public repo, AGPL-3.0:** never commit `pb_data/`, `.env`, real receipts, real data or exports.

## Locked V1 decisions (summary; spec §11 is authoritative)

- INR, `Asia/Kolkata`; full category management; login required; soft-delete with Trash; receipts private; CSV import and export; backup zip; AI-assisted entry with a rules parser that only proposes.
- Parser: day-first numeric dates, `#category ^date @payment` tokens, no category aliases in V1 (V1.1 idea).
- CSV: BOM, formula-safe, preview then confirm, duplicates skipped unless opted in. Backup: includes the Trash, no credentials, not encrypted, restore is a `pb_data` copy.
- UI: Pico + one `app.css`, jade accent, light/dark/auto, mobile-first. PWA is manifest and icons only.

## Deferred past V1 (see `docs/process/backlog.md`)

Tags (v1.4.0), Smart Lists, in-app restore, receipt downscale and EXIF stripping (v1.3.0), password-protected backups, category aliases, and the ideas taken from the shelved Nidhi Seermai project (recurring bills first, then a monthly budget per category, SVG charts, projects as a grouping). Known small gaps: the Ledger filter lists only active categories, and the stacked category rows at 390px have not been checked with a screen reader.

## Next steps

**Now (2026-12-20), after `v1.12.0`:**

1. **`v1.12.0` is released and deployed on both Macs** (all five build items: NS-095 #249, NS-099 #251, NS-089 #255, NS-100 #256, NS-115 #260; T45 and G90 approved in #258; release PR #262). Release notes: `docs/releases/v1.12.0.md`. The Operator for each item (trial, `docs/process/brief-template.md` section 0): NS-095 and NS-089 Kiro Bot; NS-099, NS-100, NS-115, the S0 docs, spec decisions, Tamil proposals, the plan and the release PR Kiro Crew.
2. **Waiting on the owner:** smoke rows 572 to 589 on the deployed `v1.12.0`, and `just validate` once on the owner's machine for the Parchment check.
3. **`v1.13.0` "Share it" (spec decision 70). All five build PRs are merged: PR A NS-116 + NS-117 as #266 (rows 590 to 595), PR B NS-111 + NS-113 as #268 (596 to 606), PR C NS-114 as #269 (607 to 614), PR D NS-112 as #271 (615 to 617) and PR E NS-110 as #272 (`d4bef5e`, rows 618 to 622).** The manual dry run of the Release workflow (Actions run 50661658055, on `d4bef5e`) was green on the first try: `check`, `build` and `smoke` for macOS arm64, macOS Intel and Windows, `publish` skipped, no Release created or changed, three archives kept as workflow artifacts for 7 days. The Operator opened the CI-built arm64 archive and smoke-tested it on this Mac. **Next: the release PR P13** (`AppVersion` to `v1.13.0`, `docs/releases/v1.13.0.md` with a Download section, the spec status line, the READMEs, `RESUME.md`, the build-plan P13 tick), then `just release-check v1.13.0`, the owner's tag, the Release workflow (rows 621 and 622) and `just release-verify v1.13.0`. Open smoke rows for the owner: 615 to 622 and any local check the owner has not reported yet. Operators: Kiro Crew for every item in v1.13.0 (the owner asked Kiro Crew to write the PR A, C, D and E briefs); Kiro Bot has no item left. Details: `docs/process/build-plan.md`, `docs/product/V1X-BINARIES.md` (section 5b), `docs/product/V1X-TOUCH-A11Y.md`.
4. **Open smoke rows (owner):** 572 to 589 on `v1.12.0`; 544 to 571; 498 to 505; 381 to 490; on staging 289, 294, 295 to 341; on the iMac 290 to 293; the iMac reboot test 135 to 145; VoiceOver 108, 146 to 150, 159. Run `just deploy-status` on the iMac and check that the `offsite:` line is recent (it fails loudly past 36 hours).
5. **Rollback of `v1.12.0`:** there is no migration and no backup format change, so going back means redeploying the previous tag (`just deploy private v1.11.0`; `docs/process/deploy.md`, Rollback; not rehearsed). A calculation added to a note stays in that note. The rollback rehearsal in `deploy.md` (step 4 undo) is still untested.
6. **Next free ids:** spec decision 71, backlog NS-119, Tamil batch T49 (T46 for NS-102 and T47 for NS-107 are reserved and not drafted; T48 is approved and built (NS-114); T45 is approved and built). Smoke rows: 572 to 589 are used by v1.12.0; 590 to 622 are reserved for v1.13.0 (see item 3); next free 623.
7. **A small risk:** the Dependabot low alert on `imaging` (TIFF crash, no fix; TIFF receipts are not accepted) was dismissed on 2026-12-08 as tolerable.

## Machines, clones and deploy names (from the v1.6.0 rename; still true)

- **Repos and clones:** this repo is `vteial/nidhi-seermai` (renamed from `vteial/oorangadi`); the shelved Vue app is `vteial/nidhi-seermai-vue-supabase`. On the iMac the Operator clone is `~/dev-home/personal/nidhi-seermai` and the Executor clone `~/dev-home/personal/nidhi-seermai-ide`, both with `origin` on the new name. GitHub forwards the old name only until the shop chat creates a new `vteial/oorangadi`, so every other clone (the MacBook) must point `origin` at `vteial/nidhi-seermai` first.
- **The prod and staging app folders are git worktrees of the Operator clone.** After moving a clone, run `git worktree repair` in it, or `just deploy` refuses with "exists but is not a worktree".
- **Deploy names (NS-043, #128 `3d8da63`):** scripts and docs now use `~/prod-home/nidhi-seermai`, `local.nidhi-seermai`, `svc:nidhi-seermai` and `NIDHI_SEERMAI_*`. An existing install moves once with `bash scripts/deploy.sh rename-home` (dry run first). MacBook staging ran it on 2026-12-12 (dry run, real run, then `just deploy staging main`; data and login carried over; healthz ok at `0b9b16a`). Still to rehearse: the rollback in `deploy.md` (step 4 undo, untested), before the iMac. Until the iMac runs it, its folders, label and Service still carry the old names.
- **Ids:** new items are `NS-nnn` from NS-041; OOR-034 to OOR-040 keep theirs.
- **Drift check:** the shared palette file is version 2 (MH-013); `app.css` has matched it since OOR-035 (#124). A Mac without `_my_works` prints `PARCHMENT CHECK SKIPPED`.

## Review habits that worked

- **Review habits that worked:** for a visual change the Operator rebuilds before and after binaries (`-buildvcs=false`, so the footer commit text matches), seeds the same data, and measures with Playwright from a scratch folder outside the repo (pnpm only, cached Chromium), including contrast. It also runs its own mutations on the new code. Keep shell commands short and single-purpose; the host blocks very long chained commands. `just validate` times out in the agent shell, so CI is the full gate.

## Notes for whoever resumes

- Read `AGENTS.md` first, then `docs/process/build-plan.md`.
- Origin history: drafted on the MacBook under `~/.kiro/crew/workspace/expense-tracker/`, moved into this repo on 2026-10-30 for cross-machine portability. Machine notes (Go via Homebrew, 16 GB, one heavy process at a time) are in the owner's work-machine guide, which is not in this repo.

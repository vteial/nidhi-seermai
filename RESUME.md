# Nidhi Seermai — Resume / Decision State

> This file carries the project context across machines. KiroCrew memory is
> per-machine and does NOT sync; this committed file is the source of truth for
> "what we decided and why". To resume in a fresh KiroCrew chat, open this repo,
> `set_project` to it, and say "resume the Nidhi Seermai project". (Until v1.6.0 this app was called Oorangadi; the repo was renamed to `vteial/nidhi-seermai` on 2026-12-11.)

Last updated: 2026-12-14 (**v1.8.0 Projects is mostly built: NS-052 to NS-057 are merged (#158 to #163) and the held cleanup NS-046 is merged (#157). Left: NS-058 (bill detail badge), NS-059 (CSV export project column, backup format 5, seed), then Tamil T34 and NS-060 (CSV import project column), then the release P8.** **The iMac runs `v1.7.0`** (owner-run; `deploy-status` on 2026-12-14: ref `v1.7.0`, sha `e18e19f`, deployed 2026-12-13T13:25Z, healthz ok on 9090, listener our binary, `offsite: ok` at 2026-12-13T14:59Z). **v1.7.0 is tagged at `e18e19f`**; the GitHub Release is published; MacBook staging runs it. v1.6.0 was skipped on the iMac (owner decision). Plan of v1.8.0: `docs/product/V1X-PROJECTS.md`, spec decision 49.)

## Where we are

**V1 is released as `v1.0.0` and the V1.x series (recurring bills and the Dashboard) is released as `v1.1.0`. `v1.2.0` (OOR-015, OOR-016, the deploy tooling) is released. `v1.3.0` (receipt downscale, the receipt viewer dialog, the Blades CSS base) is released. `v1.4.0` (tags) is released. `v1.5.0` (Ledger date range and saved filters, undo a payment, the Summary trend chart, backup format 4, the deploy self-test fix, the Parchment theme with a header theme menu) is released. `v1.6.0` (the rename to Nidhi Seermai with a new logo, the in-app confirmation dialog, Recent by last added or edited, versioned asset URLs, scheduled backups with an iCloud Drive copy, the deploy rename) is tagged and live on MacBook staging. `v1.7.0` (the app shell: left column, top bar, account panel, floating Add, page header and cards; the range-first Ledger with quick-picks, Reset, More filters, a Saved menu, a result line and a date sort; the column footer with version and commit) is cut by the release PR; the owner tags it.** Every milestone (M0 to M7, including M7a Tamil UI, M7b hardening and M7c category management) and the side items OOR-001 to OOR-007 are merged to `main`, each through a PR that the owner (Agni Eialarasu) merged after a review and, for UI work, a local smoke pass. The release process is in `docs/process/release.md` and the notes are in `docs/releases/v1.0.0.md`.

| Milestone | What | State |
|---|---|---|
| M0 to M6 | Skeleton, data and auth, expense CRUD, summary and Trash, rules parser and quick add, receipts, CSV, backup zip | done |
| M7a | Tamil UI: every string owner-approved, never invented; language switch; Tamil font | done |
| M7b | Hardening: login rate limit, sign-out revokes the session, CSRF and cookie review, `launchd` doc, backup runbook check, NFR-1..10 checklist (in PR #35) | done |
| M7c | Category management page (add, rename, archive, restore; "Other" protected) and the sign-in lockout message | done |
| OOR-001 to OOR-007 | Dev tooling; branding; icons (nav, actions, More menu); Tamil app name ஊரங்காடி; Sign out alignment | done |
| **Release v1.0.0** | tagged by the owner on 2026-12-06 at `7b4e671`; `just release-check` and `just release-verify` both passed | **done** |
| B0 to B5 (V1.x) | Requirements (decision 32), `recurring_bills` collection and date logic, Bills page, Mark paid and Skip (one transaction, stale check), Dashboard and new nav, backup zip format 2 (decision 33), Tamil batches T11 to T16 | done |
| OOR-008 to OOR-010 | Ledger filter lists archived categories; `just try-seed` covers bills and flags; seed script refusal messages | done |
| OOR-011 | `just deploy staging|private` with a machine guard (spec decision 34): MacBook = staging, iMac = private prod over `tailscale serve`; `docs/process/deploy.md` | done; first real deploys are the owner's steps |
| OOR-012 to OOR-014 | Private prod URL as a Tailscale Service (spec decision 35); deploy next-steps text fixed (OOR-013); the deploy selftest shows 6 failures on the iMac, logged and open (OOR-014, backlog) | done; OOR-014 open |
| OOR-015 | Row button labels that name their row on the Ledger, Trash and Categories pages (Tamil batch T17) | done, merged (#68) |
| OOR-016 | Bill detail page and payment history, history only (spec decision 36; Tamil batch T18) | done, merged (#69) |
| OOR-017 | `just try-seed` adds Phone (14 payments, History paging) and a trashed Rent payment | done, merged (#72) |
| **Release v1.1.0 (B6)** | tagged by the owner on 2026-12-06 at `2502a77`; `just release-check` and `just release-verify` both passed; GitHub Release published | **done** |
| **Release v1.2.0** | tagged by the owner on 2026-12-08 at `be4d791`; `just release-check` and `just release-verify` both passed; GitHub Release published; the iMac redeployed to the tag by the owner | **done** |
| OOR-018 | Receipt photos (JPEG, PNG, WebP, GIF) up to 25 MiB are resized to at most 2000 px JPEG with EXIF removed; PDF, HEIC, HEIF and AVIF keep 5 MiB (spec decision 38; Tamil batch T19) | done, merged (#77) |
| OOR-019 | The Receipt link opens a dialog on the same page (Tamil batch T20, term G81) | done, merged (#79) |
| OOR-020 | Spike (R3) and the CSS base swap from Pico 2.1.1 to Blades `pico.min.css` 3.1.4 (spec decision 39); browser minimum now Safari 17.5 and Chrome 123 | done, merged (#80, #81) |
| **Release v1.3.0** | tagged by the owner on 2026-12-08 at `7a3320c`; `just release-check` and `just release-verify` both passed; the owner redeployed the iMac to it on 2026-12-08 (`just deploy-status`: `ref=v1.3.0 sha=7a3320c`, healthz ok, listener our binary) | **done** |
| OOR-021 to OOR-026 (v1.4.0 tags) | OOR-021 installed-app start page `/` and the rupee prefix variable (decision 40, #88); OOR-023 Tags page, field, chips and icon (#92); OOR-024 Ledger tag filter and filtered export (#94); OOR-025 quick add `+tag` (#95); OOR-026 CSV tags column, backup format 3 and seed (#97); G1 data layer (#86); Tamil term G82 and batches T21 to T24 | done, merged |
| **Release v1.4.0 (G6)** | tagged by the owner on 2026-12-09 at `c2732ed`; `just release-check` and `just release-verify` both passed (binary 36,848,610 bytes); GitHub Release published; the iMac redeploy (`just deploy private v1.4.0`) is the owner's step | **done** |
| OOR-027 to OOR-032 (v1.5.0) | OOR-027 deploy self-test fix (#103); OOR-028 Ledger date range (#104); OOR-029 saved filters, migration `1733700000_f2_saved_filters` (#107); OOR-030 undo a payment, migration `1733800000_f3_paid_due` (#109); OOR-031 Summary chart Last 12 months (#110); OOR-032 backup format 4 with `saved_filters.csv` and `paid_due`, seed with saved filters and undoable Phone and Rent payments (#111). Tamil: terms G83 and G84, batches T25 to T28, register 436 rows | done, merged |
| OOR-033 (v1.5.0 Parchment) | Parchment palette and orange brand (`#bf5333`), the Auto, Light and Dark menu moved from Settings to a header icon button, the drift check as the last step of `just validate` (owner decision 2026-12-09, spec decision 42; docs #113, build #114, built on the iMac) | done, merged |
| **v1.6.0 rebrand and minor fixes (decisions 44 and 45, `docs/product/V1X-REBRAND.md`)** | P0 #120 and decision 45 #122 merged; NS-041 (code and in-app identity) merged as #121 (`736415f`); OOR-035 (palette v2) merged as #124 (`67c881a`); NS-044 (text-field focus ring) merged as #126 (`f7b0459`); NS-043 (deploy rename and `rename-home`) merged as #128 (`3d8da63`); OOR-036 and OOR-037 (confirmation dialog, tag delete rule) merged as #130 (`0b9b16a`); OOR-038 and OOR-034 (Recent last 10 added or edited; flaky test) merged as #133 (`364c367`); NS-045 (versioned static asset URLs) merged as #135 (`e17a785`); NS-042 (logo A) merged as #136 (`63ff864`); OOR-040 (scheduled backups, daily iCloud Drive copy; decision 47) merged as #138 (`00ca2a4`) | **all items merged; release PR open** |
| **Release v1.6.0 (P6)** | tagged by the owner on 2026-12-12 at `58b71b2`; GitHub Release published; MacBook staging runs it (`just deploy-status`: ref `v1.6.0`, sha `58b71b2`, healthz ok). **The iMac skips it** (owner decision 2026-12-13) and goes from `v1.5.0` straight to `v1.7.0` | **done (tagged); not deployed to the iMac** |
| **v1.7.0 app shell and Ledger (decision 48, `docs/product/V1X-SHELL.md`)** | S0 requirements and wireframes #140, #141; Tamil T30 #142 and T31 #144; NS-047 shell #143 (`b70eb71`); NS-050 theme buttons in one row #145 (`8101546`); NS-048 page header and cards #146 (`3d7184b`); NS-051 column footer with version and commit #147 (`e6d3d53`); docs tidy #148; OOR-039 range-first Ledger #149 (`bc2b74a`). Tamil register 469 rows; icons 27; no migration; backup format 4 | done, merged |
| **Release v1.7.0 (P7)** | release PR #150 merged as `e18e19f`; tagged by the owner on 2026-12-13 at `e18e19f` (annotated, "Nidhi Seermai v1.7.0"); `just release-check` and `just release-verify` both passed (binary 37,091,282 bytes from the tag, CI gates green); GitHub Release published 2026-12-13 05:37 UTC; MacBook staging runs `v1.7.0` (deployed 05:38 UTC), basic testing done by the owner. **Open: the full staging smoke rows (289, 294, 295 to 341), the rollback rehearsal, and the iMac move straight to `v1.7.0` (item 1 below)** | **released; iMac pending** |
| **v1.8.0 Projects (decision 49, `docs/product/V1X-PROJECTS.md`)** | S0 requirements #152; Tamil G85 #153, T32 with G86 and G87 #154, T33 #156; NS-052 data layer #158; NS-053 Projects page #159; NS-054 Project field, Ledger filter and saved filters #160; NS-056 a bill's default project #161; NS-055 project detail page #162; NS-057 totals by tag #163; NS-046 rename-home guards and seed #157. **Left:** NS-058 bill detail badge; NS-059 CSV export `project` column, backup format 5, seed, docs; Tamil T34 then NS-060 CSV import project column; P8 release. Register 546 rows | **mostly built; release pending** |
| **Release v1.5.0 (F7)** | tagged by the owner on 2026-12-09 at `ee9ffea`; `just release-check` and `just release-verify` both passed; GitHub Release published 2026-12-09 15:34 UTC; the iMac runs `v1.5.0` (owner-run `just deploy private v1.5.0`: backup `pb_data-20261209T153530Z-v1.5.0`, 4 files, 3,686,048 bytes, verified; `just deploy-status` reads ref `v1.5.0`, sha `ee9ffea`; healthz ok on 9090) | **done** |

The plan with Definitions of Done is `docs/process/build-plan.md`. The requirements are `docs/product/V1-REQUIREMENTS.md` (decisions in §11, 1 to 41; the V1.x requirements are `docs/product/V1X-RECURRING-BILLS.md` the v1.3.0 receipts and CSS base plan is `docs/product/V1X-RECEIPTS.md` and the v1.4.0 tags plan is `docs/product/V1X-TAGS.md`). UI layout and i18n design is `docs/product/UI-DESIGN.md`. The Tamil register (436 rows, all approved) is `docs/product/TAMIL-APPROVAL.md`.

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
- **Owner smoke test, on demand:** `just try <PR|branch|main>`, then `just try-seed` in a second terminal, then `just try-clean <ref>`. Rows are in `docs/process/smoke-test.md`; test accounts there are fake and local (`user@example.invalid` / `admin@example.invalid`, password `passpass`, port 8091).
- **Public repo, AGPL-3.0:** never commit `pb_data/`, `.env`, real receipts, real data or exports.

## Locked V1 decisions (summary; spec §11 is authoritative)

- INR, `Asia/Kolkata`; full category management; login required; soft-delete with Trash; receipts private; CSV import and export; backup zip; AI-assisted entry with a rules parser that only proposes.
- Parser: day-first numeric dates, `#category ^date @payment` tokens, no category aliases in V1 (V1.1 idea).
- CSV: BOM, formula-safe, preview then confirm, duplicates skipped unless opted in. Backup: includes the Trash, no credentials, not encrypted, restore is a `pb_data` copy.
- UI: Pico + one `app.css`, jade accent, light/dark/auto, mobile-first. PWA is manifest and icons only.

## Deferred past V1 (see `docs/process/backlog.md`)

Tags (v1.4.0), Smart Lists, in-app restore, receipt downscale and EXIF stripping (v1.3.0), password-protected backups, category aliases, and the ideas taken from the shelved Nidhi Seermai project (recurring bills first, then a monthly budget per category, SVG charts, projects as a grouping). Known small gaps: the Ledger filter lists only active categories, and the stacked category rows at 390px have not been checked with a screen reader.

## Next steps

1. **The iMac move to v1.7.0 is DONE (2026-12-13, owner-run).** `deploy-status` reads ref `v1.7.0`, sha `e18e19f`, healthz ok on 9090, `offsite: ok`. **Still open (owner):** on staging the smoke rows 289, 294, 295 to 341 and the rollback rehearsal (`deploy.md` step 4 undo); on the iMac smoke rows 290 to 293; the Tailscale `svc:oorangadi` removal and the installed-app re-add if not yet done. The hold on `scripts/` and `docs/process/deploy.md` is lifted; NS-046 is merged (#157). Remaining cosmetic: the `v1.6.0` wording in the historical rename section of `deploy.md` (kept as history).
2. **After v1.5.0 (iMac redeployed, GitHub Release published):** the iMac deploy self-test ran on 2026-12-09 with 91 passed, 0 failed and one SKIP (the busy-9090 independence test, because prod holds port 9090); the private dry run used a test port and resolved the default ref to `v1.5.0`, so the F6 fix (OOR-014) is confirmed on the iMac. Still open (owner): remove and add the installed app again for the orange icon and the Dashboard start page (smoke rows 181 and 249); the iMac reboot test (item 2). Merging to `main` is open.
3. **Deploys (first real runs done 2026-12-07; the names and URL in this item are the ones before v1.6.0):** the MacBook runs staging (`just deploy staging`, port 8190) and the iMac runs private prod (`just deploy private`, port 9090; `v1.1.0` on 2026-12-07, redeployed to `v1.2.0` and then `v1.3.0` by the owner on 2026-12-08) at `https://oorangadi.tail1a4155.ts.net/` as a Tailscale Service (spec decision 35; the iMac carries `tag:server`; no `BASE_PATH`). Sign-in over the tailnet and the `Secure` session cookie were checked on the iMac. Done: a second deploy makes a second backup (the owner saw three backup folders, one per deploy: `v1.1.0`, `v1.2.0` and `v1.3.0`, under `~/prod-home/_shared/backups/oorangadi`; folder names only, restore contents not checked), a receipt upload from an iPad Mini, and Arivagam moved to its own Service (owner report; recorded in its own repo). Still open (owner, smoke rows 135 to 145): a reboot test (proves start at login). The deploy selftest shows 6 failures on the iMac because the live app holds port 9090 (OOR-014, backlog).
4. **Owner checks:** VoiceOver (Safari, Cmd+F5) on the Categories rows (smoke row 108), the row labels (rows 146 to 150) and the History link (row 159); any gap becomes an OOR item. The Dependabot low alert (`imaging`, TIFF crash, no fix; TIFF receipts are not accepted) was dismissed on 2026-12-08 as tolerable risk. The installed app's `start_url` is now the Dashboard `/` (spec decision 40, OOR-021, merged in #88); it ships in `v1.4.0`, and smoke row 181 (reinstall the app, launch it) is the owner's check after that deploy.
5. **v1.3.0 receipts and the CSS base (released; spec decisions 38 and 39, `docs/product/V1X-RECEIPTS.md`):** smoke rows 161 to 180 are the new rows. The misspelled rupee prefix variable was fixed in OOR-021 (#88; smoke row 182, checked by the owner). Open backlog item: OOR-022, `Service.Trash` leaves `Entry.BillID` empty on trashed entries.
6. **v1.4.0 tags (spec decision 37, `docs/product/V1X-TAGS.md`, milestones G0a, G0b and G1 to G6):** free-form tags on expenses, a Tags page, a Ledger tag filter, quick add `+tag`, CSV and backup format 3. All built and merged (G1 #86, G2 #92, G3 #94, G4 #95, G5 #97); G6 is the release PR. Tamil: term G82 and batches T21 to T24 are in the app; the register has 436 rows. OOR-022 (Trash `BillID`, backlog) is open and independent. After the release: V2 Shop earns its own requirements doc, and the other candidates are in item 6.
7. **v1.5.0 (spec decisions 41 and 42, `docs/product/V1X-FILTERS-UNDO-CHARTS.md`, milestones F0 to F7 and P1):** all milestones are built and merged (see the table above); smoke rows 211 to 249 are the new rows. The release PR is the last step. **After the release:** the backlog items OOR-034 (a flaky ledger test, test-only fix) and OOR-035 (focus ring and field border contrast, and the "check this" outline against the orange accent) wait for the owner's decision, and the iMac self-test result is the owner's to report. **Later candidates, not scheduled:** in-app restore. Monthly budget per category is V2+. V2 Shop earns its own requirements doc. Hosted data (for example PocketBase on Fly) is a later decision.

## v1.6.0 working notes (2026-12-11)

- **Repos and clones:** this repo is `vteial/nidhi-seermai` (renamed from `vteial/oorangadi`); the shelved Vue app is `vteial/nidhi-seermai-vue-supabase`. On the iMac the Operator clone is `~/dev-home/personal/nidhi-seermai` and the Executor clone `~/dev-home/personal/nidhi-seermai-ide`, both with `origin` on the new name. GitHub forwards the old name only until the shop chat creates a new `vteial/oorangadi`, so every other clone (the MacBook) must point `origin` at `vteial/nidhi-seermai` first.
- **The prod and staging app folders are git worktrees of the Operator clone.** After moving a clone, run `git worktree repair` in it, or `just deploy` refuses with "exists but is not a worktree".
- **Deploy names (NS-043, #128 `3d8da63`):** scripts and docs now use `~/prod-home/nidhi-seermai`, `local.nidhi-seermai`, `svc:nidhi-seermai` and `NIDHI_SEERMAI_*`. An existing install moves once with `bash scripts/deploy.sh rename-home` (dry run first). MacBook staging ran it on 2026-12-12 (dry run, real run, then `just deploy staging main`; data and login carried over; healthz ok at `0b9b16a`). Still to rehearse: the rollback in `deploy.md` (step 4 undo, untested), before the iMac. Until the iMac runs it, its folders, label and Service still carry the old names.
- **Ids:** new items are `NS-nnn` from NS-041; OOR-034 to OOR-040 keep theirs.
- **Drift check:** the shared palette file is version 2 (MH-013); `app.css` has matched it since OOR-035 (#124). A Mac without `_my_works` prints `PARCHMENT CHECK SKIPPED`.
- **Next after v1.6.0:** v1.7.0 is the UI/UX redesign, with the shelved Nidhi Seermai screens as the reference and OOR-039 (filter block) inside it.

## v1.7.0 working notes (2026-12-13)

- **Direction (owner, with Apollo and Backfill screenshots):** a modern app shell. Sticky left column (full or icon mode, full by default on a laptop; a slide-in column under 768 px) with the logo and name, the user block and foldable link groups; a slim top bar with the toggle, page title and avatar; the avatar opens a right-hand account panel. OOR-039 (Ledger filter bar with chips) is included as S3. Requirements: `docs/product/V1X-SHELL.md`; decision 48; build-plan section v1.7.0.
- **Wireframes approved 2026-12-13** (clickable mock-up in chat; ASCII copies in `V1X-SHELL.md` section 10). The owner added a floating Add button (SH-21 to SH-25). The Ledger is range-first (owner requirements 2026-12-13, `V1X-SHELL.md` section 6 and wireframe 10.5, WF-L): From and To default to the 1st and last day of the month, quick-picks apply at once, Reset, More filters, date sort, Export stays newest first. The owner approves WF-L before OOR-039 is briefed. The app has no scheduled expenses.
- **Order:** S0 (docs PRs #140 and #141 merged); Tamil T30 approved and built; NS-047 merged as #143 (`b70eb71`); Tamil T31 approved 2026-12-13 (recorded, 19 rows, register 469); then NS-048, OOR-039, release P7. `hx-boost` is NS-049 (backlog, not in v1.7.0).
- **Holds (lifted 2026-12-14):** the iMac is on v1.7.0, so changes to `scripts/` and `docs/process/deploy.md` may merge again.
- **NS-051 merged as #147 (`e6d3d53`):** page footer removed from signed-in pages; the column footer shows the version and the 7-character commit (Go build info); `footer.signed_in_as` retired; smoke rows 323 to 327.
- **NS-048 merged as #146 (`3d7184b`):** page header and cards on all pages except the Ledger; one gap `--page-gap`; Summary stepper in the header; Bill detail in two columns from 1024 px; no new string or icon; smoke rows 315 to 322.
- **NS-047 merged as #143 (`b70eb71`); NS-050 (theme buttons in one row) merged as #145 (`8101546`):** the left column, top bar, account panel and floating Add; Tamil T30 keys added, `nav.more` retired; icon cap 27 (27 defined); smoke rows 295 to 314. The owner checked it locally.
- **After v1.7.0 (post-release list, status 2026-12-14):** (1) the iMac move: done; (2) the held `scripts/` and `deploy.md` cleanups: done in #157; (3) optional bill detail badge: now NS-058 in v1.8.0; (4) NS-049 (`hx-boost`): backlog, decide after the shell has been used; (5) v1.8.0 scope: Projects, in build.

## v1.8.0 working notes (2026-12-13)

- **Plan of three releases (owner, 2026-12-13):** v1.8.0 Projects (this plan), v1.9.0 insight and fast capture (monthly budget per category, Summary by project, quick-add project token and category aliases, Ledger extensions from LF-13, optional quick-add sheet), v2.0.0 trust and durability (in-app restore, password-protected backups, `hx-boost`, Smart Lists, a hosted-data decision). v1.9.0 and v2.0.0 are outlines in `V1X-PROJECTS.md` section 9; each gets its own requirements doc and decision when started.
- **What a project is:** a named, bounded effort with optional start and end dates (informational), one optional overall budget in paise, and a status Open or Closed. An expense has 0 or 1 project (a category says what was bought, a tag says what else is true, a project says which effort). A closed project is hidden from the picker but kept on old entries; a project used by an entry or bill is closed, never deleted.
- **Three small items ride along:** totals by tag on Summary (labelled non-additive; supersedes only decision 37's "no totals by tag" sentence), a bill's default project that Mark paid pre-fills, and the bill detail badge on the Back link line.
- **Data:** new `projects` collection, `project` on `ledger_entries` and `recurring_bills`, one migration, CSV `project` column, backup format 5, icon cap 28 (a Projects icon).
- **Tamil:** G85 திட்டம் (Project), G86 பட்ஜெட் (Budget), G87 திறந்தது, மூடப்பட்டது, மூடு, மீண்டும் திற. T32 (66 rows, recorded in #154) and T33 (11 rows: the By tag card and the bill project field, recorded in #156) are approved; the register has 546 rows, all "build pending". Budget must not reuse திட்டம்.
- **Order:** NS-052 (no UI, no Tamil) merges alone first; NS-053 needs T32; NS-057 and NS-058 are independent of the project items once their dependencies are merged.
- **Split (2026-12-14):** NS-059 ships the export column, backup format 5, seed and docs with no new Tamil. The CSV import half of PJ-17 needs new strings (the import hint, a column heading, row errors, the preview and result lines), so it waits for Tamil batch T34 and ships as NS-060. Both stay in v1.8.0. Next free ids: spec decision 50, backlog NS-061, Tamil batch T35.
- **Next:** briefs for NS-058 and NS-059 (parallel, different files); draft T34; then NS-060; the owner's local check of the Projects pages (`just try main`, `just try-seed`, smoke rows 342 to 370 and the NS-059 rows); then P8 (version bump to `v1.8.0`, release notes, the owner tags).

## Notes for whoever resumes

- Read `AGENTS.md` first, then `docs/process/build-plan.md`.
- Origin history: drafted on the MacBook under `~/.kiro/crew/workspace/expense-tracker/`, moved into this repo on 2026-10-30 for cross-machine portability. Machine notes (Go via Homebrew, 16 GB, one heavy process at a time) are in the owner's work-machine guide, which is not in this repo.

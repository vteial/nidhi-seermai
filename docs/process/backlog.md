[↑ Back to Docs Index](../README.md)

# Oorangadi — Backlog

> Candidate / future work and explicitly-deferred items. Not committed to any version until promoted into a requirements spec.
> Last verified: 2026-12-11.

## Deferred out of V1 (decided 2026-11-22, see spec §11–§12)
These were considered for V1 and consciously deferred — they are **not** gaps, they are choices.

| Item | Why deferred | Likely lands in |
|------|--------------|-----------------|
| Free-form tags on expenses | Done: spec decision 37, `docs/product/V1X-TAGS.md` (a multiple relation on `ledger_entries`, a Tags page, a Ledger filter, quick add `+tag`, CSV and backup format 3) | v1.4.0 |
| In-app restore (full import of a backup zip) | Needs FK, receipt-file and merge/replace validation; restore stays a `pb_data` copy | Not scheduled |
| Saved filters / Smart Lists (RTM-style saved queries) | Done: spec decision 41, `docs/product/V1X-FILTERS-UNDO-CHARTS.md` (a date range first, then saved filters) | v1.5.0 |
| Receipt downscale (OOR-018, done) | Built server-side per spec decision 38 and `docs/product/V1X-RECEIPTS.md` section 3.1 (photos up to 25 MiB resized to at most 2000 px JPEG with EXIF removed; PDF, HEIC, HEIF and AVIF keep 5 MiB; T19 strings). Client-side resizing remains a later option for upload bandwidth only. | Done (v1.3.0 R1) |

Decided in V1 (2026-11-22, spec §11 decisions 11-17): 10 seed categories, `payment_method`, `₹` amount entry with lakh/crore display, 25 per page with Load more, in-app backup zip (export only), `capture="environment"` receipt input, `#category ^date @payment` tokens.

## Planned small items (not milestones)

| Item | What | Needs from the owner | When |
|------|------|----------------------|------|
| OOR-002 Branding (done) | Shipped: awning logo (SVG), favicon, apple-touch and 192/512/maskable icons, `manifest.webmanifest` (standalone, jade, starts at `/add`), header and login logo, tagline "Every rupee, in its place.", add-page hint, and `NOTICE`. English only, no service worker. | Nothing further | Done |
| OOR-006 Tamil app name (done) | The Tamil UI shows the app name ஊரங்காடி in the brand, footer and page titles (11 register rows, decision 21 in the register). English UI, logo, manifest, README and spec keep Oorangadi. | Nothing further | Done |
| OOR-007 Sign out alignment (done) | The Sign out item in the More menu lines up with the other items. | Nothing further | Done |
| OOR-008 Ledger filter lists archived categories (done) | The Ledger category filter shows active categories only, so an entry in an archived category cannot be filtered by it (Summary still shows it). Found in the M7c review. Fixed: the filter now lists archived categories after the active ones, marked "(archived)"; Add, Edit, quick-add and import still offer active categories only. | Nothing further | Done |
| Screen-reader check of the stacked category rows | At 390px the Categories rows use CSS grid on table rows, which can drop table semantics in some browsers. Not tested with VoiceOver. Smoke row 108 holds the steps (`docs/process/smoke-test.md`). | The owner runs row 108 on a Mac and reports what VoiceOver says; any gap becomes an OOR item | V1.1 |
| Row action buttons do not name their row for screen readers (OOR-015, done) | Row buttons now carry `aria-label`s naming their row in English and Tamil while keeping visible text unchanged: the Bills page shipped with batches T15 and T16, and Ledger, Add Recent, deleted-row Undo, Trash and Categories shipped with batch T17 in OOR-015. | Nothing further | Done |
| OOR-009 and OOR-010 Seed covers V1.x (done) | `just try-seed` creates 12 bills in every state, paid entries linked to bills, a settled one-time bill and an archived category; `just try-seed <port> --bills-only` adds only that to an already-seeded database. | Nothing further | Done |
| Friendly URLs on the iMac (OOR-012, done) | Owner decision 2026-12-07 (spec decision 35): a Tailscale Service, `https://oorangadi.tail1a4155.ts.net/`, no path prefix and no `BASE_PATH`; the old `:10000` mount is retired. Path URLs were costed (103 template attributes, 56 redirects, 3 cookies, the font URL and the manifest) and not built. The `scripts/deploy.sh` next-steps text was fixed in OOR-013 (PR #64). Whether Arivagam gets its own Service is for its own session. | Nothing further for Oorangadi | Done |
| Deploy selftest shows 6 failures on the iMac (OOR-014, done; confirmed on the iMac 2026-12-09: 91 passed, 0 failed) | Earlier runs on the iMac hit 69 passed and 6 failed because port 9090 was held by the running prod app (causing private `--dry-run` checks to exit early) and the self-test compared the default private ref against a hard-coded `v1.1.0`. Fixed in OOR-027 (`v1.5.0` F6): `scripts/deploy-selftest.sh` reads the expected latest annotated tag from its clone's `origin/main` and picks free ports via test-mode-only `OORANGADI_TEST_PRIVATE_PORT` and `OORANGADI_TEST_STAGING_PORT` hooks in `scripts/deploy.sh`, plus a busy-9090 independence test. | Owner runs `OORANGADI_PROD_HOME=<temp folder> bash scripts/deploy-selftest.sh` on the iMac after merge | Done (OOR-027, F6) |
| Trash list leaves `Entry.BillID` empty (OOR-022, done) | `Service.Trash` in `internal/ledger/trash.go` selected no `le.bill` column, so `Entry.BillID` was always empty on trashed entries, while `List`, `Recent` and `Get` filled it. Fixed in OOR-022: added `le.bill` to `Service.Trash`'s SELECT so `entryRow` fills `Entry.BillID`, and added a unit test covering linked, unlinked, and cross-account trashed entries. | Nothing further | Done (OOR-022) |
| Bill detail page and payment history (OOR-016, done) | Owner decision (spec decision 36): history only, a page at `/bills/{id}`, only non-deleted linked entries, shipped with OOR-015 as `v1.2.0`. Requirements: `docs/product/V1X-RECURRING-BILLS.md` section 3.4 and 7.1. Tamil batch T18 (7 strings) approved 2026-12-08. Built in OOR-016 (`internal/ledger/bill_history.go`, `/bills/{id}`, History link on every Bills row). | Nothing further | Done |
| Undo a payment | Done: spec decision 41 (a `paid_due` field, a migration, backup format 4; refuses when the bill has moved since; payments made before v1.5.0 cannot be undone) | v1.5.0 |
| Receipts and the CSS base (v1.3.0, in progress) | Owner approved the requirements as proposed on 2026-12-08 (spec decisions 38 and 39, `docs/product/V1X-RECEIPTS.md`, milestones R0 to R5): OOR-018 (R1, receipt downscale) and OOR-019 (R2, receipt viewer modal, with Tamil batch T20 approved) are built, and OOR-020 (R4, swap from Pico 2.1.1 to Blades `pico.min.css` 3.1.4) is built. | Owner runs the R4 visual pass and tags `v1.3.0` (R5) | v1.3.0, after v1.2.0 |
| Tags (v1.4.0, released) | Owner approved the requirements as proposed on 2026-12-08 (spec decision 37, `docs/product/V1X-TAGS.md`, milestones G0a, G0b and G1 to G6). Built as OOR-023 (Tags page, field, chips), OOR-024 (Ledger filter and filtered export), OOR-025 (quick add `+tag`) and OOR-026 (CSV and backup format 3), with Tamil term G82 and batches T21 to T24. Ships in `v1.4.0`. | The owner tags `v1.4.0` | v1.4.0 |
| Rupee prefix background variable is misspelled (OOR-021, done) | `app.css` used a double-`n` typo for `--pico-card-sectioning-background-color`, so the rupee prefix on the amount field had a transparent background after the Blades swap. Fixed in OOR-021 (decision 40): corrected to `--pico-card-sectioning-background-color`, giving the rupee prefix the card-section background in light and dark modes. | Nothing further | Done (OOR-021) |
| Parchment theme and header theme switch (OOR-033, done) | Owner decision 2026-12-09 (spec decision 42): replace the jade palette with the shared Parchment palette, move the Auto, Light and Dark switch from Settings to a header icon button, recolour the brand icons and manifest, and add the Parchment drift check as the last step of `just validate`. Installed copies of the app cache the icons and theme colour, so they must be removed and added again. | Owner runs the local check (`just try`) and merges | v1.5.0 |
| Flaky ledger test (OOR-034, found 2026-12-09 on the iMac) | `TestPaidDueValidationStorageAndQueries` in `internal/ledger/undo_payment_test.go` failed once on the iMac and passed 2 of 3 reruns; it passed 12 of 12 on the MacBook. Probable cause (not proved): it asserts `Recent[0]` is the entry created last, but two entries created in the same millisecond tie on `created`. Fix: a test-only change (assert by id, or create the entries a few milliseconds apart). | Planned in v1.6.0 with OOR-038 (decision 44) | v1.6.0 |
| Focus ring and field border contrast (OOR-035, found 2026-12-09 reviewing OOR-033) | The iMac's measurements: the button focus ring is 1.61:1 in light and 2.14:1 in dark and field borders are about 1.4:1, below the 3:1 target for non-text parts. They were already below it with jade (1.78:1 and 1.43:1), so the Parchment change did not cause it. The "check this" outline differs from the orange accent by hue only (1.68:1), with a text hint beside it. | Planned in v1.6.0 before NS-042 (decision 45, palette v2 / MH-013) | v1.6.0 |
| In-app confirmation dialog (OOR-036, owner request 2026-12-10) | Every confirmation uses htmx `hx-confirm`, which opens the browser's own `confirm()` box, in 8 places: expense Delete (Ledger and Add Recent), bill Skip and Delete, bill History Skip and Undo payment, saved filter Delete, category Archive and tag Delete. Replace it with a Blades `<dialog>` (like the receipt viewer) by handling the `htmx:confirm` event in `app.js`; the messages keep their approved English and Tamil text. Any new button string needs Tamil approval first. | Planned in v1.6.0 (decision 44, `V1X-REBRAND.md`) | v1.6.0 |
| Tag delete confirms only when the tag is in use (OOR-037, owner request 2026-12-10) | Owner wants no confirmation when the tag has 0 expenses, and the confirmation naming the count otherwise. Today TG-8 (`V1X-TAGS.md`) always asks. On `main` in Chrome the confirmation did show for tags with 1 and 0 expenses, so the owner's "no confirmation" report was not reproduced (browser and device not yet known). Changes TG-8, so it needs a spec decision. | Planned in v1.6.0 (decision 44), with OOR-036 | v1.6.0 |
| Recent shows the last 10 added or edited (OOR-038, owner decision 2026-12-10) | Recent on Add and on the Dashboard sorts by expense date (`occurred_on DESC`, 5 rows), so a back-dated expense does not appear. Owner decision: show the last 10 added or edited, by `updated` (the field already exists). `DeleteTag` saves every tagged expense, so it must clear the tag without bumping `updated`; a Trash restore counts as an edit. The Ledger keeps sorting by expense date. Changes UI-DESIGN 5.1. | Planned in v1.6.0 (decision 44, `V1X-REBRAND.md`) | v1.6.0 |
| Ledger filter block redesign (OOR-039, owner request 2026-12-10) | The result does not say which filters produced it: the month, From and To, category, tag and search sit in one block, a date range silently overrides the month (only a hint says so), and Total this filter does not name the filter. Direction: group the filters by type (period, category, tag, notes), show the active filters as removable chips above the results, and fold Saved filters into the same block. | Owner's UI brainstorm first (mock-ups), then a spec decision | v1.7.0 (UI/UX redesign) |
| Scheduled PocketBase backups (OOR-040, owner request 2026-12-10) | Today the backups are a verified data copy at each deploy, the Settings zip (no restore) and a manual `pb_data` copy; nothing runs between deploys and every copy is on the iMac disk. PocketBase's own backups (admin `/_/`, Settings, Backups: schedule, keep N, optional S3) are already in the app. Needs: `scripts/deploy.sh` leaves `data/backups` out of its copy; a schedule while the iMac is awake (Arivagam uses 11:00 IST); a restore test with `launchd` on staging; a `backup-restore.md` section; the spec's "only full backup" line updated. Where the off-machine copy goes is open. | Planned in v1.6.0 (decision 44); owner chooses the off-machine copy before the brief | v1.6.0 |
| Receipt link opens a new tab without saying so (OOR-019, done) | The Receipt link on an expense row had `target="_blank"`. Fixed in OOR-019 (`v1.3.0` R2): row and edit links now open the receipt viewer modal on the same page, and the modal's "Open in a new tab" footer link says it opens a new tab. | Nothing further | Done (v1.3.0 R2) |
| Recurring bills requirements doc (done) | Approved 2026-12-06 as `docs/product/V1X-RECURRING-BILLS.md` (spec decision 32). Built as B0 to B5 and released as `v1.1.0` (B6); the plan is in the V1.x table in `docs/process/build-plan.md`. | Nothing further | Done |

## Deferred ideas

| Item | Why deferred | Likely lands in |
|------|--------------|-----------------|
| A second app account on private prod for testing | Owner decision 2026-12-10: no second account on the iMac; testing uses staging on the MacBook (`just deploy staging`) or `just try`. V1 is single-user (`AUTH_MODE=single`, one seeded account). | Not planned; multi-account is V3 |
| Offline entry (service worker, local queue, sync) | Needs a sync and conflict design; V1 is local and online-only. A shop till is the real use case. | V2, decided with the frontend |
| Phone access over HTTPS (for example a Tailscale proxy in front of 127.0.0.1) | Done on the iMac: a Tailscale Service in front of `127.0.0.1:9090` (spec decision 35). The app still binds to localhost only (NFR-4). | Done (OOR-011, OOR-012) |
| Revoke a session on sign-out | Done: sign-out rotates the user's token key, so an old cookie stops working (spec decision 31) | Done (M7b) |
| Login rate limiting | Done: 5 failures in 15 minutes per peer address, then HTTP 429 (spec decision 31); the built-in limiter did not cover the app's `/login` route | Done (M7b) |

## Ideas from Nidhi Seermai (reviewed 2026-12-05)

Nidhi Seermai (`vteial/nidhi-seermai`, private, shelved June 2026) is an earlier project: a Vue 3 + Supabase app for project cash flow and recurring obligations. It is not a feature superset of Oorangadi; its spec excludes everyday expenses. Only the ideas below fit Oorangadi. Review was from its docs and sprint tracker, not its source code. Nothing here is committed to a version; promote an item through a spec decision.

| Item | What Nidhi Seermai had | Oorangadi shape | Likely lands in |
|------|------------------------|-----------------|-----------------|
| **Recurring bills (main intent)** | Billing cycle (monthly, quarterly, yearly), next payment date, mark paid (advances the date, one-time items settle), payment history, cancel-at date, priority | A `recurring_bills` collection per account (name, amount in paise, category, cycle, next due date, active). "Mark paid" writes a normal `ledger_entries` row (`direction=out`) and advances the due date. The ledger stays the only record of money. | V1.x (owner decision 2026-12-06, the first item of the V1.x series); own requirements doc first |
| Cash-flow figures | Normalized monthly burn (quarterly / 3, yearly / 12, truncated), next-30-days outflow, "due soon" tag at 2 days or fewer | Computed from `recurring_bills`, integer paise, shown on Summary and in a Due list. No floats. | V1.x, with recurring bills |
| Tags | Free-form chips, tag filter, rename and delete | Done: spec decision 37, `V1X-TAGS.md` | v1.4.0 |
| Saved filters | Not present | Done: spec decision 41 | v1.5.0 |
| Monthly budget per category | Per-project `budget_cents` and a utilization bar | One optional monthly limit per category, shown as a bar on Summary. Needs a spec decision (V1 non-goal today). Owner decision 2026-12-06: moved to V2+. | V2+ |
| Summary charts | Category donut, project breakdown, 6 to 12 month trend (Chart.js) | Done: spec decision 41. One server-rendered SVG chart (Last 12 months; the category list already has bars), no chart library, no JS build step | v1.5.0 |
| Projects (jobs) as a grouping | First-class projects with status and per-project totals | Likely a tag or an optional `project` field on the ledger; decide with V2 (shop jobs, events, suppliers) | V2 |
| Calendar of due and logged dates | Month grid with payment density | Only worth it once recurring bills exist (they shipped in `v1.1.0`) | Not scheduled |
| Rule-based insights | Burn change, payment clusters, long-running subscriptions | Deterministic server code; low priority | V2+ |
| Cross-account security test | Playwright tests that try to read another user's rows | Go integration test that a second account cannot read or write the first account's rows | V3 (multi-user), earlier if cheap |
| Landing, FAQ, Terms and Privacy pages | Marketing site | Not needed until V3 deployment | V3 |

Not adopted, with reasons: push notifications (needs a cloud service; conflicts with local-first), Capacitor mobile shell (frontend is decided at V2), Supabase/Vue stack (Oorangadi is Go + PocketBase), sync-based offline (see Deferred ideas), shareable snapshots (needs public hosting; V3 at the earliest).

## Dependency watch

| Dependency | Status | Decision |
|------------|--------|----------|
| Blades CSS 3.1.4 — Pico core fork (`css/pico.min.css`, vendored as `internal/web/static/pico.min.css`) | Maintained MIT fork of Pico CSS (`open-sveti/blades`); Pico v2.1.1 was archived upstream (2026-12-05). | Swapped from Pico v2.1.1 in OOR-020 (decision 39, `v1.3.0` R4), keeping the `--pico-*` variables, moving the jade palette and `margin: 0` on `.app-header nav details.dropdown` into `app.css`, and raising minimum browsers to Safari 17.5 / Chrome 123 due to `light-dark()`. Update deliberately; re-run the visual pass after an upgrade. |
| htmx v2.0.11 (vendored) | Maintained upstream. | Update deliberately; re-run the smoke plan after an upgrade. |

Alternatives that were considered and not chosen (2026-12-08): a small hand-written stylesheet on our own CSS variables (smallest dependency, most work) and Simple.css (classless, MIT, maintained). A swap needs a full dark-mode and 390px pass by the owner either way.

## Future versions (from the roadmap, spec §10)

> **Decision 43 (2026-12-10):** V2 Shop and V3 Multi-user Shop below are no longer planned for this app; the shop is a separate repository named Oorangadi. This app becomes Nidhi Seermai (decision 44, v1.6.0); the UI/UX redesign is v1.7.0. The lines below are history.

- **V2 — Shop:** items/stock (≤100), sales (`direction=in`), cash drawer/reconciliation; retire htmx → SvelteKit *or* Flutter; deployable. Earns its own `V2-SHOP-REQUIREMENTS.md`.
- **V1.x series (started 2026-12-06):** recurring bills and the Dashboard shipped as `v1.1.0`. Row button labels (OOR-015) and the bill detail page with payment history (OOR-016) are merged and ship as `v1.2.0`. `v1.3.0` is planned as receipts and the CSS base (decisions 38 and 39, `V1X-RECEIPTS.md`); tags follow as `v1.4.0` (decision 37, `V1X-TAGS.md`). Saved filters, in-app restore and the other deferred items above are not scheduled. Monthly budget per category is V2+.
- **V3 — Multi-user Shop:** staff accounts, roles/permissions, multi-org, deployed (Fly/Railway + Litestream).

## Open questions (none blocking V1)
*(V1 requirements are complete; add here if new questions surface during implementation.)*

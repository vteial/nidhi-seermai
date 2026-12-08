[↑ Back to Docs Index](../README.md)

# Oorangadi — Backlog

> Candidate / future work and explicitly-deferred items. Not committed to any version until promoted into a requirements spec.
> Last verified: 2026-12-08.

## Deferred out of V1 (decided 2026-11-22, see spec §11–§12)
These were considered for V1 and consciously deferred — they are **not** gaps, they are choices.

| Item | Why deferred | Likely lands in |
|------|--------------|-----------------|
| Free-form tags on expenses | Planned: spec decision 37, `docs/product/V1X-TAGS.md` (a multiple relation on `ledger_entries`, a Tags page, a Ledger filter, quick add `+tag`, CSV and backup format 3) | v1.4.0 |
| In-app restore (full import of a backup zip) | Needs FK, receipt-file and merge/replace validation; restore stays a `pb_data` copy | Not scheduled |
| Saved filters / Smart Lists (RTM-style saved queries) | Adds an entity and UI. Useful only with a date range in the Ledger (it shows one month at a time) and with tags, so it follows v1.4.0 | After tags |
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
| Deploy selftest shows 6 failures on the iMac (OOR-014, found 2026-12-07 reviewing PR #64) | Running `OORANGADI_PROD_HOME=<temp folder> bash scripts/deploy-selftest.sh` on the iMac gives 69 passed and 6 failed, the same on `origin/main` and on the PR branch, so no PR caused it. Failing: "private allowed with model iMac20,1", "role file 'private' overrides a MacBook model (private allowed)", "control: a plain temp folder is still a test home (fake iMac honoured)", "private default ref is the latest annotated tag on origin/main (v1.1.0)", "the refusal names AppVersion", "private 'main' succeeds with local main behind and deploys origin/main". The run also printed that port 9090 is held by the real prod binary and skipped the private placeholder and plist tests. Cause not investigated; the iMac's real model (`Mac15,5`, no role file in the temp home) and the running prod app are the first things to check. Not yet run on the MacBook. | Owner decides whether to brief an executor: find the cause, then make the selftest independent of the host's model and ports. The script is run by hand and is not in `just gates`, CI or `just validate`. | V1.x, small |
| Trash list leaves `Entry.BillID` empty (OOR-022, found 2026-12-08 reviewing PR #86) | `Service.Trash` in `internal/ledger/trash.go` selects no `le.bill` column, so `Entry.BillID` is always empty on trashed entries, while `List`, `Recent` and `Get` fill it. Found by the OOR-021 executor and confirmed on `main` by reading the query. I found no code path that reads `BillID` from a trashed entry today (`internal/bills/service.go` reads its own rows), so there is no known user-visible effect; it matters if a later feature needs the bill link on a trashed expense (for example the open question of what happens to a bill's due date when its paying expense is trashed). Fix: add `le.bill` to the select and a test; one line plus a test. | Owner decides whether to brief it alone or club it with the next ledger item | V1.x, small |
| Bill detail page and payment history (OOR-016, done) | Owner decision (spec decision 36): history only, a page at `/bills/{id}`, only non-deleted linked entries, shipped with OOR-015 as `v1.2.0`. Requirements: `docs/product/V1X-RECURRING-BILLS.md` section 3.4 and 7.1. Tamil batch T18 (7 strings) approved 2026-12-08. Built in OOR-016 (`internal/ledger/bill_history.go`, `/bills/{id}`, History link on every Bills row). | Nothing further | Done |
| Undo a payment (later) | Reversing a Mark paid exactly needs a new field on `ledger_entries` recording the due date it paid, a migration and backup format 3; it must refuse when the bill has moved since. Trashing the paying expense must not do it silently. Not built; not scheduled. | Owner decides if wanted after using the history page | Later |
| Receipts and the CSS base (v1.3.0, in progress) | Owner approved the requirements as proposed on 2026-12-08 (spec decisions 38 and 39, `docs/product/V1X-RECEIPTS.md`, milestones R0 to R5): OOR-018 (R1, receipt downscale) and OOR-019 (R2, receipt viewer modal, with Tamil batch T20 approved) are built, and OOR-020 (R4, swap from Pico 2.1.1 to Blades `pico.min.css` 3.1.4) is built. | Owner runs the R4 visual pass and tags `v1.3.0` (R5) | v1.3.0, after v1.2.0 |
| Tags (v1.4.0, planned) | Owner approved the requirements as proposed on 2026-12-08 (spec decision 37, `docs/product/V1X-TAGS.md`, milestones G0a, G0b and G1 to G6); relabelled from v1.3.0 by decision 38. Nothing is built. G0b still needs the Tamil glossary term "Tag" and the Tamil batch for G2 (it blocks G2, not G1). | Owner approves the glossary term and the Tamil batch | v1.4.0, after v1.3.0 |
| Rupee prefix background variable is misspelled | `app.css` line 191 uses `--pico-card-sectionning-background-color` (double n); the variable does not exist in Pico or Blades, so the rupee prefix on the amount field has a transparent background today. Fixing the spelling would give it the card-section background, a small visible change. Found in the R3 spike (2026-12-08); not fixed in the CSS swap so that the swap stays a no-change PR. | The owner decides whether the prefix should have a background | After the CSS swap |
| Receipt link opens a new tab without saying so (OOR-019, done) | The Receipt link on an expense row had `target="_blank"`. Fixed in OOR-019 (`v1.3.0` R2): row and edit links now open the receipt viewer modal on the same page, and the modal's "Open in a new tab" footer link says it opens a new tab. | Nothing further | Done (v1.3.0 R2) |
| Recurring bills requirements doc (done) | Approved 2026-12-06 as `docs/product/V1X-RECURRING-BILLS.md` (spec decision 32). Built as B0 to B5 and released as `v1.1.0` (B6); the plan is in the V1.x table in `docs/process/build-plan.md`. | Nothing further | Done |

## Deferred ideas

| Item | Why deferred | Likely lands in |
|------|--------------|-----------------|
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
| Tags | Free-form chips, tag filter, rename and delete | Planned: spec decision 37, `V1X-TAGS.md` | v1.4.0 |
| Saved filters | Not present | Planned after tags; needs a date range in the Ledger first | After tags |
| Monthly budget per category | Per-project `budget_cents` and a utilization bar | One optional monthly limit per category, shown as a bar on Summary. Needs a spec decision (V1 non-goal today). Owner decision 2026-12-06: moved to V2+. | V2+ |
| Summary charts | Category donut, project breakdown, 6 to 12 month trend (Chart.js) | Server-rendered SVG or CSS only, no chart library, no JS build step | Not scheduled |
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
- **V2 — Shop:** items/stock (≤100), sales (`direction=in`), cash drawer/reconciliation; retire htmx → SvelteKit *or* Flutter; deployable. Earns its own `V2-SHOP-REQUIREMENTS.md`.
- **V1.x series (started 2026-12-06):** recurring bills and the Dashboard shipped as `v1.1.0`. Row button labels (OOR-015) and the bill detail page with payment history (OOR-016) are merged and ship as `v1.2.0`. `v1.3.0` is planned as receipts and the CSS base (decisions 38 and 39, `V1X-RECEIPTS.md`); tags follow as `v1.4.0` (decision 37, `V1X-TAGS.md`). Saved filters, in-app restore and the other deferred items above are not scheduled. Monthly budget per category is V2+.
- **V3 — Multi-user Shop:** staff accounts, roles/permissions, multi-org, deployed (Fly/Railway + Litestream).

## Open questions (none blocking V1)
*(V1 requirements are complete; add here if new questions surface during implementation.)*

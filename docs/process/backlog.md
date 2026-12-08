[↑ Back to Docs Index](../README.md)

# Oorangadi — Backlog

> Candidate / future work and explicitly-deferred items. Not committed to any version until promoted into a requirements spec.
> Last verified: 2026-12-05.

## Deferred out of V1 (decided 2026-11-22, see spec §11–§12)
These were considered for V1 and consciously deferred — they are **not** gaps, they are choices.

| Item | Why deferred | Likely lands in |
|------|--------------|-----------------|
| Free-form tags on expenses | Needs a many-to-many table, filter UI and parser syntax | V1.1 |
| In-app restore (full import of a backup zip) | Needs FK, receipt-file and merge/replace validation; restore stays a `pb_data` copy | V1.1 |
| Saved filters / Smart Lists (RTM-style saved queries) | Adds an entity and UI; month and category filters cover V1 | V1.1 |
| Client-side receipt downscale | Only if 5 MB rejections become a complaint | V1.1 |

Decided in V1 (2026-11-22, spec §11 decisions 11-17): 10 seed categories, `payment_method`, `₹` amount entry with lakh/crore display, 25 per page with Load more, in-app backup zip (export only), `capture="environment"` receipt input, `#category ^date @payment` tokens.

## Planned small items (not milestones)

| Item | What | Needs from the owner | When |
|------|------|----------------------|------|
| OOR-002 Branding (done) | Shipped: awning logo (SVG), favicon, apple-touch and 192/512/maskable icons, `manifest.webmanifest` (standalone, jade, starts at `/add`), header and login logo, tagline "Every rupee, in its place.", add-page hint, and `NOTICE`. English only, no service worker. | Nothing further | Done |
| OOR-006 Tamil app name (done) | The Tamil UI shows the app name ஊரங்காடி in the brand, footer and page titles (11 register rows, decision 21 in the register). English UI, logo, manifest, README and spec keep Oorangadi. | Nothing further | Done |
| OOR-007 Sign out alignment (done) | The Sign out item in the More menu lines up with the other items. | Nothing further | Done |
| OOR-008 Ledger filter lists archived categories (done) | The Ledger category filter shows active categories only, so an entry in an archived category cannot be filtered by it (Summary still shows it). Found in the M7c review. Fixed: the filter now lists archived categories after the active ones, marked "(archived)"; Add, Edit, quick-add and import still offer active categories only. | Nothing further | Done |
| Screen-reader check of the stacked category rows | At 390px the Categories rows use CSS grid on table rows, which can drop table semantics in some browsers. Not tested with VoiceOver. Smoke row 108 holds the steps (`docs/process/smoke-test.md`). | The owner runs row 108 on a Mac and reports what VoiceOver says; any gap becomes an OOR item | V1.1 |
| Row action buttons do not name their row for screen readers | The row buttons say only "Edit", "Delete", "Rename", "Archive" or "Restore" (Ledger, Trash and Categories; the Bills page already has the labels, batch T15 and T16). A screen-reader user who tabs through the buttons hears the same word repeated with no category or expense. Table navigation gives the context; tabbing does not. Found by reading the templates, not yet confirmed with VoiceOver (smoke row 108). Proposed fix: an `aria-label` on each row button that adds the name, for example "Rename {name}" and "Edit {amount} {category}". Visible text stays as it is. Every label is a new string in both languages, so it needs a Tamil batch approved first, and the Bills page (B2) should ship with its labels from the start. | Owner confirms with row 108, then approves the Tamil batch | V1.x, next |
| OOR-009 and OOR-010 Seed covers V1.x (done) | `just try-seed` creates 12 bills in every state, paid entries linked to bills, a settled one-time bill and an archived category; `just try-seed <port> --bills-only` adds only that to an already-seeded database. | Nothing further | Done |
| Friendly URLs on the iMac (OOR-012, done) | Owner decision 2026-12-07 (spec decision 35): a Tailscale Service, `https://oorangadi.tail1a4155.ts.net/`, no path prefix and no `BASE_PATH`; the old `:10000` mount is retired. Path URLs were costed (103 template attributes, 56 redirects, 3 cookies, the font URL and the manifest) and not built. The `scripts/deploy.sh` next-steps text was fixed in OOR-013 (PR #64). Whether Arivagam gets its own Service is for its own session. | Nothing further for Oorangadi | Done |
| Deploy selftest shows 6 failures on the iMac (OOR-014, found 2026-12-07 reviewing PR #64) | Running `OORANGADI_PROD_HOME=<temp folder> bash scripts/deploy-selftest.sh` on the iMac gives 69 passed and 6 failed, the same on `origin/main` and on the PR branch, so no PR caused it. Failing: "private allowed with model iMac20,1", "role file 'private' overrides a MacBook model (private allowed)", "control: a plain temp folder is still a test home (fake iMac honoured)", "private default ref is the latest annotated tag on origin/main (v1.1.0)", "the refusal names AppVersion", "private 'main' succeeds with local main behind and deploys origin/main". The run also printed that port 9090 is held by the real prod binary and skipped the private placeholder and plist tests. Cause not investigated; the iMac's real model (`Mac15,5`, no role file in the temp home) and the running prod app are the first things to check. Not yet run on the MacBook. | Owner decides whether to brief an executor: find the cause, then make the selftest independent of the host's model and ports. The script is run by hand and is not in `just gates`, CI or `just validate`. | V1.x, small |
| Bill detail page and payment history (OOR-016, decided 2026-12-08) | Owner decision (spec decision 36): history only, a page at `/bills/{id}`, only non-deleted linked entries, shipped with OOR-015 as `v1.2.0`. Requirements: `docs/product/V1X-RECURRING-BILLS.md` section 3.4 and 7.1. Tamil batch T18 (7 strings) approved 2026-12-08. Built after OOR-015 merges (shared i18n files). | Owner approves T18 | v1.2.0 |
| Undo a payment (later) | Reversing a Mark paid exactly needs a new field on `ledger_entries` recording the due date it paid, a migration and backup format 3; it must refuse when the bill has moved since. Trashing the paying expense must not do it silently. Not built; not scheduled. | Owner decides if wanted after using the history page | Later |
| Recurring bills requirements doc (done) | Approved 2026-12-06 as `docs/product/V1X-RECURRING-BILLS.md` (spec decision 32). Built as B0 to B5 and released as `v1.1.0` (B6); the plan is in the V1.x table in `docs/process/build-plan.md`. | Nothing further | Done |

## Deferred ideas

| Item | Why deferred | Likely lands in |
|------|--------------|-----------------|
| Offline entry (service worker, local queue, sync) | Needs a sync and conflict design; V1 is local and online-only. A shop till is the real use case. | V2, decided with the frontend |
| Phone access over HTTPS (for example a Tailscale proxy in front of 127.0.0.1) | V1 binds to localhost only (NFR-4); phone camera capture needs HTTPS | Optional test setup, or V2 deployment |
| Revoke a session on sign-out | Tokens are stateless; sign-out only clears the cookie | M7 hardening |
| Login rate limiting | Use PocketBase's built-in rate limiter | M7 hardening |

## Ideas from Nidhi Seermai (reviewed 2026-12-05)

Nidhi Seermai (`vteial/nidhi-seermai`, private, shelved June 2026) is an earlier project: a Vue 3 + Supabase app for project cash flow and recurring obligations. It is not a feature superset of Oorangadi; its spec excludes everyday expenses. Only the ideas below fit Oorangadi. Review was from its docs and sprint tracker, not its source code. Nothing here is committed to a version; promote an item through a spec decision.

| Item | What Nidhi Seermai had | Oorangadi shape | Likely lands in |
|------|------------------------|-----------------|-----------------|
| **Recurring bills (main intent)** | Billing cycle (monthly, quarterly, yearly), next payment date, mark paid (advances the date, one-time items settle), payment history, cancel-at date, priority | A `recurring_bills` collection per account (name, amount in paise, category, cycle, next due date, active). "Mark paid" writes a normal `ledger_entries` row (`direction=out`) and advances the due date. The ledger stays the only record of money. | V1.x (owner decision 2026-12-06, the first item of the V1.x series); own requirements doc first |
| Cash-flow figures | Normalized monthly burn (quarterly / 3, yearly / 12, truncated), next-30-days outflow, "due soon" tag at 2 days or fewer | Computed from `recurring_bills`, integer paise, shown on Summary and in a Due list. No floats. | V1.x, with recurring bills |
| Tags | Free-form chips, tag filter, rename and delete | Already planned (see Deferred out of V1) | V1.1 |
| Saved filters | Not present | Already planned | V1.1 |
| Monthly budget per category | Per-project `budget_cents` and a utilization bar | One optional monthly limit per category, shown as a bar on Summary. Needs a spec decision (V1 non-goal today). Owner decision 2026-12-06: moved to V2+. | V2+ |
| Summary charts | Category donut, project breakdown, 6 to 12 month trend (Chart.js) | Server-rendered SVG or CSS only, no chart library, no JS build step | V1.1 |
| Projects (jobs) as a grouping | First-class projects with status and per-project totals | Likely a tag or an optional `project` field on the ledger; decide with V2 (shop jobs, events, suppliers) | V2 |
| Calendar of due and logged dates | Month grid with payment density | Only worth it once recurring bills exist | After recurring bills |
| Rule-based insights | Burn change, payment clusters, long-running subscriptions | Deterministic server code; low priority | V2+ |
| Cross-account security test | Playwright tests that try to read another user's rows | Go integration test that a second account cannot read or write the first account's rows | V3 (multi-user), earlier if cheap |
| Landing, FAQ, Terms and Privacy pages | Marketing site | Not needed until V3 deployment | V3 |

Not adopted, with reasons: push notifications (needs a cloud service; conflicts with local-first), Capacitor mobile shell (frontend is decided at V2), Supabase/Vue stack (Oorangadi is Go + PocketBase), sync-based offline (see Deferred ideas), shareable snapshots (needs public hosting; V3 at the earliest).

## Dependency watch

| Dependency | Status | Decision |
|------------|--------|----------|
| Pico CSS v2.1.1 (vendored in `internal/web/static/`) | Archived upstream; v2.1.1 is the final release (2026-12-05). Nothing breaks: the file is vendored and embedded. | Keep for V1. Record in `VENDOR.md`. Revisit if a browser change breaks the UI (patch the vendored copy and `app.css` first) or when the V2 frontend is chosen. |
| htmx v2.0.11 (vendored) | Maintained upstream. | Update deliberately; re-run the smoke plan after an upgrade. |

If we ever need a replacement CSS layer, candidates to compare then (not now): a small hand-written stylesheet on our own CSS variables (smallest dependency, most work), Simple.css (classless, MIT, maintained), or a community Pico fork under its own name (drop-in variables, but unproven). A change would touch every template and needs a full dark-mode and 390px pass.

## Future versions (from the roadmap, spec §10)
- **V2 — Shop:** items/stock (≤100), sales (`direction=in`), cash drawer/reconciliation; retire htmx → SvelteKit *or* Flutter; deployable. Earns its own `V2-SHOP-REQUIREMENTS.md`.
- **V1.x series (started 2026-12-06):** recurring bills and the Dashboard shipped as `v1.1.0`. Next candidates: row button labels on the Ledger, Trash and Categories pages, a bill detail page with payment history, then tags, saved filters and the other V1.1 items above. Monthly budget per category is V2+.
- **V3 — Multi-user Shop:** staff accounts, roles/permissions, multi-org, deployed (Fly/Railway + Litestream).

## Open questions (none blocking V1)
*(V1 requirements are complete; add here if new questions surface during implementation.)*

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
| OOR-002 Branding | Logo (inline SVG using `currentColor`), wordmark, favicon, apple-touch and 192/512 icons, `manifest.webmanifest` (standalone, jade theme colour, start at `/add`), header logo in the nav, English tagline, and a `NOTICE` saying the name and logo are not licensed for reuse in forks (the AGPL covers the code). No service worker. | Logo direction, tagline, Tamil name if wanted (Tamil text goes through the approval register, never invented) | After M2b-2 and M3, before M7 |

## Deferred ideas

| Item | Why deferred | Likely lands in |
|------|--------------|-----------------|
| Offline entry (service worker, local queue, sync) | Needs a sync and conflict design; V1 is local and online-only. A shop till is the real use case. | V2, decided with the frontend |
| Phone access over HTTPS (for example a Tailscale proxy in front of 127.0.0.1) | V1 binds to localhost only (NFR-4); phone camera capture needs HTTPS | Optional test setup, or V2 deployment |
| Revoke a session on sign-out | Tokens are stateless; sign-out only clears the cookie | M7 hardening |
| Login rate limiting | Use PocketBase's built-in rate limiter | M7 hardening |

## Dependency watch

| Dependency | Status | Decision |
|------------|--------|----------|
| Pico CSS v2.1.1 (vendored in `internal/web/static/`) | Archived upstream; v2.1.1 is the final release (2026-12-05). Nothing breaks: the file is vendored and embedded. | Keep for V1. Record in `VENDOR.md`. Revisit if a browser change breaks the UI (patch the vendored copy and `app.css` first) or when the V2 frontend is chosen. |
| htmx v2.0.11 (vendored) | Maintained upstream. | Update deliberately; re-run the smoke plan after an upgrade. |

If we ever need a replacement CSS layer, candidates to compare then (not now): a small hand-written stylesheet on our own CSS variables (smallest dependency, most work), Simple.css (classless, MIT, maintained), or a community Pico fork under its own name (drop-in variables, but unproven). A change would touch every template and needs a full dark-mode and 390px pass.

## Future versions (from the roadmap, spec §10)
- **V2 — Shop:** items/stock (≤100), sales (`direction=in`), cash drawer/reconciliation; retire htmx → SvelteKit *or* Flutter; deployable. Earns its own `V2-SHOP-REQUIREMENTS.md`.
- **V3 — Multi-user Shop:** staff accounts, roles/permissions, multi-org, deployed (Fly/Railway + Litestream).

## Open questions (none blocking V1)
*(V1 requirements are complete; add here if new questions surface during implementation.)*

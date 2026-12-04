[↑ Back to Docs Index](../README.md)

# Oorangadi — Backlog

> Candidate / future work and explicitly-deferred items. Not committed to any version until promoted into a requirements spec.
> Last verified: 2026-12-04.

## Deferred out of V1 (decided 2026-11-22, see spec §11–§12)
These were considered for V1 and consciously deferred — they are **not** gaps, they are choices.

| Item | Why deferred | Likely lands in |
|------|--------------|-----------------|
| Free-form tags on expenses | Needs a many-to-many table, filter UI and parser syntax | V1.1 |
| In-app restore (full import of a backup zip) | Needs FK, receipt-file and merge/replace validation; restore stays a `pb_data` copy | V1.1 |
| Saved filters / Smart Lists (RTM-style saved queries) | Adds an entity and UI; month and category filters cover V1 | V1.1 |
| Client-side receipt downscale | Only if 5 MB rejections become a complaint | V1.1 |

Decided in V1 (2026-11-22, spec §11 decisions 11-17): 10 seed categories, `payment_method`, `₹` amount entry with lakh/crore display, 25 per page with Load more, in-app backup zip (export only), `capture="environment"` receipt input, `#category ^date @payment` tokens.

## Future versions (from the roadmap, spec §10)
- **V2 — Shop:** items/stock (≤100), sales (`direction=in`), cash drawer/reconciliation; retire htmx → SvelteKit *or* Flutter; deployable. Earns its own `V2-SHOP-REQUIREMENTS.md`.
- **V3 — Multi-user Shop:** staff accounts, roles/permissions, multi-org, deployed (Fly/Railway + Litestream).

## Open questions (none blocking V1)
*(V1 requirements are complete; add here if new questions surface during implementation.)*

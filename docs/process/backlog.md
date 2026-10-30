[↑ Back to Docs Index](../README.md)

# Oorangadi — Backlog

> Candidate / future work and explicitly-deferred items. Not committed to any version until promoted into a requirements spec.
> Last verified: 2026-10-30.

## Deferred out of V1 (decided 2026-10-30, see spec §11–§12)
These were considered for V1 and consciously deferred — they are **not** gaps, they are choices.

| Item | Why deferred | Likely lands in |
|------|--------------|-----------------|
| Free-form tags on expenses | Adds filter/UX surface; not load-bearing for V2 | Backlog / maybe V2 |
| In-app "export all / import all" button | copy-`pb_data` + CSV already cover V1 backup | Backlog |
| Native camera capture (receipts) | File picker is enough on mobile-web; camera matters for the V2 till app | V2 (Flutter) |
| Saved filters / Smart Lists (RTM-style saved queries) | Nice, not V1-critical | Backlog |

## Future versions (from the roadmap, spec §10)
- **V2 — Shop:** items/stock (≤100), sales (`direction=in`), cash drawer/reconciliation; retire htmx → SvelteKit *or* Flutter; deployable. Earns its own `V2-SHOP-REQUIREMENTS.md`.
- **V3 — Multi-user Shop:** staff accounts, roles/permissions, multi-org, deployed (Fly/Railway + Litestream).

## Open questions (none blocking V1)
*(V1 requirements are complete; add here if new questions surface during implementation.)*

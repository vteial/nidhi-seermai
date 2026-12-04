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

## Tooling evaluations

### CopilotKit — evaluated 2026-10-30, NOT adopted (reconsider only for a future React insights surface)
[CopilotKit](https://www.copilotkit.ai/) is a **React/JS frontend SDK** for in-app AI copilots (React hooks like `useCoAgent`, generative UI where the agent renders React components, shared agent↔frontend state, human-in-the-loop). Works with Next.js / Vite / Remix / TanStack — **React-first; no Svelte, no Flutter, no Go/htmx**.

**Verdict: does not fit V1, must not drive the V2 frontend choice.**
- **V1 (Go + html/template + htmx):** no React to attach to; adopting it would drag React + Node + a build step in, violating NFR-1/NFR-2 (one Go binary, no `node_modules`). It is also the *opposite* of V1's AI philosophy — the spec's hard invariant (NFR-10) is a deterministic parser that **proposes, never writes**, offline and zero-cost; CopilotKit sells a live, model-backed, action-taking copilot.
- **V2 (SvelteKit *or* Flutter):** CopilotKit is React-only, so choosing it would force the V2 frontend to React/Next — collapsing the "SvelteKit or Flutter" option and ruling out the leaned-toward Flutter till app. A shop till writing sales still wants fast deterministic entry, not an agent with write authority.
- **Possible future fit (V3+):** a *separate* React-based analytics/"ask my shop data" surface (RAG copilot + generative UI) is where CopilotKit would genuinely shine — additive, isolated from the PocketBase core, not touching the till. Revisit only then.

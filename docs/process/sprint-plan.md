[↑ Back to Docs Index](../README.md)

# Oorangadi — Sprint Plan & Dev Process

> The **map** (what to build, in what order, what can run in parallel) and the
> **method** (how a coordinator drives it). The live *you-are-here* state lives
> separately in `sprint-tracker.md` (born when Sprint 0 starts), not here.
> A projection of [`../product/V1-REQUIREMENTS.md`](../product/V1-REQUIREMENTS.md).
> Last verified: 2026-10-30. Interactive view: Sprint Plan artifact (slug `4e09de9bff16d64b`).

---

## 0. What this is — and what it is NOT

- **`sprint-plan.md` (this file)** = static intent. The capability tree, epic
  definitions, dependency graph, parallel waves. Changes only when scope changes.
- **`sprint-tracker.md` (future)** = live state. Which epic is in which lane
  right now, branch, PR, CI. Changes constantly; read by the live dashboard board.

Keep them separate on purpose: the plan is the map, the tracker is the dot on it.
Conflating them (one file doing both) is the thing this process improves on versus
the earlier Saranidhi `SPRINT_TRACKER.md` model.

---

## 1. Dev process — coordinator-centric & parallel-native

> **Design goal:** more effective than the Saranidhi / RBAC-platform / Arivagam
> processes *for a coordinator*. Those are human-paced, serial, single-PR. They
> work when you drive one agent at a time. Oorangadi's planning rule 3 (parallel)
> breaks that assumption, so the process is rebuilt around **dispatch, not doing.**

### 1.1 The four upgrades (vs. the earlier three projects)

1. **The plan is the dependency contract.** "What can I start?" is not a daily
   judgment call — it is *computed*: an epic is **startable** the moment every
   entry in its `depends_on` is `done`. The coordinator reads the tree and
   dispatches; it never re-derives readiness by hand.
2. **Lanes, not a queue.** The old loop was one branch → PR → merge → next. Here
   a wave's epics are **concurrent branches / worktrees**, each a separate agent
   or Antigravity handoff. The coordinator keeps N lanes full and unblocks the
   stuck — a dispatcher, not a doer.
3. **A machine-readable ready-queue.** Each epic below carries a small structured
   block (`status / depends_on / lane / branch / pr`). "What's ready" and "what's
   blocked on what" are computable from it — no prose-parsing. This is what makes
   the live board (and later, auto-dispatch) possible.
4. **Gates stay human; dispatch goes auto.** The firm rule is untouched — **a
   human gates every merge, the AI never merges to `main`.** What gets smarter is
   everything *before* the gate: pick what's ready, spin the worktree, run
   `validate-local`, open the PR. Mechanical work automates; judgment stays human.

### 1.2 The loop (per epic)

```mermaid
flowchart LR
    R{"ready?<br/>deps all done"} -->|yes| DS["dispatch<br/>feat/&lt;epic&gt; worktree"]
    DS --> BU["build<br/>slice + tests"]
    BU --> G0{"gate-0<br/>validate-local"}
    G0 -->|red| BU
    G0 -->|green| PR["PR + CI green"]
    PR --> HG{{"HUMAN GATE<br/>review + squash-merge"}}
    HG -->|changes| BU
    HG -->|merged| DN["done<br/>unblocks dependents"]
    DN -.-> R
```

```
ready?  → coordinator picks a startable epic (deps all done)
dispatch → cut feat/<epic> worktree off main; hand to an agent/Antigravity
build   → agent implements the vertical slice + tests
gate-0  → validate-local must be green (build + vet + test) — automatable
PR      → open PR; CI green
GATE    → ***human reviews & merges*** (squash, delete branch) — never the AI
done    → mark epic done in the tracker → unblocks its dependents
```

### 1.3 Parallel dispatch rules

- Two epics may occupy the **same wave** only if they (a) share no `depends_on`
  chain and (b) touch **different files**. Both are declared per-epic below, so a
  collision is visible before dispatch, not discovered at merge.
- Each parallel lane is its own `git worktree` (or Antigravity handoff) so
  working trees never collide. Shared services (the one PocketBase/SQLite) are
  single-writer — serialize any migration-touching work.
- **D-core stays solo** even though it is parallel-eligible: it is the riskiest
  piece and the one most likely to need steering.

### 1.4 Definition of Done (per epic)

`validate-local` green **and** the epic's stated "Done when" demonstrably true
**and** a human-gated PR merged. Docs that must move in lockstep at epic close:
this file's epic `status`, the tracker, and (if scope shifted) the spec.

---

## 2. Capability tree

```mermaid
flowchart TD
    S0["Sprint 0 · Walking Skeleton<br/><i>enabling, not a feature</i>"]
    A["Epic A · Capture an expense<br/><i>write-path spine · pre-fill-aware form</i>"]
    B["B · Categories"]
    C["C · Filter + Summary †"]
    D["D-core · AI parser"]
    E1["E1 · Receipts"]
    E2["E2 · Trash"]
    F["F · CSV in/out"]
    G["Epic G · Polish<br/><i>needs the UI surfaces</i>"]

    S0 --> A
    A --> B & C & D & E1 & E2 & F
    B & C & D & E1 & E2 & F --> G

    classDef scaffold stroke-dasharray: 5 5
    class S0 scaffold
```

† C is split-ready (C1 filter / C2 summary) if it runs heavy.

Read it as a tree, not a timeline — "what must exist before what", no dates.

---

## 3. Parallel waves

| Wave | Epics | Concurrency | Why |
|------|-------|-------------|-----|
| 0 | Sprint 0 | solo | foundation everything needs |
| 1 | A | solo | the write-path spine; nothing parallel yet |
| 2 | B · C · D-core · E1 · E2 · F | **6 parallel** | all depend only on A; none share files |
| 3 | G | solo | needs all UI surfaces to exist first |

```mermaid
flowchart LR
    subgraph W0["Wave 0 · solo"]
        S0["Sprint 0"]
    end
    subgraph W1["Wave 1 · solo"]
        A["A · Capture"]
    end
    subgraph W2["Wave 2 · 6 parallel lanes (one worktree each)"]
        direction TB
        B["B"]
        C["C"]
        D["D-core"]
        E1["E1"]
        E2["E2"]
        F["F"]
    end
    subgraph W3["Wave 3 · solo"]
        G["G · Polish"]
    end
    W0 --> W1 --> W2 --> W3
```

---

## 4. Epics (machine-readable)

> Each block is the ready-queue record. `status`: `todo` \| `in-flight` \|
> `review` \| `done`. `depends_on`: epic ids that must be `done` first.
> `lane`: the wave. Keep these accurate — the live board + dispatch read them.

### Sprint 0 — Walking Skeleton  _(enabling)_
```yaml
id: sprint-0
status: todo
depends_on: []
lane: 0
branch: ~
pr: ~
```
Recipes (`default`, `setup-local`, `env-doctor`, `validate-local`, `start-local`,
`stop-local`, `status-local`, `seed-local`, `validate-docs` — the shared
Arivagam/Saranidhi vocabulary, no new verbs); package layout
(`cmd/server`, `internal/service`, `internal/parser`, `internal/web`,
`migrations/`); PocketBase-as-library boot; migrate the 4 collections; `seed-local`
seeds one `personal` account + local user + the 8 default categories; login
(`AUTH_MODE=single`); `/healthz`; bind 127.0.0.1; minimal CI (`validate-local`).
**NOT now:** Docker/Fly, Litestream, React/Node, new recipe verbs, speculative abstractions.
**Done when:** `just start-local` serves at 127.0.0.1 behind login, `seed-local`
has migrated+seeded, `/healthz` green — on an otherwise empty app.

### Epic A — Capture an expense  _(spine)_
```yaml
id: A
status: todo
depends_on: [sprint-0]
lane: 1
branch: ~
pr: ~
```
A pre-fill-aware expense form (consumes a proposal; **empty when no AI**, so
FR-AI5 is structural) → server-side validate → commit once → newest-first list.
Folds in the AI pre-fill *wiring* so the form is never rebuilt by D-core later.
**FRs:** FR-1..5, FR-8, FR-19, FR-PM1, FR-UI1, FR-UI3, FR-AI3, FR-AI5.
**Done when:** I can add / edit / delete an expense and see it listed; the form
accepts a proposal but works fully empty.

### Epic B — Category management
```yaml
id: B
status: todo
depends_on: [A]
lane: 2
branch: ~
pr: ~
```
Add / rename / archive categories; the 8 seeded defaults are editable.
**FRs:** FR-6, FR-7. **Done when:** I can manage my category list and changes
reflect in the add form.

### Epic C — Filter + Summary  _(†split-ready: C1 filter / C2 summary)_
```yaml
id: C
status: todo
depends_on: [A]
lane: 2
branch: ~
pr: ~
```
Filter the ledger by month/category; monthly + per-category totals. Pre-authorized
split line if it runs heavy. **FRs:** FR-9, FR-9a, FR-10..15.
**Done when:** I can narrow the list and glance at this month's total + top categories.

### Epic D-core — AI rules parser  _(solo in its wave)_
```yaml
id: D-core
status: todo
depends_on: [A]
lane: 2
branch: ~
pr: ~
```
The deterministic parser **behind the AIParser seam**: amount/date/category
parsing + `#cat ^date` mini-syntax. Pure logic, no UI (wiring lives in A).
**Proposes, never writes.** **FRs:** FR-AI1, FR-AI2, FR-AI4, FR-AI6..9, FR-UI2.
**Done when:** typed text → a correct proposal; A's form renders+highlights it;
no DB write from the parser.

### Epic E1 — Receipts
```yaml
id: E1
status: todo
depends_on: [A]
lane: 2
branch: ~
pr: ~
```
Attach / replace / remove a receipt file on an expense. **FRs:** FR-A1..A3.
**Done when:** I can attach a receipt and view/replace/remove it.

### Epic E2 — Trash
```yaml
id: E2
status: todo
depends_on: [A]
lane: 2
branch: ~
pr: ~
```
Soft-delete sets `deleted_at`; a trash view lists deleted entries with
undo/restore + audit fields. **FRs:** FR-S1..S4.
**Done when:** I can delete an expense, find it in trash and restore it.

### Epic F — CSV import/export
```yaml
id: F
status: todo
depends_on: [A]
lane: 2
branch: ~
pr: ~
```
Export (filtered or full) to CSV; import with a dry-run preview. **FRs:** FR-16, FR-17.
**Done when:** I can export, and import a CSV after previewing what it will do.

### Epic G — Polish
```yaml
id: G
status: todo
depends_on: [A, B, C, E1, E2, F]
lane: 3
branch: ~
pr: ~
```
Keyboard-first entry, empty/onboarding states, Indian ₹ digit grouping.
**FRs:** FR-UI4, FR-UI5, FR-UI6.
**Done when:** fast keyboard entry, a sensible first-run screen, correctly-grouped ₹ amounts.

---

## 5. The live tracker & board (future, not yet)

When Sprint 0 starts, `sprint-tracker.md` is born as the live state file, and a
KiroCrew **Dashboard page** (built via the `dashboard` skill — page + TypedDict
contract + provider + parity test) folds that state into a Backlog / In-flight /
Review / Done board. Refresh is **event-driven** (the lifecycle action that
changes state refreshes the view), never a polling cron. Until real work is in
flight, an empty board adds nothing over this plan — so it waits.

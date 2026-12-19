[↑ Back to Docs Index](../README.md)

# Nidhi Seermai — Ask: questions about your own data, and Add by typing (recorded for planning, not scheduled)

**Status:** requirements for phase 1 and an outline of later phases, **not scheduled**. Owner request 2026-12-19: a small "Ask AI" interface, living in the third column (`V1X-CONTEXT-PANE.md`), that can both answer questions about the owner's own expenses and help enter one. The owner's choices: both jobs, a local model is enough for now, English first and Tamil after, and only the minimal, must-have part in phase 1, to be extended later. Recorded as spec decision 66 in `V1-REQUIREMENTS.md`. Nothing here is built; the owner re-reviews it when a release is planned.

## 1. Background (read from the spec and the code at `af0b359`)

- The spec already has an `AIParser` seam (§5.6, FR-AI1 to FR-AI9) selected by `AI_MODE`: `rules` (the default, deterministic Go, offline), `local`, `cloud` and `none`. It turns text into an expense **proposal** that pre-fills the form. Only `rules` and `none` are implemented; `local` and `cloud` are accepted but behave like `none` (the quick-add box is hidden) and log one startup warning.
- NFR-10: a parser only proposes, only deterministic server code after the user's Save writes, every query is scoped by `account`, and the app works with `AI_MODE=none`. `rules` mode makes no network call.
- **Ask is a different job from `AIParser`.** `AIParser` turns text into an entry. Ask answers a question about existing entries, so it needs its own small seam and it must be read-only.

## 2. Scope by phase

| Phase | Items | What it gives |
|---|---|---|
| **1 (this doc, MUST)** | NS-105, NS-106 | Rules-based Ask in English with two question kinds, and an Add mode that reuses the quick-add parser. No model, no network. |
| 2 (outline only) | NS-107, NS-108 | Tamil questions and answers; a local model (Ollama) that proposes the same query plan, with the rules planner as fallback. |
| 3 (outline only) | NS-109 and ideas in section 6 | Cloud bring-your-own-key; more question kinds; follow-up questions. |

| Id | Item | Depends on |
|---|---|---|
| NS-105 | The `Asker` seam, the rules planner, the Go executor and the answer with its proof link, on a `/ask` page and as a view in the context pane (AK-1 to AK-9, AK-11 to AK-12) | S0 (the pane view needs NS-102; the `/ask` page does not) |
| NS-106 | The Add mode of the same box, through the existing quick-add parser (AK-10) | NS-105 |
| NS-107 | Tamil: question keywords and answer strings (batch T47, owner approval first) | NS-105 |
| NS-108 | Local model planner through Ollama behind the same seam (section 6) | NS-105 |
| NS-109 | Cloud bring-your-own-key planner (section 6) | NS-108 |

NS-105 and NS-106 both edit `app.css`, `app.js`, the en message catalog, the smoke plan and the build plan, so they merge one at a time, NS-105 first. NS-107 to NS-109 have no requirement text beyond section 6.

## 3. The seam

```
interface Asker {
    Plan(question, ctx) -> QueryPlan | NotUnderstood
}
ctx       = { categories, projects, tags (names, this account only), today, tz }
QueryPlan = { kind: total | by_category,
              from, to,                 // inclusive dates in APP_TZ
              category?, project?, tag?,
              understood: text }        // the phrases the planner used
```

The planner never touches the database. The **executor** is plain Go and is the only code that reads entries. Every backend (the rules planner now, a model later) returns the same `QueryPlan`; the executor validates it before running it.

## 4. Phase 1 requirements

- **AK-1 (MUST)** One new package holds the `Asker` interface, `QueryPlan`, the rules planner and the executor. It is separate from `AIParser` and shares no state with it. It imports `internal/money` for amounts and uses no floats anywhere.
- **AK-2 (MUST)** Question kinds in phase 1, no others:
  - `total`: how much was spent, for a range and optional filters.
  - `by_category`: the same range split by category (words such as "by category", "breakdown", "per category", "top categories").
  A question that fits neither is **not understood** (AK-6). No question can ever create, change or delete anything.
- **AK-3 (MUST)** The rules planner reads English only and is deterministic. **Ranges** (matched case-insensitively): `today`, `yesterday`, `this week` and `last week` (Monday to Sunday), `this month`, `last month`, `last N days` (N from 1 to 366), `this financial year` and `last financial year` (1 April to 31 March, as the Summary presets), `last 12 months`, and a month name with an optional year (`in november`, `in nov 2026`; with no year it is the latest such month not after today, as the quick-add date rule says). With no range the question means **this month**, and the answer says so. **Filters:** a word that equals a whole word of exactly one category name (the same rule as quick-add), or the explicit tokens `#category`, `+tag` and `~project`, which win over words. An unknown or ambiguous filter is not guessed.
- **AK-4 (MUST)** The **executor** runs the plan with the same queries and rules as Summary: signed-in account only, trashed entries excluded, integer paise, the 3-year range cap with the approved `error.range.*` strings, and money shown with the existing formatter. It is read-only and adds no migration and no backup change.
- **AK-5 (MUST)** The **answer** has three parts: a sentence with the number, a **Used** line stating exactly what was applied (the kind, the range with its dates, each filter, and "this month (assumed)" when no range was given), and a **proof link** to the Summary or Ledger URL that shows the same numbers (the existing `from`, `to` and filter parameters), so the owner can check any answer in one click. `by_category` lists the categories with amounts, largest first, and their total.
- **AK-6 (MUST)** When any part of the question is not understood or is ambiguous, the answer **does not guess a number**. It says which words it did not understand and shows three example questions. A question is never partly answered with a part silently ignored.
- **AK-7 (MUST)** Surfaces: a full page `GET /ask?q=…` (a normal form with a text box; the question is in the URL so it works without JavaScript, can be bookmarked and needs no write), and, once the context pane exists (NS-102), the same content as a pane view opened from a button. Both render the same partial. No conversation is kept: each question is independent. The question text is not stored and not logged.
- **AK-8 (MUST)** `AI_MODE`: with `rules` (the default) Ask works; with `none` Ask is hidden and `/ask` answers 404, as quick-add is hidden today; `local` and `cloud` behave like `none` in phase 1, with the existing startup warning.
- **AK-9 (MUST)** Quality: English only in phase 1. New strings go in `en.json` with register rows; until Tamil batch T47 is approved the Tamil UI shows English for them (the register rule). No new JavaScript library and no CSP change; at most about 40 lines in `app.js`. Checked at 390, 1280 and 1600 px, light and dark, with a Tamil-language UI still working. Buttons at least 44 px high on a phone. The entry point may use one new icon (the cap is 28 and 27 are in use); more than one needs the owner's decision.
- **AK-10 (MUST, NS-106)** The box has two explicit modes, **Ask** and **Add**, chosen by the user and never guessed from the text (a wrong guess on money is worse than one extra tap). Add sends the text through the existing quick-add parser and opens the same pre-filled form quick-add opens; the user reviews and presses Save. Add never writes anything, keeps the `#`, `^`, `@`, `+`, `~` tokens, and is hidden when quick-add is hidden.
- **AK-11 (MUST)** Safety: Ask is a `GET`, read-only, rate-limited like other pages, and every query is scoped by `account`. The planner receives only the question text and the names of the account's own categories, projects and tags, today's date and the time zone, never amounts and never note text.
- **AK-12 (MUST)** Tests: the planner is table-tested with every range, filter and token rule above, and with questions that must be **not understood**; the executor is tested against a seeded account and a second account to show no leak; the proof link is parsed back and must give the same total.

## 5. Examples (phase 1)

| Question | Plan | The Used line says |
|---|---|---|
| How much did I spend last month? | total, last month | Total spent, last month (1 Nov to 30 Nov 2026) |
| food this financial year | total, this financial year, category Food & Dining | Total spent, this financial year, category Food & Dining |
| spend by category in november | by_category, month of November | By category, November 2026 |
| total ~Goa trip +fuel | total, this month (assumed), project Goa trip, tag fuel | Total spent, this month (assumed), project Goa trip, tag fuel |
| why is my bill so high | not understood | (no number; three examples are shown) |

## 6. Later phases (outline, for the owner to re-review)

- **NS-107 Tamil.** Tamil question keywords (ranges, kinds, the word for "spent" and the like) and the Tamil answer strings, as batch T47. The owner approves every Tamil word before it is built; nothing is written until then.
- **NS-108 Local model.** With `AI_MODE=local`, a model served by Ollama on the same machine or the home network proposes the same `QueryPlan` as strict JSON (a schema, not free text). Go validates it: the kind is in the whitelist, the dates are valid and within the cap, and every category, project and tag name resolves to one of the account's own. Anything else is discarded and the **rules planner answers instead**, so the box works when the model is off or slow (FR-AI5). The model gets only what AK-11 allows, so note text can never steer it. Whether `local` also makes `AIParser` real is decided then, not now.
- **NS-109 Cloud.** Bring your own key, off by default, key only in an environment variable, the same privacy rule, a per-day question cap, and an explicit setting to turn it on. Needs its own decision.
- **Ideas, not items:** compare two ranges, budget status, bills due, biggest expenses, the calculator tape proposed from a question (the owner still presses Use in amount), and follow-up questions, which need a decision on keeping a conversation across page loads (CP-12 in `V1X-CONTEXT-PANE.md`).

## 7. Wireframes (low fidelity)

### 7.1 The Ask view in the context pane (1600 px and wider)

```
+--------------+---------------------------------+-----------------------+
| left column  | the page, as it was             | Ask              [x]  |
|              |                                 | (Ask) (Add)           |
|              |                                 | [ how much on food  ] |
|              |                                 | [ last month?  ][Ask] |
|              |                                 |                       |
|              |                                 | You spent 4,210.00    |
|              |                                 | Used: total, last     |
|              |                                 | month (1 Nov to 30    |
|              |                                 | Nov 2026), Food &     |
|              |                                 | Dining                |
|              |                                 | Open in Summary       |
+--------------+---------------------------------+-----------------------+
```

### 7.2 Not understood

```
| Ask                                 |
| [ why is my bill so high ]    [Ask] |
|                                     |
| I could not read: "why", "bill".    |
| Try:                                |
|  - How much did I spend last month? |
|  - Spend by category this month     |
|  - Food this financial year         |
```

## 8. Smoke rows (reserved)

The build PRs add rows from the next free number: each range and kind; a filter by word, by `#`, `+` and `~`; an unknown word gives a not-understood answer with no number; the proof link shows the same total; `/ask` works without JavaScript; `AI_MODE=none` hides it; a second account never sees the first's totals; Add mode fills the form and does not save; Tamil UI still shows English for the new strings.

## 9. Open questions and risks

| Item | Note |
|---|---|
| Rules coverage | A fixed grammar will miss many natural questions. That is accepted for phase 1; the not-understood answer must be helpful, and the local model in NS-108 is the way to widen it. |
| Model size | A small local model may be weak at Tamil and at sticking to the schema. NS-108 starts with an English trial on the owner's machines and reports before anything is built on it. |
| Entry point | The button to open Ask needs a place (the top bar or the pane) and probably one icon. Decided in the NS-105 brief with the owner. |
| Add and Ask in one box | Two explicit modes cost a tap but avoid a wrong guess. Reconsider only after the owner has used both. |
| Cloud | Expense data is personal. NS-109 stays off by default and needs its own decision before any work. |

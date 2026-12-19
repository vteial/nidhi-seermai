[↑ Back to Docs Index](../README.md)

# Nidhi Seermai — The context pane, a third column on the right (recorded for planning, not scheduled)

**Status:** requirements and low-fidelity wireframes, **not scheduled**. Owner request 2026-12-19: on a large screen the page body leaves blank space on both sides, so add a third column on the right that shows information: select an expense in the Ledger and its details appear there in view mode, press Edit and the same place switches to edit mode. On medium and small screens the same column is a right drawer. Later the same place is meant to hold an **Ask AI** interface. Recorded as spec decision 65 in `V1-REQUIREMENTS.md`. It amends SH-8 (one content width) and SH-23 (the floating Add button) in `V1X-SHELL.md`. Nothing here is built; the owner re-reviews it when a release is planned.

## 1. Where the shell is today (read from `V1X-SHELL.md` and `app.css` at `3cfd589`)

- Two columns: a sticky left column (full mode 17 rem, icon mode 4.5 rem, hidden under 768 px) and the page body.
- The body is capped at `--oor-max-width: 64rem` and centred (SH-8, "no Wide variant", owner decision 2026-12-13). From 1024 px the root font size is 118.75%, so 1 rem is 19 px.
- By that arithmetic the body stops filling the width at about **1540 px** (17 rem + 64 rem = 81 rem = 1539 px). Below that there is no blank space; a 13-inch MacBook (1280 to 1440 px) has none. This figure is computed from the CSS and is **measured first** in NS-102 (CP-14).
- Edit is a full page (`/expenses/{id}/edit`, `edit.html`). `GET /expenses/{id}` returns a single row fragment. Bills and Projects have their own detail pages. Pages are full page loads with htmx used inside them, no `hx-boost`.

## 2. Goal and non-goals

**Goal:** one reusable slot at the right of the shell that shows one thing about the selected item, first an expense's details and its edit form, without leaving the list, and that later can also hold Ask AI.

**Non-goals (this slice):**

- No Ask AI, and no empty "Ask AI" tab or placeholder. The slot is built for it; the AI gets its own decision (CP-12).
- No pane for the Add page, Summary, Dashboard, Bills or Projects in the first two items. NS-104 is the later follow-up for Bills and Projects.
- No resizing or dragging of the pane, no multi-select, no second pane.
- No change to the 64 rem body cap while the pane is closed.
- No `hx-boost`, no new JS library, no change to the CSP.

## 3. Items

| Id | Item | Depends on |
|---|---|---|
| NS-102 | The pane slot, the drawer, the URL state and the Ledger entry in **view mode** (CP-1 to CP-9, CP-11 to CP-14) | S0, T46 |
| NS-103 | **Edit mode** in the pane for a Ledger entry (CP-10) | NS-102 |
| NS-104 | The same pane for a Bill and a Project (their detail pages stay) | NS-102 |

NS-102 and NS-103 both edit `app.css`, `app.js`, the Ledger templates, the smoke plan and the build plan, so they merge one at a time, NS-102 first. NS-104 is a later idea and has no requirement text yet. Tamil batch **T46** (T45 is reserved for the calculator, NS-100) is drafted and approved by the owner before NS-102 is briefed.

## 4. Requirements

**The slot and where it shows**

- **CP-1 (MUST)** The shell gets one `<aside id="context-pane" aria-label="…">` after `<main>`. It is a single, content-agnostic slot: whatever fills it is a server-rendered partial, loaded with htmx. Pages that do not use it render it empty and hidden, so no page pays for it.
- **CP-2 (MUST)** From **1600 px** (**PROPOSED**; the first build reports the measured body widths and the owner may lower it to 1440 px) the pane is an **inline third column**: 22 rem wide, `position: sticky` from the bottom of the top bar to the bottom of the window with its own scroll. The body flexes between the left column and the pane; the 64 rem cap stays. At 1600 px with the full left column the body is about 45 rem (about 860 px), wider than the 682 px body of the icon-mode layout at 768 px that already works.
- **CP-3 (MUST)** When nothing is selected the pane takes **no width** and is not in the tab order, so the body keeps today's layout. (Consequence: on a very wide screen the blank sides are still there until something is selected. What an idle pane could show is an open question, section 8.)
- **CP-4 (MUST)** Under 1600 px the same element is a **right drawer** that slides over a dimmed page: `min(26rem, 100vw)` wide, a full-width sheet under 480 px. While it is open `<main>` and the left column are `inert`, focus moves to the pane heading, and Esc, a click on the dimmed area and the Close button close it and return focus to the row that opened it. Motion is a short slide and none under `prefers-reduced-motion`. This is the same pattern as the left drawer (SH-7), so the JS is shared.

**Selection and the URL**

- **CP-5 (MUST)** The selected entry is part of the URL: the Ledger URL gains `entry=<id>` and keeps every filter parameter. The server renders the pane for that entry in the full page response, so a reload, a bookmark, Back and Forward and a no-JavaScript browser all work. With JavaScript, selecting a row fetches the pane partial (`hx-get`, target `#context-pane`) and pushes the same URL (`hx-push-url`), without reloading the list or losing its scroll position.
- **CP-6 (MUST)** Only the signed-in account's own, not-trashed entries can be shown. Any other `entry` value (another account, trashed, unknown, malformed) renders the page as if the parameter were absent, with no error and no information. Every query stays scoped by `account`.
- **CP-7 (MUST)** The way to select: the category and amount line of a Ledger card becomes a link to the `entry=` URL (its accessible name is the existing row text). The card's own buttons (Delete, Edit, Duplicate) keep their meaning. The selected card has `aria-current="true"` and a visible accent edge. Selecting another card replaces the pane content. Close removes `entry` from the URL.

**View mode (NS-102)**

- **CP-8 (MUST)** The pane in view mode shows, from top to bottom: a heading (the category), the amount, the date, the full note (the card truncates it), the project, the tags, the payment method, the receipt (a link to the existing receipt viewer) and the line of dates created and changed. Below that, the actions: **Edit**, **Duplicate** and **Delete**, with Delete at the left, as on the card. Delete keeps its in-app confirmation and, on success, closes the pane and removes the row. It is one partial (`expense_detail`) used for both the inline column and the drawer.
- **CP-9 (MUST)** The floating Add button: in the inline layout it stays at the bottom right of the **body column**, never over the pane; it is hidden while the drawer is open (SH-23 already hides it while a dialog is open). The sticky Ledger header keeps its `top` and the pane's sticky `top` uses the same top bar height variable.

**Edit mode (NS-103)**

- **CP-10 (MUST)** Edit in the pane loads the edit form into the pane (`GET /expenses/{id}/edit` answers a fragment when the request is an htmx request). **Save** posts, and on success the pane returns to view mode and the Ledger row updates in place (an out-of-band swap of the row), with no full reload. A validation error shows beside the field inside the pane and keeps what was typed. **Cancel**, Esc and Close leave without saving and discard changes, the same as leaving the Edit page today. The full-page `/expenses/{id}/edit` route stays for browsers without JavaScript, for deep links and for the Edit button on the Add page's Recent list. The form is the same partial as the page, so the two cannot drift. (Form drafts, NS-071, do not cover edit forms and are not added here.)

**Future and quality**

- **CP-11 (MUST)** No new JavaScript library. The added JS (open, close, focus return, `inert`, selected-row marking) is one small addition to `app.js`, under about 100 lines, and works with `allowEval:false`. The CSP is unchanged.
- **CP-12 (NOTE)** **Ask AI (future, needs its own decision).** The slot is content-agnostic so the AI can be a second view in it. Three things are deliberately left open until then: a conversation outlives a page load, but pages are full loads, so keeping it across navigation needs `hx-boost` or `sessionStorage` (decide with the AI decision, not now); the AI only proposes and the user's Save writes, as today; and the app works with `AI_MODE=none`, so no part of the pane may need the AI. The calculator tape (NS-100) could also dock in the pane on wide screens; that is optional and not part of this slice.
- **CP-13 (MUST)** Quality: landmark `<aside>` with a label; the pane heading takes focus when it opens by user action; Tamil labels wrap and nothing has a fixed width; buttons at least 44 px high on a phone; checked at 390, 768, 1024, 1280, 1600 and 1920 px, English and Tamil, light and dark; no sideways scroll; the Ledger scroll position and filters survive selecting, editing and closing.
- **CP-14 (MUST)** The first step of NS-102 is a measurement, reported in the PR body: the real body width at 1280, 1440, 1536, 1680 and 1920 px with the left column in full and icon mode, so that the 1600 px breakpoint in CP-2 and the 22 rem width are confirmed or changed with data. A change needs the owner's yes.

## 5. Wireframes (low fidelity)

### 5.1 Wide, 1600 px and wider, an entry selected (inline third column)

```
+--------------+----------------------------------------+-------------------+
| ^ Nidhi S.   | [<<]  Ledger                           | Groceries      [x]|
| (AE) Agni E. +----------------------------------------+-------------------+
|--------------| [filter bar]                           | 820.00            |
| OVERVIEW     | [Dec 2026 x] [Food x]       Clear all  | 12 Dec 2026       |
|  Dashboard   | Total . Dec 2026 . Food        4,210   | Cash              |
| MONEY        |                                        |                   |
|  Add         | 12 Dec                                 | Weekly shop with  |
| >Ledger<     | +-----------------------------+        | the full note     |
|  Bills       | | Groceries             820   | <----  | shown here, not   |
| INSIGHTS     | | weekly shop...              |        | cut to one line.  |
|  Summary     | | Home . #food    Receipt     |        |                   |
| ORGANISE     | | [Delete]   [Edit][Duplicate]|        | Project: Home     |
|  Categories  | +-----------------------------+        | Tags: food        |
|  Tags        | | Dinner                640   |        | Receipt: view     |
| DATA         | | ...                         |        | Added 12 Dec      |
|  Trash       | +-----------------------------+        |                   |
| v1.12 . abc  |                       ( + Add )        | [Delete] [Edit]   |
+--------------+----------------------------------------+ [Duplicate]       |
                                                         +-------------------+
```

### 5.2 Wide, nothing selected (the pane takes no width)

```
+--------------+---------------------------------------------------------+
| left column  | [<<]  Ledger                                            |
|              | ...body as today, capped at 64 rem and centred...       |
+--------------+---------------------------------------------------------+
```

### 5.3 Edit mode in the pane

```
+-----------------------------------+      the list row updates in place
| Edit entry                     [x]|      when Save succeeds; the pane
+-----------------------------------+      then returns to view mode
| Amount     [ 820.00 ]             |
| Date       [ 2026-12-12 ]         |
| Category   [ Groceries v ]        |
| Payment    [ Cash v ]             |
| Note       [ Weekly shop...     ] |
| Project    [ Home v ]   Tags [..] |
|                                   |
| [Cancel]                  [Save]  |
+-----------------------------------+
```

### 5.4 Medium (768 to 1599 px): the pane is a right drawer over a dimmed page

```
+--+-----------------------------------+------------------------+
|  | [<<] Ledger                       |/// dimmed ///| Groceries [x]
|L | ...list stays where it was...     |/// page   ///| 820.00        |
|  |                                   |/// inert  ///| 12 Dec 2026   |
|  |                                   |///        ///| ...           |
+--+-----------------------------------+--------------+---------------+
   Esc, the dimmed area or [x] closes it; focus returns to the card.
```

### 5.5 Phone (under 480 px): a full-width sheet

```
+---------------------------+
| [x]  Groceries            |
| 820.00 . 12 Dec 2026      |
| Cash . Home . #food       |
| Weekly shop...            |
| Receipt: view             |
| [Delete]  [Edit][Dupl.]   |
+---------------------------+
```

## 6. Tamil

Batch **T46** (to be drafted, owner approval before NS-102 is briefed). Expected new rows: the pane's accessible name, the Close button's label if no approved one exists, and a heading for the edit form in the pane. Everything else reuses approved keys (Edit, Duplicate, Delete, Receipt, the field labels, Save, Cancel). The Operator checks the register for existing keys first and drafts only what is missing. The Tamil text is the owner's to approve; nothing is written here.

## 7. Smoke rows (reserved)

The build PRs add rows from 572 (or the next free number). Expected: select a Ledger entry at 1600 and 1920 px and see the inline pane; the same at 1280 px as a drawer; reload and Back with `entry=` in the URL; an `entry` of another account's or a trashed entry shows nothing; Edit, Save with an error, Save, Cancel and Esc in the pane; Delete in the pane; Tamil at 390 px; Ledger filters and scroll survive; the floating Add button never covers the pane.

## 8. Open questions and risks

| Item | Note |
|---|---|
| Breakpoint | 1600 px is a proposal. At 1440 px the body would be about 700 px, still wider than the 682 px that already works at 768 px. The measurement (CP-14) decides. The owner's 13-inch MacBook gets the drawer at the proposed value. |
| Idle pane | CP-3 collapses an empty pane, so blank sides remain on a big screen until something is selected. Options for later: show the Ledger total and the month's budget status there, or the recent activity. Not decided; each would be a new requirement. |
| Dirty edit | Selecting another row, Cancel and Close discard an unsaved edit without asking, as leaving the Edit page does now. If this loses data in practice, a "discard changes?" step is a small follow-up. |
| Two paths | Every action exists as a full page and as a pane fragment. The shared partials and the tests for the htmx and non-htmx answers keep them equal. |
| Size | The shell, CSS, Ledger templates, two handlers, tests and many smoke rows: two PRs, one at a time. |
| Ask AI state | A conversation that survives navigation needs a decision (CP-12). It must not block this slice. |

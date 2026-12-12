[↑ Back to Docs Index](../README.md)

# Nidhi Seermai v1.7.0 — App shell and Ledger filters (requirements)

> Path: `docs/product/V1X-SHELL.md` · Last verified: 2026-12-13
>
> Status: **owner direction of 2026-12-13** (spec decision 48), given in the Operator chat with reference screenshots (Apollo by PrimeNG, Backfill). Items marked **PROPOSED** are the Operator's defaults; the owner approves them by merging this docs PR or names the ones to change.

## 1. Goal

Replace the top navigation with a modern app shell: a sticky left column that holds the app identity, the signed-in user and the page links in groups, plus a slim top bar. The shell must take later pages and features without a redesign. Then rebuild the Ledger filters on the same visual language (OOR-039), so a result always says which filters produced it.

## 2. Non-goals

- No change to data, money handling, migrations or the backup format (it stays format 4).
- No new framework. Go templates, htmx and Blades CSS stay (decision 43). No SPA.
- No new colours: the shell uses the Parchment tokens in `app.css` and the Pico variables only, so the drift check in `just validate` keeps passing. Apollo and Backfill are references for structure, not for colour.
- No `hx-boost` page swapping in v1.7.0 (backlog NS-049). Every page is a normal page load.
- No command search (⌘K), notifications or workspace switcher. The app is single-account and has no notification source.
- No change to `scripts/` or `docs/process/deploy.md`.
- No invented Tamil: every new string is a batch the owner approves (T30 for the shell, T31 for the filters).

## 3. Reference (screenshots, 2026-12-12)

| Seen in | Taken for Nidhi Seermai |
|---|---|
| Apollo | Left column with logo, labelled groups and a chevron accordion; a hamburger in the top bar; on small screens the column slides over a dimmed page; the avatar opens a right-hand panel (Profile, Settings, Sign Out). |
| Backfill | Workspace block on top of the column; labelled groups with an active-row highlight; a page header with the title and its actions; a filter bar; a detail page with a breadcrumb and side cards (Totals, Summary); "Viewing 1 to 33 of 33" with Previous and Next. |

## 4. Shell requirements (S1, NS-047)

### 4.1 Left column

- **SH-1 (MUST)** One left column on every signed-in page, replacing the top nav. Signed-out pages (sign-in) show no shell.
- **SH-2 (MUST)** Top of the column, in this order: the logo and the app name (the name links to the Dashboard); the user block (an initials avatar, then the display name, then the email on a second line; the name falls back to the email when empty); then the groups.
- **SH-3 (MUST)** Groups and links (**PROPOSED**; the labels are a Tamil batch):

  | Group | Links |
  |---|---|
  | Overview | Dashboard |
  | Money | Add, Ledger, Bills |
  | Insights | Summary |
  | Organise | Categories, Tags |
  | Data | Import / Export, Trash |

  Settings and Sign out are not in the column; they are in the account panel (SH-9).
- **SH-4 (MUST)** Accordion: every group heading is a native `<details open>` summary with a chevron, so any group folds. The group that holds the current page is always open on load. The fold state is remembered in `localStorage`. No JS is needed to fold.
- **SH-5 (MUST)** The current page link has `aria-current="page"` and a visible highlight that passes 3:1 against the column in both themes.

### 4.2 Modes and sizes

- **SH-6 (MUST)** Full mode: the column is about 17 rem wide with icon and label per link. Icon mode: about 4.5 rem wide, icon only, each link has an `aria-label` and a tooltip (`title`); group headings are replaced by a divider and fold state is ignored. Choosing the mode is a toggle button; the choice is saved in `localStorage` (`nidhi-seermai.nav`, values `full` and `icon`) and applied before first paint (in `theme-init.js`) so the page never flashes.
- **SH-7 (MUST)** Breakpoints (**PROPOSED**):
  - 1024 px and wider: sticky column, full by default (owner decision), the toggle switches to icon mode.
  - 768 to 1023 px: sticky column, icon mode by default; the toggle switches to full mode.
  - Under 768 px: no column on screen; the hamburger slides it in over a dimmed page (full mode only). Esc, the dimmed area, a link tap and the close button close it. While it is open `<main>` is `inert`, focus moves into the column, and it returns to the hamburger on close.
- **SH-8 (MUST)** The column is `position: sticky; top: 0; height: 100dvh` with its own scroll, so a long group list never moves the page. Content keeps a readable maximum width on wide screens (the current 48 rem column can widen to about 64 rem for the Ledger and Summary; **PROPOSED**).

### 4.3 Top bar and account panel

- **SH-9 (MUST)** A slim top bar above the content: on the left the toggle (the hamburger on small screens), then the page title; on the right the avatar button. Adding stays one tap away through the floating Add button (SH-21), so the bar has no Add button. The avatar opens a right-hand panel (a `<dialog>`, like the receipt viewer) with: the user name and email; Settings; the theme choice (Auto, Light, Dark, the existing three-way control); Sign out. The header theme menu and the **More** menu are removed. (**PROPOSED:** a panel rather than a dropdown, because the old `dir="rtl"` dropdown clipped long Tamil labels.)
- **SH-10 (MUST)** Page title: each page sets one `<h1>`; the top bar shows the section name only on small screens where the `<h1>` would scroll away. The page header pattern is in section 5.

### 4.4 Quality

- **SH-11 (MUST)** Landmarks: `<aside>` with `<nav aria-label>`, `<header>`, `<main>`; a skip link to `<main>`; the toggle has `aria-expanded` and `aria-controls`.
- **SH-12 (MUST)** Motion: the slide and fold use a short transition and none under `prefers-reduced-motion`.
- **SH-13 (MUST)** Tamil: no fixed widths on links or headings; a label wraps instead of clipping; checked at 390 px, 768 px and 1280 px in Tamil. Full mode is wide enough for the longest Tamil label on one or two lines.
- **SH-14 (MUST)** No new JS library. The new JS (toggle, drawer, fold memory, account panel) is one small addition to `app.js` and `theme-init.js`, under about 120 lines, and works with `allowEval:false`.
- **SH-15 (MUST)** Server side: the page data gains the user's display name and email, and the active group (derived from `ActiveNav`). No new route.
- **SH-16 (MUST)** Icons: decision 37 caps the set at 21. The shell adds `menu`, `panel-left`, `chevron-down`, `x` and `filter` (S3 uses `filter` and `x`), so the cap becomes **26** (**PROPOSED**); `icons_test.go` is updated with it.

### 4.5 Floating Add button (owner request 2026-12-13)

- **SH-21 (MUST)** A floating Add button on every signed-in page except Add, Edit and the sign-in page. It links to `/add` (a normal link, no JS). On phones it is a 56 px circle with the add icon; from 768 px it is an extended pill with the icon and the word Add (**PROPOSED**, so the label is visible on wide screens). Position: bottom right, 1.25 rem from the edges plus `env(safe-area-inset-bottom)` for the installed app.
- **SH-22 (MUST)** It never covers content: `<main>` gets bottom padding of about 5 rem so the last row, Load more and every form button can scroll clear of it.
- **SH-23 (MUST)** It hides while the column drawer, the account panel, a filter sheet or any dialog is open, and while a text field, select or textarea has focus (`:has()`; inside the browser minimum), so it never sits over the keyboard or a Save button. It is not printed.
- **SH-24 (MUST)** Its accessible name is the existing `nav.add` string, so no new Tamil string and no new icon. Its stacking is below dialogs and above content.
- **SH-25 (NOT NOW)** Opening a quick-add sheet from the button instead of the Add page is a later idea, not in v1.7.0. The Ledger and Bills page headers keep their own primary actions (Bills: Add bill); the button always means Add expense.

## 5. Page pattern (S2, NS-048)

- **SH-17 (MUST)** Every page starts with a page header: the `<h1>`, an optional one-line description, and the page's primary action on the right (for example Add on the Ledger, Add bill on Bills). Under 640 px the action goes under the title.
- **SH-18 (MUST)** Content blocks are cards (Pico `<article>`) with consistent spacing; tables and lists keep their current markup and behaviour.
- **SH-19 (SHOULD)** The bill detail page gets a breadcrumb (Bills, then the bill) and, from 1024 px, its summary in a side card beside the history. No new data.
- **SH-20 (MUST)** Behaviour does not change: forms, validation, htmx swaps, the confirmation dialog, the receipt viewer and every existing test keep working. Only markup structure and CSS move.

## 6. Ledger filters (S3, OOR-039)

- **LF-1 (MUST)** The filter bar groups the controls by type: **Period**, **Category**, **Tag**, **Search**, and a **Saved** menu. On 768 px and wider they sit in one wrapping row above the results; under 768 px the row collapses to one **Filters (n)** button (n counts active filters) that opens a bottom sheet (`<dialog>`) with the same controls and an Apply button. (**PROPOSED:** inline on wide screens and a sheet on phones, because a row of selects does not fit 390 px in Tamil.)
- **LF-2 (MUST)** Period is one control with two modes, **Month** and **Date range**. Choosing one clears the other, so the form never submits both and the silent "range overrides month" case cannot occur from the UI. The server keeps its rule for old links and saved filters (range wins), and the page says so only when a link carries both.
- **LF-3 (MUST)** Active filters show as removable chips above the results, in this order: Period, Category, Tag, Search. A chip reads like `Dec 2026`, `1 Dec to 12 Dec 2026`, `Food`, `#trip`, `"rent"`. Each chip's × is a plain link that drops that one parameter (works without JS; htmx swaps the results as today). A **Clear all** link shows from two chips up. An empty period still shows the current month chip, because the Ledger always has a period.
- **LF-4 (MUST)** The total line names the filters: `Total · Dec 2026 · Food · #trip`. Export CSV, Load more and the count follow the same filters, as in v1.5.0.
- **LF-5 (MUST)** Saved filters move into the **Saved** menu of the same bar: apply one, **Save current filters** (name field, up to 20, as in decision 41), delete one (with the confirmation dialog). The separate Saved filters block on the page goes away. Relative periods, the fall-back to All for a missing category or tag, and the 20 limit are unchanged.
- **LF-6 (MUST)** Behaviour and URLs are unchanged: the same query parameters, so bookmarks and saved filters keep working. No change to `ledger` queries or to `ExportFilter`.
- **LF-7 (MUST)** Tamil and accessibility: the sheet traps focus and returns it to the Filters button; chips have an `aria-label` naming the filter and "remove"; the results region announces the new total (`aria-live="polite"`).

## 7. Milestones and release

| Id | Item | Depends on |
|---|---|---|
| S0 | This requirements doc, spec decision 48, backlog and build-plan rows (docs PR) | owner |
| T30 | Tamil batch for the shell strings (group names, mode toggle, drawer, account panel, user block) | S0 |
| NS-047 | S1: the shell (SH-1 to SH-16) and the floating Add button (SH-21 to SH-24) | S0, T30 |
| NS-048 | S2: page header and card pattern on all 13 pages (SH-17 to SH-20) | NS-047 |
| WF-L | Detailed wireframe of the Ledger filter bar, chips, Saved menu and phone sheet (owner reviews and approves it before OOR-039 is briefed) | S0 |
| T31 | Tamil batch for the filter strings | S0 |
| OOR-039 | S3: Ledger filter bar, chips, named total, Saved menu (LF-1 to LF-7) | NS-048, T31, WF-L |
| NS-049 | S4 (not in v1.7.0, backlog): `hx-boost` content swapping | NS-048 |
| P7 | `v1.7.0` release; the owner tags and deploys | all above |

Each milestone is one branch and one PR. Build NS-047 first and merge it alone before NS-048, because every later PR rebases on the new layout.

## 8. Definition of Done (each milestone)

- `just validate` passes (gofmt, vet, tests, build, hygiene, the Parchment drift check).
- Tests: the nav and layout tests are rewritten for the new markup; a test per mode class; the icon test follows SH-16; the Ledger tests assert chips, the named total and that no request submits both month and range.
- The Operator measures in a clean worktree, with a throwaway Chromium: sticky behaviour, the three breakpoints, focus return, `inert` while the drawer is open, contrast of the active row in both themes, and Tamil at 390 px.
- Owner smoke rows are added to `docs/process/smoke-test.md` for the shell (both modes, the drawer, the account panel, Tamil) and the filters; the owner checks them with `just try`.

## 9. Risks

- A new layout touches every page, so a visual regression is likely and only the owner's eye proves it. Mitigation: NS-047 ships alone, with smoke rows.
- The installed app may cache old CSS. NS-045 versioned assets (v1.6.0) already prevent this.
- Fold state and mode live in `localStorage`; a cleared browser returns to defaults (full, all open). That is acceptable.

## 10. Wireframes (approved by the owner 2026-12-13, low fidelity)

The Ledger filter bar, the Saved menu and the phone filter sheet get a detailed wireframe later (milestone WF-L); the sketches here only show where they sit.

### 10.1 Wide, full mode (1024 px and wider)

```
+--------------------+--------------------------------------------------+
| ^ Nidhi Seermai    | [<<]  Ledger                              (AE)   |  top bar
| (AE) Agni E.       +--------------------------------------------------+
|      user@mail     |  Ledger                    [Export CSV]          |  page header
|--------------------|  +--------------------------------------------+  |
| OVERVIEW        v  |  | filter bar (WF-L)                          |  |
|  Dashboard         |  +--------------------------------------------+  |
| MONEY           v  |  [Dec 2026 x] [Food x]            Clear all      |  chips
|  Add               |  Total . Dec 2026 . Food               4,210     |
| >Ledger<           |  12 Dec  Groceries                       820     |
|  Bills             |  11 Dec  Dinner                          640     |
| INSIGHTS        v  |                                                  |
|  Summary           |                                         ( + Add )|  floating Add
| ORGANISE        v  |                                                  |
|  Categories        |                                                  |
|  Tags              |                                                  |
| DATA            v  |                                                  |
|  Import / Export   |                                                  |
|  Trash             |                                                  |
+--------------------+--------------------------------------------------+
```

### 10.2 Wide, icon mode (768 to 1023 px by default)

```
+----+-------------------------------------------------------+
| ^  | [>>]  Ledger                                    (AE)  |
|(AE)|-------------------------------------------------------|
| D  |  Ledger                                               |
|----|  content gets the room                                |
| +  |                                                       |
| >L<|                                           ( + Add )   |
| B  |                                                       |
|----|                                                       |
| S  |   D Dashboard  + Add  L Ledger  B Bills  S Summary    |
|----|   each icon has a tooltip and an aria-label           |
| C  |                                                       |
| T  |                                                       |
+----+-------------------------------------------------------+
```

### 10.3 Phone, closed and menu open (under 768 px)

```
+------------------------+   +------------------------+
| [=]  Ledger       (AE) |   |#####+----------------+#|
+------------------------+   |#####| ^ Nidhi    [x] |#|
|  Ledger                |   |#####| (AE) Agni E.   |#|
|  [Filters (2)] [Saved] |   |#####| MONEY       v  |#|
|  [Dec 2026 x] [Food x] |   |#####|  Add           |#|
|  Total . Food    4,210 |   |#####| >Ledger<       |#|
|  Groceries         820 |   |#####|  Bills         |#|
|  Dinner            640 |   |#####| INSIGHTS    v  |#|
|  Tea                40 |   |#####|  Summary       |#|
|                  (+)   |   |#####| ORGANISE    v  |#|
+------------------------+   +-----+----------------+-+
 floating Add, bottom right   dimmed page, Esc or tap outside closes
```

### 10.4 Account panel (avatar)

```
+------------------------------+----------------------+
| [<<]  Ledger           (AE)  |  Account        [x]  |
|##############################| (AE) Agni Eialarasu  |
|##### dimmed page ############| user@mail            |
|##############################| [ Settings ]         |
|##############################| Theme                |
|##############################| (Auto)(Light)(Dark)  |
|##############################| [ Sign out ]         |
+------------------------------+----------------------+
```

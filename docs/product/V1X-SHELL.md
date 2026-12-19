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

  Settings and Sign out are not in the column; they are in the account panel (SH-9). **Amended by decision 60 (v1.11.0): Settings, the theme control and Sign out move to the foot of the column and the account panel is removed (`V1X-COLUMN-FOOTER.md`, CF-1 to CF-8).**
- **SH-4 (MUST)** Accordion: every group heading is a native `<details open>` summary with a chevron, so any group folds. The group that holds the current page is always open on load. The fold state is remembered in `localStorage`. No JS is needed to fold.
- **SH-5 (MUST)** The current page link has `aria-current="page"` and a visible highlight that passes 3:1 against the column in both themes.

### 4.2 Modes and sizes

- **SH-6 (MUST)** Full mode: the column is about 17 rem wide with icon and label per link. Icon mode: about 4.5 rem wide, icon only, each link has an `aria-label` and a tooltip (`title`); group headings are replaced by a divider and fold state is ignored. Choosing the mode is a toggle button; the choice is saved in `localStorage` (`nidhi-seermai.nav`, values `full` and `icon`) and applied before first paint (in `theme-init.js`) so the page never flashes.
- **SH-7 (MUST)** Breakpoints (**PROPOSED**):
  - 1024 px and wider: sticky column, full by default (owner decision), the toggle switches to icon mode.
  - 768 to 1023 px: sticky column, icon mode by default; the toggle switches to full mode.
  - Under 768 px: no column on screen; the hamburger slides it in over a dimmed page (full mode only). Esc, the dimmed area, a link tap and the close button close it. While it is open `<main>` is `inert`, focus moves into the column, and it returns to the hamburger on close.
- **SH-8 (MUST)** The column is `position: sticky; top: 0; height: 100dvh` with its own scroll, so a long group list never moves the page. Every page uses one content width of 64 rem; there is no Wide variant (owner decision 2026-12-13). Text blocks (intro paragraphs, field hints) are capped at 70ch. From 1024 px the root font size is capped at 118.75% (owner request 2026-12-13, MacBook 13), so rem sizes, the 17 rem column included, stop growing at 1280 px and 1536 px. *(Amended by decision 65, not yet built: the cap stays while no context pane is open; beside an open pane the body flexes. See `V1X-CONTEXT-PANE.md`.)*

### 4.3 Top bar and account panel

- **SH-9 (MUST)** A slim top bar above the content: on the left the toggle (the hamburger on small screens), then the page title; on the right the avatar button (**removed in v1.11.0 by decision 60: the bar then has the toggle and the title only**). Adding stays one tap away through the floating Add button (SH-21), so the bar has no Add button. The avatar opens a right-hand panel (a `<dialog>`, like the receipt viewer) with: the user name and email; Settings; the theme choice (Auto, Light, Dark, the existing three-way control); Sign out. The header theme menu and the **More** menu are removed. (**PROPOSED:** a panel rather than a dropdown, because the old `dir="rtl"` dropdown clipped long Tamil labels.)
- **SH-10 (MUST)** Page title (owner decision 2026-12-13): the top bar carries the page's `<h1>` (one line, ellipsis when long, full text in `title`); the page body has no title. Pages define the heading text once and the layout puts it in the top bar. Sign-in has no shell and keeps its `<h1>` in the card. The page header pattern is in section 5.

### 4.4 Quality

- **SH-11 (MUST)** Landmarks: `<aside>` with `<nav aria-label>`, `<header>`, `<main>`; a skip link to `<main>`; the toggle has `aria-expanded` and `aria-controls`.
- **SH-12 (MUST)** Motion: the slide and fold use a short transition and none under `prefers-reduced-motion`.
- **SH-13 (MUST)** Tamil: no fixed widths on links or headings; a label wraps instead of clipping; checked at 390 px, 768 px and 1280 px in Tamil. Full mode is wide enough for the longest Tamil label on one or two lines.
- **SH-14 (MUST)** No new JS library. The new JS (toggle, drawer, fold memory, account panel) is one small addition to `app.js` and `theme-init.js`, under about 120 lines, and works with `allowEval:false`.
- **SH-15 (MUST)** Server side: the page data gains the user's display name and email, and the active group (derived from `ActiveNav`). No new route.
- **SH-16 (MUST)** Icons: decision 37 caps the set at 21. The shell adds `menu`, `panel-left`, `chevron-down`, `x` and `filter` (S3 uses `x`; `filter` is spare), so the cap becomes **26** (**PROPOSED**); `icons_test.go` is updated with it. The account panel adds `monitor`, `sun` and `moon` for the theme buttons (owner decision 2026-12-13), so the cap is **27** (24 + 3 = 27 defined).

### 4.5 Floating Add button (owner request 2026-12-13)

- **SH-21 (MUST)** A floating Add button on every signed-in page except Add, Edit and the sign-in page. It links to `/add` (a normal link, no JS). On phones it is a 56 px circle with the add icon; from 768 px it is an extended pill with the icon and the word Add (**PROPOSED**, so the label is visible on wide screens). Position: bottom right, 1.25 rem from the edges plus `env(safe-area-inset-bottom)` for the installed app.
- **SH-22 (MUST)** It never covers content: `<main>` gets bottom padding of about 5 rem so the last row, Load more and every form button can scroll clear of it.
- **SH-23 (MUST)** It hides while the column drawer, the account panel, a filter sheet or any dialog is open, and while a text field, select or textarea has focus (`:has()`; inside the browser minimum), so it never sits over the keyboard or a Save button. It is not printed. *(Amended by decision 65, not yet built: with an inline context pane it stays at the bottom right of the body column, and it hides while the pane drawer is open.)*
- **SH-24 (MUST)** Its accessible name is the existing `nav.add` string, so no new Tamil string and no new icon. Its stacking is below dialogs and above content.
- **SH-25 (NOT NOW)** Opening a quick-add sheet from the button instead of the Add page is a later idea, not in v1.7.0. The Ledger and Bills page headers keep their own primary actions (Bills: Add bill); the button always means Add expense.

- **SH-26 (MUST, NS-051, owner request 2026-12-13)** No page footer in the shell: the signed-in user is already in the column, so the footer line with the version and "Signed in as" is removed from every signed-in page. The sign-in page has no column and keeps its footer line (`footer.version` only, no email).
- **SH-27 (MUST, NS-051)** A footer at the bottom of the left column shows the app version and the first 7 characters of the commit id, for example `v1.6.0 · 3d7184b`; the tooltip holds the full commit id. In icon mode (4.5 rem) only the version shows. The commit comes from Go build info (`vcs.revision` through `runtime/debug.ReadBuildInfo`), so it is absent in tests and in builds without git; then only the version shows. `vcs.modified` is not shown and no build flag is used. No translated words, no new key, no icon. The head and user block stay on top, the links scroll in between, and the footer stays pinned at the bottom without covering a link, also in a short window.
## 5. Page pattern (S2, NS-048) - built in v1.7.0
- **SH-17 (MUST, built)** Every page that has something to put there starts with a page header: an optional one-line description and the page's primary action on the right. It has no title, because the top bar carries the `<h1>` (SH-10). Under 640 px the action goes under the description. It is one shared set of partials (`page-header`, `page-header-desc`, `page-header-actions`; each page defines the `page-desc` and `page-actions` hooks it needs) and a page with nothing to show does not call it, so no empty header is rendered. Used by Add, Bills (list and pay form), Bill detail, Categories, Tags, Trash (description) and Summary (the month stepper as the action). Dashboard, Data, Settings and Edit have no header. The Ledger uses the actions-only header (Export CSV only) since OOR-039.
- **SH-18 (MUST, built)** Content blocks are cards (Pico `<article>`) in a `<section class="page">` whose children are separated by one gap, `--page-gap` (1.25 rem), defined once in `app.css`. Inside a card the `<h2>` sits first. Tables, lists, forms, htmx targets and element ids are unchanged (for example `#expense-form-wrap` is now the card itself and keeps receiving the swapped form).
- **SH-19 (SHOULD, built differently)** The bill detail page keeps its existing "Back to Bills" link as the first line of its page header instead of a breadcrumb, because a breadcrumb label would be a new Tamil string. From 1024 px the summary cards sit beside the payment history in two columns (pure CSS grid). No new data and no new string.
- **SH-20 (MUST, built)** Behaviour does not change: forms, validation, htmx swaps, the confirmation dialog, the receipt viewer and every existing test keep working. Only markup structure and CSS moved. No i18n key and no icon was added.
## 6. Ledger filters (S3, OOR-039) - built
**Built in OOR-039 (v1.7.0 S3).** LF-1 to LF-13 are met. Notes on how, and the small deviations:
- **Form marker `f=1`.** The Filter form sends a hidden `f=1` (and the current `sort`). With `f=1`, exactly one of From and To empty is an error (`error.range.from_required` / `error.range.to_required`, status 422, previous results kept). Without `f=1` an old link with one bound keeps its open-ended meaning (From only, To only), so v1.5.0 links and saved filters keep working.
- **Month and range.** `month=YYYY-MM` with no range becomes its first and last day, shown in From and To. A range plus `month` keeps the old rule (the range wins). No parameters means the whole current month in `Asia/Kolkata`. `ledger.Service.ResolveRange` does this; `ListFilter.Month` stays for the CSV export and old callers.
- **Sort.** `sort=asc|desc` (anything else is desc). The cursor carries its direction (`d`); a cursor for the other direction, or a cursor without a direction used with `sort=asc`, is refused like an invalid cursor (the first page comes back). `applyKeysetCursor` reads the direction from the cursor rather than taking a new parameter, so `internal/ledger/csv.go` is untouched and the CSV export stays newest first. Links write `sort=asc` only; desc is the default.
- **Export link.** The Export CSV link in the page header carries the resolved `from` and `to` (not `month`). The old `/export.csv?month=` URLs still work.
- **Result header.** The header gained the entry count (`ListResult.Count`). Edit, delete and restore refresh `#ledger-count` and `#ledger-total` by out-of-band swap. The Filter button is a plain page load (no `hx-get`), so the htmx range-error retarget and the `ledger_results_with_range` partial were removed.
- **Saved menu.** The Saved `<details>` is a sibling of the filter form (forms cannot nest). "As shown above" saves the From and To on screen.
- **Header.** The page header holds only Export CSV; Import / Export is in the sidebar, so `ledger.import_export` is retired.
- **Layout.** Saved sits on the More filters line through a CSS grid (the form is `display: contents`); either one opens to full width.

Owner direction 2026-12-13: the Ledger is range-first. Most visits ask "what did I spend between these dates". The old Month select goes away; Category, Tag and Search stay (v1.4.0 and v1.5.0 features) behind a collapsed line. The wireframe is section 10.5.

### 6.1 Range bar

- **LF-1 (MUST)** The top of the Ledger is a form with **From** and **To** date fields (native date inputs), a **Filter** button and a **Reset** button. Defaults, in `Asia/Kolkata`: From is the 1st of the current month, To is the **last day of the current month** (owner decision; this keeps an expense dated later this month in the default view). The form is a plain GET, so the URL carries `from`, `to`, `sort` and the other filters, and Back, reload and bookmarks work.
- **LF-2 (MUST)** Reset goes to the default range, clears Category, Tag and Search, sets the sort to newest first, and applies at once (a link to `/ledger`).
- **LF-3 (MUST)** A second row of **quick-picks**. Clicking one **fills From and To and applies at once** (owner decision). The server computes the dates and renders them into the links, so there is no date maths in the browser, and each pick works without JS. Meanings (calendar months, ends at the last day of the current month unless stated):
  - This month: 1st of this month.
  - Last month: the whole previous month (ends on its last day).
  - Last 2 months: 1st of last month.
  - Last 3 months: 1st of two months ago.
  - Last 6 months: 1st of five months ago.
  - This year: 1 Jan to 31 Dec.
  The pick that matches the current From and To shows as pressed (`aria-current="true"`). Labels reuse existing Tamil terms where they exist (This month, Last month, This year; decision 41); the others are in T31.
- **LF-4 (MUST)** Validation: From after To, a missing date, or a range longer than 3 years (decision 41) shows an error message and keeps the previous results. An empty From or To is not allowed from the form.
- **LF-5 (MUST)** Compatibility: old links and saved filters that carry `month` or the old `from` and `to` still work. The server turns `month=YYYY-MM` into its first and last day. A request with both `month` and a range keeps the old rule (the range wins).

### 6.2 More filters and Saved

- **LF-6 (MUST)** A collapsed **More filters (n)** line (a native `<details>`) holds Category, Tag and Search. It opens by itself when any of them is active, and n counts the active ones. Each active one also shows as a removable chip under the bar (its x is a plain link that drops that one parameter). The date range is not a chip, because it is always in the result header.
- **LF-7 (MUST)** The **Saved** menu sits in the same bar: apply a saved filter, save the current filters (name, up to 20, decision 41), delete one (with the confirmation dialog). The separate Saved filters block goes away. Relative periods, the fall-back to All for a missing category or tag, and the limit of 20 are unchanged.
- **LF-8 (MUST)** No bottom sheet on phones. The same form is used at every width: From and To side by side, the quick-picks in a row that scrolls sideways, Filter and Reset under them.

### 6.3 Result header and sort

- **LF-9 (MUST)** The result header names the filters: `1 Dec 2026 to 31 Dec 2026 · Food · #trip · 42 entries · Total 24,310`. Category, Tag and a search text appear only when active (search as `"rent"`). The entry count is the number of matching entries; the total and the count follow the filters, as in v1.5.0.
- **LF-10 (MUST)** **Sort by date:** a control on the right of the header toggles **Newest first** (default) and **Oldest first** (`sort=desc|asc`). The tie-break (`created`, then `id`) follows the same direction, and Load more follows the sort; a cursor made for one direction is refused for the other. The change is in the Ledger list query and its cursor only.
- **LF-11 (MUST)** **Export CSV stays newest first** whatever the sort (owner decision), and follows the same filters as today. `internal/ledger/csv.go` is not changed.
- **LF-12 (MUST)** Accessibility: the results region has `aria-live="polite"` so a new total is announced; the sort control states the current order in words; quick-picks are real links or buttons with visible focus; the `<details>` is keyboard operable.
- **LF-13 (MUST)** The detail of this section is the whole of S3: no other filter, saved view, chart or column is added now. Later extensions (more sort keys, an amount range, a payment-method filter) are separate items on need.

### 6.4 Scheduled expenses (owner question 2026-12-13)

The app has no scheduled or recurring expenses. A recurring bill is a reminder: Mark paid opens the Add form pre-filled with today's date, and Save writes a normal entry. A future date is possible only when the owner types one (`ledger.go` allows it). The default To of the last day of the month therefore only affects entries dated later in the current month.

## 7. Milestones and release

| Id | Item | Depends on |
|---|---|---|
| S0 | This requirements doc, spec decision 48, backlog and build-plan rows (docs PR) | owner |
| T30 | Tamil batch for the shell strings (group names, mode toggle, drawer, account panel, user block) | S0 |
| NS-047 | S1: the shell (SH-1 to SH-16) and the floating Add button (SH-21 to SH-24) | S0, T30 |
| NS-048 | S2: page header (description and action, no title) and card pattern on all 13 pages (SH-17 to SH-20) | NS-047 |
| NS-051 | Page footer out, version and commit in the column footer (SH-26, SH-27) | NS-048 |
| WF-L | Ledger filter wireframe (section 10.5, drawn from the owner requirements of 2026-12-13); the owner approves it before OOR-039 is briefed | S0 |
| T31 | Tamil batch for the filter strings | S0 |
| OOR-039 | S3: Ledger filter bar, chips, named total, Saved menu (LF-1 to LF-13) | NS-048, T31, WF-L |
| NS-049 | S4 (not in v1.7.0, backlog): `hx-boost` content swapping | NS-048 |
| P7 | `v1.7.0` release; the owner tags and deploys | all above |

Each milestone is one branch and one PR. Build NS-047 first and merge it alone before NS-048, because every later PR rebases on the new layout.

## 8. Definition of Done (each milestone)

- `just validate` passes (gofmt, vet, tests, build, hygiene, the Parchment drift check).
- Tests: the nav and layout tests are rewritten for the new markup; a test per mode class; the icon test follows SH-16; the Ledger tests assert the default range (1st to last day of the month in `Asia/Kolkata`), each quick-pick, Reset, the validation errors, `month` links still working, the result header text, both sort directions with Load more, and that Export CSV stays newest first.
- The Operator measures in a clean worktree, with a throwaway Chromium: sticky behaviour, the three breakpoints, focus return, `inert` while the drawer is open, contrast of the active row in both themes, and Tamil at 390 px.
- Owner smoke rows are added to `docs/process/smoke-test.md` for the shell (both modes, the drawer, the account panel, Tamil) and the filters; the owner checks them with `just try`.

## 9. Risks

- A new layout touches every page, so a visual regression is likely and only the owner's eye proves it. Mitigation: NS-047 ships alone, with smoke rows.
- The installed app may cache old CSS. NS-045 versioned assets (v1.6.0) already prevent this.
- Fold state and mode live in `localStorage`; a cleared browser returns to defaults (full, all open). That is acceptable.

## 10. Wireframes (approved by the owner 2026-12-13, low fidelity)

The Ledger filter wireframe is section 10.5 (milestone WF-L).

### 10.1 Wide, full mode (1024 px and wider)

```
+--------------------+--------------------------------------------------+
| ^ Nidhi Seermai    | [<<]  Ledger                              (AE)   |  top bar
| (AE) Agni E.       +--------------------------------------------------+
|      user@mail     |  one-line description      [Export CSV]          |  page header (no title)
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
| D  |  (page header: description and action, no title)      |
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
|  (description, action) |   |#####| (AE) Agni E.   |#|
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

### 10.5 Ledger, range-first (WF-L)

```
 Ledger                                              [Export CSV]
 +------------------------------------------------------------+
 | From [01 Dec 2026]  To [31 Dec 2026]   [Filter]  [Reset]   |
 | (This month)(Last month)(2 mo)(3 mo)(6 mo)(This year)      |
 | > More filters (0)                              Saved v    |
 +------------------------------------------------------------+
 [Food x] [#trip x]                  <- only when a filter is active
 1 Dec 2026 to 31 Dec 2026 . Food . #trip . 42 entries . 24,310
                                         Date v  Newest first
 12 Dec  Groceries                                         820
 11 Dec  Dinner  #trip                                     640
                                                [ Load more ]
```

With More filters open:

```
 | v More filters (2)                                         |
 |   Category [Food v]   Tag [#trip v]   Search [rent______]  |
```

Phone (From and To side by side, quick-picks scroll sideways, no sheet):

```
 Ledger
 From [01 Dec 2026]  To [31 Dec 2026]
 (This month)(Last month)(2 mo)(3 mo)(6 mo)(This year) ->
 [ Filter ]  [ Reset ]
 > More filters (0)          Saved v
 1 Dec to 31 Dec . 42 entries . 24,310
 Date v Newest first
 ...                                                    (+)
```

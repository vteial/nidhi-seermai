[↑ Back to Docs Index](../README.md)

# Nidhi Seermai — V1 UI Design

> Companion to [`V1-REQUIREMENTS.md`](V1-REQUIREMENTS.md) §7A and §11 decisions 18-21. The spec is authoritative; this file holds the layout, wireframes and i18n design that the Executor builds M2b against.
> Status: draft for owner review.

## 1. Principles

- Minimal must-input, minimal must-show (spec §7A). The daily path is: type, glance, save.
- Server-rendered Go templates + htmx. No JS build step. Semantic HTML first; classes only where Pico needs them.
- English first. Tamil is the last V1 step (M7a), so every user-visible string goes through the message table from the first template (section 6).
- Phone-friendly from day one. Receipt capture uses the phone camera.

## 2. Styling: Blades CSS (Pico core fork)

- **Blades CSS (`@sveti/blades` `3.1.4`)**, the Pico core fork (`css/pico.min.css`, 71,584 bytes, regular class-supporting minified CSS keeping the `--pico-*` variables), vendored at `internal/web/static/pico.min.css`. Record the exact version, source URL and SHA-256 in `internal/web/static/VENDOR.md`, with the MIT licence texts beside it (`internal/web/static/BLADES-LICENSE` and `internal/web/static/PICO-LICENSE`). No CDN, no runtime network.
- **Minimum browsers:** **Safari 17.5** (on iPhone, iPad and Mac) and **Chrome 123**, because Blades' Pico core defines colours with CSS `light-dark()`. The previous floor on Pico CSS v2.1.1 was **Safari 15.4**.
- **`internal/web/static/app.css`**: the only project stylesheet. It sets the Parchment palette (decision 42; `--pico-*` colour variables and `--pico-text-selection-color` for light and dark, using Pico's selector structure so manual theme overrides force light and dark against the OS setting), overrides `--pico-*` variables where needed, and adds the few app-specific rules below. No other CSS framework or utility library.
- **htmx**: vendored single file `internal/web/static/htmx.min.js`, pinned version recorded beside it.
- **Icons:** limited set, see section 2.1 (decision 29). Text labels stay everywhere.
- App-specific rules (keep this list short):
  - `.amount`: right-aligned, `font-variant-numeric: tabular-nums`.
  - `.needs-attention`: highlight for uncertain pre-filled fields (FR-AI4, FR-UI2). Uses a border and a text hint, never color alone.
  - `.muted`: secondary text.
  - A max width of `64rem` on the main container (`--oor-max-width`; `48rem` before v1.7.0, NS-047). From 1024 px the root font size is capped at 118.75% (Pico would step to 125% and 131.25%).

### 2.1 Icons (OOR-004, decision 29)

- **Scope:** nav and key actions only. Every icon sits beside its visible text label, in both languages. There are no icon-only controls, except the existing Edit and Delete row buttons, which keep their `aria-label` from the message table.
- **Set (27 icons max, decision 48; 21 before v1.7.0, decision 37):** nav Dashboard, Add, Ledger, More; actions Save, Clear, Edit, Delete, Undo, Restore, Export, Import, Download backup; Settings theme (Auto, Light, Dark may share one sun/moon icon). OOR-005 adds the More menu items: Settings, Import / Export (`arrow-left-right`, distinct from the Export and Import action icons), Trash (reuses the Delete icon) and Sign out (`log-out`). Decision 37 raises the cap from 20 to 21 for the Tags icon (`tags`, distinct from the Categories `tag` icon). The dropdown is `dir="rtl"`, so the icon must sit on the same side of the label as in the nav in both languages. Decision 48 (NS-047) raises the cap from 21 to 27 for the app shell: `menu`, `panel-left`, `chevron-down` and `x` are added, plus `monitor`, `sun` and `moon` for the account panel's theme buttons (27 icons are defined) and `ellipsis` (the More icon) is removed with the More menu. The toggle, close and avatar buttons are icon-only or initials-only and carry an `aria-label` and a `title`.
- **Source:** Lucide (ISC license), copied once as inline SVG into one Go template partial (`icon "<name>"`). The license text and exact version are recorded in `internal/web/static/VENDOR.md`. No icon font, no sprite file fetched at runtime, no CDN, no JS. The CSP does not change.
- **Markup:** `<svg aria-hidden="true" focusable="false">` with `stroke="currentColor"`, so icons follow the accent and both themes. Size `1.1em`, aligned to the text baseline through one `.icon` rule in `app.css`.
- **No new strings.** Icons use existing labels. Tamil needs no approval row.
- **Phone (under 640px):** the nav may show the icon above a shortened label only if the Tamil label still fits without clipping; otherwise icons are hidden below 640px and the nav stays text-only. The Executor checks this in Tamil at 390px.
- **Not in V1:** icons in table cells, empty states, error messages, category rows, or decoration.

## 3. Theme

- Automatic light/dark from `prefers-color-scheme` (Pico's default behaviour).
- Manual override: a three-way choice (Auto, Light, Dark) in the account panel (v1.7.0; decision 42 put it in a header menu after **More**; before v1.5.0 it was a Settings fieldset). It sets `data-theme` on `<html>` from `localStorage` (`nidhi-seermai.theme`; v1.5.0 and earlier used `oorangadi.theme`, which `theme-init.js` copies once). A tiny inline script in `<head>` applies it before first paint to avoid a flash. No other client-side JS in V1 except htmx.
- **Parchment** is the palette (decision 42): cream light, warm dark and an orange accent, set through the `--pico-*` variables in `app.css`. The values live in the owner's shared palette file and are copied, never typed from memory. Before v1.5.0 the accent was jade (decisions in section 8, item 1).
- Contrast of at least 4.5:1 for body text in both themes.

## 4. Layout

> **Page pattern (NS-048, v1.7.0):** a shell page is a `<section class="page">` of cards (Pico `<article>`) separated by one gap, `--page-gap` (1.25 rem), after an optional page header (one-line description and the primary action; no title). Bill detail shows its summary beside the history from 1024 px.
>
> **Page title (owner decision 2026-12-13):** the top bar carries each page's one `<h1>`; the page body has no title and starts with its intro paragraph and actions.
>
> **Since v1.7.0 (NS-047) the shell is a sticky left column, a slim top bar and a right-hand account panel** (spec decision 48; requirements and wireframes in `V1X-SHELL.md` sections 4 and 10). The diagram, the More list and the nav notes below describe `v1.6.0` and are kept as history.
**Shell (all pages):**

```
+--------------------------------------------------+
| Nidhi Seermai  Dashboard  Add  Ledger  More v    |   <- top nav (Pico nav), from v1.1.0
+--------------------------------------------------+
|                                                  |
|   main content, one centered column, max 48rem   |  (v1.6.0; 64rem since v1.7.0)
|                                                  |
+--------------------------------------------------+
```

- Footer (NS-051): this top-nav layout is superseded by the left column (`V1X-SHELL.md`). There is no page footer on signed-in pages; the column's own footer shows the app version and the 7-character commit id (SH-26, SH-27). Only the sign-in page keeps a footer line (the version).
- Phone (under 640px): the nav collapses to a single row of the primary links (Dashboard, Add, Ledger) plus a **More** `<details>` dropdown. Content is full width with 1rem side padding.
- **More** contains: Summary, Bills, Settings (language, Backup), Categories, Tags, Import / Export, Trash, Sign out (v1.1.0; in v1.0.0 Summary was a primary link and Bills did not exist; Tags added in v1.4.0).
- The top-left product name links to the Dashboard, the home page at `/` (v1.1.0; in v1.0.0 `/` redirected to the Add page). The Dashboard has three read-only cards: Due soon, This month, Recent (`V1X-RECURRING-BILLS.md` section 4.1). The icon set has a 27-icon cap (decision 48).

## 5. Wireframes

### 5.1 Add (home): quick-add + form

```
Add an expense
+--------------------------------------------------+
| Type naturally: 250 lunch #food ^yesterday @cash |  <- quick-add box, autofocus
+--------------------------------------------------+
  (Enter = fill the form below. Optional: skip and type below.)

Amount            Date
+-------------+   +--------------+
| ₹ 250       |   | 2026-12-03   |
+-------------+   +--------------+
Category          Payment method
+-------------+   +--------------+
| Food & Din v|   | Cash       v |
+-------------+   +--------------+
Note
+--------------------------------------------------+
| lunch                                            |
+--------------------------------------------------+
Receipt (optional)   [ Choose file or take photo ]

[ Save ]    [ Clear ]
```

- Uncertain or blank parsed fields get `.needs-attention` plus a short hint under the field ("Check this: not sure").
- Enter in the quick-add box fills the form. Enter in the form saves (FR-UI4). Focus returns to the quick-add box after save.
- After Save, a small "Saved: ₹250 Food & Dining, 3 Dec. Undo" message appears above the box, and the recent list below updates.
- Below the form: "Recent" shows the last 5 entries (the ledger row layout from 5.2). *From v1.6.0 (decision 44, OOR-038): the last 10 expenses added or edited, newest first, on the Add page; the Dashboard Recent card keeps 5 rows in the same order (decision 46).*
- Empty state (first run): "No expenses yet. Try typing: 250 lunch #food" (FR-UI5).

### 5.2 Ledger
Range-first from v1.7.0 (OOR-039, `V1X-SHELL.md` section 6 and wireframe 10.5):
```
                                          [Export CSV]
+----------------------------------------------------------+
| From [01/12/2026]  To [31/12/2026]   [Filter] [Reset]    |
| (This month)(Last month)(Last 2 months)(3)(6)(This year) |
| > More filters (0)                                Saved > |
+----------------------------------------------------------+
[Food x] [#trip x]                  <- only when a filter is active
1 Dec 2026 to 31 Dec 2026 . Food . #trip . 42 expenses . Total this filter: 24,310
                                                   Newest first v
Thu 3 Dec
+--------------------------------------------------+
| Food & Dining                          Rs 250    |
| lunch  - Cash                          [Edit][x] |
+--------------------------------------------------+
                [ Load more ]  (25 per page)
```
- The range bar is one card. The Filter form is a plain GET (`from`, `to`, `sort`, `category`, `tag`, `q`, and the marker `f=1`). Quick-picks are plain links computed on the server; the one equal to the range on screen is pressed (`aria-current="true"`, filled pill). Under 640 px From and To sit side by side, the picks scroll sideways and Filter and Reset share a row.
- Rows are grouped by date, in the chosen sort order. Amount right-aligned. The receipt shows a small "Receipt" link when present.
- Edit swaps the row for the inline form (htmx). Delete (x) soft-deletes with a confirm step (FR-3), then offers Undo.
- The count and total are for the whole filter, not just the visible page (FR-13 / FR-9). Export CSV follows the filter and stays newest first.
### 5.3 Summary

```
Summary
Month [ < ]  Dec 2026  [ > ]

Total spent   ₹18,420

By category
+--------------------------------------------------+
| Food & Dining       ₹6,200   ███████████░░░░ 34% |
| Rent                ₹8,000   ██████████████░ 43% |
| Transport           ₹1,420   ███░░░░░░░░░░░░  8% |
| ...                                              |
+--------------------------------------------------+
Each row links to the Ledger filtered to that category and month.
```

- The bars are plain HTML (`<progress>` or a width-styled `<span>`) with the percentage as text. No chart library (charts are a V1 non-goal).
- Month steppers use GET links, so the page works without JS.

### 5.4 Secondary pages (sketched; same shell)

- **Categories:** a table of name and status, with Add, Rename, Archive and Restore (decision 30). "Other" can be neither renamed nor archived.
- **Trash:** the ledger row layout with Restore. A note: "Items are kept until purged." **Amended by decision 61 (v1.11.0): a four-row card with the actions in the last row, Delete permanently at the left and Restore at the right, and the note "Items stay here until you delete them permanently." (`V1X-TRASH.md`).**
- **Import / Export:** Export CSV button (honors the current filter). Import: a file field, a dry-run preview table, then Confirm.
- **Backup:** a single Download backup (.zip) button, plus two lines of text about restoring from a `pb_data` copy.
- **Settings:** Theme (Auto, Light, Dark), Language (English now; Tamil in M7a).
- **Login:** one centered card: email, password, Sign in. No sign-up link (signups off).

## 6. Internationalisation (i18n) design

**Goal:** add Tamil at the end of V1 without touching templates.

- All user-visible text lives in message files, embedded with `embed.FS`: `internal/i18n/messages/en.json` and `internal/i18n/messages/ta.json`. Flat keys, grouped by prefix: `nav.add`, `form.amount`, `error.amount_invalid`, `ledger.empty`.
- A template function `T "key"` (and `T "key" "n" 3` for named parameters) returns the string for the request language. A missing key in the active language falls back to English; a missing English key renders the key itself and logs a warning.
- A Go test fails the build if a key used in a template or handler is missing from `en.json`, or if `ta.json` has a key that `en.json` lacks. A second test reports (but does not fail on) keys missing from `ta.json`; M7a closes this gap.
- **Active language:** cookie `lang` (`en` or `ta`), default `en`, set from Settings. `<html lang="...">` follows it.
- **Strings never in Go or template code.** The one exception is invented test fixtures.
- **Parser keywords** (`cash`, `card`, `upi`, category names the user types) are data, not UI strings, and are not translated. The mini-syntax tokens `#`, `^`, `@` are language-independent.
- **Plurals and parameters:** keep messages as full sentences with named placeholders. Do not concatenate fragments. Tamil word order differs from English.
- **Numbers and dates:** the amount formatter (lakh/crore grouping, FR-UI7) is language-independent and uses Western digits in both languages. Month and weekday names come from the message files, not from Go's `time` formatting. (Decided: Western digits in both languages.)
- **Tamil approval (owner gate):** Tamil text is never invented by an agent. The Operator proposes the Tamil for each English string in `docs/product/TAMIL-APPROVAL.md` (key, English, proposed Tamil, status). The owner approves each row as written or edits it. Only approved rows go into `ta.json`, and the Executor copies them verbatim. A script checks `ta.json` against the register.
- **Font:** vendor **Noto Sans Tamil** (SIL OFL), subsetted to the Tamil block, as `internal/web/static/fonts/`, with its license file. Add it to `--pico-font-family` only when `lang=ta`. English keeps the system font stack. The vendoring is part of M7a.
- **Layout safety:** Tamil strings are usually longer. Do not set fixed widths on buttons, nav items or labels; let text wrap, and check the phone layout in Tamil during M7a.

## 7. Accessibility

- Every input has a visible `<label>`. Placeholders are hints, not labels.
- Visible keyboard focus (Pico default, do not remove).
- Errors are text next to the field, plus `aria-invalid="true"`. They never rely on color alone.
- htmx swaps keep focus sensible: after Save, focus goes to the quick-add box; after Edit, to the first field. Status messages use `role="status"`.
- Headings are in order, one `<h1>` per page. `lang` attribute follows the active language.

## 8. Decisions and open questions

Decided by the owner on 2026-12-04:
1. **Accent color:** jade (replaced by Parchment on 2026-12-09, decision 42).
2. **Tamil numerals:** no. Western digits in both languages.
3. **Tamil scope:** the whole UI, including error messages, not only labels and navigation.

Still open:
4. **Wireframes:** approve, or list changes by section number (for example "5.1: move Receipt below Note"). M2b waits for this.

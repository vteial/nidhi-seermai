[↑ Back to Docs Index](../README.md)

# Nidhi Seermai — The Summary range form like the Ledger's (v1.11.0, in planning)

**Status:** requirements for `v1.11.0`, with `V1X-COLUMN-FOOTER.md`, `V1X-TRASH.md` and `V1X-ROW-CARDS.md`. Owner request 2026-12-18: the Summary page should have the same kind of form as the Ledger list. The Operator compared both pages and showed two wireframes; the owner chose this design: the stepper and the preset list only fill From and To and apply the filter, the stepper sits at the left of the third row and the presets become a dropdown at its right, and the applied filter is shown under its own heading above the data. Recorded as spec decision 63 in `V1-REQUIREMENTS.md`. This changes SR-1 in `V1X-REFINE.md` (a note there points here).

## 1. What the Summary page does today (measured on `main` at `e9e551f`)

A month stepper floats above a card of seven preset links (This month, Last month, Last 3 months, This financial year, Last financial year, Last 12 months, Custom). From and To exist only inside the Custom disclosure, with one "Show" button and no Reset. So the dates a preset covers are never shown, the chips take two lines at 1280 px and three at 390 px, and the stepper appears only for a single whole month, which moves the card up and down. The Ledger shows From and To always, then Filter and Reset, then its chips in one scrolling row.

## 2. Item

| Id | Item | Depends on |
|---|---|---|
| NS-098 | The Summary range form and the "Applied filter" section (SF-1 to SF-10) | S0, T44, NS-097 |

NS-098 edits `app.css`, the smoke plan and the build plan, as NS-096 and NS-097 do, so it merges after them.

## 3. Requirements

**The form card**

- **SF-1 (MUST)** The form card has the same first two rows as the Ledger's range form (reuse the `ledger_range_fields` partial, so the two pages cannot drift apart): row 1 **From** and **To** (always visible, `ledger.filter_from`, `ledger.filter_to`); the **Filter** and **Reset** buttons (`ledger.filter_apply`, `ledger.reset`), on the same line at wide widths and as equal halves under 480 px. Filter submits From and To as today (`/summary?f=1&from=..&to=..`) with the same validation, errors beside the fields and 3-year cap (`error.range.*`). Reset goes to `/summary` (This month).
- **SF-2 (MUST)** Row 3: the **month stepper** at the left and the **period dropdown** at the right. Under 480 px the two may share the line if they fit, otherwise the dropdown is full width on its own line below the stepper. Every control is at least 44 px high on a phone. The word "Month" in front of the stepper goes (the stepper group keeps `summary.month_label` as its accessible name).
- **SF-3 (MUST)** The **stepper** shows the previous-month button, the month label (`Dec 2026`) and the next-month button, as today, and links to `/summary?month=YYYY-MM` as today (so it works without JavaScript). It is active only when the applied range is exactly one whole calendar month; for any other range it stays visible, greyed, with `aria-disabled="true"` and no links, so the card never changes height. Next is disabled at the current month, previous at the first month with data, as today.
- **SF-4 (MUST)** The **period dropdown** is a native `<select>` with the accessible name `ledger.saved_period_label` (Period). Its options are the six presets: This month, Last month, Last 3 months, This financial year, Last financial year, Last 12 months (`ledger.period_this_month`, `ledger.period_last_month`, `ledger.pick_3_months`, `summary.period_this_fy`, `summary.period_last_fy`, `summary.period_last_12`; these are the keys `summaryPresetDefs` uses today), plus **Custom** (`summary.period_custom`) which is present and selected only when the applied dates match none of them. The selected option always matches the applied range. Choosing a preset **applies it at once** (it loads the same URL the preset link loads today and the From and To fields then show the preset's dates). It needs JavaScript; without it the dropdown is hidden and From, To, Filter, Reset and the stepper links still work.
- **SF-5 (MUST)** The seven chips and the Custom disclosure are removed, and so is the "Show" button (`summary.range_apply`, whose register row becomes `retired`). `summary.period_custom` stays in use as the dropdown's no-match option.

**Applied filter and data**

- **SF-6 (MUST)** Below the form card a divider and the heading **Applied filter** (`summary.applied_heading`, new) start the results. Under the heading one line states the range that is really applied: the preset name when the applied dates equal a preset, then a middle dot and the dates (`ledger.period_range_both`, "{from} to {to}", with the long date form including the year); otherwise the dates alone. Dates typed in the form but not yet applied never change this section.
- **SF-7 (MUST)** The rest of the page is unchanged and follows below that heading: Total spent, the Last 12 months chart for a single month or the range chart otherwise (decision 57), By category with budgets, By project, By tag, and the empty states. The drill-down links keep carrying `from`, `to`, `min` and `max`.
- **SF-8 (MUST)** The Summary has no draft (NS-084 stays Ledger-only) and no More filters or Saved menu; those are not part of this item.

**Quality**

- **SF-9 (MUST)** Checked at 1280, 768 and 390 px, English and Tamil, light and dark: no sideways scroll; the form card has the same height whatever range is applied; with each preset, with a typed custom range, with one whole month (stepper active) and with a longer range (stepper greyed); an invalid range shows its error beside the fields and keeps the previous results.
- **SF-10 (NOTE, owner decision)** The dropdown applies on `change`. In some browsers a keyboard user who presses the arrow keys on the closed dropdown applies each option as they pass it. The owner accepted this for this app; if it proves annoying, the fallback is "the dropdown only fills the dates and the user presses Filter", a small change to the same item.

## 4. Tamil

Batch **T44** in `TAMIL-APPROVAL.md`: one new row, `summary.applied_heading` (Applied filter). The dropdown name reuses the approved `ledger.saved_period_label`, and Filter, Reset, From, To, the presets and Custom are approved already. The owner approved T44 as written on 2026-12-18; NS-098 is briefed after NS-097 merges.

## 5. Smoke rows (reserved)

NS-098: 567 to 571 (the form rows and Filter and Reset; each dropdown preset applies at once and the dates follow; the stepper and its greyed state; the Applied filter heading and range line; Tamil at 390 px). The build PR adds them.

[↑ Back to Docs Index](../README.md)

# Nidhi Seermai — Touch buttons on tablets and the calculator announcement (released in v1.13.0)

**Status:** built and released in `v1.13.0` (PR A, #266); requirements recorded in spec decision 70. Two small items from the `v1.12.0` reviews, built in **one PR** (PR A in `docs/process/build-plan.md`) because both are display and accessibility only and share no file. The owner's choice for NS-116 (44 px on touch tablets, accepting taller cards) is the default in decision 70. No migration, no backup format change, no new string and no new icon.

## 1. Items

| Id | Item | Depends on |
|---|---|---|
| NS-116 | Card buttons are at least 44 px high on touch tablets (TB-1 to TB-6) | S0 |
| NS-117 | The calculator announces "Amount set to ..." after it closes (AS-1 to AS-5) | S0 |

The two items are one PR with a deliverables block for each. NS-116 edits `app.css`; NS-117 edits `app.js` and `layout.html`. The PR also carries the smoke rows for both (rows 590 to 595 are reserved).

## 2. NS-116, card buttons on touch tablets

**Found** in the NS-099 review (2026-12-20): at 768 px on a touch device the card buttons on the Ledger, Bills, Trash and Add Recent cards are 33.9 px high. Only under 480 px do they reach 44 px (decision 62). This was already so before NS-099. Apple and WCAG 2.5.8 treat 44 px (and 24 px as a minimum) as the target for a finger; a tablet is a finger device.

- **TB-1 (MUST)** First step of the PR: measure the **before** values with a throwaway Chromium (own Playwright, outside the repo) at 768 and 1024 px wide, English, light, **with** touch emulation (`hasTouch`, so `pointer: coarse` matches) and **without** it, for the Ledger plain card, the Ledger card with a Receipt chip and tags, the Bills card, the Trash card, the Add Recent card and the button height inside each. Report the same set **after** the change. The Operator re-measures independently.
- **TB-2 (MUST)** One rule, scoped to a coarse pointer and a width from 480 to 1024 px (`@media (pointer: coarse) and (min-width: 480px) and (max-width: 1024px)`), makes the card buttons at least **44 px** high. They are the buttons that already reach 44 px under 480 px, and the class the Executor finds is the one that rule uses; no new class is added to a template unless the existing class cannot be reached.
- **TB-3 (MUST)** Nothing changes for a **mouse** (`pointer: fine`) at any width, and nothing changes under 480 px or above 1024 px. A desktop browser window at 768 px with a mouse keeps its compact cards (decision 69, CT-3). This is deliberate: the finger size is for a finger.
- **TB-4 (MUST)** The card structure of decisions 61 and 62 does not change: the same rows in the same order, Delete at the left and the main action at the right. The Bills row 5 buttons wrap cleanly, with no sideways scroll, in English and Tamil, light and dark. The left column footer items (about 40 px since NS-099, CT-2) are measured and reported but **not changed here**; raising them would break the 1280 by 800 fit, which is a mouse layout.
- **TB-5 (MUST)** The PR states the new card heights at 768 touch. The Operator expects each card to grow by about 10 px; this is accepted by decision 70. The owner checks a real iPad or tablet if one is at hand and says so; the Operator cannot.
- **TB-6 (MUST)** Display only: no change to a Go file, a template's text or a string. The Parchment drift check is the owner's (agents do not have `_my_works`). Smoke rows are added in the same PR.

## 3. NS-117, the calculator announcement

**Found** in the NS-115 review (2026-12-20): after **Use in amount** the dialog closes and the status text "Amount set to {amount}." sits inside the closed dialog. A screen reader may not read it, so the focus moving to the amount field is the only feedback.

- **AS-1 (MUST)** After **Use in amount**, the page announces the existing string `calc.used_status` ("Amount set to {amount}." and its approved Tamil, batch T45) politely, once. The focus still moves to the amount field.
- **AS-2 (MUST)** One visually hidden live region (`role="status"`, `aria-live="polite"`) is added to `layout.html`, **outside** the dialog, on signed-in pages only (never `/login`), empty on load. After the dialog closes, `app.js` clears the region and sets its text to the value already carried in the line's `data-status` (the server's localized text). Nothing is computed in JavaScript, as before; no `eval`, `new Function` or `innerHTML`.
- **AS-3 (MUST)** The in-dialog `#calc-status` stays for as long as the dialog is open. The new region does not appear on screen and does not change any layout.
- **AS-4 (MUST)** No new string and no new Tamil. The language follows the page.
- **AS-5 (MUST)** Tests: the region appears once on signed-in pages and not on the sign-in page; the localized status is the server text in English and Tamil. The Operator checks in Chromium that the region's text equals the status after **Use in amount**, in both languages. Whether VoiceOver reads it is the owner's smoke row (a row is added); if it does not, the item stays open with the finding recorded.

## 4. Not in this release

- Raising the left column footer items to 44 px on a coarse pointer (see TB-4).
- A keyboard shortcut for the calculator, and marking tape lines as mine, the friend's or shared (NS-101).

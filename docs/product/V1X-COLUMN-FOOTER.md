[↑ Back to Docs Index](../README.md)

# Nidhi Seermai — Account controls in the left column (v1.11.0, in planning)

**Status:** requirements for the next release, `v1.11.0`. Owner request 2026-12-18, answered with a wireframe: theme control **A** (an icon row), the name set on **Settings**, and the **name and email line kept**. Recorded as spec decision 60 in `V1-REQUIREMENTS.md`. More items may join `v1.11.0`; this document covers only the items below. Build order is in `docs/process/build-plan.md`.

## 1. Why

The top-right avatar opens an Account panel (Settings, Color theme, Sign out) over the page. The owner wants no right-hand panel. The same three controls move into the left column, stacked at its foot, so everything account-related sits in one place. The user block at the top of the column shows the full name. Nothing is said yet about where a user sets that name, so Settings gains a field.

## 2. Items

| Id | Item | Depends on |
|---|---|---|
| NS-091 | Settings, theme, Sign out and the version stacked at the foot of the left column; the avatar button and the Account panel removed (CF-1 to CF-8) | S0, this document |
| NS-092 | A "Your name" card on Settings (CF-9 to CF-11) and Tamil batch T42 | S0, T42 approved |

NS-091 and NS-092 both edit `en.json` and `ta.json`, so they merge one at a time, NS-091 first.

## 3. Requirements

**The foot of the left column (NS-091)**

- **CF-1 (MUST)** The left column ends in a footer that is pinned to the bottom of the column. The navigation groups scroll above it; the footer never scrolls away. In this order, top to bottom: **Settings**, the **theme control**, **Sign out**, then the **version and commit** line. It appears on every signed-in page in all three layouts: full column, icon-only column, and the phone drawer.
- **CF-2 (MUST)** **Settings** is a link to `/settings` with the existing settings icon and the existing `nav.settings` label. It carries `aria-current="page"` on the Settings page. In the icon-only column it is the icon alone, with the label as its tooltip and accessible name.
- **CF-3 (MUST)** The **theme control** (owner choice A) is a row of three icon buttons: Auto, Light, Dark. Each button has `aria-pressed`, a tooltip and an accessible name taken from the existing `settings.theme.auto`, `settings.theme.light` and `settings.theme.dark`. The row is a `role="group"` named by the existing `settings.theme.legend`. Behaviour is unchanged: the choice is stored in this browser's `localStorage` under `nidhi-seermai.theme`, Auto follows the system, and the page never flashes the wrong theme (`theme-init.js`). No new string.
- **CF-4 (MUST)** In the **icon-only column** the three buttons do not fit, so the theme control is one button that cycles Auto, then Light, then Dark, then Auto. Its icon shows the current choice, and its accessible name is the existing `settings.theme.legend`, a colon and a space, then the label of the current choice (no new string).
- **CF-5 (MUST)** **Sign out** is a form that posts to `/logout`, with the existing sign-out icon and `nav.sign_out` label. In the icon-only column it is the icon alone with the label as tooltip and accessible name. Sign out still clears every saved draft (NS-071 and NS-084 behaviour is unchanged): `app.js` finds the form by `action="/logout"`, so the new form must keep that action.
- **CF-6 (MUST)** The **version line** stays as SH-26 defines it (`v1.x.y · <7 characters of the commit>`; in the icon-only column the version alone). It is the last line of the footer.
- **CF-7 (MUST)** The **top bar** has the toggle and the page title and nothing on the right. The avatar button, the Account dialog (`#account-panel`), its JavaScript, its CSS, the `noscript` account list, and the strings `account.open` and `account.title` are removed. The user block at the top of the column (SH-2) stays as it is.
- **CF-8 (MUST)** Without JavaScript the footer still works: Settings is a plain link, Sign out is a plain form, and the theme row is hidden as the old Account panel's theme buttons were (the system theme applies). The footer stays reachable at 390 px, in Tamil, with the phone drawer open on a short screen (the navigation scrolls, the footer does not). Floating-Add hiding while the drawer is open (SH-23) is unchanged. Keyboard order is the navigation first, then the footer top to bottom.

**Your name (NS-092)**

- **CF-9 (MUST)** Settings gets a card above Language with the heading **Your name**, one text field **Full name**, a hint and a **Save** button (the existing `form.save`). The value is the display name of the signed-in user and nothing else: it is stored in that user's `name` field, never in a ledger table, and it never changes the email or the sign-in.
- **CF-10 (MUST)** The server trims the value. An empty value clears the name, so the column shows the email again (SH-2: the name falls back to the email when empty). A value longer than 60 characters, counted in characters not bytes, is refused with an error beside the field and nothing is saved. After a save the card shows the status "Name saved." with `role="status"`. The field is not a draft form and has no `data-draft` mark. A user can change only the name of the account they are signed in as; a request for any other user is not possible because the handler uses the session's user.
- **CF-11 (MUST)** The user block (column and phone drawer) shows the name on one line and the email on a second line, in English and in Tamil, as SH-2 already specifies. The initials on the avatar come from the name when one is set, otherwise from the email (unchanged).

## 4. Tamil

Batch **T42** (5 new rows, approved as written by the owner on 2026-12-18, in `TAMIL-APPROVAL.md`): `settings.name.heading`, `settings.name.label`, `settings.name.hint`, `settings.name.saved` and `error.user_name.too_long`. NS-092 is briefed after NS-091 merges. NS-091 adds no string and retires two: its PR removes `account.open` and `account.title` from `en.json` and `ta.json` and marks their register rows `retired` in the same change, as NS-051 did for `footer.signed_in_as` (the register test fails if an approved row has no key).

## 5. Out of scope

A profile picture, changing the email or the password, any change to the language setting, a name on the sign-in page, and removing the theme setting from the browser's `localStorage`. The Settings page keeps Language and Backup as they are.

## 6. Smoke rows (reserved)

NS-091: 544 to 547 (the footer in full, icon-only and phone layouts; the theme row and the cycle button; Sign out; no top-right avatar; Tamil at 390 px). NS-092: 548 to 550 (set, clear and over-long names; the column shows the name and email). Rows in `docs/process/smoke-test.md` are added by the build PRs.

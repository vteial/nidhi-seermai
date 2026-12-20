[↑ Back to Docs Index](../README.md)

# Nidhi Seermai — The calculator with a tape (released in v1.12.0)

**Status:** built and released in `v1.12.0` (NS-100 as #256, NS-115 as #260); the requirements below are what was built, with the note separator in CA-17 as built. Requirements for `v1.12.0`, with `V1X-COMPACT.md`. The need and the main choices come from spec decision 64 (2026-12-19: our own calculator, no vendored library, a popover with a tape, "Use in amount", the working in the note as an option that is off by default). Spec decision 69 refines it in four ways, so read this doc where it differs from decision 64: **the arithmetic runs in Go on the server, not in the browser** (section 3); the work is split into two items, NS-100 (engine and route, no UI) and NS-115 (button and dialog); rounding happens at the end of each line (CA-9); and the quick-add text box does not get a button (CA-1). Tamil batch **T45** and the term **G90** are proposed in `TAMIL-APPROVAL.md` and need the owner's approval before NS-115 is briefed. NS-101 (mine, friend's or shared marking) is **not** in `v1.12.0`.

## 1. The need

Entering an expense from a large receipt without leaving the app. The owner often shares a bill with a friend, pays all of it, gets the friend's share in cash, and wants only the owner's part in the ledger. Many similar sums will come up, so the tool is a small calculator with a tape, not a single expression box.

| What the owner does | Types, one line each | Tape shows |
|---|---|---|
| Receipt of 1,240; friend's share 620 | `1240`, then `- 620` | `1240 = 1,240.00`, `- 620 = 620.00` |
| Receipt 1,800 split three ways, owner pays one share | `1800 / 3` | `1800 / 3 = 600.00` |
| Meal 950 plus 18% tax on it | `950`, then `+ 18%` | `950 = 950.00`, `+ 18% = 1,121.00` |
| Four items bought | `250 * 2 + 175 + 80` | `... = 755.00` |

Pressing **Use in amount** puts the last result into the amount field. The server still validates it on Save, as it does today.

## 2. Items

| Id | Item | Depends on |
|---|---|---|
| NS-100 | The calculator engine and its route: `internal/calc` and `POST /calc`, with tests and **no UI** (CA-4 to CA-14, CA-18) | S0 |
| NS-115 | The calculator button and dialog on the amount fields, the tape, Use in amount, Add the calculation to the note (CA-1 to CA-3, CA-15 to CA-17, CA-19) | NS-100, T45 |

NS-100 ships alone, as NS-052 did for Projects: it has only server code and tests, so the arithmetic can be reviewed and mutation-tested before any screen depends on it. NS-115 then adds the interface. NS-100 has no new string; the error strings belong to NS-115's batch T45 and the route returns error codes that NS-115 turns into text.

## 3. Why the server does the arithmetic (decision 69)

Decision 64 put a 100-line parser in the browser. Checking the repo changed that:

- The repo is Go only (`AGENTS.md`: no `package.json`, no Node in the build). `go test` cannot run browser JavaScript, so a browser calculator would have **no automated test in CI**. Money arithmetic without a CI test is the wrong place to save a round trip.
- The route runs on the same machine or the owner's tailnet, so a round trip is a few milliseconds to a few tens of milliseconds, and the dialog only needs it when the user presses `=`.
- One tested Go implementation can later be reused by the Ask feature (decision 66): a model or the rules planner can **propose** an expression, and the same engine evaluates it. The "AI only proposes" rule from decision 64 holds more strongly: the browser never does the sum at all.
- The cost: the calculator needs the network path to the app, like every other page. The app is not an offline app today.

If the owner prefers the browser version after all, the fallback is decision 64 as written plus a `node`-based test that CI runs; it is more moving parts for the same result.

## 4. Requirements

**Where it shows (NS-115)**

- **CA-1 (MUST)** A calculator button appears in the **amount field of an expense or a bill**: Add, Edit (the page and the inline edit), Mark paid, and the Add bill and Edit bill forms. The wrapper `.amount-input` of those fields gets the attribute `data-calc`. It does **not** appear on the Ledger Min and Max amount filters, on budget fields, or on the quick-add text box (that box holds free text; the form it fills has the button).
- **CA-2 (MUST)** The button sits at the right end of the field, shows the icon `calculator`, and has the accessible name and tooltip `calc.open`. It is hidden in the HTML and shown by JavaScript, so a browser without JavaScript sees the form exactly as today. It is at least 44 px high on a phone. The icon is the 28th and last in the set (decision 37's cap); the next feature that needs an icon raises the cap with an owner decision.
- **CA-3 (MUST)** The button opens one shared `<dialog>` per page (shown with `showModal()`, like the receipt viewer), titled `calc.title`. **Esc**, the Close button (`calc.close`) and a click outside close it, focus returns to the button that opened it, and **nothing in the form changes** when it closes without Use. The dialog is 24 rem wide from 480 px and a full-width sheet below that, uses the Parchment tokens in light and dark, and respects `prefers-reduced-motion`.

**The engine (NS-100)**

- **CA-4 (MUST)** A new package `internal/calc` has one pure function: evaluate an expression text, with an optional previous result, and return the result in integer paise or a coded error. It imports `internal/money` for the limits and the formatting, uses `math/big` or integers only, and **no floating point anywhere**. It reads no database and no clock.
- **CA-5 (MUST)** The route is `POST /calc` with fields `expr` and `ans` (the previous result in paise, optional). It needs a signed-in user, rejects other methods, limits the body to 1 KB, and writes nothing. It returns an HTML fragment for the tape: one line with the expression, the result formatted with the Indian grouping (`1,24,000.00`), and the result in paise in a data attribute; or an error line. It also returns the new `ans` in an out-of-band hidden input, so the browser keeps no arithmetic state. The expression text is **not stored and not logged**. A refused or invalid request returns a status htmx does not swap, so nothing changes on screen.
- **CA-6 (MUST)** Accepted input: whole and decimal numbers (`12`, `12.5`, `.5`), the operators `+ - * /` and the Unicode `− × ÷`, parentheses, a unary minus, the postfix `%`, the word `ans`, spaces, a leading `₹`, and commas as digit grouping, accepted only inside one number and only when the groups follow the Western pattern (`1,240,000`) or the Indian pattern (`12,40,000`); `1,240` and `1,24,000.50` read as written. **Anything else is a syntax error**: letters other than `ans`, a stray symbol, two decimal points in one number, a comma that does not follow one of those patterns (`1,2,3`, `12,34`), an empty line, `%%` (at most one `%` per number or group), and a unary minus anywhere except at the start of the line, after `(`, or after `*` or `/` (so `5 - -2`, `5 + -2` and `--5` are syntax errors, while `-5 + 8` and `3 * -2` are fine). Maximum length 200 characters and maximum nesting 20 parentheses; longer input is a syntax error.
- **CA-7 (MUST)** A line that **starts with an operator** (`+ 120`, `- 620`, `* 2`, `/ 3`) means `ans` followed by that operator, so a tape works as a running total. With no `ans` yet (an empty tape and a field with no valid amount) a leading `+`, `*` or `/` is a syntax error, but a leading `-` is a unary minus (`-5 + 8` is 3.00). With an `ans`, a leading `-` is always a continuation (`-5 + 8` after a result of 100.00 means `ans - 5 + 8`, 103.00). A line without a leading operator ignores `ans` unless it writes `ans`.
- **CA-8 (MUST)** Percent: `x%` alone is `x / 100`. After `+` or `-`, `a + b%` means `a + a * b / 100` and `a - b%` means `a - a * b / 100`, as on a phone calculator (`950 + 18%` is `1121.00`). After `*` or `/`, `b%` is `b / 100` (`200 * 7.5%` is `15.00`). A `%` anywhere else is `x / 100`.
- **CA-9 (MUST)** Exactness and rounding: inside one line every value is an exact integer at six decimal places (a `big` integer scaled by 1,000,000); a product or a quotient is rounded half away from zero at the sixth place, and `a + b%` and `a - b%` are computed as one step (`a * b / 100`, one rounding). **At the end of the line the result is rounded half away from zero to two decimals (paise)** (half up for positive results; `-0.005` is `-0.01`). That rounded value is the line's result and the next line's `ans`, so the tape shows exactly what `Use in amount` will put in the field. Typed numbers keep up to six decimals (so `x * 0.075` works); more than six is a syntax error. Examples that must hold: `0.1 + 0.2 = 0.30`; `1800 / 3 = 600.00`; `100 / 3 = 33.33`; `100 / 3 * 3 = 100.00` (one line, no rounding in between); `100 / 3` then `* 3` as two lines is `99.99`.
- **CA-10 (MUST)** Errors are codes, not text: `syntax`, `divide_zero`, `too_large` (any value above ₹99,99,99,999.99 in size at any step, the amount field's maximum, `money.MaxMinor`). A negative or zero result is **not** an error on the tape (it can be a stage in a longer sum) but cannot be used (CA-16).
- **CA-11 (MUST)** The evaluator is a small hand-written tokenizer and precedence-climbing parser: no `eval`, no regular expression with nested quantifiers, no recursion beyond the nesting limit. Operator precedence: unary minus and postfix `%` bind tightest, then `* /`, then `+ -`, left to right.
- **CA-12 (MUST)** Table tests for every rule above, with the examples in section 1, the percent cases, the rounding examples in CA-9, each error code, each accepted spelling (commas, `₹`, `×`, `÷`, `−`), the length and nesting limits, and lines that must be rejected (`1 +`, `(1`, `1..2`, `abc`, `1,2,3`, `12,34`, `--5`; a single unary minus as in `-5 + 8` and `3 * -2` is allowed). A property test compares the engine against an independent `big.Rat` reference on thousands of random expressions of `+ - * /` and checks that the rounded result equals the reference rounded half up. Mutation checks by the Operator: the tests must catch a changed rounding mode, a changed percent rule, a dropped overflow check and a swapped operator precedence.
- **CA-13 (MUST)** Handler tests: not signed in is refused; a signed-in request returns the tape line; an invalid body is not swapped; the fragment contains the paise in the data attribute and the hidden `ans`; a second account sends the same text and gets the same answer (the engine reads no account data); no log line contains the expression (checked with a captured logger).
- **CA-14 (MUST)** `AI_MODE` has no effect on the calculator: it works in every mode, because it uses no model.

**The dialog (NS-115)**

- **CA-15 (MUST)** The dialog has: a text input (accessible name `calc.input_label`; no placeholder text, so no string; a plain text keyboard, because the user needs the operators), a **Calculate** button (`calc.equals`) so a phone user need not find Enter, the tape (an ordered list with the accessible name `calc.tape_label`, newest at the bottom, scrolling inside the dialog), one hint line (`calc.hint`), **Clear** (`calc.clear`, empties the tape and `ans`) and **Use in amount**. `Enter` in the input does the same as Calculate. The tape lives only in the open dialog and the page; it is not stored and is cleared when the page changes.
- **CA-16 (MUST)** **Use in amount** is enabled only when the last tape line is a good result above zero and not above the maximum. It writes the result into the field that opened the dialog, as plain digits with two decimals and no grouping (`620.00`), closes the dialog, puts focus on the field, and announces `calc.used_status` in a live region. If the last result is below zero or zero, Use stays disabled and the line shows the existing `error.amount.negative` or `error.amount.zero` text; above the maximum it shows `error.amount.too_large`.
- **CA-17 (MUST)** **Add the calculation to the note** (`calc.add_working`) is a tick box, **off by default**, remembered nowhere. When ticked, Use also appends the working to the note field of the same form as one line made of every tape line since the last Clear, each written `<expression> = <result>` with the result as plain digits, joined by ` ; ` (for example `1240 = 1240.00 ; - 620 = 620.00`), added after a new line if the note field is a multi-line `textarea` and after ` ; ` if it is a single-line `input` (all five note fields are single-line inputs today, which cannot hold a new line), and only when the note already has text; the tick box is switched off every time the dialog opens. If the result would pass 500 characters the note is left alone and the note field shows the existing `error.note.too_long`. Forms without a note field (Mark paid and the bill amount fields where there is none) hide the tick box.
- **CA-18 (MUST)** Nothing in this feature writes to the database, a draft or a log, and the form draft (NS-071) only sees the amount field changing, as if the user had typed it.
- **CA-19 (MUST)** Quality: checked at 390, 768 and 1280 px, English and Tamil, light and dark; keyboard-only use (open with Enter on the button, type, Enter, Tab to Use, Esc); a screen reader hears the result and the status line; buttons at least 44 px on a phone; no new JS library, at most about 60 lines added to `app.js`; the CSP is unchanged; the browser minimum is unchanged.
- **CA-20 (MUST, NS-115; the contract NS-100 built, merged as #256)** `POST /calc` takes the form fields `expr` and `ans` (paise, optional) and returns, with status 200, either `<li class="calc-line" data-result-minor="N"><span class="calc-expr">…</span> <span class="calc-result">1,24,000.00</span></li>` followed by `<input type="hidden" id="calc-ans" name="ans" value="N" hx-swap-oob="true">`, or `<li class="calc-line calc-error" data-error="syntax|divide_zero|too_large"><span class="calc-expr">…</span></li>` with no hidden input (so the previous `ans` stays). A missing `expr` or a bad `ans` gives 400 and a body over 1 KB gives 413; htmx does not swap those. The fragment holds no words: NS-115 turns `data-error` into the approved texts and writes the separator between the expression and the result with CSS or a template string. The dialog must therefore contain (a) a list that receives the lines (`hx-target` with `hx-swap="beforeend"`), (b) an element with `id="calc-ans"` and `name="ans"` that the form sends back, and (c) a form whose `hx-post` is `/calc`. The echoed expression is HTML-escaped (a `+` appears as `&#43;`, which the browser shows as `+`); **Use in amount** reads `data-result-minor` of the last line and writes it with `money.FormValue`-style digits (`620.00`), never by parsing the displayed text.

## 5. Tamil and strings

Batch **T45** (14 rows) and the term **G90** (Calculator, கணிப்பான்) are proposed in `TAMIL-APPROVAL.md`. The error and field messages reuse approved rows where they exist: `error.amount.negative`, `error.amount.zero`, `error.amount.too_large`, `error.note.too_long`. NS-100 adds no string. NS-115 is not briefed until the owner approves T45 and G90.

## 6. Smoke rows (reserved)

NS-115 adds rows from the next free number (572 or higher): open the dialog from each amount field; every line of section 1; each percent rule; each error; Use in amount with the field empty and with a value; Use with the note option on and off; Esc and outside click leave the form unchanged; the form draft after Use; keyboard-only; Tamil at 390 px; the button is absent on the Ledger filter, the budget fields and the quick-add box.

## 7. Open questions and risks

| Item | Note |
|---|---|
| Server or browser | Section 3 changes decision 64's browser parser to a Go route. The owner may veto it when approving the docs PR; the fallback is in section 3. |
| Rounding at the line end | `100 / 3 * 3` is `100.00` on one line and `99.99` across two lines. That is what a receipt does and the tape shows it, but it can surprise. The alternative, keeping six decimals in `ans`, would show `33.33` and use `33.333333`, which is worse for money. |
| Percent after plus | `950 + 18%` meaning 18% of 950 follows phone calculators. A user who types `950 + 0.18` gets `950.18`, which is also correct arithmetic. |
| Network use | Every `=` is a request. If the owner uses the app over a slow link, the dialog feels slower than a browser calculator. Measure on the iPhone over Tailscale after NS-115. |
| One icon left | The calculator takes the 28th icon. The context pane and Ask may need the cap raised. |

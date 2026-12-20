[↑ Back to Docs Index](../README.md)

# Oorangadi — Tamil UI Approval Register

> Status: **draft.** Glossary terms G01 to G46 approved by the owner on 2026-12-05; batches T1 (31 messages), T2 (55 daily-screen strings), T3 (40 summary, trash and date strings) and T4 (14 quick-add and receipt strings) T5 (22 settings and backup strings) and T6 (45 import page strings) approved as written, T7 (23 import error and result strings) and T8 (2 branding strings) approved as written. **The register is complete: all 232 rows and all 66 glossary terms are approved.** Built for milestone M7a (Tamil UI, spec decision 18). Generated from `internal/i18n/messages/en.json` on 2026-12-05 (229 keys in use).

## How this works

- **Tamil text is never invented by an agent.** The Operator (Kiro Crew) *proposes* Tamil here; **Agni Eialarasu approves each row**, edits it, or rejects it. These proposals are machine-drafted and have **not** been checked by a native speaker, so read every row critically.
- Status values: `not drafted`, `proposed`, `approved` (as written), `edited` (the approved text is the Tamil column as the owner changed it), `rejected`.
- Only `approved` and `edited` rows go into `internal/i18n/messages/ta.json`, copied **verbatim** by the Executor. A script then checks `ta.json` against this register (same keys, same text, same placeholders). Nobody edits an approved row; a change is a new proposal.
- Rules for every row: keep `{placeholders}` exactly as in English; Western digits (0 to 9), `₹` and brackets as in English; `CSV`, `PDF`, `UPI`, `MB`, file-type names, `#category ^date @payment` and the app name **Oorangadi** (English UI only; the Tamil UI uses ஊரங்காடி, decision 21) stay in Latin letters; polite imperative style (-வும்) for sentences and bare imperatives for buttons (approved).
- Batches follow your usual order: highest risk first. Approve a whole batch as written, or list row keys to change.
- **Data, not UI text, so not translated here:** the ten seeded category names (Food & Dining, Groceries, ...) are rows in your database that you can rename yourself; CSV column names (`date, amount, category, payment_method, note`) are file format and stay English.

## Planned changes to English strings (made in M7a, not here)

- Remove the unused key `summary.coming_soon` (left over from the M2 stub); it is excluded from this register.
- Reword `settings.language.hint` (now: "Tamil arrives in a later milestone."; new English: "Your choice is saved on this device.") and add `settings.language.ta` (English "Tamil", Tamil `தமிழ்`). Both are rows in batch T5, which therefore has 22 rows.
- `app.tagline` ("Every rupee, in its place.") and `add.flow_hint` ("Type it. Check it. Save it.") arrive with OOR-002 and join batch T2 when that PR is merged. Whether to translate the tagline is your decision.
- `month.short.*`, `weekday.short.*`, `import.status.*` and `import.field.*` look unused in a text search because the code builds the key at run time; they are used.

## Decisions so far (owner, 2026-12-05)

1. Ledger = பதிவுகள் (not பேரேடு).
2. Trash = குப்பைத்தொட்டி (not நீக்கியவை or குப்பை).
3. Undo = செயல்தவிர் (not திரும்பப்பெறு).
4. Light / Dark theme = வெளிச்சம் / இருள் (not வெளிர் / அடர் or ஒளி / இருள்).
5. Archived = காப்பகப்படுத்தப்பட்ட (not செயலற்ற).
6. Payment method = கட்டண முறை (not செலுத்தும் முறை). The narrow import column "Payment" is decided in batch T6.
7. Cash / Card / Other (payment) = ரொக்கம் / அட்டை / மற்றவை.
8. Add / Delete / Clear = சேர் / நீக்கு / அழி.
9. Backup / Import / Export = காப்புப்பிரதி / இறக்குமதி / ஏற்றுமதி.
10. Style of sentences = polite imperative ending in -வும் (for example தொகையை உள்ளிடவும்). Buttons stay bare imperatives (சேமி, நீக்கு, சேர்).
11. Batch T1 (31 error, confirmation and status messages) approved as written.
12. Batch T2 (55 daily-screen strings: navigation, sign-in, Add, Ledger, form labels, payment methods) approved as written. The app name stays Oorangadi in Latin letters; no Tamil name yet.
13. Batch T3 (40 strings: summary, trash, dates, short month and weekday names) approved as written.
14. Batch T4 (14 strings: quick add and receipts) and the term G47 படிவம் (form) approved as written. Note: the quick-add parser understands English only in V1, so the example placeholder stays English.
15. Batch T5 (22 strings: settings and backup, including the new `settings.language.ta` and the reworded `settings.language.hint`) and the terms G48 to G54 approved as written.
16. Batch T6 (45 strings: the Import / Export page and preview) and the terms G55 to G62 approved as written. The narrow import column "Payment" uses கட்டண முறை.
17. Batch T7 (23 strings: import row errors, file errors and the result page) and the terms G63 to G66 approved as written. With this, batches T1 to T7 are complete: 230 rows approved.
18. Batch T8 (the tagline and the Add page hint, both from OOR-002) approved as written. The register is complete: 232 rows. These two keys exist only once the OOR-002 PR is merged.
19. Batch T9 (27 strings: the Categories page, M7c) and the terms G67 to G71 approved as written on 2026-12-06. The register now has 259 rows. The T9 rows read "owner-approved, build pending" until the M7c build adds the keys to `en.json` and `ta.json`; that PR then changes only the status of each row to `approved 2026-12-06` (the guard test accepts an approved row only when its key is in `ta.json`). The Tamil text is not edited.
20. Batch T10 (1 string, the sign-in lockout message `login.error_rate_limited`) approved as written on 2026-12-06. The register now has 260 rows. Like T9, the row reads "owner-approved, build pending" until the M7c build adds the key to `en.json` and `ta.json` and flips the status.
21. Tamil app name (OOR-006): the owner gave ஊரங்காடி on 2026-12-06 and approved the 11 rows that carry the name (`app.name`, `footer.version` and the nine page titles) as written. This replaces decision 12 for the Tamil UI only: the English UI, the logo, the installed-app manifest, the README and the spec keep the Latin name Oorangadi.

22. Batches T11 (15 strings, Dashboard and nav), T12 (39, Bills page) and T13 (10, Mark paid and Skip) and the terms G73 to G80 approved as written on 2026-12-06. The register now has 324 rows. The rows read "owner-approved, build pending" until each milestone build adds its keys.

23. Batch T14 (1 string, `ledger.filter_category_archived`, the archived mark in the Ledger category filter, OOR-008) approved as written on 2026-12-06. The register now has 325 rows. The row reads "owner-approved, build pending" until a build adds the key.

24. Batch T15 (4 strings, row button labels on the Bills page) approved as written on 2026-12-06. The register now has 329 rows.

25. Batch T16 (3 strings: the stale-bill error and the Mark paid and Skip button labels) approved as written on 2026-12-06. The register now has 332 rows.
26. Batch T17 (8 strings: row button labels on the Ledger, Trash and Categories pages, for screen readers) approved as written on 2026-12-08. The register now has 340 rows. The rows read "owner-approved, build pending" until the build adds the keys.
27. Batch T18 (7 strings: the bill detail page and payment history, OOR-016) approved as written on 2026-12-08. The register now has 347 rows. The rows read "owner-approved, build pending" until the build adds the keys.
28. Batch T19 (3 strings: receipt downscale hint and errors, OOR-018) approved as written on 2026-12-08. The register now has 350 rows. The rows read "owner-approved, build pending" until the build adds the keys.
29. Batch T20 (4 strings: the receipt viewer dialog, OOR-019) and the term G81 (தாவல், browser tab) approved as written on 2026-12-08. The register now has 354 rows. The rows read "owner-approved, build pending" until the build adds the keys.
30. The term G82 (குறிச்சொல், Tag; plural குறிச்சொற்கள்) approved on 2026-12-08, chosen over டேக், அடையாளம் and முத்திரை. It is the same kind of choice as G81 (a Tamil word over a loanword). The register row count is unchanged. The Tamil batch for the tags screens (T21, milestone G2) is not drafted yet.
31. Batch T21 (30 strings: the Tags page, the Tags field on Add and Edit, the chips and the errors, milestone G2) approved as written on 2026-12-08, with "expense(s)" in the English of `tags.delete_confirm`. The register now has 384 rows. The rows read "owner-approved, build pending" until the build adds the keys.
32. Batch T22 (2 strings: the Ledger tag filter label and its All option, milestone G3) approved as written on 2026-12-08. The register now has 386 rows. The rows read "owner-approved, build pending" until the build adds the keys.
33. Batch T23 (1 changed row: `quickadd.hint` gains `+tag`, milestone G4) approved as written on 2026-12-08. It adds no new key, so the row count stays 386. The T2 row is edited in place by the G4 build.
34. Batch T24 (9 new strings and 2 changed rows: CSV import and backup with tags, milestone G5) approved as written on 2026-12-08. The register now has 395 rows. The changed rows (`data.import.hint_columns`, `settings.backup.contents`) are edited in place by the G5 build.
35. The terms G83 (சேமித்த வடிகட்டி, saved filter; plural சேமித்த வடிகட்டிகள்) and G84 (தேதி வரம்பு, date range) approved on 2026-12-09, chosen over the alternatives listed in the glossary rows. The word காலம் (period) is used for the saved filter's Period label and is drafted in the first v1.5.0 batch. The register row count is unchanged; the Tamil batches for the v1.5.0 screens are not drafted yet.
36. Batch T25 (8 strings: the Ledger date range, milestone F1) approved as written on 2026-12-09. The register now has 403 rows. The rows read "owner-approved, build pending" until the build adds the keys.
37. Batch T26 (26 strings: saved filters, milestone F2) approved as written on 2026-12-09. The register now has 429 rows. The rows read "owner-approved, build pending" until the build adds the keys. The requirements gained a Period select on the Save control (see `V1X-FILTERS-UNDO-CHARTS.md` SF-4).
38. Batch T27 (4 strings: undo a payment, milestone F3) approved as written on 2026-12-09, including the verb form செயல்தவிர்க்கவா in the confirmation. The register now has 433 rows. The rows read "owner-approved, build pending" until the build adds the keys.
39. Batch T28 (3 strings: the Summary chart Last 12 months, milestone F4) approved as written on 2026-12-09; the owner chose the trend chart only. The register now has 436 rows. The rows read "owner-approved, build pending" until the build adds the keys.
40. Batch T29 (rebrand, decision 44): the owner gave the Tamil name நிதி சீர்மை and the subtitle செல்வ ஓட்டம் on 2026-12-11. One new key (`app.subtitle`) and 15 changed rows in which only the name changes. The register now has 437 rows. The new row reads "owner-approved, build pending" until NS-041 adds the key.
41. Batch T30 (app shell, decision 48): the owner approved the 13 rows as written on 2026-12-13, including மெனு for menu, புள்ளிவிவரங்கள் for Insights and கண்ணோட்டம் for Overview.
42. Batch T31 (Ledger filters, decision 48): the owner approved the 19 rows as written on 2026-12-13, including சேமித்தவை for the Saved menu, மீட்டமை for Reset and புதியது முதலில் / பழையது முதலில் for the sort.
43. The term G85 (திட்டம், Project; plural திட்டங்கள்) approved on 2026-12-13 for v1.8.0 Projects (`V1X-PROJECTS.md`, spec decision 49), chosen over பணித்திட்டம், செயல்திட்டம், ப்ராஜெக்ட், முயற்சி and பணி. The word is already in the approved `tags.hint`. Because வரவு செலவுத் திட்டம் (budget) contains திட்டம், the term for Budget is decided separately, with its own comparison, in batch T32 and must not reuse திட்டம். The terms for Open, Closed, Close and Reopen are also decided there. The register row count is unchanged; batch T32 is not drafted yet.
44. The terms G86 (பட்ஜெட், Budget) and G87 (திறந்தது and மூடப்பட்டது for Open and Closed, மூடு and மீண்டும் திற for Close and Reopen) and batch T32 (66 rows: the Projects page, form, detail page, filter, chips and errors, milestone NS-053 onward, spec decision 49) approved as written by the owner on 2026-12-13. The register now has 535 rows. The rows read "owner-approved, build pending" until the builds add the keys. Batch T33 (the By tag card and a bill's project field, about 10 strings) is not drafted yet.
45. Batch T33 (11 strings: the By tag card on Summary, NS-057, and a bill's project field, NS-056, spec decision 49) approved as written by the owner on 2026-12-13, including the non-additive note `summary.by_tag_note` and the hint wording செலவுப் படிவத்தில் for the expense form. The register now has 546 rows. The rows read "owner-approved, build pending" until the builds add the keys.
46. Batch T34 (10 rows: the CSV import project column, NS-060, and the Settings backup project count; 9 new rows and 1 changed row, `data.import.hint_columns`) approved as written by the owner on 2026-12-14. The register now has 555 rows. The rows read "owner-approved, build pending" until NS-060 adds the keys.
47. Batches T35 (19 rows: category budget), T36 (15 new rows and 1 changed row, `quickadd.hint`: By project, Open projects, the `~project` token) and T37 (6 rows: Duplicate and a bill's default tags) and the term G88 (நகலெடு, Duplicate) approved as written by the owner on 2026-12-15, for v1.9.0 (spec decisions 50 and 51). The register now has 595 rows. The rows read "owner-approved, build pending" until each build PR adds the keys.
48. Batch T38 (4 rows: form drafts, NS-071) approved as written by the owner on 2026-12-16, for v1.9.0 (spec decision 52). The register now has 599 rows. The rows read "owner-approved, build pending" until NS-071 adds the keys.
49. Batches T39 (2 rows: the tag delete confirmation when a tag is also a bill default, NS-076) and T40 (6 new rows and 1 changed row, `date.heading`: the amount filter and the year in the Ledger day heading, NS-080 and NS-083) **approved as written by the owner on 2026-12-17** for v1.10.0 (spec decision 54). The register now has 607 rows. The rows read "owner-approved, build pending" until NS-076, NS-080 and NS-083 add the keys. No new glossary term.
50. Batch T41 (23 rows: the Summary date range, scaled budgets and the range chart, NS-085 and NS-086) and the term G89 (நிதியாண்டு, financial year) **approved as written by the owner on 2026-12-17** for v1.10.0 (spec decisions 54 and 57). The register now has 630 rows. The rows read "owner-approved, build pending" until NS-085 and NS-086 add the keys.
51. Batch T42 (5 rows: the Settings "Your name" card, NS-092) **approved as written by the owner on 2026-12-18** for v1.11.0 (spec decision 60). The register has 635 rows. The rows read "owner-approved, build pending" until NS-092 adds the keys.
52. Batch T43 (4 new rows and 1 changed English row: Delete permanently on the Trash card, NS-094) **approved as written by the owner on 2026-12-18** for v1.11.0 (spec decision 61). The register has 639 rows. The new rows read "owner-approved, build pending" until NS-094 adds the keys.
53. Batch T44 (1 row: the Summary "Applied filter" heading, NS-098) **approved as written by the owner on 2026-12-18** for v1.11.0 (spec decision 63). The register has 640 rows. The new row reads "owner-approved, build pending" until NS-098 adds the key.
54. Batch T45 (14 rows: the calculator with a tape, NS-115) and the term G90 (கணிப்பான், calculator) **approved as written by the owner on 2026-12-20** for v1.12.0 (spec decisions 64 and 69). The register has 654 rows. The new rows read "owner-approved, build pending" until NS-115 adds the keys. G90 is in the glossary.
55. Batch T48 (11 rows: the Settings "Change password" card, NS-114) **proposed on 2026-12-20** for v1.13.0 (spec decisions 68 and 70). The register has 665 rows, 11 of them proposed and not yet approved. Three of the Tamil words are new to the register (தற்போதைய, உள்நுழையவும், and மாற்று as a button); they are flagged in the T48 section.

## Open questions for the owner

1. ~~**Tamil app name**~~ Decided on 2026-12-06: ஊரங்காடி (decision 21, OOR-006).
2. The installed-app manifest (name, description) stays English in V1.

## Glossary (decide first)

G01 to G46 are approved (2026-12-05): 15 were decided one by one, the other 31 were confirmed together as proposed. G47 (with batch T4) and G48 to G54 (with batch T5) were added later and approved with those batches. G55 to G62 (with T6) were approved with that batch. G63 to G66 (with T7) were approved with that batch. Every glossary term is now approved. Note: வரிசை (row) and வரி (line of a file) look alike; the import page uses both.

| ID | English | Proposed Tamil | Alternative | Status |
|----|---------|----------------|-------------|--------|
| G01 | Expense | **செலவு** | — | **approved as proposed 2026-12-05** |
| G02 | Ledger (nav, page title) | **பதிவுகள்** | பேரேடு (accounting term) | **approved 2026-12-05** |
| G03 | Summary | **சுருக்கம்** | — | **approved as proposed 2026-12-05** |
| G04 | Add (nav) | **சேர்** | சேர்க்க | **approved 2026-12-05** |
| G05 | More (menu) | **மேலும்** | — | **approved as proposed 2026-12-05** |
| G06 | Settings | **அமைப்புகள்** | — | **approved as proposed 2026-12-05** |
| G07 | Sign in / Sign out | **உள்நுழை / வெளியேறு** | உள்நுழைக / வெளியேறுக | **approved as proposed 2026-12-05** |
| G08 | Trash | **குப்பைத்தொட்டி** | நீக்கியவை | **approved 2026-12-05** |
| G09 | Restore | **மீட்டெடு** | மீட்க | **approved as proposed 2026-12-05** |
| G10 | Undo | **செயல்தவிர்** | திரும்பப்பெறு | **approved 2026-12-05** |
| G11 | Delete | **நீக்கு** | அழி | **approved 2026-12-05** |
| G12 | Edit | **திருத்து** | மாற்று | **approved as proposed 2026-12-05** |
| G13 | Save | **சேமி** | — | **approved as proposed 2026-12-05** |
| G14 | Cancel | **ரத்துசெய்** | — | **approved as proposed 2026-12-05** |
| G15 | Clear (empty the form) | **அழி** | துடை | **approved 2026-12-05** |
| G16 | Amount | **தொகை** | — | **approved as proposed 2026-12-05** |
| G17 | Date | **தேதி** | — | **approved as proposed 2026-12-05** |
| G18 | Category | **வகை** | — | **approved as proposed 2026-12-05** |
| G19 | Payment method | **கட்டண முறை** | செலுத்தும் முறை | **approved 2026-12-05** |
| G20 | Cash | **ரொக்கம்** | பணம் | **approved 2026-12-05** |
| G21 | Card | **அட்டை** | — | **approved 2026-12-05** |
| G22 | UPI | **UPI (stays Latin)** | — | **approved as proposed 2026-12-05** |
| G23 | Other (payment) | **மற்றவை** | பிற | **approved 2026-12-05** |
| G24 | Note | **குறிப்பு** | — | **approved as proposed 2026-12-05** |
| G25 | Receipt | **ரசீது** | பற்றுச்சீட்டு | **approved as proposed 2026-12-05** |
| G26 | Search | **தேடு** | — | **approved as proposed 2026-12-05** |
| G27 | Filter | **வடிகட்டு** | — | **approved as proposed 2026-12-05** |
| G28 | Month | **மாதம்** | — | **approved as proposed 2026-12-05** |
| G29 | Total | **மொத்தம்** | — | **approved as proposed 2026-12-05** |
| G30 | Load more | **மேலும் காட்டு** | — | **approved as proposed 2026-12-05** |
| G31 | Archived (category) | **காப்பகப்படுத்தப்பட்ட** | செயலற்ற | **approved 2026-12-05** |
| G32 | Backup | **காப்புப்பிரதி** | — | **approved 2026-12-05** |
| G33 | Import | **இறக்குமதி** | உள்ளிடு | **approved 2026-12-05** |
| G34 | Export | **ஏற்றுமதி** | வெளியே எடு | **approved 2026-12-05** |
| G35 | Preview | **முன்னோட்டம்** | — | **approved as proposed 2026-12-05** |
| G36 | Duplicate (row) | **நகல்** | — | **approved as proposed 2026-12-05** |
| G37 | Theme | **தோற்றம்** | — | **approved as proposed 2026-12-05** |
| G38 | Light / Dark | **வெளிச்சம் / இருள்** | வெளிர் / அடர் | **approved 2026-12-05** |
| G39 | Auto (follow system) | **தானியங்கி (கணினியைப் பின்பற்று)** | — | **approved as proposed 2026-12-05** |
| G40 | Language | **மொழி** | — | **approved as proposed 2026-12-05** |
| G41 | Email / Password | **மின்னஞ்சல் / கடவுச்சொல்** | — | **approved as proposed 2026-12-05** |
| G42 | File | **கோப்பு** | — | **approved as proposed 2026-12-05** |
| G43 | Photo | **புகைப்படம்** | — | **approved as proposed 2026-12-05** |
| G44 | Camera | **கேமரா** | — | **approved as proposed 2026-12-05** |
| G45 | Field (a form field) | **புலம்** | — | **approved as proposed 2026-12-05** |
| G46 | Quick add | **விரைவுச் சேர்ப்பு** | விரைவுப் பதிவு | **approved as proposed 2026-12-05** |
| G47 | Form (the expense form) | **படிவம்** | — | **approved 2026-12-05** |
| G48 | Download | **பதிவிறக்கு** | — | **approved 2026-12-05** |
| G49 | App | **செயலி** | ஆப் | **approved 2026-12-05** |
| G50 | Folder | **கோப்புறை** | — | **approved 2026-12-05** |
| G51 | Version | **பதிப்பு** | — | **approved 2026-12-05** |
| G52 | Device | **சாதனம்** | — | **approved 2026-12-05** |
| G53 | Encrypted | **குறியாக்கம் செய்யப்பட்ட** | — | **approved 2026-12-05** |
| G54 | Button | **பொத்தான்** | — | **approved 2026-12-05** |
| G55 | Row (of a table or file) | **வரிசை** | — | **approved 2026-12-05** |
| G56 | Column | **நெடுவரிசை** | பத்தி | **approved 2026-12-05** |
| G57 | Status | **நிலை** | — | **approved 2026-12-05** |
| G58 | Error | **பிழை** | — | **approved 2026-12-05** |
| G59 | Line (of a file) | **வரி** | — | **approved 2026-12-05** |
| G60 | Sample | **மாதிரி** | — | **approved 2026-12-05** |
| G61 | Confirm | **உறுதிசெய்** | — | **approved 2026-12-05** |
| G62 | New (row status) | **புதியது** | — | **approved 2026-12-05** |
| G63 | Upload | **பதிவேற்றம்** | — | **approved 2026-12-05** |
| G64 | Header row (first row of a CSV) | **தலைப்பு வரிசை** | — | **approved 2026-12-05** |
| G65 | Checkbox (tick-box) | **தேர்வுப்பெட்டி** | — | **approved 2026-12-05** |
| G66 | Text (plain text in a file) | **உரை** | — | **approved 2026-12-05** |
| G72 | App name | **ஊரங்காடி** | — | **approved 2026-12-06** (owner-given) |
| G67 | Archive (verb) | **காப்பகப்படுத்து** | — | **approved 2026-12-06** |
| G68 | Rename | **மறுபெயரிடு** | பெயரை மாற்று | **approved 2026-12-06** |
| G69 | Name | **பெயர்** | — | **approved 2026-12-06** |
| G70 | Active (not archived) | **செயலில்** | பயன்பாட்டில் | **approved 2026-12-06** |
| G71 | Default (the "Other" category) | **இயல்புநிலை** | — | **approved 2026-12-06** |

## Batches

Row format: key, English (current `en.json`), Tamil, note, status.

### T1 — Errors, confirmations and status messages (highest risk: the user must not misread these)

31 rows. Tamil proposed for every row below.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `login.error_invalid` | Invalid email or password. | மின்னஞ்சல் அல்லது கடவுச்சொல் தவறானது. |  | approved 2026-12-05 |
| `error.unauthorized` | Sign in required. | உள்நுழைவு தேவை. |  | approved 2026-12-05 |
| `error.csrf_rejected` | Request rejected: cross-origin requests are not allowed. | கோரிக்கை நிராகரிக்கப்பட்டது: வேறு தளங்களிலிருந்து வரும் கோரிக்கைகள் அனுமதிக்கப்படுவதில்லை. | Technical; a plainer wording is possible. | approved 2026-12-05 |
| `error.internal` | Something went wrong. Please try again. | ஏதோ தவறு நடந்துவிட்டது. மீண்டும் முயற்சிக்கவும். |  | approved 2026-12-05 |
| `expense.delete_confirm` | Delete this expense? | இந்தச் செலவை நீக்கவா? | Question form. The entry goes to the Trash, not gone for good. | approved 2026-12-05 |
| `expense.not_found` | Expense not found. | செலவு கிடைக்கவில்லை. |  | approved 2026-12-05 |
| `expense.deleted_status` | Deleted: {amount} {category}. | நீக்கப்பட்டது: {amount} {category}. | Keep {amount} and {category} exactly. | approved 2026-12-05 |
| `add.undone_status` | Removed: {amount} {category}. | அகற்றப்பட்டது: {amount} {category}. | English says Removed (after Undo on a new entry); Tamil uses a different verb from Deleted on purpose. | approved 2026-12-05 |
| `trash.restored_status` | Restored: {amount} {category}. | மீட்டெடுக்கப்பட்டது: {amount} {category}. |  | approved 2026-12-05 |
| `form.validation_summary` | Please fix the highlighted fields. | குறிக்கப்பட்ட புலங்களைச் சரிசெய்யவும். | "fields" = form fields (G45). | approved 2026-12-05 |
| `error.amount.empty` | Enter an amount. | தொகையை உள்ளிடவும். |  | approved 2026-12-05 |
| `error.amount.negative` | Amount must be positive. | தொகை நேர்மறை எண்ணாக இருக்க வேண்டும். |  | approved 2026-12-05 |
| `error.amount.zero` | Amount must be greater than zero. | தொகை பூஜ்யத்தை விட அதிகமாக இருக்க வேண்டும். |  | approved 2026-12-05 |
| `error.amount.invalid_char` | Enter digits only (for example 250, 1,250, or 1.2k). | இலக்கங்களை மட்டும் உள்ளிடவும் (எ.கா. 250, 1,250 அல்லது 1.2k). | The examples stay as typed; 1.2k is what the app accepts. | approved 2026-12-05 |
| `error.amount.invalid_comma` | Check the commas in the amount. | தொகையில் உள்ள காற்புள்ளிகளைச் சரிபார்க்கவும். |  | approved 2026-12-05 |
| `error.amount.too_many_dots` | Use at most one decimal point. | தசமப் புள்ளி ஒன்றுக்கு மேல் இருக்கக்கூடாது. |  | approved 2026-12-05 |
| `error.amount.too_precise` | Use at most 2 decimal places. | தசம இடங்கள் அதிகபட்சம் 2 வரை மட்டும் பயன்படுத்தவும். |  | approved 2026-12-05 |
| `error.amount.too_large` | Amount exceeds the maximum allowed. | தொகை அனுமதிக்கப்பட்ட அதிகபட்ச அளவை மீறுகிறது. |  | approved 2026-12-05 |
| `error.amount.no_digits` | Enter a valid amount. | சரியான தொகையை உள்ளிடவும். |  | approved 2026-12-05 |
| `error.category.required` | Choose a category. | வகையைத் தேர்ந்தெடுக்கவும். |  | approved 2026-12-05 |
| `error.category.invalid` | Choose a valid category. | சரியான வகையைத் தேர்ந்தெடுக்கவும். |  | approved 2026-12-05 |
| `error.category.archived` | That category is archived; choose an active category. | அந்த வகை காப்பகப்படுத்தப்பட்டுள்ளது; செயலில் உள்ள வகையைத் தேர்ந்தெடுக்கவும். | Uses G31 (archived). Alternative: செயலற்ற. | approved 2026-12-05 |
| `error.date.required` | Enter a date. | தேதியை உள்ளிடவும். |  | approved 2026-12-05 |
| `error.date.invalid` | Enter a valid date. | சரியான தேதியை உள்ளிடவும். |  | approved 2026-12-05 |
| `error.payment_method.invalid` | Choose a valid payment method. | சரியான கட்டண முறையைத் தேர்ந்தெடுக்கவும். | Uses G19 (decided 2026-12-05: கட்டண முறை). | approved 2026-12-05 |
| `error.note.too_long` | Note must be 500 characters or fewer. | குறிப்பு 500 எழுத்துகளுக்கு மிகாமல் இருக்க வேண்டும். |  | approved 2026-12-05 |
| `error.receipt.too_large` | That file is over 5 MB. Choose a smaller file. | அந்தக் கோப்பு 5 MB-ஐ விடப் பெரியது. சிறிய கோப்பைத் தேர்ந்தெடுக்கவும். | MB stays Latin. | retired |
| `error.receipt.empty` | That file is empty. Choose the file again. | அந்தக் கோப்பு காலியாக உள்ளது. கோப்பை மீண்டும் தேர்ந்தெடுக்கவும். |  | approved 2026-12-05 |
| `error.receipt.type` | Use a photo (JPEG, PNG, WebP, GIF, HEIC, AVIF) or a PDF. Choose the file again. | புகைப்படம் (JPEG, PNG, WebP, GIF, HEIC, AVIF) அல்லது PDF-ஐப் பயன்படுத்தவும். கோப்பை மீண்டும் தேர்ந்தெடுக்கவும். | File type names stay Latin. | approved 2026-12-05 |
| `quickadd.error.too_long` | Please keep it to 500 characters or fewer. | 500 எழுத்துகளுக்கு மிகாமல் உள்ளிடவும். |  | approved 2026-12-05 |
| `form.receipt_choose_again` | Your receipt file was not kept. Choose the file again. | உங்கள் ரசீது கோப்பு சேமிக்கப்படவில்லை. கோப்பை மீண்டும் தேர்ந்தெடுக்கவும். |  | approved 2026-12-05 |

### T2 — Daily screens: navigation, sign-in, Add, Ledger, form labels, payment methods, expense actions

55 rows. Tamil proposed for every row below.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `app.name` | Nidhi Seermai | நிதி சீர்மை | The Tamil app name நிதி சீர்மை, given by the owner on 2026-12-11 (T29, decision 44). Replaced ஊரங்காடி (OOR-006). | approved 2026-12-11 |
| `nav.add` | Add | சேர் | G04. | approved 2026-12-05 |
| `nav.ledger` | Ledger | பதிவுகள் | G02. | approved 2026-12-05 |
| `nav.summary` | Summary | சுருக்கம் | G03. | approved 2026-12-05 |
| `nav.more` | More | மேலும் | G05. | retired 2026-12-13 (NS-047) |
| `nav.settings` | Settings | அமைப்புகள் | G06. | approved 2026-12-05 |
| `nav.sign_out` | Sign out | வெளியேறு | G07. | approved 2026-12-05 |
| `nav.aria_label` | Primary navigation | முதன்மை வழிசெலுத்தல் | Read aloud by screen readers. | approved 2026-12-05 |
| `footer.version` | Nidhi Seermai {version} | நிதி சீர்மை {version} | Tamil app name plus version number. | approved 2026-12-11 |
| `footer.signed_in_as` | Signed in as {email} | உள்நுழைந்தவர்: {email} | Literally "signed in: {email}". | retired 2026-12-13 (NS-051) |
| `login.title` | Sign in — Nidhi Seermai | உள்நுழை — நிதி சீர்மை | Browser tab title. | approved 2026-12-11 |
| `login.heading` | Sign in | உள்நுழை | G07. | approved 2026-12-05 |
| `login.email` | Email | மின்னஞ்சல் | G41. | approved 2026-12-05 |
| `login.password` | Password | கடவுச்சொல் | G41. | approved 2026-12-05 |
| `login.submit` | Sign in | உள்நுழை | Button. | approved 2026-12-05 |
| `add.title` | Add — Nidhi Seermai | சேர் — நிதி சீர்மை | Browser tab title. | approved 2026-12-11 |
| `add.heading` | Add an expense | செலவைச் சேர் | Heading uses the same bare imperative as the nav and buttons. | approved 2026-12-05 |
| `add.recent_heading` | Recent | சமீபத்தியவை |  | approved 2026-12-05 |
| `add.empty` | No expenses yet. Add your first expense above. | இன்னும் செலவுகள் இல்லை. உங்கள் முதல் செலவை மேலே சேர்க்கவும். |  | approved 2026-12-05 |
| `add.saved_status` | Saved: {amount} {category}, {date}. | சேமிக்கப்பட்டது: {amount} {category}, {date}. | Keep all three placeholders. | approved 2026-12-05 |
| `ledger.title` | Ledger — Nidhi Seermai | பதிவுகள் — நிதி சீர்மை | Browser tab title. | approved 2026-12-11 |
| `ledger.heading` | Ledger | பதிவுகள் | G02. | approved 2026-12-05 |
| `ledger.filter_month` | Month | மாதம் | G28. | retired 2026-12-13 (OOR-039) |
| `ledger.filter_category` | Category | வகை | G18. | approved 2026-12-05 |
| `ledger.filter_category_all` | All | அனைத்தும் |  | approved 2026-12-05 |
| `ledger.filter_search` | Search | தேடு | G26. | approved 2026-12-05 |
| `ledger.filter_search_placeholder` | Search notes... | குறிப்புகளில் தேடு... |  | approved 2026-12-05 |
| `ledger.filter_apply` | Filter | வடிகட்டு | G27. Button. | approved 2026-12-05 |
| `ledger.total_this_filter` | Total this filter: {amount} | இந்த வடிகட்டலின் மொத்தம்: {amount} | G29. | approved 2026-12-05 |
| `ledger.load_more` | Load more | மேலும் காட்டு | G30. | approved 2026-12-05 |
| `ledger.empty` | No matching expenses. | பொருந்தும் செலவுகள் இல்லை. |  | approved 2026-12-05 |
| `form.amount` | Amount | தொகை | G16. | approved 2026-12-05 |
| `form.date` | Date | தேதி | G17. | approved 2026-12-05 |
| `form.category` | Category | வகை | G18. | approved 2026-12-05 |
| `form.category_placeholder` | Choose category | வகையைத் தேர்ந்தெடுக்கவும் | Placeholder option; sentence style. | approved 2026-12-05 |
| `form.payment_method` | Payment method | கட்டண முறை | G19. | approved 2026-12-05 |
| `form.payment_method_blank` | Optional | விருப்பமானது | The empty option of the dropdown: "Optional". | approved 2026-12-05 |
| `form.note` | Note | குறிப்பு | G24. | approved 2026-12-05 |
| `form.note_placeholder` | Optional note | விருப்பமான குறிப்பு |  | approved 2026-12-05 |
| `form.save` | Save | சேமி | G13. | approved 2026-12-05 |
| `form.clear` | Clear | அழி | G15. | approved 2026-12-05 |
| `form.cancel` | Cancel | ரத்துசெய் | G14. | approved 2026-12-05 |
| `payment.cash` | Cash | ரொக்கம் | G20. | approved 2026-12-05 |
| `payment.card` | Card | அட்டை | G21. | approved 2026-12-05 |
| `payment.upi` | UPI | UPI | G22. Stays Latin. | approved 2026-12-05 |
| `payment.other` | Other | மற்றவை | G23. | approved 2026-12-05 |
| `expense.edit` | Edit | திருத்து | G12. | approved 2026-12-05 |
| `expense.edit_title` | Edit expense — Nidhi Seermai | செலவைத் திருத்து — நிதி சீர்மை | Browser tab title. | approved 2026-12-11 |
| `expense.edit_heading` | Edit expense | செலவைத் திருத்து |  | approved 2026-12-05 |
| `expense.delete` | Delete | நீக்கு | G11. | approved 2026-12-05 |
| `expense.undo` | Undo | செயல்தவிர் | G10. | approved 2026-12-05 |
| `nav.trash` | Trash | குப்பைத்தொட்டி | G08. | approved 2026-12-05 |
| `nav.data` | Import / Export | இறக்குமதி / ஏற்றுமதி | G33, G34. | approved 2026-12-05 |
| `ledger.export_csv` | Export CSV | CSV ஏற்றுமதி | G34. CSV stays Latin. | approved 2026-12-05 |
| `ledger.import_export` | Import / Export | இறக்குமதி / ஏற்றுமதி | G33, G34. | retired 2026-12-13 (OOR-039) |

### T3 — Summary, Trash and dates (month and weekday names are short forms)

40 rows. Tamil proposed for every row below.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `summary.title` | Summary — Nidhi Seermai | சுருக்கம் — நிதி சீர்மை | Browser tab title. | approved 2026-12-11 |
| `summary.heading` | Summary | சுருக்கம் | G03. | approved 2026-12-05 |
| `month.short.01` | Jan | ஜன | Short month names. Alternatives are the full names (ஜனவரி ...) if you prefer. | approved 2026-12-05 |
| `month.short.02` | Feb | பிப் |  | approved 2026-12-05 |
| `month.short.03` | Mar | மார் |  | approved 2026-12-05 |
| `month.short.04` | Apr | ஏப் |  | approved 2026-12-05 |
| `month.short.05` | May | மே |  | approved 2026-12-05 |
| `month.short.06` | Jun | ஜூன் |  | approved 2026-12-05 |
| `month.short.07` | Jul | ஜூலை |  | approved 2026-12-05 |
| `month.short.08` | Aug | ஆக |  | approved 2026-12-05 |
| `month.short.09` | Sep | செப் |  | approved 2026-12-05 |
| `month.short.10` | Oct | அக் |  | approved 2026-12-05 |
| `month.short.11` | Nov | நவ |  | approved 2026-12-05 |
| `month.short.12` | Dec | டிச |  | approved 2026-12-05 |
| `weekday.short.0` | Sun | ஞாயி | Sunday (ஞாயிறு). Short weekday names; single letters (ஞா தி செ பு வி வெ ச) are the alternative. | approved 2026-12-05 |
| `weekday.short.1` | Mon | திங் | Monday (திங்கள்). | approved 2026-12-05 |
| `weekday.short.2` | Tue | செவ் | Tuesday (செவ்வாய்). | approved 2026-12-05 |
| `weekday.short.3` | Wed | புத | Wednesday (புதன்). | approved 2026-12-05 |
| `weekday.short.4` | Thu | வியா | Thursday (வியாழன்). | approved 2026-12-05 |
| `weekday.short.5` | Fri | வெள் | Friday (வெள்ளி). | approved 2026-12-05 |
| `weekday.short.6` | Sat | சனி | Saturday (சனி). | approved 2026-12-05 |
| `date.heading` | {weekday} {day} {month} {year} | {weekday} {day} {month} {year} | Same order as English: weekday, day, month (digits stay Western). The year was added in v1.10.0 by T40 (NS-080). | approved 2026-12-05 |
| `date.short` | {day} {month} | {day} {month} | Same order as English. | approved 2026-12-05 |
| `date.month_year` | {month} {year} | {month} {year} | Same order as English. | approved 2026-12-05 |
| `summary.month_label` | Month | மாதம் | G28. | approved 2026-12-05 |
| `summary.prev_month` | Previous month | முந்தைய மாதம் | Screen-reader label of the < button. | approved 2026-12-05 |
| `summary.next_month` | Next month | அடுத்த மாதம் | Screen-reader label of the > button. | approved 2026-12-05 |
| `summary.total_spent` | Total spent | மொத்தச் செலவு | G29, G01. | approved 2026-12-05 |
| `summary.by_category` | By category | வகை வாரியாக |  | approved 2026-12-05 |
| `summary.percent` | {percent}% | {percent}% | Same as English. | approved 2026-12-05 |
| `summary.category_hint` | Select a category to view its expenses in the ledger. | பதிவுகளில் அந்த வகையின் செலவுகளைக் காண ஒரு வகையைத் தேர்ந்தெடுக்கவும். | Uses G02 (பதிவுகள்) for the Ledger page. | approved 2026-12-05 |
| `summary.empty` | No expenses in {month}. | {month}-இல் செலவுகள் இல்லை. | {month} is a short month and year such as டிச 2026; "-இல்" is "in". | approved 2026-12-05 |
| `summary.empty_cta` | Add an expense | செலவைச் சேர் | Button; same as the Add heading. | approved 2026-12-05 |
| `trash.title` | Trash — Nidhi Seermai | குப்பைத்தொட்டி — நிதி சீர்மை | Browser tab title (G08). | approved 2026-12-11 |
| `trash.heading` | Trash | குப்பைத்தொட்டி | G08. | approved 2026-12-05 |
| `trash.retention_note` | Items stay here until you delete them permanently. | நிரந்தரமாக நீக்கப்படும் வரை செலவுகள் இங்கே வைக்கப்படும். | "Purged" means permanently removed by the maintenance command. "Items" is rendered as செலவுகள் (expenses), not பதிவுகள், to avoid clashing with the Ledger word. | approved 2026-12-05 |
| `trash.deleted_on` | Deleted {date} | நீக்கப்பட்டது {date} | Keep {date}. | approved 2026-12-05 |
| `trash.restore` | Restore | மீட்டெடு | G09. | approved 2026-12-05 |
| `trash.load_more` | Load more | மேலும் காட்டு | G30. | approved 2026-12-05 |
| `trash.empty` | Trash is empty. | குப்பைத்தொட்டி காலியாக உள்ளது. |  | approved 2026-12-05 |

### T4 — Quick add and receipts

14 rows. Tamil proposed for every row below.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `quickadd.label` | Quick add | விரைவுச் சேர்ப்பு | G46. | approved 2026-12-05 |
| `quickadd.placeholder` | 250 lunch #food ^yesterday @cash | 250 lunch #food ^yesterday @cash | Same as English ON PURPOSE: in V1 the quick-add parser only understands English words, English dates and your category names, so a Tamil example would mislead. | approved 2026-12-05 |
| `quickadd.submit` | Fill the form | படிவத்தை நிரப்பு | Button. Uses G47 (படிவம், form). | approved 2026-12-05 |
| `quickadd.hint` | Enter fills the form below. Tokens: #category ^date @payment +tag ~project | Enter விசையை அழுத்தினால் கீழே உள்ள படிவம் நிரம்பும். குறியீடுகள்: #category ^date @payment +tag ~project | "Enter" and the three symbols stay as typed; "tokens" = குறியீடுகள். | approved 2026-12-15 |
| `quickadd.shortcuts` | After #, use the up and down arrow keys to choose a category, Enter or Tab to accept, Esc to close. | # க்குப் பிறகு, வகையைத் தேர்ந்தெடுக்க மேல், கீழ் அம்புக்குறி விசைகளையும், ஏற்க Enter அல்லது Tab விசையையும், மூட Esc விசையையும் பயன்படுத்தவும். | Key names (Enter, Tab, Esc) stay Latin as on the keyboard. | approved 2026-12-05 |
| `quickadd.suggestions_label` | Category suggestions | வகை பரிந்துரைகள் | Read aloud by screen readers. | approved 2026-12-05 |
| `form.check_this` | Check this: not sure | இதைச் சரிபார்க்கவும்: உறுதியாகத் தெரியவில்லை | Shown next to a field the quick-add parser was unsure about. | approved 2026-12-05 |
| `form.receipt` | Receipt (optional) | ரசீது (விருப்பமானது) | G25; "optional" as in the approved form.payment_method_blank. | approved 2026-12-05 |
| `form.receipt_hint` | Photo or PDF, up to 5 MB. | புகைப்படம் அல்லது PDF, 5 MB வரை. | G43. | retired |
| `form.receipt_camera` | On a phone, this can open the camera. | கைபேசியில் இது கேமராவைத் திறக்கக்கூடும். | G44. "கைபேசி" = mobile phone. | approved 2026-12-05 |
| `form.receipt_attach_after` | Attach the file after filling the form. | படிவத்தை நிரப்பிய பிறகு கோப்பை இணைக்கவும். | Uses G47. | approved 2026-12-05 |
| `form.receipt_remove` | Remove the receipt | ரசீதை நீக்கு | Checkbox label; G11. | approved 2026-12-05 |
| `expense.receipt_view` | View receipt | ரசீதைப் பார் | Link next to a saved receipt. | approved 2026-12-05 |
| `expense.receipt_link` | Receipt | ரசீது | G25. Small link on a row. | approved 2026-12-05 |

### T5 — Settings and backup

22 rows. Tamil proposed for every row below.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `settings.title` | Settings — Nidhi Seermai | அமைப்புகள் — நிதி சீர்மை | Browser tab title (G06). | approved 2026-12-11 |
| `settings.heading` | Settings | அமைப்புகள் | G06. | approved 2026-12-05 |
| `settings.theme.heading` | Theme | தோற்றம் | G37. | retired |
| `settings.theme.legend` | Color theme | வண்ணத் தோற்றம் | Label for the radio group (read by screen readers). | approved 2026-12-05 |
| `settings.theme.auto` | Auto (follow system) | தானியங்கி (கணினியைப் பின்பற்று) | G39, as approved. | approved 2026-12-05 |
| `settings.theme.light` | Light | வெளிச்சம் | G38. | approved 2026-12-05 |
| `settings.theme.dark` | Dark | இருள் | G38. | approved 2026-12-05 |
| `settings.theme.hint` | Saved on this device. | இந்தச் சாதனத்தில் சேமிக்கப்படும். | Uses G52 (சாதனம், device). | retired |
| `settings.language.heading` | Language | மொழி | G40. | approved 2026-12-05 |
| `settings.language.label` | Display language | காட்டப்படும் மொழி |  | approved 2026-12-05 |
| `settings.language.en` | English | English | A language name is shown in its own script in the list, so this stays English in both languages. | approved 2026-12-05 |
| `settings.language.hint` | Your choice is saved on this device. | உங்கள் தேர்வு இந்தச் சாதனத்தில் சேமிக்கப்படும். | The ENGLISH text changes in M7a (now: "Tamil arrives in a later milestone."). G52. | approved 2026-12-05 |
| `settings.backup.heading` | Backup | காப்புப்பிரதி | G32. | approved 2026-12-05 |
| `settings.backup.contents` | The backup is a zip file with your expenses (including the ones in the Trash), categories and tags as CSV files, your receipt files, and a manifest with counts and checksums. | காப்புப்பிரதி ஒரு zip கோப்பு. அதில் உங்கள் செலவுகள் (குப்பைத்தொட்டியில் உள்ளவை உட்பட), வகைகள் மற்றும் குறிச்சொற்கள் CSV கோப்புகளாகவும், உங்கள் ரசீது கோப்புகளும், எண்ணிக்கைகளும் சரிபார்ப்புக் கூட்டுத்தொகைகளும் கொண்ட manifest.json கோப்பும் இருக்கும். | zip, CSV and manifest.json are file names and stay Latin. "Checksums" = சரிபார்ப்புக் கூட்டுத்தொகைகள். | approved 2026-12-08 |
| `settings.backup.restore` | Version 1 has no restore button. To restore, stop the app and copy a saved pb_data folder back. The zip is not encrypted and holds private receipts, so keep it somewhere safe. | பதிப்பு 1-இல் மீட்டெடுக்கும் பொத்தான் இல்லை. மீட்டெடுக்க, செயலியை நிறுத்திவிட்டு, சேமித்து வைத்த pb_data கோப்புறையைத் திரும்ப நகலெடுக்கவும். zip கோப்பு குறியாக்கம் செய்யப்படவில்லை; அதில் தனிப்பட்ட ரசீதுகள் உள்ளன. எனவே அதைப் பாதுகாப்பான இடத்தில் வைக்கவும். | New terms: G49 செயலி (app), G50 கோப்புறை (folder), G51 பதிப்பு (version), G53 குறியாக்கம் (encryption), G54 பொத்தான் (button). pb_data is a folder name and stays Latin. | approved 2026-12-05 |
| `settings.backup.counts_label` | What the backup will contain | காப்புப்பிரதியில் என்ன இருக்கும் | Read by screen readers. | approved 2026-12-05 |
| `settings.backup.count_entries` | Expenses: {n} | செலவுகள்: {n} | G01. | approved 2026-12-05 |
| `settings.backup.count_trash` | In the Trash: {n} | குப்பைத்தொட்டியில்: {n} | G08. | approved 2026-12-05 |
| `settings.backup.count_categories` | Categories: {n} | வகைகள்: {n} | G18. | approved 2026-12-05 |
| `settings.backup.count_receipts` | Receipts: {n} | ரசீதுகள்: {n} | G25. | approved 2026-12-05 |
| `settings.backup.download` | Download backup | காப்புப்பிரதியைப் பதிவிறக்கு | Uses G48 (பதிவிறக்கு, download). | approved 2026-12-05 |
| `settings.language.ta` | Tamil | தமிழ் | NEW key added in M7a. The language name in its own script, as in the language list. | approved 2026-12-05 |

### T6 — Import / Export, part 1: page, preview, table headings and statuses

45 rows. Tamil proposed for every row below.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `data.title` | Import / Export — Nidhi Seermai | இறக்குமதி / ஏற்றுமதி — நிதி சீர்மை | Browser tab title (G33, G34). | approved 2026-12-11 |
| `data.heading` | Import / Export | இறக்குமதி / ஏற்றுமதி | G33, G34. | approved 2026-12-05 |
| `data.export.heading` | Export | ஏற்றுமதி | G34. | approved 2026-12-05 |
| `data.export.hint` | Download your expenses as a CSV file that opens in Excel, Numbers and Google Sheets. To export one month or category, use Export CSV on the Ledger. | உங்கள் செலவுகளை Excel, Numbers, Google Sheets ஆகியவற்றில் திறக்கக்கூடிய CSV கோப்பாகப் பதிவிறக்கவும். ஒரு மாதம் அல்லது வகையை மட்டும் ஏற்றுமதி செய்ய, பதிவுகள் பக்கத்தில் உள்ள “CSV ஏற்றுமதி” ஐப் பயன்படுத்தவும். | Program names stay Latin. "CSV ஏற்றுமதி" is the approved text of the Ledger button; பதிவுகள் is the Ledger (G02). | approved 2026-12-05 |
| `data.export.all` | Export everything | அனைத்தையும் ஏற்றுமதி செய் | Button. | approved 2026-12-05 |
| `data.import.heading` | Import | இறக்குமதி | G33. | approved 2026-12-05 |
| `data.import.file_label` | CSV file | CSV கோப்பு | G42. | approved 2026-12-05 |
| `data.import.hint_columns` | Columns: date, amount, category, payment_method, note, tags, project. The first three are required. Other columns are ignored. | நெடுவரிசைகள்: date, amount, category, payment_method, note, tags, project. முதல் மூன்று கட்டாயம். மற்ற நெடுவரிசைகள் புறக்கணிக்கப்படும். | The six column names are the file format and stay in English letters. G56 நெடுவரிசை (column). | approved 2026-12-14 |
| `data.import.hint_date` | Dates: YYYY-MM-DD, or day first as 31/12/2026, 31-12-2026 or 31.12.2026. | தேதிகள்: YYYY-MM-DD, அல்லது நாள் முதலில்: 31/12/2026, 31-12-2026 அல்லது 31.12.2026. | Formats stay as typed. | approved 2026-12-05 |
| `data.import.hint_amount` | Amounts: for example 1250.00, 1,250 or 1.2k. Zero, negative amounts and more than 2 decimals are rejected. | தொகைகள்: எ.கா. 1250.00, 1,250 அல்லது 1.2k. பூஜ்யம், எதிர்மறைத் தொகைகள் மற்றும் 2-க்கு மேற்பட்ட தசம இடங்கள் நிராகரிக்கப்படும். |  | approved 2026-12-05 |
| `data.import.hint_category` | Category: the name of one of your active categories (capitals do not matter). An import never creates categories. Payment method: blank, cash, card, upi or other. | வகை: உங்கள் செயலில் உள்ள வகைகளில் ஒன்றின் பெயர் (ஆங்கில எழுத்துகளில் பெரிய, சிறிய எழுத்து வேறுபாடு பொருட்டல்ல). இறக்குமதி புதிய வகைகளை உருவாக்காது. கட்டண முறை: காலியாக, அல்லது cash, card, upi, other. | The payment values in the file are English words and stay Latin. | approved 2026-12-05 |
| `data.import.hint_limits` | A file can have up to 2000 rows and 1 MB. | ஒரு கோப்பில் அதிகபட்சம் 2000 வரிசைகளும் 1 MB அளவும் இருக்கலாம். | G55 வரிசை (row). | approved 2026-12-05 |
| `data.import.sample_link` | Download a sample file | மாதிரிக் கோப்பைப் பதிவிறக்கு | G60, G48. | approved 2026-12-05 |
| `data.import.preview_button` | Preview | முன்னோட்டம் | G35. | approved 2026-12-05 |
| `data.import.note_new_only` | An import only adds new entries. It never changes or deletes existing ones. | இறக்குமதி புதிய செலவுகளை மட்டுமே சேர்க்கும். ஏற்கனவே உள்ளவற்றை மாற்றாது, நீக்காது. |  | approved 2026-12-05 |
| `import.preview.heading` | Preview | முன்னோட்டம் | G35. | approved 2026-12-05 |
| `import.preview.not_saved` | Nothing has been saved yet. Check the rows, then confirm. | இன்னும் எதுவும் சேமிக்கப்படவில்லை. வரிசைகளைச் சரிபார்த்து, பிறகு உறுதிசெய்யவும். | G61 உறுதிசெய் (confirm). | approved 2026-12-05 |
| `import.preview.counts_label` | Rows by status | நிலை வாரியாக வரிசைகள் | Read by screen readers. G57 நிலை (status). | approved 2026-12-05 |
| `import.preview.table_label` | Rows found in the file | கோப்பில் கண்ட வரிசைகள் | Read by screen readers. | approved 2026-12-05 |
| `import.preview.showing_first` | Showing the first {shown} of {total} rows. Every row with an error is listed below. | {total} வரிசைகளில் முதல் {shown} காட்டப்படுகின்றன. பிழை உள்ள ஒவ்வொரு வரிசையும் கீழே பட்டியலிடப்பட்டுள்ளது. | Keep {shown} and {total}; the order of the two numbers is swapped on purpose to read naturally in Tamil. | approved 2026-12-05 |
| `import.preview.include_duplicates` | Also import the rows marked as duplicates | நகல் எனக் குறிக்கப்பட்ட வரிசைகளையும் இறக்குமதி செய் | Checkbox label. G36. | approved 2026-12-05 |
| `import.preview.confirm` | Confirm import | இறக்குமதியை உறுதிசெய் | Button. G61. | approved 2026-12-05 |
| `import.preview.nothing` | Nothing to import. No row in this file can be added. | இறக்குமதி செய்ய எதுவும் இல்லை. இந்தக் கோப்பில் எந்த வரிசையையும் சேர்க்க முடியாது. |  | approved 2026-12-05 |
| `import.preview.nothing_new` | No new rows. Every valid row already exists in your ledger. | புதிய வரிசைகள் இல்லை. சரியான ஒவ்வொரு வரிசையும் ஏற்கனவே உங்கள் பதிவுகளில் உள்ளது. | பதிவுகள் = the Ledger (G02). | approved 2026-12-05 |
| `import.preview.back` | Choose another file | வேறு கோப்பைத் தேர்ந்தெடு | Button. | approved 2026-12-05 |
| `import.count.ok` | New: {n} | புதியவை: {n} | G62. | approved 2026-12-05 |
| `import.count.duplicate` | Duplicates: {n} | நகல்கள்: {n} | G36. | approved 2026-12-05 |
| `import.count.error` | Errors: {n} | பிழைகள்: {n} | G58. | approved 2026-12-05 |
| `import.col.line` | Line | வரி | G59. The line number in the file. | approved 2026-12-05 |
| `import.col.date` | Date | தேதி | G17. | approved 2026-12-05 |
| `import.col.amount` | Amount | தொகை | G16. | approved 2026-12-05 |
| `import.col.category` | Category | வகை | G18. | approved 2026-12-05 |
| `import.col.payment` | Payment | கட்டண முறை | Narrow column heading. Same words as the approved form label (decision 6). கட்டணம் alone could be read as "fee", so it is not used. | approved 2026-12-05 |
| `import.col.note` | Note | குறிப்பு | G24. | approved 2026-12-05 |
| `import.col.status` | Status | நிலை | G57. | approved 2026-12-05 |
| `import.status.ok` | New | புதியது | G62. | approved 2026-12-05 |
| `import.status.duplicate` | Duplicate | நகல் | G36. | approved 2026-12-05 |
| `import.status.error` | Error | பிழை | G58. | approved 2026-12-05 |
| `import.errors.heading` | Rows with errors | பிழைகள் உள்ள வரிசைகள் |  | approved 2026-12-05 |
| `import.errors.line` | Line {line} | வரி {line} | Keep {line}. | approved 2026-12-05 |
| `import.field.date` | Date | தேதி | G17. | approved 2026-12-05 |
| `import.field.amount` | Amount | தொகை | G16. | approved 2026-12-05 |
| `import.field.category` | Category | வகை | G18. | approved 2026-12-05 |
| `import.field.payment_method` | Payment method | கட்டண முறை | G19. | approved 2026-12-05 |
| `import.field.note` | Note | குறிப்பு | G24. | approved 2026-12-05 |

### T7 — Import / Export, part 2: row errors, file errors and the result page

23 rows. Tamil proposed for every row below.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `import.row_error.date_required` | The date is missing. | தேதி இல்லை. | Shown next to a row of the import preview. | approved 2026-12-05 |
| `import.row_error.date_invalid` | The date is not valid. Use YYYY-MM-DD or day first (31/12/2026). | தேதி சரியானதல்ல. YYYY-MM-DD அல்லது நாள் முதலில் (31/12/2026) என்ற வடிவத்தைப் பயன்படுத்தவும். | Date formats stay as typed. | approved 2026-12-05 |
| `import.row_error.category_required` | The category is missing. | வகை இல்லை. |  | approved 2026-12-05 |
| `import.row_error.category_invalid` | No active category has this name. Add the category first; an import never creates one. | இந்தப் பெயரில் செயலில் உள்ள வகை எதுவும் இல்லை. முதலில் அந்த வகையைச் சேர்க்கவும்; இறக்குமதி வகைகளை உருவாக்காது. |  | approved 2026-12-05 |
| `import.row_error.category_archived` | This category is archived. | இந்த வகை காப்பகப்படுத்தப்பட்டுள்ளது. | G31, same wording as the approved error.category.archived. | approved 2026-12-05 |
| `import.row_error.payment_method_invalid` | The payment method must be blank, cash, card, upi or other. | கட்டண முறை காலியாக இருக்க வேண்டும், அல்லது cash, card, upi, other ஆக இருக்க வேண்டும். | The four values are English words typed in the file and stay Latin. | approved 2026-12-05 |
| `import.row_error.note_too_long` | The note is longer than 500 characters. | குறிப்பு 500 எழுத்துகளுக்கு மேல் உள்ளது. |  | approved 2026-12-05 |
| `import.row_error.unknown` | This row is not valid. | இந்த வரிசை சரியானதல்ல. | G55. | approved 2026-12-05 |
| `import.file_error.too_large` | That file is over 1 MB. Split it into smaller files. | அந்தக் கோப்பு 1 MB-ஐ விடப் பெரியது. அதைச் சிறிய கோப்புகளாகப் பிரிக்கவும். | MB stays Latin. | approved 2026-12-05 |
| `import.file_error.too_many_rows` | That file has more than 2000 rows. Split it into smaller files. | அந்தக் கோப்பில் 2000-க்கு மேற்பட்ட வரிசைகள் உள்ளன. அதைச் சிறிய கோப்புகளாகப் பிரிக்கவும். |  | approved 2026-12-05 |
| `import.file_error.empty` | That file is empty or has no header row. | அந்தக் கோப்பு காலியாக உள்ளது, அல்லது தலைப்பு வரிசை இல்லை. | G64 தலைப்பு வரிசை (header row). | approved 2026-12-05 |
| `import.file_error.encoding` | That file is not valid UTF-8 text. In Excel, save it as CSV UTF-8. | அந்தக் கோப்பு சரியான UTF-8 உரை அல்ல. Excel-இல் அதை CSV UTF-8 ஆகச் சேமிக்கவும். | G66 உரை (text). "CSV UTF-8" is the name of the Excel save option and stays Latin. | approved 2026-12-05 |
| `import.file_error.missing_column` | The header row is missing required columns: {columns}. | தலைப்பு வரிசையில் தேவையான நெடுவரிசைகள் இல்லை: {columns}. | {columns} is a list of English column names such as date, amount. | approved 2026-12-05 |
| `import.file_error.malformed` | That file could not be read as CSV (problem near line {line}). | அந்தக் கோப்பை CSV ஆகப் படிக்க முடியவில்லை (வரி {line}-க்கு அருகில் சிக்கல்). | Keep {line}. G59. | approved 2026-12-05 |
| `import.file_error.no_file` | Choose a CSV file first. | முதலில் ஒரு CSV கோப்பைத் தேர்ந்தெடுக்கவும். |  | approved 2026-12-05 |
| `import.file_error.unreadable` | That upload could not be read. Choose the file again. | அந்தப் பதிவேற்றத்தைப் படிக்க முடியவில்லை. கோப்பை மீண்டும் தேர்ந்தெடுக்கவும். | G63 பதிவேற்றம் (upload). | approved 2026-12-05 |
| `import.result.heading` | Import finished | இறக்குமதி முடிந்தது | G33. | approved 2026-12-05 |
| `import.result.created` | Created: {n} | உருவாக்கப்பட்டவை: {n} |  | approved 2026-12-05 |
| `import.result.skipped_duplicates` | Skipped duplicates: {n} | தவிர்க்கப்பட்ட நகல்கள்: {n} | G36. | approved 2026-12-05 |
| `import.result.skipped_errors` | Skipped rows with errors: {n} | தவிர்க்கப்பட்ட பிழை உள்ள வரிசைகள்: {n} | G58, G55. | approved 2026-12-05 |
| `import.result.again_note` | Importing the same file again skips rows that already exist, unless you tick the duplicates box. | அதே கோப்பை மீண்டும் இறக்குமதி செய்தால், ஏற்கனவே உள்ள வரிசைகள் தவிர்க்கப்படும்; நகல் வரிசைகளுக்கான தேர்வுப்பெட்டியைத் தேர்ந்தெடுத்தால் மட்டும் அவை சேர்க்கப்படும். | Same meaning as the English: the duplicates tick-box is the only way to add them. G65 தேர்வுப்பெட்டி (checkbox). | approved 2026-12-05 |
| `import.result.view_ledger` | View {month} in the Ledger | பதிவுகளில் {month}-ஐப் பார் | {month} is a short month and year such as டிச 2026. G02. | approved 2026-12-05 |
| `import.result.back` | Back to Import / Export | இறக்குமதி / ஏற்றுமதிக்குத் திரும்பு | Link; G33, G34. | approved 2026-12-05 |

### T8 — Branding strings that arrive with OOR-002 (the tagline and the Add page hint); optional

2 rows. Tamil proposed for every row below.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `app.tagline` | Every rupee, in its place. | ஒவ்வொரு ரூபாயும், அதற்குரிய இடத்தில். | OPTIONAL. Shown on the sign-in page. English only is also fine for V1; if you skip this row the English text is shown. The installed-app manifest stays English either way. | approved 2026-12-05 |
| `add.flow_hint` | Type it. Check it. Save it. | உள்ளிடு. சரிபார். சேமி. | OPTIONAL. A three-word reminder under the Add heading (type, check, save). Bare imperatives like the buttons. | approved 2026-12-05 |

### T9 — Category management (M7c, FR-7): new strings for the Categories page

27 rows. Tamil proposed for every row below. **These keys are not in `en.json` yet.** The English column is the proposed English; the M7c Executor adds it to `en.json` exactly as written here, and adds a key to `ta.json` only after its row is approved. Rows that reuse an existing word (Save, Cancel) are not repeated: the page uses `form.save` and `form.cancel`.

Terms used by this batch. Approved with the batch on 2026-12-06 and added to the glossary as G67 to G71:

| ID | English | Proposed Tamil | Alternative | Status |
|----|---------|----------------|-------------|--------|
| P1 | Archive (verb) | **காப்பகப்படுத்து** | — | approved 2026-12-06 (now G67) |
| P2 | Rename | **மறுபெயரிடு** | பெயரை மாற்று | approved 2026-12-06 (now G68) |
| P3 | Name | **பெயர்** | — | approved 2026-12-06 (now G69) |
| P4 | Active (not archived) | **செயலில்** | பயன்பாட்டில் | approved 2026-12-06 (now G70) |
| P5 | Default (the "Other" category) | **இயல்புநிலை** | — | approved 2026-12-06 (now G71) |

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `nav.categories` | Categories | வகைகள் | More-menu item. Plural of G18. | approved 2026-12-06 |
| `categories.title` | Categories — Nidhi Seermai | வகைகள் — நிதி சீர்மை | Page title, same pattern as the other titles. | approved 2026-12-11 |
| `categories.heading` | Categories | வகைகள் |  | approved 2026-12-06 |
| `categories.hint` | Categories group your expenses. Archive a category you no longer use; its past expenses keep it. | வகைகள் உங்கள் செலவுகளைத் தொகுக்கின்றன. இனி பயன்படுத்தாத வகையைக் காப்பகப்படுத்தவும்; அதன் பழைய செலவுகளில் அது அப்படியே இருக்கும். |  | approved 2026-12-06 |
| `categories.add_heading` | New category | புதிய வகை |  | approved 2026-12-06 |
| `categories.name_label` | Category name | வகையின் பெயர் | Label of the add field. | approved 2026-12-06 |
| `categories.add_button` | Add | சேர் | Button, decision 8. | approved 2026-12-06 |
| `categories.list_heading` | Your categories | உங்கள் வகைகள் |  | approved 2026-12-06 |
| `categories.col_name` | Name | பெயர் | Table column. | approved 2026-12-06 |
| `categories.col_status` | Status | நிலை | Table column, G57. | approved 2026-12-06 |
| `categories.status_active` | Active | செயலில் |  | approved 2026-12-06 |
| `categories.status_archived` | Archived | காப்பகப்படுத்தப்பட்ட | G31 as decided. A shorter alternative for a status cell is காப்பகத்தில். | approved 2026-12-06 |
| `categories.rename` | Rename | மறுபெயரிடு | Button. | approved 2026-12-06 |
| `categories.archive` | Archive | காப்பகப்படுத்து | Button. | approved 2026-12-06 |
| `categories.unarchive` | Restore | மீட்டெடு | Button on an archived row. Same word as the Trash Restore (G09), on a different page. | approved 2026-12-06 |
| `categories.protected_note` | {name} is the default category. It cannot be renamed or archived. | {name} என்பது இயல்புநிலை வகை. இதை மறுபெயரிடவோ காப்பகப்படுத்தவோ முடியாது. | Shown on the "Other" row. `{name}` is the stored category name, which stays as the data says. | approved 2026-12-06 |
| `categories.rename_label` | New name for {name} | {name} வகையின் புதிய பெயர் | Label of the inline rename field. | approved 2026-12-06 |
| `categories.archive_confirm` | Archive {name}? You can restore it later. Past expenses keep this category. | {name} வகையைக் காப்பகப்படுத்தவா? பின்னர் மீட்டெடுக்கலாம். பழைய செலவுகள் இதே வகையில் இருக்கும். | Question form, like `expense.delete_confirm`. | approved 2026-12-06 |
| `categories.added_status` | Added category: {name}. | வகை சேர்க்கப்பட்டது: {name}. |  | approved 2026-12-06 |
| `categories.renamed_status` | Renamed {old} to {new}. | {old} என்பது {new} என மறுபெயரிடப்பட்டது. |  | approved 2026-12-06 |
| `categories.archived_status` | Archived: {name}. | காப்பகப்படுத்தப்பட்டது: {name}. |  | approved 2026-12-06 |
| `categories.unarchived_status` | Restored: {name}. | மீட்டெடுக்கப்பட்டது: {name}. |  | approved 2026-12-06 |
| `error.category_name.required` | Enter a category name. | வகையின் பெயரை உள்ளிடவும். |  | approved 2026-12-06 |
| `error.category_name.too_long` | Use {max} characters or fewer. | {max} எழுத்துகளுக்குள் உள்ளிடவும். | The limit (proposed 40) is set in the M7c brief. | approved 2026-12-06 |
| `error.category_name.duplicate` | A category with this name already exists. It may be archived. | இந்தப் பெயரில் ஏற்கெனவே ஒரு வகை உள்ளது. அது காப்பகத்தில் இருக்கலாம். | The check ignores capitals and includes archived categories. | approved 2026-12-06 |
| `error.category.protected` | {name} cannot be renamed or archived. | {name} வகையை மறுபெயரிடவோ காப்பகப்படுத்தவோ முடியாது. | Shown if the request is forced; the buttons are not offered for this row. | approved 2026-12-06 |
| `error.category.not_found` | That category was not found. | அந்த வகை கிடைக்கவில்லை. |  | approved 2026-12-06 |

### T10 — Sign-in lockout message (M7b follow-up)

1 row, approved as written on 2026-12-06. This key is not in `en.json` yet; the M7c build adds it. `{minutes}` is the wait rounded up to whole minutes. The lockout page currently shows the generic `error.internal` text, which does not tell the user to wait.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `login.error_rate_limited` | Too many failed sign-in attempts. Try again in {minutes} min. | உள்நுழைவு முயற்சிகள் பலமுறை தவறாகிவிட்டன. {minutes} நிமிடம் கழித்து மீண்டும் முயற்சிக்கவும். | Shown on the sign-in page after 5 wrong passwords in 15 minutes. | approved 2026-12-06 |

## V1.x batches (recurring bills and Dashboard, B2 to B4)

Batches T11 to T13 were proposed by the Operator and **approved as written by the owner on 2026-12-06** (spec decision 32, `V1X-RECURRING-BILLS.md`). Each row reads "owner-approved, build pending" until the milestone build adds its key to `en.json` and `ta.json`; that PR then changes only the status to `approved 2026-12-06`. The Tamil text is not edited. None of these keys is in `en.json` yet. The English column is the proposed English; the Executor adds it to `en.json` exactly as written, and adds a key to `ta.json` only after its row is approved. These are machine-drafted, not checked by a native speaker: read every row critically.

Rows that reuse an existing string are not repeated: the Dashboard's Recent heading uses `add.recent_heading`, "Add an expense" uses `summary.empty_cta`, the bill form's amount, category, payment method, note and Save use the `form.*` keys, and amount and category errors reuse the existing `error.*` keys. English avoids number-dependent plurals ("Due {date}", not "Due in {n} days") so no plural rules are needed.

New terms for these batches. Approved with the batches on 2026-12-06 as G73 to G80:

| ID | English | Proposed Tamil | Alternative | Status |
|----|---------|----------------|-------------|--------|
| G73 | Bill (a recurring payment) | **பில்** | கட்டணம் | approved 2026-12-06 |
| G74 | Dashboard (nav and page) | **முகப்பு** | முகப்புப் பலகை | approved 2026-12-06 |
| G75 | Due date | **செலுத்த வேண்டிய தேதி** | கெடு தேதி | approved 2026-12-06 |
| G76 | Overdue | **தாமதமானது** | நிலுவையில் | approved 2026-12-06 |
| G77 | Cycle (how often a bill repeats) | **சுழற்சி** | — | approved 2026-12-06 |
| G78 | Mark paid (button) | **செலுத்தியதாகக் குறி** | செலுத்தப்பட்டது எனக் குறி | approved 2026-12-06 |
| G79 | Skip | **தவிர்** | — | approved 2026-12-06 |
| G80 | Pause / Resume | **இடைநிறுத்து / மீண்டும் தொடங்கு** | நிறுத்து / தொடர் | approved 2026-12-06 |
| G81 | Tab (browser tab) | **தாவல்** | டேப் | approved 2026-12-08 (with batch T20) |
| G82 | Tag (a free-form label on an expense; plural குறிச்சொற்கள்) | **குறிச்சொல்** | டேக், அடையாளம், முத்திரை | approved 2026-12-08 (for the tags feature, `V1X-TAGS.md`) |
| G83 | Saved filter (a named Ledger filter; plural சேமித்த வடிகட்டிகள்) | **சேமித்த வடிகட்டி** | சேமித்த வடிகட்டல், சேமித்த தேடல், பிடித்த வடிகட்டி | approved 2026-12-09 (for v1.5.0, `V1X-FILTERS-UNDO-CHARTS.md`) |
| G84 | Date range (the From and To dates on the Ledger; also the "fixed range" choice of a saved filter) | **தேதி வரம்பு** | தேதி இடைவெளி, காலவரம்பு | approved 2026-12-09 (for v1.5.0) |
| G85 | Project (a named, bounded effort with dates and a budget; plural திட்டங்கள்) | **திட்டம்** | பணித்திட்டம், செயல்திட்டம், ப்ராஜெக்ட், முயற்சி, பணி | approved 2026-12-13 (for v1.8.0, `V1X-PROJECTS.md`) |
| G86 | Budget (a project's optional spending target) | **பட்ஜெட்** | ஒதுக்கீடு, செலவு வரம்பு, வரவு செலவுத் திட்டம் | approved 2026-12-13 (for v1.8.0; a loanword like G73 பில், and வரவு செலவுத் திட்டம் was ruled out because it contains திட்டம்) |
| G87 | Project status and actions: Open, Closed, Close, Reopen | **திறந்தது, மூடப்பட்டது, மூடு, மீண்டும் திற** | செயலில் / முடிந்தது / முடி / மீண்டும் செயல்படுத்து; நடப்பில் / நிறைவுற்றது / நிறைவுசெய் / மீண்டும் தொடங்கு | approved 2026-12-13 (for v1.8.0; முடிந்தது is kept for a settled bill) |
| G88 | Duplicate (copy an expense into a new one) | **நகலெடு** | மீண்டும் சேர், ஒத்ததைச் சேர், நகலிடு, இரட்டிப்பாக்கு | approved 2026-12-15 (for v1.9.0; நகல் is the everyday word for a copy, and it says the original stays) |
| G89 | Financial year (1 April to 31 March; the Summary presets) | **நிதியாண்டு** | நிதி ஆண்டு, வரவு செலவு ஆண்டு | approved 2026-12-17 (for v1.10.0; the single word used in Tamil government and press writing, and short on a phone; ஆண்டு as in `ledger.period_this_year`) |
| G90 | Calculator (the calculator with a tape on the amount fields) | **கணிப்பான்** | கால்குலேட்டர், கணக்கி, கணிப்பி | approved 2026-12-20 (for v1.12.0, `V1X-CALCULATOR.md`; the word used in Tamil school books and government writing, and short on a phone) |

### T11 — Dashboard and navigation (B4)

15 rows. The nav shows முகப்பு as the first item; check it fits at 390px beside சேர், பதிவுகள் and மேலும் (the Executor checks this).

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `nav.dashboard` | Dashboard | முகப்பு | Nav item, G74. | approved 2026-12-06 |
| `nav.bills` | Bills | பில்கள் | More-menu item, G73. | approved 2026-12-06 |
| `dashboard.title` | Dashboard — Nidhi Seermai | முகப்பு — நிதி சீர்மை | Page title, same pattern as the other titles. | approved 2026-12-11 |
| `dashboard.heading` | Dashboard | முகப்பு |  | approved 2026-12-06 |
| `dashboard.due_heading` | Due soon | விரைவில் செலுத்த வேண்டியவை | Card heading: overdue bills and bills due in the next 7 days. | approved 2026-12-06 |
| `dashboard.due_empty` | Nothing due in the next 7 days. | அடுத்த 7 நாட்களில் செலுத்த வேண்டியவை எதுவுமில்லை. | Card empty state. | approved 2026-12-06 |
| `dashboard.due_empty_no_bills` | You have no bills yet. | உங்களிடம் இன்னும் பில்கள் இல்லை. | Card empty state when no bill exists. | approved 2026-12-06 |
| `dashboard.add_bill_cta` | Add a bill | பில் சேர் | Link beside the empty state. Button style, decision 8. | approved 2026-12-06 |
| `dashboard.view_all_bills` | View all bills | அனைத்து பில்களையும் பார் | Link to `/bills`. | approved 2026-12-06 |
| `dashboard.month_heading` | This month | இந்த மாதம் | Card heading. | approved 2026-12-06 |
| `dashboard.month_empty` | No expenses this month yet. | இந்த மாதம் இன்னும் செலவுகள் இல்லை. | Card empty state; the Add button reuses `summary.empty_cta`. | approved 2026-12-06 |
| `dashboard.month_top` | Top categories | முக்கிய வகைகள் | Sub-heading above the top 3 categories. | approved 2026-12-06 |
| `dashboard.view_summary` | View the full month | முழு மாதத்தையும் பார் | Link to `/summary`. | approved 2026-12-06 |
| `dashboard.recent_empty` | No entries yet. | இன்னும் பதிவுகள் இல்லை. | Card empty state; the card heading reuses `add.recent_heading`. | approved 2026-12-06 |
| `dashboard.view_ledger` | View the ledger | பதிவுகளைப் பார் | Link to `/ledger`. | approved 2026-12-06 |

### T12 — Bills page: form, statuses, actions, messages, errors (B2)

39 rows.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `bills.title` | Bills — Nidhi Seermai | பில்கள் — நிதி சீர்மை | Page title. | approved 2026-12-11 |
| `bills.heading` | Bills | பில்கள் |  | approved 2026-12-06 |
| `bills.hint` | Bills that repeat, such as rent or a subscription. Marking one paid adds an expense and moves its due date. | வாடகை அல்லது சந்தா போன்று மீண்டும் மீண்டும் வரும் பில்கள். செலுத்தியதாகக் குறித்தால் ஒரு செலவு சேர்க்கப்பட்டு, செலுத்த வேண்டிய தேதி நகரும். | Page hint. | approved 2026-12-06 |
| `bills.add_heading` | New bill | புதிய பில் |  | approved 2026-12-06 |
| `bills.name_label` | Bill name | பில்லின் பெயர் | Label of the name field. | approved 2026-12-06 |
| `bills.cycle_label` | Cycle | சுழற்சி | Label of the select, G77. | approved 2026-12-06 |
| `bills.cycle.monthly` | Monthly | மாதந்தோறும் | Select option. | approved 2026-12-06 |
| `bills.cycle.quarterly` | Every 3 months | 3 மாதங்களுக்கு ஒருமுறை | Select option; avoids the formal word for a quarter. | approved 2026-12-06 |
| `bills.cycle.yearly` | Yearly | ஆண்டுதோறும் | Select option. | approved 2026-12-06 |
| `bills.cycle.once` | One time | ஒருமுறை | Select option; the bill is settled when paid. | approved 2026-12-06 |
| `bills.due_date_label` | Next due date | அடுத்து செலுத்த வேண்டிய தேதி | Label of the date field, G75. | approved 2026-12-06 |
| `bills.status_overdue` | Overdue | தாமதமானது | Badge and section heading, G76. Shown as text plus colour. | approved 2026-12-06 |
| `bills.status_due_soon` | Due soon | விரைவில் செலுத்த வேண்டும் | Badge and section heading. | approved 2026-12-06 |
| `bills.status_upcoming` | Upcoming | வரவிருக்கிறது | Badge and section heading. | approved 2026-12-06 |
| `bills.status_paused` | Paused | இடைநிறுத்தப்பட்டது | Badge and section heading, G80. | approved 2026-12-06 |
| `bills.status_settled` | Settled | முடிந்தது | Badge on a paid one-time bill. | approved 2026-12-06 |
| `bills.due_on` | Due {date} | செலுத்த வேண்டிய தேதி: {date} | Row detail; `{date}` is formatted by the app. | approved 2026-12-06 |
| `bills.overdue_since` | Overdue since {date} | {date} முதல் தாமதம் | Row detail on an overdue bill. | approved 2026-12-06 |
| `bills.empty` | No bills yet. Add one above. | இன்னும் பில்கள் இல்லை. மேலே ஒன்றைச் சேர்க்கவும். | Page empty state. | approved 2026-12-06 |
| `bills.edit` | Edit | திருத்து | Button, G12. | approved 2026-12-06 |
| `bills.pause` | Pause | இடைநிறுத்து | Button, G80. | approved 2026-12-06 |
| `bills.resume` | Resume | மீண்டும் தொடங்கு | Button on a paused bill. | approved 2026-12-06 |
| `bills.delete` | Delete | நீக்கு | Button, decision 8. | approved 2026-12-06 |
| `bills.delete_confirm` | Delete {name}? You can undo this. Past expenses stay. | {name} பில்லை நீக்கவா? செயல்தவிர் மூலம் மீட்கலாம். முந்தைய செலவுகள் அப்படியே இருக்கும். | Question form, like `expense.delete_confirm`. | approved 2026-12-06 |
| `bills.added_status` | Added bill: {name}. | பில் சேர்க்கப்பட்டது: {name}. |  | approved 2026-12-06 |
| `bills.updated_status` | Updated bill: {name}. | பில் புதுப்பிக்கப்பட்டது: {name}. |  | approved 2026-12-06 |
| `bills.paused_status` | Paused: {name}. | இடைநிறுத்தப்பட்டது: {name}. |  | approved 2026-12-06 |
| `bills.resumed_status` | Resumed: {name}. | மீண்டும் தொடங்கப்பட்டது: {name}. |  | approved 2026-12-06 |
| `bills.deleted_status` | Deleted bill: {name}. | பில் நீக்கப்பட்டது: {name}. | Shown with the Undo button (`undo`, G10). | approved 2026-12-06 |
| `bills.restored_status` | Restored bill: {name}. | பில் மீட்டெடுக்கப்பட்டது: {name}. | After Undo. | approved 2026-12-06 |
| `bills.cashflow_30` | Due in the next 30 days | அடுத்த 30 நாட்களில் செலுத்த வேண்டியது | Figure label (RB-13); the amount is shown beside it. | approved 2026-12-06 |
| `bills.cashflow_monthly` | Monthly total of active bills | செயலில் உள்ள பில்களின் மாதாந்திர மொத்தம் | Figure label (RB-13); quarterly and yearly bills are averaged per month. | approved 2026-12-06 |
| `bills.history_heading` | Payment history | செலுத்தியவற்றின் வரலாறு | Heading on the bill detail page. | approved 2026-12-06 |
| `bills.history_empty` | No payments recorded yet. | இதுவரை எந்தப் பணம் செலுத்தலும் பதிவாகவில்லை. | Empty state on the bill detail page. | approved 2026-12-06 |
| `error.bill_name.required` | Enter a bill name. | பில்லின் பெயரை உள்ளிடவும். |  | approved 2026-12-06 |
| `error.bill_name.too_long` | Use {max} characters or fewer. | {max} எழுத்துகளுக்குள் உள்ளிடவும். | Same text as the category one; limit set in the B2 brief. | approved 2026-12-06 |
| `error.bill_cycle.invalid` | Choose how often this bill repeats. | இந்த பில் எத்தனை முறை வருகிறது என்பதைத் தேர்ந்தெடுக்கவும். |  | approved 2026-12-06 |
| `error.bill_due_date.invalid` | Enter a valid due date. | சரியான செலுத்த வேண்டிய தேதியை உள்ளிடவும். |  | approved 2026-12-06 |
| `error.bill.not_found` | That bill was not found. | அந்த பில் கிடைக்கவில்லை. |  | approved 2026-12-06 |

### T13 — Mark paid and Skip (B3)

10 rows. Mark paid opens the Add form pre-filled and the owner presses Save (RB-6). The "still overdue" message is the risky one: after paying an overdue bill the date may still be in the past (RB-12), and the text must not read as if everything is settled.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `bills.mark_paid` | Mark paid | செலுத்தியதாகக் குறி | Button on a bill and on the Dashboard card, G78. | approved 2026-12-06 |
| `bills.pay_heading` | Pay {name} | {name} பில்லைச் செலுத்து | Heading of the pre-filled form. | approved 2026-12-06 |
| `bills.pay_hint` | Check the amount and date, then save. Saving adds this expense and moves the due date. | தொகையையும் தேதியையும் சரிபார்த்துச் சேமிக்கவும். சேமித்தால் இந்தச் செலவு சேர்க்கப்பட்டு, செலுத்த வேண்டிய தேதி நகரும். | The form button reuses `form.save`. | approved 2026-12-06 |
| `bills.paid_status` | Paid: {name}, {amount}. Next due {date}. | செலுத்தப்பட்டது: {name}, {amount}. அடுத்த தேதி: {date}. | After Save. | approved 2026-12-06 |
| `bills.paid_once_status` | Paid: {name}, {amount}. This bill is settled. | செலுத்தப்பட்டது: {name}, {amount}. இந்த பில் முடிந்தது. | After Save on a one-time bill. | approved 2026-12-06 |
| `bills.paid_still_overdue_status` | Paid: {name}, {amount}. Still overdue: next due {date}. | செலுத்தப்பட்டது: {name}, {amount}. இன்னும் தாமதத்தில் உள்ளது: அடுத்த தேதி {date}. | After Save when the new due date is still in the past (RB-12). | approved 2026-12-06 |
| `bills.skip` | Skip this cycle | இந்தச் சுழற்சியைத் தவிர் | Button, G79. Proposed: not offered on one-time bills (nothing to advance); the B3 brief will say so. | approved 2026-12-06 |
| `bills.skip_confirm` | Skip this cycle for {name}? No expense is added. The next due date is {date}. | {name} பில்லின் இந்தச் சுழற்சியைத் தவிர்க்கவா? செலவு எதுவும் சேர்க்கப்படாது. அடுத்த தேதி: {date}. | Question form. | approved 2026-12-06 |
| `bills.skipped_status` | Skipped: {name}. Next due {date}. | தவிர்க்கப்பட்டது: {name}. அடுத்த தேதி: {date}. |  | approved 2026-12-06 |
| `error.bill.inactive_pay` | Resume this bill before marking it paid. | செலுத்தியதாகக் குறிக்கும் முன் இந்த பில்லை மீண்டும் தொடங்கவும். | Shown if a paused or settled bill is forced to pay. | approved 2026-12-06 |

### T14 — Archived mark in the Ledger category filter (OOR-008)

1 row, **approved as written by the owner on 2026-12-06**; it reads "owner-approved, build pending" until a build adds the key to `en.json` and `ta.json`. OOR-008 may first ship with the existing approved word G31 in brackets, which reads `Food (காப்பகப்படுத்தப்பட்ட)` and is long inside a dropdown at 390px. The change that adds this key swaps the template to use it and flips the status to `approved 2026-12-06`. The shorter word காப்பகத்தில் ("in the archive") was already noted as an alternative in T9 (`categories.status_archived`); it is used here only inside this one option, so the Categories page keeps G31.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `ledger.filter_category_archived` | {name} (archived) | {name} (காப்பகத்தில்) | One option in the Ledger category filter; `{name}` is the stored category name. | approved 2026-12-06 |

### T15 — Row button labels on the Bills page (B2)

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `bills.edit_aria` | Edit {name} | {name} பில்லைத் திருத்து | aria-label on the row button; the visible text does not change | approved 2026-12-06 |
| `bills.pause_aria` | Pause {name} | {name} பில்லை இடைநிறுத்து | aria-label on the row button; the visible text does not change | approved 2026-12-06 |
| `bills.resume_aria` | Resume {name} | {name} பில்லை மீண்டும் தொடங்கு | aria-label on the row button; the visible text does not change | approved 2026-12-06 |
| `bills.delete_aria` | Delete {name} | {name} பில்லை நீக்கு | aria-label on the row button; the visible text does not change | approved 2026-12-06 |

### T16 — Stale bill error and Mark paid / Skip button labels (B3)

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `bills.stale` | This bill changed since you opened it. Open it again. | நீங்கள் திறந்த பிறகு இந்த பில் மாற்றப்பட்டுள்ளது. மீண்டும் திறக்கவும். | Shown when a bill's due date changed before Pay or Skip is submitted | approved 2026-12-06 |
| `bills.mark_paid_aria` | Mark paid: {name} | செலுத்தியதாகக் குறி: {name} | aria-label on the Mark paid button; the visible text does not change | approved 2026-12-06 |
| `bills.skip_aria` | Skip this cycle: {name} | இந்தச் சுழற்சியைத் தவிர்: {name} | aria-label on the Skip button; the visible text does not change | approved 2026-12-06 |

### T17 — Row button labels on the Ledger, Trash and Categories pages (screen readers)

8 rows, **approved as written by the owner on 2026-12-08**. Each row reads "owner-approved, build pending" until the build adds its key to `en.json` and `ta.json`; that PR then changes only the status to `approved 2026-12-08`. The Tamil text is not edited. None of these keys is in `en.json` yet. Same idea as T15 on the Bills page: each row button gets an `aria-label` that names the row, so a screen-reader user who tabs through the buttons does not hear "Edit, Edit, Edit". The visible text, icons and layout do not change. Each English label starts with the visible word. Each Tamil label contains the visible Tamil word, with the row first, as in T15. No new glossary terms: செலவு (G01), வகை (G18), ரசீது (G25) and the verbs are already approved. Machine-drafted, not checked by a native speaker: read every row critically.

Placeholders. For an expense row, `{amount}` is the amount as shown on the row (for example ₹1,200), `{category}` the category name and `{date}` the short date (as in `add.saved_status`), so two rows with the same amount and category on different days sound different. For a category row, `{name}` is the stored category name.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `expense.edit_aria` | Edit {amount} {category}, {date} | {amount} {category}, {date} செலவைத் திருத்து | aria-label on the Edit button of an expense row (Ledger and the Add page's Recent list). Visible text stays `expense.edit`. | approved 2026-12-08 |
| `expense.delete_aria` | Delete {amount} {category}, {date} | {amount} {category}, {date} செலவை நீக்கு | aria-label on the Delete button of an expense row. Visible text stays `expense.delete`. | approved 2026-12-08 |
| `expense.undo_aria` | Undo delete: {amount} {category}, {date} | நீக்கியதைச் செயல்தவிர்: {amount} {category}, {date} | aria-label on the Undo button after an expense is deleted. Visible text stays `expense.undo`. The Tamil starts with what is undone, because "செயல்தவிர்" alone would not say what. | approved 2026-12-08 |
| `expense.receipt_aria` | Receipt: {amount} {category}, {date} | ரசீது: {amount} {category}, {date} | aria-label on the Receipt link of an expense row. Visible text stays `expense.receipt_link`. | approved 2026-12-08 |
| `trash.restore_aria` | Restore {amount} {category}, {date} | {amount} {category}, {date} செலவை மீட்டெடு | aria-label on the Restore button of a Trash row. Visible text stays `trash.restore`. | approved 2026-12-08 |
| `categories.rename_aria` | Rename {name} | {name} வகையை மறுபெயரிடு | aria-label on the Rename button of a category row. Visible text stays `categories.rename`. | approved 2026-12-08 |
| `categories.archive_aria` | Archive {name} | {name} வகையைக் காப்பகப்படுத்து | aria-label on the Archive button of a category row. Visible text stays `categories.archive`. | approved 2026-12-08 |
| `categories.unarchive_aria` | Restore {name} | {name} வகையை மீட்டெடு | aria-label on the Restore button of an archived category row. Visible text stays `categories.unarchive`. | approved 2026-12-08 |

### T18 — Bill detail page and payment history (OOR-016)

7 rows, **approved as written by the owner on 2026-12-08**. Each row reads "owner-approved, build pending" until the build adds its key to `en.json` and `ta.json`; that PR then changes only the status to `approved 2026-12-08`. The Tamil text is not edited. None of these keys is in `en.json` yet. The page reuses existing strings wherever it can: `bills.history_heading` ("Payment history"), `bills.history_empty`, `error.bill.not_found`, `ledger.load_more` ("Load more"), and the field and status words already on the Bills page (`form.amount`, `form.category`, `form.payment_method`, `form.note`, `bills.cycle_label`, `bills.due_date_label`, the cycle names, the status badges). No new glossary terms: வரலாறு is already in `bills.history_heading`, மொத்தம் is G29, and the payment words follow `bills.history_empty`. Machine-drafted, not checked by a native speaker: read every row critically.

`{name}` is the bill's name as stored (user data, not translated).

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `bills.detail_title` | {name} — Nidhi Seermai | {name} — நிதி சீர்மை | Page title, same pattern as the other titles. | approved 2026-12-11 |
| `bills.back` | Back to Bills | பில்களுக்குத் திரும்பு | Link at the top of the detail page. | approved 2026-12-08 |
| `bills.summary_count` | Payments recorded | பதிவான பணம் செலுத்தல்கள் | Summary label; the number is shown beside it. The words follow `bills.history_empty`. | approved 2026-12-08 |
| `bills.summary_total` | Total paid | செலுத்திய மொத்தம் | Summary label; the amount is shown beside it. | approved 2026-12-08 |
| `bills.summary_last` | Last paid | கடைசியாகச் செலுத்தியது | Summary label; the date is shown beside it. Shown only when there is a payment. | approved 2026-12-08 |
| `bills.history_link` | History | வரலாறு | Visible link on each Bills row. | approved 2026-12-08 |
| `bills.history_aria` | Payment history: {name} | செலுத்தியவற்றின் வரலாறு: {name} | aria-label on the History link; the visible text stays `bills.history_link`. Contains the visible word. | approved 2026-12-08 |

### T19 — Receipt downscale messages (OOR-018)

3 rows, **approved as written by the owner on 2026-12-08**. Each row reads "owner-approved, build pending" until the build adds its key to `en.json` and `ta.json`; that PR then changes only the status to `approved 2026-12-08`. The Tamil text is not edited. None of these keys is in `en.json` yet. They replace two approved rows whose English changes with the downscale: `form.receipt_hint` ("Photo or PDF, up to 5 MB.") and `error.receipt.too_large` ("That file is over 5 MB. Choose a smaller file."). A key never gets new English in place (the register guard compares each key's English with `en.json`), so the build adds these new keys, removes the two old keys from `en.json` and `ta.json`, and changes the two old rows to status `retired` in the same PR. No new glossary terms: புகைப்படம் (G43), கோப்பு (G42) and the size wording follow the rows they replace. Machine-drafted, not checked by a native speaker: read every row critically.

`{max}` is the limit in megabytes, a whole number: 25 for photos, 5 for PDF, HEIC, HEIF and AVIF.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `form.receipt_hint_resize` | Photo up to 25 MB (resized automatically) or PDF up to 5 MB. | புகைப்படம் 25 MB வரை (தானாக அளவு குறைக்கப்படும்) அல்லது PDF 5 MB வரை. | Hint under the receipt field. Replaces `form.receipt_hint`. | approved 2026-12-08 |
| `error.receipt.over_max` | That file is over {max} MB. Choose a smaller file. | அந்தக் கோப்பு {max} MB-ஐ விடப் பெரியது. சிறிய கோப்பைத் தேர்ந்தெடுக்கவும். | Same words as the approved `error.receipt.too_large`, with the limit as a placeholder. Replaces it. | approved 2026-12-08 |
| `error.receipt.pixels` | That photo is too large to process. Choose a smaller photo. | அந்தப் புகைப்படம் செயலாக்க முடியாத அளவுக்குப் பெரியது. சிறிய புகைப்படத்தைத் தேர்ந்தெடுக்கவும். | A photo with more than 40 million pixels (RC-2). New. | approved 2026-12-08 |

### T20 — Receipt viewer dialog (OOR-019)

4 rows, **approved as written by the owner on 2026-12-08**, with the new term G81 (தாவல், browser tab). Each row reads "owner-approved, build pending" until the build adds its key to `en.json` and `ta.json`; that PR then changes only the status to `approved 2026-12-08`. The Tamil text is not edited. None of these keys is in `en.json` yet. The dialog heading, its accessible name and the image alt text reuse the approved `expense.receipt_aria` ("Receipt: {amount} {category}, {date}"); the link text on the rows stays `expense.receipt_link` and `expense.receipt_view`. Machine-drafted, not checked by a native speaker: read every row critically.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `receipt.close` | Close | மூடு | Close button of the dialog. Same verb as "மூட" in `quickadd.shortcuts`. | approved 2026-12-08 |
| `receipt.open_new_tab` | Open in a new tab | புதிய தாவலில் திற | Footer link of the dialog (RV-2, RV-6). Uses G81. | approved 2026-12-08 |
| `receipt.download` | Download | பதிவிறக்கு | Footer link of the dialog (`?download=1`). G48. | approved 2026-12-08 |
| `receipt.frame_title` | Receipt file | ரசீது கோப்பு | `title` of the PDF frame, for screen readers (RV-5). G25 and கோப்பு (G42). | approved 2026-12-08 |

### T21 — Tags: the Tags page, the Tags field, chips and errors (milestone G2)

30 rows, **approved as written by the owner on 2026-12-08**, with one English change: `tags.delete_confirm` reads "expense(s)". Each row reads "owner-approved, build pending" until the build adds its key to `en.json` and `ta.json`; that PR then changes only the status to `approved 2026-12-08`. The Tamil text is not edited. None of these keys is in `en.json` yet. The term is G82 (குறிச்சொல், plural குறிச்சொற்கள்). The Ledger tag filter strings (G3) and the quick-add strings (G4) are later batches. The not-found message for another account's tag (TG-9) reuses the existing not-found string.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `nav.tags` | Tags | குறிச்சொற்கள் | More-menu item. | approved 2026-12-08 |
| `tags.title` | Tags — Nidhi Seermai | குறிச்சொற்கள் — நிதி சீர்மை | Page title, same pattern as the other titles. | approved 2026-12-11 |
| `tags.heading` | Tags | குறிச்சொற்கள் |  | approved 2026-12-08 |
| `tags.hint` | Tags group expenses by purpose, such as a trip or a project. An expense can have up to 5 tags. | குறிச்சொற்கள் செலவுகளை நோக்கத்தின்படி தொகுக்கின்றன, எடுத்துக்காட்டாக ஒரு பயணம் அல்லது ஒரு திட்டம். ஒரு செலவில் 5 குறிச்சொற்கள் வரை இருக்கலாம். | Limit 5 is TG-2. | approved 2026-12-08 |
| `tags.add_heading` | New tag | புதிய குறிச்சொல் |  | approved 2026-12-08 |
| `tags.name_label` | Tag name | குறிச்சொல்லின் பெயர் | Label of the add field. | approved 2026-12-08 |
| `tags.add_button` | Add | சேர் | Decision 8. | approved 2026-12-08 |
| `tags.list_heading` | Your tags | உங்கள் குறிச்சொற்கள் |  | approved 2026-12-08 |
| `tags.col_name` | Name | பெயர் | Table column. | approved 2026-12-08 |
| `tags.col_count` | Expenses | செலவுகள் | Column showing how many non-deleted expenses use the tag. | approved 2026-12-08 |
| `tags.empty` | No tags yet. Add one here, or type tags when you add an expense. | இன்னும் குறிச்சொற்கள் இல்லை. இங்கே ஒன்றைச் சேர்க்கவும், அல்லது செலவைச் சேர்க்கும்போது குறிச்சொற்களை உள்ளிடவும். | Shown when the account has none. | approved 2026-12-08 |
| `tags.rename` | Rename | மறுபெயரிடு | Button. | approved 2026-12-08 |
| `tags.delete` | Delete | நீக்கு | Button. | approved 2026-12-08 |
| `tags.rename_label` | New name for {name} | {name} குறிச்சொல்லின் புதிய பெயர் | Label of the inline rename field. | approved 2026-12-08 |
| `tags.delete_confirm` | Delete {name}? It will be removed from {n} expense(s). | {name} குறிச்சொல்லை நீக்கவா? இது {n} செலவுகளிலிருந்து நீக்கப்படும். | TG-8 text. The owner chose "expense(s)" in English so no plural handling is needed. | approved 2026-12-08 |
| `tags.added_status` | Added tag: {name}. | குறிச்சொல் சேர்க்கப்பட்டது: {name}. |  | approved 2026-12-08 |
| `tags.renamed_status` | Renamed {old} to {new}. | {old} என்பது {new} என மறுபெயரிடப்பட்டது. | Same pattern as the category row. | approved 2026-12-08 |
| `tags.deleted_status` | Deleted tag: {name}. | குறிச்சொல் நீக்கப்பட்டது: {name}. |  | approved 2026-12-08 |
| `tags.rename_aria` | Rename {name} | {name} குறிச்சொல்லை மறுபெயரிடு | aria-label on the Rename button of a tag row. Visible text stays `tags.rename`. | approved 2026-12-08 |
| `tags.delete_aria` | Delete {name} | {name} குறிச்சொல்லை நீக்கு | aria-label on the Delete button of a tag row. Visible text stays `tags.delete`. | approved 2026-12-08 |
| `form.tags_label` | Tags | குறிச்சொற்கள் | Label of the Tags field on Add and Edit. | approved 2026-12-08 |
| `form.tags_hint` | Separate with commas. Up to 5. | காற்புள்ளியால் பிரிக்கவும். அதிகபட்சம் 5. | Under the field. | approved 2026-12-08 |
| `form.tags_placeholder` | e.g. trip, office | எ.கா. பயணம், அலுவலகம் | Example only. | approved 2026-12-08 |
| `form.tags_suggestions` | Your tags | உங்கள் குறிச்சொற்கள் | Label of the suggestions list, for screen readers. | approved 2026-12-08 |
| `expense.tags_aria` | Tags: {names} | குறிச்சொற்கள்: {names} | aria-label on the chips of a row. `{names}` are the stored tag names, which stay as typed. | approved 2026-12-08 |
| `error.tag.required` | Enter a tag name. | குறிச்சொல்லின் பெயரை உள்ளிடவும். |  | approved 2026-12-08 |
| `error.tag.too_long` | Use {max} characters or fewer for each tag. | ஒவ்வொரு குறிச்சொல்லிலும் {max} எழுத்துகளுக்குள் உள்ளிடவும். | Limit 30 (TG-1). | approved 2026-12-08 |
| `error.tag.too_many` | Use {max} tags or fewer on one expense. | ஒரு செலவில் {max} குறிச்சொற்களுக்கு மிகாமல் உள்ளிடவும். | Limit 5 (TG-2). | approved 2026-12-08 |
| `error.tag.invalid_char` | A tag name cannot contain a comma or a semicolon. | குறிச்சொல்லின் பெயரில் காற்புள்ளி அல்லது அரைப்புள்ளி இருக்கக் கூடாது. | TG-1. Shown on the Tags page add and rename fields. In the Tags field of an entry the comma splits names. | approved 2026-12-08 |
| `error.tag.duplicate` | A tag with this name already exists. | இந்தப் பெயரில் ஏற்கெனவே ஒரு குறிச்சொல் உள்ளது. | The check ignores capitals. | approved 2026-12-08 |

### T22 — Ledger tag filter (milestone G3)

2 rows, **approved as written by the owner on 2026-12-08**. Each row reads "owner-approved, build pending" until the build adds its key to `en.json` and `ta.json`; that PR then changes only the status to `approved 2026-12-08`. The Tamil text is not edited. The filter reuses the approved rows for Filter (`ledger.filter_apply`), "Total this filter", Export CSV, Load more and the empty message. The tag names in the select are stored data and stay as typed.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `ledger.filter_tag` | Tag | குறிச்சொல் | Label of the Tag select on the Ledger filter bar. Singular, G82, as `ledger.filter_category` is வகை. | approved 2026-12-08 |
| `ledger.filter_tag_all` | All | அனைத்தும் | First option of the Tag select. Same text as `ledger.filter_category_all`, with its own key so the two selects can change independently. | approved 2026-12-08 |

### T23 — Quick add hint lists the `+tag` token (milestone G4)

1 changed row, **approved as written by the owner on 2026-12-08**. This is a **change to an already-approved row**, not a new key, so it is written here as text and not as a table row: the register test allows one row per key and compares each row with `en.json`. The existing T2 row for `quickadd.hint` stays as it is until the G4 build, which edits it in place (English and Tamil to the text below, status to `approved 2026-12-08`) in the same PR that changes `en.json` and `ta.json`.

- Key: `quickadd.hint`
- English: Enter fills the form below. Tokens: #category ^date @payment +tag
- Tamil: Enter விசையை அழுத்தினால் கீழே உள்ள படிவம் நிரம்பும். குறியீடுகள்: #category ^date @payment +tag
- Only `+tag` is added, in Latin like the other tokens. The Tamil sentence is unchanged. `quickadd.placeholder`, `quickadd.shortcuts` and `quickadd.suggestions_label` are unchanged.

### T24 — CSV import and backup with tags (milestone G5)

9 new rows and 2 changed rows, **approved as written by the owner on 2026-12-08**. Each new row reads "owner-approved, build pending" until the build adds its key to `en.json` and `ta.json`; that PR then changes only the status to `approved 2026-12-08`. The Tamil text is not edited. The CSV column header `tags` and the file name `tags.csv` stay in Latin like the other column and file names. Duplicate tags in one row collapse without an error. The term is G82.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `data.import.hint_tags` | Tags (optional column): names separated by a semicolon, up to 5 per row and 30 characters each. Tags that do not exist yet are created when you confirm the import. | குறிச்சொற்கள் (விருப்ப நெடுவரிசை): பெயர்களை அரைப்புள்ளியால் பிரிக்கவும்; ஒரு வரிசைக்கு அதிகபட்சம் 5, ஒவ்வொன்றும் 30 எழுத்துகளுக்குள். இதுவரை இல்லாத குறிச்சொற்கள் இறக்குமதியை உறுதிசெய்யும்போது உருவாக்கப்படும். | New hint line under the column hints. Limits are TG-1 and TG-2. The separator is the CSV rule in TG-11. | approved 2026-12-08 |
| `import.col.tags` | Tags | குறிச்சொற்கள் | Preview table column. | approved 2026-12-08 |
| `import.field.tags` | Tags | குறிச்சொற்கள் | Field name in the row error list, beside Date and Category. | approved 2026-12-08 |
| `import.row_error.tags_too_many` | A row can have at most 5 tags. | ஒரு வரிசையில் அதிகபட்சம் 5 குறிச்சொற்கள் இருக்கலாம். |  | approved 2026-12-08 |
| `import.row_error.tag_too_long` | A tag name is longer than 30 characters. | குறிச்சொல்லின் பெயர் 30 எழுத்துகளுக்கு மேல் உள்ளது. |  | approved 2026-12-08 |
| `import.row_error.tag_invalid` | A tag name has a character that is not allowed, such as a comma. | குறிச்சொல்லின் பெயரில் அனுமதிக்கப்படாத எழுத்து உள்ளது, எடுத்துக்காட்டாக காற்புள்ளி. | Covers a comma or a control character (TG-1). | approved 2026-12-08 |
| `import.preview.new_tags` | New tags this import will create: {n} | இந்த இறக்குமதி உருவாக்கும் புதிய குறிச்சொற்கள்: {n} | Shown on the preview only when {n} is above 0. Nothing is created until Confirm. | approved 2026-12-08 |
| `import.result.tags_created` | Tags created: {n} | உருவாக்கப்பட்ட குறிச்சொற்கள்: {n} | Result page, beside Created and the skipped counts. | approved 2026-12-08 |
| `settings.backup.count_tags` | Tags: {n} | குறிச்சொற்கள்: {n} | The list "What the backup will contain", beside Categories. | approved 2026-12-08 |

**Changed rows** (written as text, not as table rows, because the register test allows one row per key and compares each row with `en.json`). The G5 build edits the existing rows in place (English and Tamil to the text below, status to `approved 2026-12-08`) in the same PR that changes `en.json` and `ta.json`.

1. Key `data.import.hint_columns`
   - English: Columns: date, amount, category, payment_method, note, tags. The first three are required. Other columns are ignored.
   - Tamil: நெடுவரிசைகள்: date, amount, category, payment_method, note, tags. முதல் மூன்று கட்டாயம். மற்ற நெடுவரிசைகள் புறக்கணிக்கப்படும்.
   - Only `tags` is added, in Latin like the other column names.
2. Key `settings.backup.contents`
   - English: The backup is a zip file with your expenses (including the ones in the Trash), categories and tags as CSV files, your receipt files, and a manifest with counts and checksums.
   - Tamil: காப்புப்பிரதி ஒரு zip கோப்பு. அதில் உங்கள் செலவுகள் (குப்பைத்தொட்டியில் உள்ளவை உட்பட), வகைகள் மற்றும் குறிச்சொற்கள் CSV கோப்புகளாகவும், உங்கள் ரசீது கோப்புகளும், எண்ணிக்கைகளும் சரிபார்ப்புக் கூட்டுத்தொகைகளும் கொண்ட manifest.json கோப்பும் இருக்கும்.
   - Only "and tags" (`மற்றும் குறிச்சொற்கள்`) is added.

### T25 — Ledger date range (milestone F1)

8 rows, **approved as written by the owner on 2026-12-09**. Each row reads "owner-approved, build pending" until the build adds its key to `en.json` and `ta.json`; that PR then changes only the status to `approved 2026-12-09`. The Tamil text is not edited.

The date range reuses the approved rows for Filter, Month, Category, Search, "Total this filter", Export CSV, Load more and the empty message. The terms are G84 (தேதி வரம்பு) and G17 (தேதி). A "Clear dates" button and a "Showing from … to …" line are not part of F1. The export file name is not UI text.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `ledger.filter_range` | Date range | தேதி வரம்பு | G84. Legend of the From and To group on the filter bar. | retired 2026-12-13 (OOR-039) |
| `ledger.filter_from` | From | தொடக்கத் தேதி | Label of the From date. "Start date" in Tamil, so a screen reader hears what the field is. | approved 2026-12-09 |
| `ledger.filter_to` | To | முடிவுத் தேதி | Label of the To date. "End date" in Tamil. | approved 2026-12-09 |
| `ledger.range_hint` | Enter From or To to use a date range. The month is then ignored. | தேதி வரம்பைப் பயன்படுத்த தொடக்கத் தேதி அல்லது முடிவுத் தேதியை உள்ளிடவும். அப்போது மாதம் புறக்கணிக்கப்படும். | Under the From and To fields. | retired 2026-12-13 (OOR-039) |
| `error.range.from_invalid` | The From date is not valid. | தொடக்கத் தேதி சரியானதல்ல. | Same pattern as `import.row_error.date_invalid`. | approved 2026-12-09 |
| `error.range.to_invalid` | The To date is not valid. | முடிவுத் தேதி சரியானதல்ல. |  | approved 2026-12-09 |
| `error.range.order` | The From date must not be after the To date. | தொடக்கத் தேதி முடிவுத் தேதிக்குப் பிறகு இருக்கக் கூடாது. |  | approved 2026-12-09 |
| `error.range.too_wide` | A date range can be at most 3 years. | தேதி வரம்பு அதிகபட்சம் 3 ஆண்டுகள் இருக்கலாம். | DR-3. | approved 2026-12-09 |

### T26 — Saved filters (milestone F2)

26 rows, **approved as written by the owner on 2026-12-09**. Each row reads "owner-approved, build pending" until the build adds its key to `en.json` and `ta.json`; that PR then changes only the status to `approved 2026-12-09`. The Tamil text is not edited. The saved filters reuse the approved words for Filter (G27), Category, Tag, Search, Save (G13), Name (G69), Delete (G11) and the terms G83 (சேமித்த வடிகட்டி) and G84 (தேதி வரம்பு). Category, tag and search values shown with a saved filter are stored data and stay as typed.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `ledger.saved_heading` | Saved filters | சேமித்த வடிகட்டிகள் | G83 plural. Heading of the list on the Ledger. | approved 2026-12-09 |
| `ledger.saved_empty` | No saved filters yet. Set a filter and use Save this filter. | சேமித்த வடிகட்டிகள் இன்னும் இல்லை. ஒரு வடிகட்டியை அமைத்து “இந்த வடிகட்டியைச் சேமி” என்பதைப் பயன்படுத்தவும். | Empty state. Quotes the button text. | approved 2026-12-09 |
| `ledger.saved_save` | Save this filter | இந்த வடிகட்டியைச் சேமி | Button. | approved 2026-12-09 |
| `ledger.saved_name_label` | Filter name | வடிகட்டியின் பெயர் | Label of the name field. | approved 2026-12-09 |
| `ledger.saved_period_label` | Period | காலம் | Label of the Period select. | approved 2026-12-09 |
| `ledger.saved_period_asis` | As shown above | மேலே காட்டியபடி | Default option of the Period select. | approved 2026-12-09 |
| `ledger.period_this_month` | This month | இந்த மாதம் | Same Tamil as `dashboard.month_heading`. | approved 2026-12-09 |
| `ledger.period_last_month` | Last month | கடந்த மாதம் |  | approved 2026-12-09 |
| `ledger.period_last_30` | Last 30 days | கடந்த 30 நாட்கள் |  | approved 2026-12-09 |
| `ledger.period_last_90` | Last 90 days | கடந்த 90 நாட்கள் |  | approved 2026-12-09 |
| `ledger.period_this_year` | This year | இந்த ஆண்டு |  | approved 2026-12-09 |
| `ledger.period_range_both` | {from} to {to} | {from} முதல் {to} வரை | Shown for a fixed range. The dates stay in YYYY-MM-DD. | approved 2026-12-09 |
| `ledger.period_range_from` | From {from} | {from} முதல் | A fixed range with no end. | approved 2026-12-09 |
| `ledger.period_range_to` | Up to {to} | {to} வரை | A fixed range with no start. | approved 2026-12-09 |
| `ledger.saved_apply` | Apply | பயன்படுத்து | Button. | approved 2026-12-09 |
| `ledger.saved_delete` | Delete | நீக்கு | Button. G11. | approved 2026-12-09 |
| `ledger.saved_apply_aria` | Apply {name} | {name} வடிகட்டியைப் பயன்படுத்து | aria-label; the visible text stays `ledger.saved_apply`. | approved 2026-12-09 |
| `ledger.saved_delete_aria` | Delete {name} | {name} வடிகட்டியை நீக்கு | aria-label; the visible text stays `ledger.saved_delete`. | approved 2026-12-09 |
| `ledger.saved_delete_confirm` | Delete the saved filter {name}? | {name} என்ற சேமித்த வடிகட்டியை நீக்கவா? | Question form, like `expense.delete_confirm`. No Undo. | approved 2026-12-09 |
| `ledger.saved_saved_status` | Filter saved: {name}. | வடிகட்டி சேமிக்கப்பட்டது: {name}. | Status after a save. | approved 2026-12-09 |
| `ledger.saved_deleted_status` | Filter deleted: {name}. | வடிகட்டி நீக்கப்பட்டது: {name}. | Status after a delete. | approved 2026-12-09 |
| `error.saved_filter.required` | Enter a name for the filter. | வடிகட்டிக்கு ஒரு பெயரை உள்ளிடவும். |  | approved 2026-12-09 |
| `error.saved_filter.too_long` | Use {max} characters or fewer. | {max} எழுத்துகளுக்குள் உள்ளிடவும். | Same text as `error.category_name.too_long`; the limit is 40 (SF-1). | approved 2026-12-09 |
| `error.saved_filter.duplicate` | A saved filter with this name already exists. | இந்தப் பெயரில் ஏற்கெனவே ஒரு சேமித்த வடிகட்டி உள்ளது. | The check ignores capitals. | approved 2026-12-09 |
| `error.saved_filter.limit` | You can keep up to 20 saved filters. Delete one first. | 20 சேமித்த வடிகட்டிகள் வரை வைத்திருக்கலாம். முதலில் ஒன்றை நீக்கவும். | SF-3. | approved 2026-12-09 |
| `error.saved_filter.invalid` | This filter name is not valid. | இந்த வடிகட்டிப் பெயர் சரியானதல்ல. | For a name with control characters. | approved 2026-12-09 |

### T27 — Undo a payment (milestone F3)

4 rows, **approved as written by the owner on 2026-12-09**. Each row reads "owner-approved, build pending" until the build adds its key to `en.json` and `ta.json`; that PR then changes only the status to `approved 2026-12-09`. The Tamil text is not edited. The failure case (a payment that can no longer be undone because the bill has moved) reuses `bills.stale`. The Undo uses G10 (செயல்தவிர்), Mark paid G78, Due date G75 and Trash (குப்பைத்தொட்டி). The expense moved to the Trash needs no new string.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `bills.undo_payment` | Undo payment | செலுத்தியதைச் செயல்தவிர் | Button on a payment row of the bill detail page. Follows `expense.undo_aria` (நீக்கியதைச் செயல்தவிர்): "undo what was paid". | approved 2026-12-09 |
| `bills.undo_payment_aria` | Undo payment: {amount}, {date} | செலுத்தியதைச் செயல்தவிர்: {amount}, {date} | aria-label; the visible text stays `bills.undo_payment`. `{amount}` and `{date}` are as shown on the row. | approved 2026-12-09 |
| `bills.undo_payment_confirm` | Undo the payment of {amount} on {date}? The expense moves to the Trash and the due date goes back to {due}. | {date} அன்று செலுத்திய {amount} தொகையைச் செயல்தவிர்க்கவா? செலவு குப்பைத்தொட்டிக்குச் செல்லும்; செலுத்த வேண்டிய தேதி {due} ஆகத் திரும்பும். | Confirmation, question form like `bills.skip_confirm`. The owner approved the verb form செயல்தவிர்க்கவா as written. | approved 2026-12-09 |
| `bills.undo_payment_status` | Payment undone: {name}. Due {date} again. | செலுத்தியது செயல்தவிர்க்கப்பட்டது: {name}. செலுத்த வேண்டிய தேதி மீண்டும் {date}. | Status after the undo. Same pattern as `bills.skipped_status`. | approved 2026-12-09 |

### T28 — Summary chart: Last 12 months (milestone F4)

3 rows, **approved as written by the owner on 2026-12-09**. Each row reads "owner-approved, build pending" until the build adds its key to `en.json` and `ta.json`; that PR then changes only the status to `approved 2026-12-09`. The Tamil text is not edited. The chart reuses `summary.month_label`, `summary.total_spent` and the month names `month.short.01` to `12`. The owner chose the trend chart only (decision 39); the category list on Summary is unchanged, so there is no category chart string.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `summary.trend_heading` | Last 12 months | கடந்த 12 மாதங்கள் | Heading of the trend chart. | approved 2026-12-09 |
| `summary.chart_trend_aria` | Bar chart of the total spent in each of the last 12 months, up to {month} | {month} வரையிலான கடந்த 12 மாதங்களில் ஒவ்வொரு மாதத்தின் மொத்தச் செலவு காட்டும் பட்டை வரைபடம் | aria-label of the chart. `{month}` is the label shown in the month stepper (for example "Dec 2026"). | approved 2026-12-09 |
| `summary.trend_table_caption` | Total spent by month | மாத வாரியாக மொத்தச் செலவு | Caption of the screen-reader table beside the chart. Its column headings reuse `summary.month_label` and `summary.total_spent`. | approved 2026-12-09 |

### T29 — Rebrand to Nidhi Seermai (decision 44, NS-041)

**Approved by the owner on 2026-12-11** (name and subtitle given in the Operator chat; merging this PR approves the 15 rows below, in which only the name changes). Each changed row stays as it is in its earlier batch until the NS-041 build, which edits it in place (English and Tamil to the text below, status to `approved 2026-12-11`) in the same PR that changes `en.json` and `ta.json`. The changed rows are written as a plain list because the register test allows one table row per key. The tagline `app.tagline` is unchanged.

New key:

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `app.subtitle` | Wealth Flow | செல்வ ஓட்டம் | Shown on the sign-in page between the app name and `app.tagline` (RB-2). செல்வம் = wealth. | approved 2026-12-11 |

Changed rows (Key, new English, new Tamil):

- `app.name` · Nidhi Seermai · நிதி சீர்மை
- `footer.version` · Nidhi Seermai {version} · நிதி சீர்மை {version}
- `login.title` · Sign in — Nidhi Seermai · உள்நுழை — நிதி சீர்மை
- `add.title` · Add — Nidhi Seermai · சேர் — நிதி சீர்மை
- `ledger.title` · Ledger — Nidhi Seermai · பதிவுகள் — நிதி சீர்மை
- `expense.edit_title` · Edit expense — Nidhi Seermai · செலவைத் திருத்து — நிதி சீர்மை
- `summary.title` · Summary — Nidhi Seermai · சுருக்கம் — நிதி சீர்மை
- `settings.title` · Settings — Nidhi Seermai · அமைப்புகள் — நிதி சீர்மை
- `trash.title` · Trash — Nidhi Seermai · குப்பைத்தொட்டி — நிதி சீர்மை
- `data.title` · Import / Export — Nidhi Seermai · இறக்குமதி / ஏற்றுமதி — நிதி சீர்மை
- `categories.title` · Categories — Nidhi Seermai · வகைகள் — நிதி சீர்மை
- `bills.title` · Bills — Nidhi Seermai · பில்கள் — நிதி சீர்மை
- `dashboard.title` · Dashboard — Nidhi Seermai · முகப்பு — நிதி சீர்மை
- `bills.detail_title` · {name} — Nidhi Seermai · {name} — நிதி சீர்மை
- `tags.title` · Tags — Nidhi Seermai · குறிச்சொற்கள் — நிதி சீர்மை

### T30 — App shell (decision 48, NS-047)

13 rows, **approved as written by the owner on 2026-12-13**. NS-047 added the keys to `en.json` and `ta.json` and changed only the status to `approved 2026-12-13`. The Tamil text was not edited. Terms: மெனு (menu, the common loanword; பட்டி was not chosen). The shell reuses the approved rows for the page links (`nav.dashboard`, `nav.add`, `nav.ledger`, `nav.bills`, `nav.summary`, `nav.categories`, `nav.tags`, `nav.data`, `nav.trash`), `nav.settings`, `nav.sign_out`, `nav.aria_label`, the theme rows (`settings.theme.legend`, `.auto`, `.light`, `.dark`) and `receipt.close`; the floating Add button uses `nav.add`. The key `nav.more` became unused and NS-047 removed it from `en.json` and `ta.json`; its row in the earlier batch stays here as history with the status `retired 2026-12-13 (NS-047)`.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `nav.group.overview` | Overview | கண்ணோட்டம் | Group heading above Dashboard (முகப்பு). | approved 2026-12-13 |
| `nav.group.money` | Money | பணம் | Group heading of Add, Ledger and Bills. | approved 2026-12-13 |
| `nav.group.insights` | Insights | புள்ளிவிவரங்கள் | Group heading of Summary. The alternative பார்வைகள் was not chosen. | approved 2026-12-13 |
| `nav.group.organise` | Organise | ஒழுங்கமைப்பு | Group heading of Categories and Tags. | approved 2026-12-13 |
| `nav.group.data` | Data | தரவு | Group heading of Import / Export and Trash. | approved 2026-12-13 |
| `nav.collapse` | Collapse menu | மெனுவைச் சுருக்கு | Toggle label and tooltip, full mode to icon mode. | approved 2026-12-13 |
| `nav.expand` | Expand menu | மெனுவை விரி | Toggle label and tooltip in icon mode. | approved 2026-12-13 |
| `nav.open` | Open menu | மெனுவைத் திற | Hamburger button on phones (under 768 px). | approved 2026-12-13 |
| `nav.close` | Close menu | மெனுவை மூடு | Close button of the slide-in column. | approved 2026-12-13 |
| `nav.skip` | Skip to content | உள்ளடக்கத்திற்குச் செல் | Skip link, read by screen readers. | approved 2026-12-13 |
| `nav.user` | Signed-in user | உள்நுழைந்த பயனர் | Accessible label of the user block in the column. | approved 2026-12-13 |
| `account.title` | Account | கணக்கு | Heading of the right-hand account panel. | retired 2026-12-18 (NS-091) |
| `account.open` | Account menu | கணக்கு மெனு | Accessible name of the avatar button. | retired 2026-12-18 (NS-091) |

### T31 — Ledger filters (decision 48, OOR-039)

19 rows, **approved as written by the owner on 2026-12-13**. The OOR-039 build added the 19 keys to `en.json` and `ta.json` and changed only the status of each row to `approved 2026-12-13`. The Tamil text was not edited. The Ledger reuses the approved rows for From and To (`ledger.filter_from`, `ledger.filter_to`), Filter (`ledger.filter_apply`), Category, Tag, Search and its placeholder, Load more, Export CSV, the empty message, the periods This month, Last month and This year (`ledger.period_*`), "{from} to {to}" (`ledger.period_range_both`), "Total this filter: {amount}", the saved-filter strings and the existing range errors. `ledger.filter_month`, `ledger.filter_range` and `ledger.range_hint` became unused (the Month select and the "month is ignored" hint went away) and were retired in the OOR-039 build in the way `nav.more` was retired in NS-047: the register row status is "retired 2026-12-13 (OOR-039)" and the key is deleted from `en.json` and `ta.json`.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `ledger.reset` | Reset | மீட்டமை | Button next to Filter. Goes back to the default range and clears the extra filters. | approved 2026-12-13 |
| `ledger.pick_2_months` | Last 2 months | கடந்த 2 மாதங்கள் | Quick-pick. Calendar months, in the style of கடந்த 30 நாட்கள். | approved 2026-12-13 |
| `ledger.pick_3_months` | Last 3 months | கடந்த 3 மாதங்கள் | Quick-pick. | approved 2026-12-13 |
| `ledger.pick_6_months` | Last 6 months | கடந்த 6 மாதங்கள் | Quick-pick. | approved 2026-12-13 |
| `ledger.picks_aria` | Quick date ranges | விரைவு தேதி வரம்புகள் | Label of the quick-pick group, for screen readers. | approved 2026-12-13 |
| `ledger.more_filters` | More filters | மேலும் வடிகட்டிகள் | The collapsed line when no extra filter is active. | approved 2026-12-13 |
| `ledger.more_filters_count` | More filters ({count}) | மேலும் வடிகட்டிகள் ({count}) | The same line when {count} extra filters are active. | approved 2026-12-13 |
| `ledger.saved_menu` | Saved | சேமித்தவை | Label of the Saved menu. The existing heading சேமித்த வடிகட்டிகள் stays inside it. | approved 2026-12-13 |
| `ledger.sort_label` | Sort by date | தேதிப்படி வரிசைப்படுத்து | Accessible label of the sort control. | approved 2026-12-13 |
| `ledger.sort_newest` | Newest first | புதியது முதலில் | Sort state and button text (default). | approved 2026-12-13 |
| `ledger.sort_oldest` | Oldest first | பழையது முதலில் | Sort state and button text. | approved 2026-12-13 |
| `ledger.sort_to_oldest_aria` | Sorted newest first. Switch to oldest first. | புதியது முதலில் வரிசைப்படுத்தப்பட்டுள்ளது. பழையது முதலில் என மாற்று. | Spoken state and action. | approved 2026-12-13 |
| `ledger.sort_to_newest_aria` | Sorted oldest first. Switch to newest first. | பழையது முதலில் வரிசைப்படுத்தப்பட்டுள்ளது. புதியது முதலில் என மாற்று. | Spoken state and action. | approved 2026-12-13 |
| `ledger.result_count` | {count} expenses | {count} செலவுகள் | Count in the result header. The UI says expenses, as `ledger.empty` does, not entries. | approved 2026-12-13 |
| `ledger.result_count_one` | 1 expense | 1 செலவு | Singular form. | approved 2026-12-13 |
| `ledger.search_chip` | Search: {q} | தேடல்: {q} | Chip for an active search text. | approved 2026-12-13 |
| `ledger.chip_remove_aria` | Remove filter: {name} | வடிகட்டியை நீக்கு: {name} | Accessible name of a chip's x link. Category and tag chips show just the name. | approved 2026-12-13 |
| `error.range.from_required` | Enter a From date. | தொடக்கத் தேதியை உள்ளிடவும். | Empty From. | approved 2026-12-13 |
| `error.range.to_required` | Enter a To date. | முடிவுத் தேதியை உள்ளிடவும். | Empty To. | approved 2026-12-13 |

### T32 — Projects (decision 49, v1.8.0)

66 rows, **approved as written by the owner on 2026-12-13**, with the new terms G86 (பட்ஜெட், Budget) and G87 (திறந்தது and மூடப்பட்டது for Open and Closed, மூடு and மீண்டும் திற for Close and Reopen). Each row reads "owner-approved, build pending" until the build adds its key to `en.json` and `ta.json`; that PR then changes only the status to `approved 2026-12-13`. The Tamil text is not edited. None of these keys is in `en.json` yet. The Projects pages reuse the approved rows for Total spent (`summary.total_spent`), spending by category (`summary.by_category`), Save, Cancel and the chip remove label (`ledger.chip_remove_aria`). Machine-drafted, not checked by a native speaker: read every row critically.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `nav.projects` | Projects | திட்டங்கள் | Nav link under Organise. | approved 2026-12-13 |
| `projects.title` | Projects — Nidhi Seermai | திட்டங்கள் — நிதி சீர்மை | Page title, same pattern as the other titles. | approved 2026-12-13 |
| `projects.heading` | Projects | திட்டங்கள் |  | approved 2026-12-13 |
| `projects.hint` | Projects group the expenses of one effort, such as a renovation or a wedding. An expense can be in one project. | திட்டங்கள் வீடு புதுப்பித்தல் அல்லது திருமணம் போன்ற ஒரு பணியின் செலவுகளைத் தொகுக்கின்றன. ஒரு செலவு ஒரு திட்டத்தில் மட்டுமே இருக்க முடியும். | PJ-7. பணி is used for "effort". | approved 2026-12-13 |
| `projects.add_heading` | New project | புதிய திட்டம் |  | approved 2026-12-13 |
| `projects.edit_heading` | Edit project | திட்டத்தைத் திருத்து |  | approved 2026-12-13 |
| `projects.name_label` | Project name | திட்டத்தின் பெயர் |  | approved 2026-12-13 |
| `projects.start_label` | Start date (optional) | தொடக்கத் தேதி (விருப்பமானது) | PJ-1. | approved 2026-12-13 |
| `projects.end_label` | End date (optional) | முடிவுத் தேதி (விருப்பமானது) | PJ-1. | approved 2026-12-13 |
| `projects.budget_label` | Budget (optional) | பட்ஜெட் (விருப்பமானது) | PJ-3, term G86. | approved 2026-12-13 |
| `projects.add_button` | Add | சேர் | Decision 8. | approved 2026-12-13 |
| `projects.list_heading` | Your projects | உங்கள் திட்டங்கள் |  | approved 2026-12-13 |
| `projects.col_name` | Name | பெயர் | Table column. | approved 2026-12-13 |
| `projects.col_status` | Status | நிலை | Table column. | approved 2026-12-13 |
| `projects.col_dates` | Dates | தேதிகள் | Table column. | approved 2026-12-13 |
| `projects.col_spent` | Spent | செலவானது | Table column. | approved 2026-12-13 |
| `projects.col_budget` | Budget | பட்ஜெட் | Table column, term G86. | approved 2026-12-13 |
| `projects.col_share` | Share | பங்கு | Column of spending by category on the detail page. | approved 2026-12-13 |
| `projects.empty` | No projects yet. Add one here. | இன்னும் திட்டங்கள் இல்லை. இங்கே ஒன்றைச் சேர்க்கவும். | Shown when the account has none. | approved 2026-12-13 |
| `projects.status_open` | Open | திறந்தது | Status, term G87. | approved 2026-12-13 |
| `projects.status_closed` | Closed | மூடப்பட்டது | Status, term G87. | approved 2026-12-13 |
| `projects.edit` | Edit | திருத்து | Button. | approved 2026-12-13 |
| `projects.close` | Close | மூடு | Button, term G87. | approved 2026-12-13 |
| `projects.reopen` | Reopen | மீண்டும் திற | Button, term G87. | approved 2026-12-13 |
| `projects.delete` | Delete | நீக்கு | Button. | approved 2026-12-13 |
| `projects.edit_aria` | Edit {name} | {name} திட்டத்தைத் திருத்து | aria-label on the Edit button of a project row. | approved 2026-12-13 |
| `projects.close_aria` | Close {name} | {name} திட்டத்தை மூடு | aria-label on the Close button. | approved 2026-12-13 |
| `projects.reopen_aria` | Reopen {name} | {name} திட்டத்தை மீண்டும் திற | aria-label on the Reopen button. | approved 2026-12-13 |
| `projects.delete_aria` | Delete {name} | {name} திட்டத்தை நீக்கு | aria-label on the Delete button. | approved 2026-12-13 |
| `projects.delete_confirm` | Delete the project {name}? | {name} திட்டத்தை நீக்கவா? | PJ-5. Confirmation dialog. | approved 2026-12-13 |
| `projects.added_status` | Added project: {name}. | திட்டம் சேர்க்கப்பட்டது: {name}. |  | approved 2026-12-13 |
| `projects.updated_status` | Updated project: {name}. | திட்டம் புதுப்பிக்கப்பட்டது: {name}. |  | approved 2026-12-13 |
| `projects.closed_status` | Closed project: {name}. | திட்டம் மூடப்பட்டது: {name}. |  | approved 2026-12-13 |
| `projects.reopened_status` | Reopened project: {name}. | திட்டம் மீண்டும் திறக்கப்பட்டது: {name}. |  | approved 2026-12-13 |
| `projects.deleted_status` | Deleted project: {name}. | திட்டம் நீக்கப்பட்டது: {name}. |  | approved 2026-12-13 |
| `projects.in_use_note` | Used by expenses or bills. Close it instead of deleting. | செலவுகள் அல்லது பில்களில் உள்ளது. நீக்குவதற்குப் பதிலாக மூடவும். | PJ-5. Shown on a row that cannot be deleted. | approved 2026-12-13 |
| `projects.progress_text` | {spent} of {budget} | {budget}-இல் {spent} | PJ-14. Text first, the bar is decoration. | approved 2026-12-13 |
| `projects.left_text` | {amount} left | {amount} மீதம் | PJ-14. | approved 2026-12-13 |
| `projects.over_text` | {amount} over budget | பட்ஜெட்டை விட {amount} அதிகம் | PJ-14. Over budget is stated in words, not colour alone. | approved 2026-12-13 |
| `projects.no_budget` | No budget set | பட்ஜெட் அமைக்கப்படவில்லை | PJ-3. | approved 2026-12-13 |
| `projects.progress_aria` | Budget used: {spent} of {budget} | பயன்படுத்திய பட்ஜெட்: {budget}-இல் {spent} | Accessible name of the progress bar. | approved 2026-12-13 |
| `projects.back` | Back to Projects | திட்டங்களுக்குத் திரும்பு | Link on the detail page, like `bills.back`. | approved 2026-12-13 |
| `projects.detail_title` | {name} — Nidhi Seermai | {name} — நிதி சீர்மை | Detail page title. | approved 2026-12-13 |
| `projects.detail_entries` | Entries: {n} | பதிவுகள்: {n} | Count card on the detail page. | approved 2026-12-13 |
| `projects.detail_latest` | Latest entries | சமீபத்திய பதிவுகள் | PJ-15. | approved 2026-12-13 |
| `projects.detail_view_all` | View all in the Ledger | அனைத்தையும் பதிவுகளில் பார் | PJ-15. | approved 2026-12-13 |
| `projects.detail_empty` | No expenses in this project yet. | இந்தத் திட்டத்தில் இன்னும் செலவுகள் இல்லை. |  | approved 2026-12-13 |
| `projects.dates_range` | {start} to {end} | {start} முதல் {end} வரை | Both dates set. | approved 2026-12-13 |
| `projects.dates_from` | From {start} | {start} முதல் | Only a start date. | approved 2026-12-13 |
| `projects.dates_until` | Until {end} | {end} வரை | Only an end date. | approved 2026-12-13 |
| `form.project_label` | Project | திட்டம் | Label of the Project select on Add and Edit, term G85. | approved 2026-12-14 |
| `form.project_none` | None | இல்லை | First option of the Project select. | approved 2026-12-14 |
| `form.project_closed_option` | {name} (closed) | {name} (மூடப்பட்டது) | PJ-8. An entry that keeps a closed project. | approved 2026-12-14 |
| `expense.project_aria` | Project: {name} | திட்டம்: {name} | aria-label on the project text of a row. | approved 2026-12-14 |
| `ledger.filter_project` | Project | திட்டம் | PJ-11. Label in More filters. | approved 2026-12-14 |
| `ledger.filter_project_all` | All | அனைத்தும் | PJ-11. | approved 2026-12-14 |
| `ledger.filter_project_none` | No project | திட்டம் இல்லை | PJ-11. | approved 2026-12-14 |
| `error.project_name.required` | Enter a project name. | திட்டத்தின் பெயரை உள்ளிடவும். |  | approved 2026-12-13 |
| `error.project_name.too_long` | Use {max} characters or fewer. | {max} எழுத்துகளுக்குள் உள்ளிடவும். | Limit 60 (PJ-1). | approved 2026-12-13 |
| `error.project_name.duplicate` | A project with this name already exists. | இந்தப் பெயரில் ஏற்கெனவே ஒரு திட்டம் உள்ளது. | The check ignores capitals. | approved 2026-12-13 |
| `error.project.invalid` | Choose a valid project. | சரியான திட்டத்தைத் தேர்ந்தெடுக்கவும். |  | approved 2026-12-14 |
| `error.project.closed` | That project is closed; choose an open project. | அந்தத் திட்டம் மூடப்பட்டுள்ளது; திறந்த திட்டத்தைத் தேர்ந்தெடுக்கவும். | PJ-8. | approved 2026-12-14 |
| `error.project.not_found` | That project was not found. | அந்தத் திட்டம் கிடைக்கவில்லை. | PJ-6. | approved 2026-12-13 |
| `error.project.dates_order` | The end date must be on or after the start date. | முடிவுத் தேதி தொடக்கத் தேதிக்கு முன் இருக்கக் கூடாது. | PJ-2. | approved 2026-12-13 |
| `error.project.budget_invalid` | Enter a budget greater than zero. | பூஜ்யத்தை விட அதிகமான பட்ஜெட்டை உள்ளிடவும். | PJ-3. | approved 2026-12-13 |
| `error.project.in_use` | {name} is used by expenses or bills, so it cannot be deleted. Close it instead. | {name} செலவுகள் அல்லது பில்களில் பயன்படுத்தப்படுவதால் நீக்க முடியாது. அதற்குப் பதிலாக மூடவும். | PJ-5. | approved 2026-12-13 |

### T33 — By tag on Summary and a bill's project (decision 49, v1.8.0)

11 rows, **approved as written by the owner on 2026-12-13**. Each row reads "owner-approved, build pending" until the build adds its key to `en.json` and `ta.json` (NS-057 for the Summary rows, NS-056 for the bill rows); that PR then changes only the status to `approved 2026-12-13`. The Tamil text is not edited. None of these keys is in `en.json` yet. The rows reuse the approved Project select label, None and closed option from T32 (`form.project_label`, `form.project_none`, `form.project_closed_option`) and the project errors (`error.project.*`). Machine-drafted, not checked by a native speaker: read every row critically.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `summary.by_tag` | By tag | குறிச்சொல் வாரியாக | Card heading. Same pattern as `summary.by_category`. | approved 2026-12-14 |
| `summary.by_tag_note` | An expense counts under each of its tags, so these rows do not add up to the month's total. | ஒரு செலவு அதன் ஒவ்வொரு குறிச்சொல்லின் கீழும் கணக்கிடப்படும், எனவே இந்த வரிசைகளின் கூட்டுத்தொகை மாதத்தின் மொத்தத்துக்குச் சமமாக இருக்காது. | TT-2. States that the card is not additive. | approved 2026-12-14 |
| `summary.by_tag_empty` | No tagged expenses in {month}. | {month}-இல் குறிச்சொற்கள் உள்ள செலவுகள் இல்லை. | Same pattern as `summary.empty`. | approved 2026-12-14 |
| `summary.by_tag_caption` | Spent by tag, {month} | {month}: குறிச்சொல் வாரியாகச் செலவு | Table caption for screen readers, like `summary.trend_table_caption`. | approved 2026-12-14 |
| `summary.by_tag_col_tag` | Tag | குறிச்சொல் | Column heading, term G82. | approved 2026-12-14 |
| `summary.by_tag_col_count` | Expenses | செலவுகள் | Column heading. | approved 2026-12-14 |
| `summary.by_tag_col_amount` | Amount | தொகை | Column heading. | approved 2026-12-14 |
| `summary.by_tag_link_aria` | View {tag} expenses in the Ledger | {tag} குறிச்சொல் உள்ள செலவுகளைப் பதிவுகளில் பார் | TT-3. aria-label of the row link; the visible text stays the tag name. | approved 2026-12-14 |
| `bills.project_label` | Project (optional) | திட்டம் (விருப்பமானது) | BP-1. Label of the Project select on the bill form. | approved 2026-12-14 |
| `bills.project_hint` | Mark paid fills this project into the expense form. | செலுத்தியதாகக் குறிக்கும்போது இந்தத் திட்டம் செலவுப் படிவத்தில் நிரப்பப்படும். | BP-1. Under the select. "Mark paid" follows `bills.mark_paid`. | approved 2026-12-14 |
| `bills.project_line` | Project: {name} | திட்டம்: {name} | BP-2. Visible line on a bill row and on the bill detail page. | approved 2026-12-14 |

### T34 — CSV import project column and the backup project count (decision 49, v1.8.0, NS-060)

9 new rows and 1 changed row, **approved as written by the owner on 2026-12-14**. Each row reads "owner-approved, build pending" until NS-060 adds its key to `en.json` and `ta.json`; that PR then changes only the status to `approved 2026-12-14`. The Tamil text is not edited. The changed row is written below as text, not as a table row, because the register test allows one row per key and compares each row with `en.json`; the NS-060 build edits `data.import.hint_columns` in place (English and Tamil to the text below, status stays `approved 2026-12-08` for the unchanged parts and the row is re-approved 2026-12-14) in the same PR that changes `en.json` and `ta.json`. `settings.backup.contents` is deliberately not changed (it names expenses, categories and tags only, and also omits bills and saved filters). Machine-drafted, not checked by a native speaker: read every row critically.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `data.import.hint_project` | Project (optional column): one project name per row, up to 60 characters. A project that does not exist yet is created, open, when you confirm the import. A closed project cannot be used. | திட்டம் (விருப்ப நெடுவரிசை): ஒரு வரிசைக்கு ஒரு திட்டத்தின் பெயர், 60 எழுத்துகளுக்குள். இதுவரை இல்லாத திட்டம் இறக்குமதியை உறுதிசெய்யும்போது திறந்த நிலையில் உருவாக்கப்படும். மூடப்பட்ட திட்டத்தைப் பயன்படுத்த முடியாது. | PJ-1 limit 60 and PJ-17. Same shape as `data.import.hint_tags`. | approved 2026-12-14 |
| `import.col.project` | Project | திட்டம் | Preview table column heading, term G85. | approved 2026-12-14 |
| `import.field.project` | Project | திட்டம் | Field name in file-level error messages, like `import.field.tags`. | approved 2026-12-14 |
| `import.row_error.project_too_long` | A project name is longer than 60 characters. | திட்டத்தின் பெயர் 60 எழுத்துகளுக்கு மேல் உள்ளது. | PJ-1. Same pattern as `import.row_error.tag_too_long`. | approved 2026-12-14 |
| `import.row_error.project_invalid` | A project name has a character that is not allowed. | திட்டத்தின் பெயரில் அனுமதிக்கப்படாத எழுத்து உள்ளது. | PJ-1 (no control characters). | approved 2026-12-14 |
| `import.row_error.project_closed` | This project is closed. | இந்தத் திட்டம் மூடப்பட்டுள்ளது. | PJ-8. Same pattern as `import.row_error.category_archived`. An import never reopens a project. | approved 2026-12-14 |
| `import.preview.new_projects` | New projects this import will create: {n} | இந்த இறக்குமதி உருவாக்கும் புதிய திட்டங்கள்: {n} | Same pattern as `import.preview.new_tags`. | approved 2026-12-14 |
| `import.result.projects_created` | Projects created: {n} | உருவாக்கப்பட்ட திட்டங்கள்: {n} | Same pattern as `import.result.tags_created`. | approved 2026-12-14 |
| `settings.backup.count_projects` | Projects: {n} | திட்டங்கள்: {n} | Settings backup counts list, like `settings.backup.count_tags`. Not built in NS-059 (no approved Tamil then); NS-060 adds it. | approved 2026-12-14 |

**Changed row** (text, not a table row):

1. Key `data.import.hint_columns`
   - English: Columns: date, amount, category, payment_method, note, tags, project. The first three are required. Other columns are ignored.
   - Tamil: நெடுவரிசைகள்: date, amount, category, payment_method, note, tags, project. முதல் மூன்று கட்டாயம். மற்ற நெடுவரிசைகள் புறக்கணிக்கப்படும்.
   - Only `, project` is added to the column list, in Latin like the other column names.

### T35 — Monthly budget per category (decision 50, v1.9.0, NS-062 and NS-063)

19 rows, **approved as written by the owner on 2026-12-15**. Each row reads "owner-approved, build pending" until the build adds its key; that PR then changes only the status to `approved 2026-12-15`. The Tamil text is not edited. None of these keys is in `en.json` yet. Where an approved Projects string already says the same thing, the Tamil is the same and the Note names it, so you can approve those at a glance. New words: none (பட்ஜெட் is G86, மாதாந்திர is in `bills.cashflow_monthly`).

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `categories.budget_label` | Monthly budget (optional) | மாதாந்திர பட்ஜெட் (விருப்பமானது) | CB-1. Label of the budget field beside the name in the add form. Pattern of `projects.budget_label`; மாதாந்திர is already approved in `bills.cashflow_monthly`. | approved 2026-12-15 |
| `categories.budget_hint` | Leave blank for no limit. It applies to every month. | வரம்பு வேண்டாம் எனில் காலியாக விடவும். இது ஒவ்வொரு மாதத்துக்கும் பொருந்தும். | CB-1, CB-2. Under the field. | approved 2026-12-15 |
| `categories.col_budget` | Monthly budget | மாதாந்திர பட்ஜெட் | CB-4. Column heading of the categories list. | approved 2026-12-15 |
| `categories.no_budget` | No budget set | பட்ஜெட் அமைக்கப்படவில்லை | CB-4. Same Tamil as `projects.no_budget`. | approved 2026-12-15 |
| `categories.edit` | Edit | திருத்து | CB-4. Row action that opens the inline edit (name and budget). Same Tamil as `expense.edit`. | approved 2026-12-15 |
| `categories.edit_aria` | Edit {name} | {name} வகையைத் திருத்து | CB-4. aria-label, pattern of `categories.rename_aria`. | approved 2026-12-15 |
| `categories.budget_edit_label` | Monthly budget for {name} | {name} வகையின் மாதாந்திர பட்ஜெட் | CB-4. Label of the budget field in the inline edit; a blank value clears it. | approved 2026-12-15 |
| `categories.budget_archived_note` | Restore this category to change its budget. | இதன் பட்ஜெட்டை மாற்ற, வகையை மீட்டெடுக்கவும். | CB-4. Shown on an archived row. மீட்டெடு follows `categories.unarchive`. | approved 2026-12-15 |
| `error.category.budget_invalid` | Enter a budget greater than zero, or leave it blank. | பூஜ்யத்தை விட அதிகமான பட்ஜெட்டை உள்ளிடவும், அல்லது காலியாக விடவும். | CB-1. Pattern of `error.project.budget_invalid`. | approved 2026-12-15 |
| `categories.budget_saved_status` | Budget for {name}: {amount} a month. | {name} வகையின் பட்ஜெட்: மாதத்துக்கு {amount}. | Status line after saving a budget. | approved 2026-12-15 |
| `categories.budget_cleared_status` | Budget removed for {name}. | {name} வகையின் பட்ஜெட் நீக்கப்பட்டது. | Status line after clearing a budget. | approved 2026-12-15 |
| `summary.budget_text` | {spent} of {budget} | {budget}-இல் {spent} | CB-5. Same Tamil as `projects.progress_text`. | approved 2026-12-15 |
| `summary.budget_left` | {amount} left | {amount} மீதம் | CB-5. Same Tamil as `projects.left_text`. | approved 2026-12-15 |
| `summary.budget_over` | {amount} over budget | பட்ஜெட்டை விட {amount} அதிகம் | CB-5, CB-7. Same Tamil as `projects.over_text`. Over budget is stated in words. | approved 2026-12-15 |
| `summary.budget_aria` | {category}: {spent} of {budget} | {category}: {budget}-இல் {spent} | CB-7. Accessible name of the progress bar; names the category and the figures. | approved 2026-12-15 |
| `dashboard.budget_heading` | Near or over budget | பட்ஜெட்டுக்கு அருகில் அல்லது மேல் | CB-6. Block heading in the This month card. | approved 2026-12-15 |
| `dashboard.budget_line` | {category}: {spent} of {budget} | {category}: {budget}-இல் {spent} | CB-6. One line per category. | approved 2026-12-15 |
| `dashboard.budget_line_over` | {category}: {amount} over budget | {category}: பட்ஜெட்டை விட {amount} அதிகம் | CB-6, CB-7. | approved 2026-12-15 |
| `dashboard.budget_link_aria` | View {category} expenses this month in the Ledger | இந்த மாதம் {category} செலவுகளைப் பதிவுகளில் பார் | CB-6. aria-label of the line's link; pattern of `summary.by_tag_link_aria`. | approved 2026-12-15 |

### T36 — By project, Open projects and the quick-add hint (decision 50, v1.9.0, NS-064 to NS-066)

15 new rows and 1 changed row, **approved as written by the owner on 2026-12-15** (status "owner-approved, build pending" until built). None of the new keys is in `en.json` yet.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `summary.by_project` | By project | திட்டம் வாரியாக | SP-1. Card heading. Pattern of `summary.by_tag`. | approved 2026-12-15 |
| `summary.by_project_note` | Each expense is in at most one project, so these rows add up to the month's total. | ஒரு செலவு அதிகபட்சம் ஒரு திட்டத்தில் மட்டுமே இருக்கும், எனவே இந்த வரிசைகளின் கூட்டுத்தொகை மாதத்தின் மொத்தத்துக்குச் சமம். | SP-2. The opposite of `summary.by_tag_note`: this card is additive. | approved 2026-12-15 |
| `summary.by_project_caption` | Spent by project, {month} | {month}: திட்டம் வாரியாகச் செலவு | SP-4. Table caption for screen readers. | approved 2026-12-15 |
| `summary.by_project_col_project` | Project | திட்டம் | Column heading, term G85. | approved 2026-12-15 |
| `summary.by_project_col_count` | Expenses | செலவுகள் | Column heading. | approved 2026-12-15 |
| `summary.by_project_col_amount` | Amount | தொகை | Column heading. | approved 2026-12-15 |
| `summary.by_project_none` | No project | திட்டம் இல்லை | SP-1. Last row. Same Tamil as `ledger.filter_project_none`. | approved 2026-12-15 |
| `summary.by_project_link_aria` | View project {name} | {name} திட்டத்தைப் பார் | SP-1. aria-label of the project name link. | approved 2026-12-15 |
| `summary.by_project_none_aria` | View expenses with no project in the Ledger | திட்டம் இல்லாத செலவுகளைப் பதிவுகளில் பார் | SP-1. aria-label of the No project link. | approved 2026-12-15 |
| `summary.by_project_total` | Month total: {amount} | மாத மொத்தம்: {amount} | SP-2. Shown once under the card. | approved 2026-12-15 |
| `dashboard.projects_heading` | Open projects | திறந்த திட்டங்கள் | DP-1. Card heading; திறந்த from G87. | approved 2026-12-15 |
| `dashboard.projects_view_all` | View all projects | அனைத்துத் திட்டங்களையும் பார் | DP-2. Pattern of `dashboard.view_all_bills`. | approved 2026-12-15 |
| `dashboard.projects_line` | {name}: {spent} of {budget} | {name}: {budget}-இல் {spent} | DP-2. A project with a budget. | approved 2026-12-15 |
| `dashboard.projects_line_over` | {name}: {amount} over budget | {name}: பட்ஜெட்டை விட {amount} அதிகம் | DP-2. | approved 2026-12-15 |
| `dashboard.projects_line_no_budget` | {name}: {spent} (No budget set) | {name}: {spent} (பட்ஜெட் அமைக்கப்படவில்லை) | DP-2. A project without a budget. | approved 2026-12-15 |

**Changed row** (text, not a table row, approved 2026-12-15):

1. Key `quickadd.hint`
   - English: Enter fills the form below. Tokens: #category ^date @payment +tag ~project
   - Tamil: Enter விசையை அழுத்தினால் கீழே உள்ள படிவம் நிரம்பும். குறியீடுகள்: #category ^date @payment +tag ~project
   - Only ` ~project` is added at the end, in Latin like the other tokens (the parser understands English only).
   - Built in NS-066.

### T37 — Duplicate an entry and a bill's default tags (decision 51, v1.9.0, NS-068 and NS-070)

6 rows, **approved as written by the owner on 2026-12-15** (status "owner-approved, build pending" until built). The Tags field on Mark paid (NS-069) needs no new string. None of these keys is in `en.json` yet. **Term G88** (approved 2026-12-15, now in the glossary table): Duplicate = **நகலெடு**; alternatives மீண்டும் சேர், ஒத்ததைச் சேர், நகலிடு, இரட்டிப்பாக்கு. நகல் is the everyday word for a copy and it says the original stays.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `expense.duplicate` | Duplicate | நகலெடு | DU-1. Ledger row action, new term G88. Sits beside `expense.edit` and `expense.delete`. | approved 2026-12-15 |
| `expense.duplicate_aria` | Duplicate {amount} {category}, {date} | {amount} {category}, {date} செலவை நகலெடு | DU-1. aria-label, pattern of `expense.edit_aria`. | approved 2026-12-15 |
| `add.duplicate_hint` | Copied from an earlier expense. Check the amount and the date, then save. | முந்தைய செலவிலிருந்து நகலெடுக்கப்பட்டது. தொகையையும் தேதியையும் சரிபார்த்துச் சேமிக்கவும். | DU-4. One line above the form when it was opened with Duplicate. | approved 2026-12-15 |
| `bills.tags_label` | Default tags (optional) | இயல்புநிலைக் குறிச்சொற்கள் (விருப்பமானவை) | BT-2. Label of the tags field on the bill form. இயல்புநிலை as in `categories.protected_note`. | approved 2026-12-15 |
| `bills.tags_hint` | Mark paid fills these tags into the expense form. | செலுத்தியதாகக் குறிக்கும்போது இந்தக் குறிச்சொற்கள் செலவுப் படிவத்தில் நிரப்பப்படும். | BT-2. Pattern of `bills.project_hint`. | approved 2026-12-15 |
| `bills.tags_line` | Tags: {names} | குறிச்சொற்கள்: {names} | BT-3. Visible line on the bill detail page. Same Tamil as `expense.tags_aria`. | approved 2026-12-15 |

### T38 — Form drafts (decision 52, v1.9.0, NS-071)

4 rows, **approved as written by the owner on 2026-12-16**. Each row reads "owner-approved, build pending" until NS-071 adds its key; that PR then changes only the status to `approved 2026-12-16`. The Tamil text is not edited. None of these keys is in `en.json` yet. No new term.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `form.draft_restored` | Your unsaved entry was restored. | சேமிக்கப்படாத உங்கள் பதிவு மீட்டெடுக்கப்பட்டது. | FD-5. Line above the form; மீட்டெடு as in `categories.unarchive`. | approved 2026-12-16 |
| `form.draft_clear` | Clear form | படிவத்தை அழி | FD-5. Button; அழி is the approved Clear (decision 8), படிவம் is G47. | approved 2026-12-16 |
| `form.draft_cleared_status` | Form cleared. | படிவம் அழிக்கப்பட்டது. | FD-6. Status line after Clear form or Esc. | approved 2026-12-16 |
| `form.draft_undo` | Undo | செயல்தவிர் | FD-6. Link in the status line; same Tamil as `expense.undo`. | approved 2026-12-16 |

### T39 — Tag delete confirmation with bills (decision 54, v1.10.0, NS-076)

2 rows, **approved as written by the owner on 2026-12-17**. Each row reads "owner-approved, build pending" until its build PR adds the key; that PR then changes only the status to `approved 2026-12-17`. The Tamil text is not edited. None of these keys is in `en.json` yet. Since v1.9.0 deleting a tag also removes it from every bill's default tags, but the confirmation names expenses only, and it appears only when the tag has expenses (`tags.html` guards `hx-confirm` with the expense count). NS-076 keeps `tags.delete_confirm` exactly as it is (a tag on expenses only) and chooses between three texts: expenses only, bills only, both. A tag with neither is deleted with no confirmation, as today. பில் (bill) is the approved term in `nav.bills` and `bills.delete_confirm`; இயல்புநிலை as in T37. No new term.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `tags.delete_confirm_bills` | Delete {name}? It will be removed from the default tags of {b} bill(s). | {name} குறிச்சொல்லை நீக்கவா? இது {b} பில்களின் இயல்புநிலைக் குறிச்சொற்களிலிருந்து நீக்கப்படும். | NS-076. Shown when the tag is on no expense but is a default tag of {b} bills. Same shape as `tags.delete_confirm`. | approved 2026-12-17 |
| `tags.delete_confirm_both` | Delete {name}? It will be removed from {n} expense(s) and from the default tags of {b} bill(s). | {name} குறிச்சொல்லை நீக்கவா? இது {n} செலவுகளிலிருந்தும், {b} பில்களின் இயல்புநிலைக் குறிச்சொற்களிலிருந்தும் நீக்கப்படும். | NS-076. Shown when the tag is on {n} expenses and on {b} bills. | approved 2026-12-17 |

### T40 — Amount filter and the year in the Ledger day heading (decision 54, v1.10.0, NS-080 and NS-083)

7 rows (6 new and 1 changed), **approved as written by the owner on 2026-12-17**. None of the new keys is in `en.json` yet. No new term. The amount filter reuses the approved amount errors (`error.amount.empty`, `.zero`, `.negative`, `.invalid_char` and the rest) for a value that is not an amount; only the "Min is more than Max" message is new. Both fields use the word தொகை (G16, Amount). அதிகபட்சம் (at most) is the word `error.amount.too_large` and `error.range.too_wide` already use. Chips and the result line show the amount through the same money formatting as the list, so `{amount}`, `{min}` and `{max}` arrive already formatted with ₹.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `ledger.filter_amount_min` | Min amount | குறைந்தபட்சத் தொகை | AM-1. Label of the first amount field in the Ledger filter. Alternatives: குறைந்த தொகை, தொகை (குறைந்தது). | approved 2026-12-17 |
| `ledger.filter_amount_max` | Max amount | அதிகபட்சத் தொகை | AM-1. Label of the second amount field. | approved 2026-12-17 |
| `ledger.amount_chip_min` | Amount at least {amount} | தொகை குறைந்தது {amount} | AM-4. Removable chip when only Min is set. Remove label reuses `ledger.chip_remove_aria`. | approved 2026-12-17 |
| `ledger.amount_chip_max` | Amount at most {amount} | தொகை அதிகபட்சம் {amount} | AM-4. Chip when only Max is set. Alternative: தொகை {amount} வரை (up to). | approved 2026-12-17 |
| `ledger.amount_chip_range` | Amount {min} to {max} | தொகை {min} முதல் {max} வரை | AM-4. Chip when both are set; pattern of `ledger.period_range_both`. | approved 2026-12-17 |
| `error.amount_filter.min_over_max` | Min amount cannot be more than Max amount. | குறைந்தபட்சத் தொகை அதிகபட்சத் தொகையை விட அதிகமாக இருக்கக்கூடாது. | AM-3. Shown beside the Min field. Pattern of `error.amount.negative` (இருக்கக்கூடாது). | approved 2026-12-17 |
| `date.heading` (changed) | {weekday} {day} {month} {year} | {weekday} {day} {month} {year} | YR-1, YR-2. Ledger day heading, for example "Sat 10 Jan 2026". Adds `{year}`; the order of the other three parts is unchanged and the year follows the month as in `date.month_year`. Previous text: `{weekday} {day} {month}` in both languages. | approved 2026-12-17 |

### T41 — Summary date range, scaled budgets and the range chart (decision 54, v1.10.0, NS-085 and NS-086)

23 rows, **approved as written by the owner on 2026-12-17**. Each row reads "owner-approved, build pending" until its build PR (NS-085 or NS-086) adds the key; that PR then changes only the status to `approved 2026-12-17`. The Tamil text is not edited. None of these keys is in `en.json` yet. The Summary range reuses these approved strings and adds no row for them: From and To (`ledger.filter_from`, `ledger.filter_to`), This month and Last month (`ledger.period_this_month`, `ledger.period_last_month`), Last 3 months (`ledger.pick_3_months`), the quick-range group name (`ledger.picks_aria`), Period (`ledger.saved_period_label`), `{from} to {to}` (`ledger.period_range_both`), every range error (`error.range.from_required`, `to_required`, `from_invalid`, `to_invalid`, `order`, `too_wide`), the budget words (`summary.budget_left`, `summary.budget_over`) and the table captions that take a period (`summary.by_tag_caption`, `summary.by_project_caption`, which receive the period text in `{month}`). Rows for the one-calendar-month view are unchanged: the one-month wording stays and the new rows below are used only for other periods (and for budgets over 2 or more months).

**Term G89** (approved as written on 2026-12-17, now in the glossary table): Financial year (April to March) = **நிதியாண்டு**. Alternatives: நிதி ஆண்டு (two words), வரவு செலவு ஆண்டு. நிதியாண்டு is the single word used in Tamil government and press writing for "2025-26 நிதியாண்டு", and it keeps the label short on a phone. ஆண்டு (year) is already approved in `ledger.period_this_year`.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `summary.period_last_12` | Last 12 months | கடந்த 12 மாதங்கள் | SR-1. Preset chip. Same Tamil as the approved `summary.trend_heading`. | approved 2026-12-17 |
| `summary.period_this_fy` | This financial year | இந்த நிதியாண்டு | SR-1. Preset chip, 1 April to 31 March. Uses the proposed term G89. Pattern of `ledger.period_this_year` (இந்த ஆண்டு). | approved 2026-12-17 |
| `summary.period_last_fy` | Last financial year | கடந்த நிதியாண்டு | SR-1. Preset chip. Pattern of `ledger.period_last_month` (கடந்த மாதம்). | approved 2026-12-17 |
| `summary.period_custom` | Custom | தனிப்பயன் | SR-1. Preset chip that shows the From and To fields. Alternative: தனிப்பயன் வரம்பு (custom range, with G84). | approved 2026-12-17 |
| `summary.range_apply` | Show | காட்டு | SR-1. Button beside the From and To fields. From, To and the other presets reuse approved strings. | retired 2026-12-18 (NS-098) |
| `summary.empty_range` | No expenses in this period. | இந்தக் காலத்தில் செலவுகள் இல்லை. | SR-2. Empty state for a range that is not one calendar month. The one-month text `summary.empty` stays. காலம் as in `ledger.saved_period_label`. | approved 2026-12-17 |
| `summary.by_tag_empty_range` | No tagged expenses in this period. | இந்தக் காலத்தில் குறிச்சொற்கள் உள்ள செலவுகள் இல்லை. | SR-2. Pattern of `summary.by_tag_empty`. | approved 2026-12-17 |
| `summary.by_tag_note_range` | An expense counts under each of its tags, so these rows do not add up to the period's total. | ஒரு செலவு அதன் ஒவ்வொரு குறிச்சொல்லின் கீழும் கணக்கிடப்படும், எனவே இந்த வரிசைகளின் கூட்டுத்தொகை இந்தக் காலத்தின் மொத்தத்துக்குச் சமமாக இருக்காது. | SR-2. Same as `summary.by_tag_note` with the period in place of the month. | approved 2026-12-17 |
| `summary.by_project_note_range` | Each expense is in at most one project, so these rows add up to the period's total. | ஒரு செலவு அதிகபட்சம் ஒரு திட்டத்தில் மட்டுமே இருக்கும், எனவே இந்த வரிசைகளின் கூட்டுத்தொகை இந்தக் காலத்தின் மொத்தத்துக்குச் சமம். | SR-2. Same as `summary.by_project_note` with the period in place of the month. | approved 2026-12-17 |
| `summary.by_project_total_range` | Period total: {amount} | காலத்தின் மொத்தம்: {amount} | SR-2. Pattern of `summary.by_project_total` (மாத மொத்தம்). | approved 2026-12-17 |
| `summary.budget_text_months` | {spent} of {budget} (budget for {n} months) | {budget}-இல் {spent} ({n} மாதங்களுக்கான பட்ஜெட்) | SR-5. Budget line when the period touches 2 or more months; the one-month text `summary.budget_text` stays. `summary.budget_left` and `summary.budget_over` are reused. | approved 2026-12-17 |
| `summary.budget_aria_months` | {category}: {spent} of {budget}, budget for {n} months | {category}: {budget}-இல் {spent}, {n} மாதங்களுக்கான பட்ஜெட் | SR-5. Accessible name of the budget bar for 2 or more months; pattern of `summary.budget_aria`. | approved 2026-12-17 |
| `summary.budget_range_note` | Budgets are monthly. For a longer period each budget is multiplied by the number of months the period touches, and a partly covered month counts as a whole month. | பட்ஜெட்டுகள் மாதாந்திரமானவை. நீண்ட காலத்துக்கு, அந்தக் காலம் தொடும் மாதங்களின் எண்ணிக்கையால் ஒவ்வொரு பட்ஜெட்டும் பெருக்கப்படும்; ஓரளவு மட்டும் உள்ளடங்கிய மாதமும் முழு மாதமாகக் கணக்கிடப்படும். | SR-5. One line under the By category budget lines when the period touches 2 or more months. | approved 2026-12-17 |
| `summary.trend_heading_month` | By month | மாத வாரியாக | SR-7. Chart heading when bars are months. Same form as the approved caption `summary.trend_table_caption` (மாத வாரியாக). | approved 2026-12-17 |
| `summary.trend_heading_week` | By week | வார வாரியாக | SR-7. Chart heading when bars are weeks (Monday to Sunday, PROPOSED). | approved 2026-12-17 |
| `summary.trend_heading_day` | By day | நாள் வாரியாக | SR-7. Chart heading when bars are days. | approved 2026-12-17 |
| `summary.chart_aria_month` | Bar chart of the total spent in each month, {from} to {to} | {from} முதல் {to} வரை ஒவ்வொரு மாதத்தின் மொத்தச் செலவு காட்டும் பட்டை வரைபடம் | SR-7. Accessible name of the chart; `{from}` and `{to}` are long dates, as in `ledger.period_range_both`. Pattern of `summary.chart_trend_aria`. | approved 2026-12-17 |
| `summary.chart_aria_week` | Bar chart of the total spent in each week, {from} to {to} | {from} முதல் {to} வரை ஒவ்வொரு வாரத்தின் மொத்தச் செலவு காட்டும் பட்டை வரைபடம் | SR-7. Same, bars are weeks. | approved 2026-12-17 |
| `summary.chart_aria_day` | Bar chart of the total spent on each day, {from} to {to} | {from} முதல் {to} வரை ஒவ்வொரு நாளின் மொத்தச் செலவு காட்டும் பட்டை வரைபடம் | SR-7. Same, bars are days. | approved 2026-12-17 |
| `summary.trend_table_caption_week` | Total spent by week | வார வாரியாக மொத்தச் செலவு | SR-7. Caption of the visually hidden chart table; month version `summary.trend_table_caption` stays. | approved 2026-12-17 |
| `summary.trend_table_caption_day` | Total spent by day | நாள் வாரியாக மொத்தச் செலவு | SR-7. Same, days. | approved 2026-12-17 |
| `summary.col_week` | Week | வாரம் | SR-7. First column heading of the hidden chart table for weeks; for months `summary.month_label` is reused. | approved 2026-12-17 |
| `summary.col_day` | Day | நாள் | SR-7. First column heading of the hidden chart table for days. | approved 2026-12-17 |

### T42 — Your name on Settings (decision 60, v1.11.0, NS-092)

5 rows, **approved as written by the owner on 2026-12-18**. Each row reads "owner-approved, build pending" until its build PR (NS-092) adds the key; that PR then changes only the status to `approved 2026-12-18`. The Tamil text is not edited. None of these keys is in `en.json` yet. The theme icons, the Settings link and Sign out reuse approved strings (`settings.theme.auto`, `settings.theme.light`, `settings.theme.dark`, `settings.theme.legend`, `nav.settings`, `nav.sign_out`, `form.save`) and add no row. NS-091 retires `account.open` and `account.title` (the Account panel goes away) and marks their rows `retired` in this register in the same PR, as NS-051 did for `footer.signed_in_as` (the rows stay; the register test accepts a retired row without a key). Approve the whole batch as written, or list the keys to change.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `settings.name.heading` | Your name | உங்கள் பெயர் | CF-9. Heading of the new Settings card. Pattern of `settings.language.heading` (மொழி); பெயர் is the approved G69. | approved 2026-12-18 |
| `settings.name.label` | Full name | முழுப் பெயர் | CF-9. Label of the text field. Pattern of `projects.name_label` (திட்டத்தின் பெயர்). | approved 2026-12-18 |
| `settings.name.hint` | Shown above the menu. Leave it empty to show your email. | மெனுவுக்கு மேலே காட்டப்படும். காலியாக விட்டால் உங்கள் மின்னஞ்சல் காட்டப்படும். | CF-9, CF-10. Hint under the field. மெனு is the approved word in `nav.open`; மின்னஞ்சல் is the approved `login.email`. | approved 2026-12-18 |
| `settings.name.saved` | Name saved. | பெயர் சேமிக்கப்பட்டது. | CF-10. Status line after a save (`role="status"`). | approved 2026-12-18 |
| `error.user_name.too_long` | Use {max} characters or fewer. | {max} எழுத்துகளுக்குள் உள்ளிடவும். | CF-10. Same text as the approved `error.category_name.too_long`; {max} is 60. | approved 2026-12-18 |

### T43 — Delete permanently on the Trash card (decision 61, v1.11.0, NS-094)

4 new rows and 1 changed English row, **approved as written by the owner on 2026-12-18**. Each new row reads "owner-approved, build pending" until its build PR (NS-094) adds the key; that PR then changes only the status to `approved 2026-12-18`. The Tamil text is not edited. None of these keys is in `en.json` yet. The four-row card (NS-093) adds no string. The changed row is `trash.retention_note`: its English changes to "Items stay here until you delete them permanently." and its approved Tamil, நிரந்தரமாக நீக்கப்படும் வரை செலவுகள் இங்கே வைக்கப்படும்., stays as it is, because it already says "until permanently deleted". Its register row is not edited now; NS-094 changes the English in `en.json` and in the register together, and the status stays approved. Approve the whole batch as written, or list the keys to change.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `trash.purge` | Delete permanently | நிரந்தரமாக நீக்கு | TP-1. Button text. நிரந்தரமாக நீக்கு is the wording already used in the approved `trash.retention_note`; நீக்கு is the approved `expense.delete`. | approved 2026-12-18 |
| `trash.purge_aria` | Delete {amount} {category}, {date} permanently | {amount} {category}, {date} செலவை நிரந்தரமாக நீக்கு | TP-1. Accessible name of the button. Pattern of `trash.restore_aria` and `expense.delete_aria`. | approved 2026-12-18 |
| `trash.purge_confirm` | Delete {amount} {category}, {date} permanently? It cannot be restored. | {amount} {category}, {date} செலவை நிரந்தரமாக நீக்கவா? இதை மீட்டெடுக்க முடியாது. | TP-2. Text of the in-app confirmation. Question form of `expense.delete_confirm` (இந்தச் செலவை நீக்கவா?); மீட்டெடு is the approved `trash.restore`. | approved 2026-12-18 |
| `trash.purged_status` | Deleted permanently: {amount} {category}. | நிரந்தரமாக நீக்கப்பட்டது: {amount} {category}. | TP-5. Status line after the card is removed. Pattern of `trash.restored_status` and `expense.deleted_status`. | approved 2026-12-18 |

### T44 — The Summary range form (decision 63, v1.11.0, NS-098)

1 row, **approved as written by the owner on 2026-12-18**. The row reads "owner-approved, build pending" until its build PR (NS-098) adds the key; that PR then changes only the status to `approved 2026-12-18`. The Tamil text is not edited. The key is not in `en.json` yet. The dropdown's accessible name reuses the approved `ledger.saved_period_label` (Period, காலம்); Filter, Reset, From, To, the presets and Custom are approved already. NS-098 also retires `summary.range_apply` ("Show"); its row becomes `retired` in that PR. Approve as written, or give the Tamil to change.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `summary.applied_heading` | Applied filter | பயன்படுத்தப்பட்ட வடிகட்டி | SF-6. Heading of the results section, above the line that states the applied range. வடிகட்டி is the approved term in `ledger.filter_apply` (வடிகட்டு) and G83; பயன்படுத்து is the approved `ledger.saved_apply` (Apply). | approved 2026-12-18 |

### T45 — The calculator with a tape (decision 64 and 69, v1.12.0, NS-115)

14 rows and one term, **approved as written by the owner on 2026-12-20** for v1.12.0 (spec decisions 64 and 69). Each row reads "owner-approved, build pending" until its build PR (NS-115) adds the key; that PR then changes only the status to `approved 2026-12-20`. The Tamil text is not edited. None of these keys is in `en.json` yet. NS-100 (the engine and route) adds no string. The error texts for a negative, zero or too large result and for a note that gets too long reuse the approved `error.amount.negative`, `error.amount.zero`, `error.amount.too_large` and `error.note.too_long`, so they are not in this batch.

**Term G90 (Calculator): கணிப்பான், approved 2026-12-20.** It is the word used in Tamil school books and government writing for a calculator, and it is short. Alternatives considered and not chosen: கால்குலேட்டர், கணக்கி and கணிப்பி. It is now in the glossary table below.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `calc.open` | Open calculator | கணிப்பானைத் திற | CA-2. Accessible name and tooltip of the icon button in the amount field. Uses the proposed G90; திற is the approved word in `projects.reopen` (மீண்டும் திற). | approved 2026-12-20 |
| `calc.title` | Calculator | கணிப்பான் | CA-3. Heading of the dialog. The proposed G90. | approved 2026-12-20 |
| `calc.input_label` | Calculation | கணக்கீடு | CA-15. Accessible name of the text input. | approved 2026-12-20 |
| `calc.equals` | Calculate | கணக்கிடு | CA-15. Button text next to the input (the same job as pressing Enter). Bare imperative, as the other buttons. | approved 2026-12-20 |
| `calc.use` | Use in amount | தொகையாகப் பயன்படுத்து | CA-16. Button text. தொகை is the approved `form.amount`; பயன்படுத்து is the approved `ledger.saved_apply` (Apply). | approved 2026-12-20 |
| `calc.add_working` | Add the calculation to the note | கணக்கீட்டைக் குறிப்பில் சேர் | CA-17. Label of the tick box. குறிப்பு is the approved `form.note`; சேர் is the approved word for Add. | approved 2026-12-20 |
| `calc.close` | Close | மூடு | CA-3. Button text. Same Tamil as the approved `receipt.close`. | approved 2026-12-20 |
| `calc.clear` | Clear | அழி | CA-15. Button text that empties the tape. Same Tamil as the approved `form.clear`. | approved 2026-12-20 |
| `calc.tape_label` | Earlier calculations | முந்தைய கணக்கீடுகள் | CA-15. Accessible name of the list of tape lines. | approved 2026-12-20 |
| `calc.hint` | Use + - * / ( ) and %. ans is the previous result. | + - * / ( ) மற்றும் % ஆகியவற்றைப் பயன்படுத்தவும். ans என்பது முந்தைய முடிவு. | CA-15. One hint line under the input. The signs and `ans` stay as typed on the keyboard; polite imperative as in the other hints. | approved 2026-12-20 |
| `calc.error.syntax` | Check the calculation. | கணக்கீட்டைச் சரிபார்க்கவும். | CA-10. Error line on the tape. சரிபார் is the approved word in `quickadd` and `form.check_this`. | approved 2026-12-20 |
| `calc.error.divide_zero` | Cannot divide by zero. | பூஜ்யத்தால் வகுக்க முடியாது. | CA-10. Error line on the tape. பூஜ்யம் is the approved word in `error.amount.zero`. | approved 2026-12-20 |
| `calc.error.too_large` | The result is too large. | முடிவு மிகப் பெரியது. | CA-10. Error line on the tape when any step passes the amount maximum. | approved 2026-12-20 |
| `calc.used_status` | Amount set to {amount}. | தொகை {amount} ஆக அமைக்கப்பட்டது. | CA-16. Status line read aloud after Use in amount. Pattern of the other status lines. | approved 2026-12-20 |

### T48 — The Change password card (decision 68 and 70, v1.13.0, NS-114)

11 rows, **proposed for the owner's approval**; NS-114 is not briefed until they are approved. The rows read "proposed, awaiting owner approval" and none of the keys is in `en.json` yet. The rate-limit message on a wrong current password reuses the approved `login.error_rate_limited`. Approve the whole batch as written, or list the keys to change.

**Words new to the register (please look at these first):** `தற்போதைய` (current), `மீண்டும் உள்நுழையவும்` (sign in again, the polite form of the approved `உள்நுழை`, G07) and `மாற்று` as a button verb (it appears only inside two approved sort hints as "switch"). Alternatives considered for current: நடப்பு (more formal), இப்போதைய (spoken). The pattern `…தவறானது` for a wrong value is the approved `login.error_invalid`.

| Key | English | Tamil | Note | Status |
|-----|---------|-------|------|--------|
| `settings.password.heading` | Change password | கடவுச்சொல்லை மாற்று | BN-19. Card heading above Language, after Your name. கடவுச்சொல் is the approved G41. | proposed, awaiting owner approval |
| `settings.password.current` | Current password | தற்போதைய கடவுச்சொல் | BN-19a. Label of the first field. | proposed, awaiting owner approval |
| `settings.password.new` | New password | புதிய கடவுச்சொல் | BN-19a. Label of the second field. புதிய is used in `categories.add_heading`. | proposed, awaiting owner approval |
| `settings.password.confirm` | New password again | புதிய கடவுச்சொல் மீண்டும் | BN-19a. Label of the third field. | proposed, awaiting owner approval |
| `settings.password.hint` | At least 8 characters. After the change you sign in again. | குறைந்தது 8 எழுத்துகள். மாற்றிய பிறகு மீண்டும் உள்நுழைய வேண்டும். | BN-19a and BN-19b. One hint line under the fields. குறைந்தது is the approved `ledger.amount_chip_min`. | proposed, awaiting owner approval |
| `settings.password.submit` | Change password | கடவுச்சொல்லை மாற்று | BN-19. Button text. The same as the heading, as a bare imperative like the other buttons. | proposed, awaiting owner approval |
| `settings.password.done` | Password changed. Sign in with your new password. | கடவுச்சொல் மாற்றப்பட்டது. புதிய கடவுச்சொல்லுடன் உள்நுழையவும். | BN-19b. Notice on the sign-in page after a change. The first sentence follows `settings.name.saved`. | proposed, awaiting owner approval |
| `error.password.current_wrong` | The current password is not correct. | தற்போதைய கடவுச்சொல் தவறானது. | BN-19a. Error under the first field. Follows `login.error_invalid`. | proposed, awaiting owner approval |
| `error.password.too_short` | Use at least {min} characters. | குறைந்தது {min} எழுத்துகளை உள்ளிடவும். | BN-19a. Error under the second field. Pattern of `error.user_name.too_long`. | proposed, awaiting owner approval |
| `error.password.too_long` | Use {max} characters or fewer. | {max} எழுத்துகளுக்குள் உள்ளிடவும். | BN-19a. Same Tamil as the approved `error.user_name.too_long`. | proposed, awaiting owner approval |
| `error.password.mismatch` | The two new passwords do not match. | இரண்டு புதிய கடவுச்சொற்களும் பொருந்தவில்லை. | BN-19a. Error under the third field. | proposed, awaiting owner approval |

## Coverage

| Batch | Rows | Drafted | Approved |
|-------|------|---------|----------|
| T1 | 31 | 31 | 31 |
| T2 | 55 | 55 | 55 |
| T3 | 40 | 40 | 40 |
| T4 | 14 | 14 | 14 |
| T5 | 22 | 22 | 22 |
| T6 | 45 | 45 | 45 |
| T7 | 23 | 23 | 23 |
| T8 | 2 | 2 | 2 |
| T9 | 27 | 27 | 27 |
| T10 | 1 | 1 | 1 |
| T11 | 15 | 15 | 15 |
| T12 | 39 | 39 | 39 |
| T13 | 10 | 10 | 10 |
| T14 | 1 | 1 | 1 |
| T15 | 4 | 4 | 4 |
| T16 | 3 | 3 | 3 |
| T17 | 8 | 8 | 8 |
| T18 | 7 | 7 | 7 |
| T19 | 3 | 3 | 3 |
| T20 | 4 | 4 | 4 |
| T21 | 30 | 30 | 30 |
| T22 | 2 | 2 | 2 |
| T23 | 0 new (1 changed row) | 1 | 1 |
| T24 | 9 new (2 changed rows) | 11 | 11 |
| T25 | 8 | 8 | 8 |
| T26 | 26 | 26 | 26 |
| T27 | 4 | 4 | 4 |
| T28 | 3 | 3 | 3 |
| T29 | 1 new (15 changed rows) | 16 | 16 |
| T30 | 13 | 13 | 13 |
| T31 | 19 | 19 | 19 |
| T32 | 66 | 66 | 66 |
| T33 | 11 | 11 | 11 |
| T34 | 9 new (1 changed row) | 10 | 10 |
| T35 | 19 | 19 | 19 |
| T36 | 15 new (1 changed row) | 16 | 16 |
| T37 | 6 | 6 | 6 |
| T38 | 4 | 4 | 4 |
| T39 | 2 | 2 | 2 |
| T40 | 6 new (1 changed row) | 7 | 7 |
| T41 | 23 | 23 | 23 |
| T42 | 5 | 5 | 5 |
| T43 | 4 new (1 changed row) | 5 | 5 |
| T44 | 1 | 1 | 1 |
| T45 | 14 | 14 | 14 |
| T48 | 11 | 11 | 0 |
| **Total** | **665** | **665** | **654** |

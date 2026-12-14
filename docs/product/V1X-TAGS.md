[↑ Back to Docs Index](../README.md)

# Oorangadi v1.4.0 — Tags (requirements, draft)

> Status: **approved by the owner on 2026-12-08 as proposed** (spec decision 37; first labelled v1.3.0, relabelled v1.4.0 by decision 38). Items marked **PROPOSED** are the Operator's defaults, approved as written. Origin: spec decision 12 (tags deferred to V1.1), decision 17, and the "Projects (jobs) as a grouping" idea in `docs/process/backlog.md`. The V1 spec and `V1X-RECURRING-BILLS.md` stay authoritative for everything not changed here.

## 1. Goal

Group expenses by purpose across categories (a trip, a project, "reimbursable"), and find them again from the Ledger. A category says what was bought; a tag says what it was for.

## 2. Non-goals

- No totals by tag on Summary or the Dashboard. An entry with two tags would count twice, so a by-tag total is not additive. Revisit when a real need appears. *(Superseded by spec decision 49, NS-057: Summary gains a By tag card labelled as non-additive. Only this sentence changes.)*
- No saved filters (separate item; it needs a date range in the Ledger first, see the backlog).
- No tag colours, icons, nesting or ordering. No tags on recurring bills, and Mark paid adds none.
- No change to money handling, accounts or the Trash rules.

## 3. Functional requirements

### 3.1 Tags and entries

- **TG-1 (MUST)** A tag has a name and belongs to an account. The name is trimmed, 1 to 30 characters, may not contain `;`, `,` or control characters, and is unique per account ignoring capitals (the same Unicode fold as category names, `foldName`).
- **TG-2 (MUST)** An expense has 0 to 5 tags (**PROPOSED** limit). Duplicate names on one entry collapse to one. Every tag on an entry must belong to the entry's account; the ledger service verifies it, so no other account's tag can be linked.
- **TG-3 (MUST, PROPOSED)** Tags are created **on the fly**: the Add and Edit forms have one text field, "Tags", with names separated by commas and suggestions from the account's existing tags. Unknown names are created when the entry is saved, in the same database transaction as the entry. If anything fails, no tag and no entry is written. Validation errors (too long, too many, bad character) show next to the field and keep what was typed.
- **TG-4 (MUST)** Rows show their tags as plain text chips (not colour alone) on the Ledger, the Add page's Recent list, the Trash and the Dashboard's Recent card. Chips are read-only.
- **TG-5 (MUST)** The Trash keeps an entry's tags. Restoring the entry restores them. Deleting a tag (3.3) removes it from trashed entries too, so a restore never brings back a deleted tag.

### 3.2 Finding entries

- **TG-6 (MUST)** The Ledger has a Tag filter (one tag, chosen from the account's tags, plus "All") that combines with the month, category and note search. "Total this filter" and the page's Export CSV link follow it, as they do for category.
- **TG-7 (MUST)** The tag filter works with the Ledger's keyset paging and Load more, and counts only non-deleted entries.

### 3.3 Managing tags

- **TG-8 (MUST)** A **Tags** page under More lists the account's tags with the number of non-deleted expenses that use each, and offers add, rename and delete. Rename keeps the uniqueness rule; entries follow the new name. Delete asks for confirmation that states the count ("Delete {name}? It will be removed from {n} expenses.") and removes the tag from every entry; the entries themselves are unchanged. There is no Undo for a tag delete (**PROPOSED**; tags carry no money), so the confirmation is the safeguard. *Changed in v1.6.0 by decision 44 (OOR-037): a tag with 0 expenses is deleted without a confirmation.*
- **TG-9 (MUST)** Every tag query and write is scoped by `account`. A tag id from another account returns the not-found message.

### 3.4 Quick add

- **TG-10 (MUST, PROPOSED)** The rules parser accepts `+tag` tokens (up to 5) beside `#category ^date @payment`: `250 taxi +office +trip`. A tag token starts with a letter, so `+500` is not a tag. The parser only proposes: it returns the tag names, matched ignoring capitals to existing tags so the stored spelling is reused. The pre-filled form shows them in the Tags field. Nothing is created until the owner presses Save. Tags never mark a field as "check this". With `AI_MODE=none` the parser is off, as today.

### 3.5 Data portability

- **TG-11 (SHOULD, PROPOSED)** CSV export gains an optional sixth column `tags` (names joined by `; `). The import accepts the existing five-column file unchanged and, when the sixth column is present, reads it with the same rules; the preview shows the tags and unknown tags are created when the owner confirms the import. Bad tags reject that row with a row error, like other fields.
- **TG-12 (MUST)** The backup zip becomes **format 3**: a new `tags.csv` (`id,name,created`) and two columns appended last to `ledger_entries.csv` (`tags`, names joined by `; `, and `tag_ids`, ids joined by `; `), so the first five columns the CSV import reads stay unchanged. The manifest counts gain `tags`. Zips made before this are format 1 or 2 and have no tags. `docs/process/backup-restore.md` and decision 33's description are updated.

## 4. Pages

| Route | Page | Status |
|---|---|---|
| `/tags` | **Tags** (More menu): list with counts, add | v1.4.0, new |
| `/tags/{id}/rename`, `POST /tags/{id}` | rename (inline, like Categories) | v1.4.0, new |
| `POST /tags/{id}/delete` | delete with confirmation | v1.4.0, new |
| `/ledger?tag=<id>` | Ledger tag filter | v1.4.0, changed |
| `/add`, `/ledger` edit | Tags field | v1.4.0, changed |

The nav does not change (Tags sits in More). The icon set is at its 20-icon cap (`UI-DESIGN.md` section 2.1): a Tags icon needs the owner to raise the cap to 21 (**PROPOSED**: Lucide `tags`, distinct from the Categories `tag` icon).

## 5. Data model (proposed)

- New collection `tags`: `account` (relation, required), `name` (text, required), `created`. Uniqueness is checked in the service with `foldName`, as for categories, and indexed on `(account, name)`.
- New field on `ledger_entries`: `tags`, a relation to `tags`, multiple, `maxSelect` 5, no cascade delete. PocketBase stores a multiple relation as a JSON array (confirmed in the PocketBase v0.40.6 source: `JSON DEFAULT '[]' NOT NULL`). The by-tag query is `EXISTS (SELECT 1 FROM json_each(le.tags) WHERE value = {:tag})`; milestone G1 starts with a test that proves it on a real database and with the Trash and keyset paging.
- API rules mirror `ledger_entries`: owner account only.
- Money is untouched: no new money path, no floats.

## 6. Other requirements

- **Tamil:** every new string is drafted by the Operator and approved by the owner as written. The one new glossary term is **Tag**. The owner decides glossary terms one at a time with a comparison table, so I will propose it on its own before any batch (candidates to compare: குறிச்சொல், லேபிள், அடையாளம்). Batches follow the milestones (about 35 strings for the Tags page, form, chips, filter and errors; about 10 for quick add, CSV and backup messages).
- **Accessibility:** chips are text; the Tags field has a label; each Tags page button names its row (the `aria-label` pattern of batches T15 to T17); the delete confirmation names the count.
- **Smoke plan:** each PR adds its rows to `docs/process/smoke-test.md`.
- **Seed:** `just try-seed` adds tags to the invented data in the CSV and backup milestone.
- **Spec:** the route list, the backup description (decision 33) and a new decision 37 are updated by the docs PR that approves this document.

## 7. Milestones (proposed; one item = one branch = one PR)

| Id | Item | Depends on |
|---|---|---|
| G0a | This document approved (2026-12-08); spec decision 37 | owner |
| G0b | The glossary term "Tag" (approved 2026-12-08: G82 குறிச்சொல்) and the Tamil batch for G2 (T21, 30 rows) approved on 2026-12-08 | owner |
| G1 | `tags` collection and `ledger_entries.tags` migration; ledger service for tags (create on the fly, rename, delete, counts) and for entry validation; `ListFilter` tag filter and the by-tag query; tests (account isolation, Trash, paging, uniqueness, 5-tag limit); no UI | G0a |
| G2 | Tags page; Tags field on Add and Edit; chips on the row lists; icon; strings | G1, G0b |
| G3 | Ledger tag filter, Total and Export link follow it; strings | G2 |
| G4 | Quick add `+tag` token; strings | G2 |
| G5 | CSV export and import tags column; backup format 3; seed; smoke rows; docs | G3 |
| G6 | `v1.4.0` release (the steps in `docs/process/release.md`); the owner tags | G3, G4, G5 |

G3 and G4 touch different files and can build in parallel after G2; the other steps are in order. Each milestone that adds strings waits for its Tamil batch to be approved.

## 8. Decisions (owner, 2026-12-08)

The draft was approved as proposed, so every PROPOSED default stands: tags are created on the fly (TG-3); the quick-add token is `+tag` (TG-10); no totals by tag (section 2); 5 tags per entry and 30 characters per name (TG-1, TG-2); a tag delete has no Undo, only the confirmation with the count (TG-8); CSV export and import carry tags in v1.4.0 (TG-11); the icon cap rises from 20 to 21 for a Tags icon (section 4); the release is `v1.4.0`, after `v1.3.0` (the receipts and CSS base release, decisions 38 and 39). The owner did not state what tags are mainly for (question 1 of the draft); that does not change the design, and the seed data will use trips and projects. Recorded as spec decision 37. G0b is complete when the glossary term "Tag" and the Tamil batch for G2 are approved; G2 waits for it, G1 does not.

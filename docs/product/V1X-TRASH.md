[↑ Back to Docs Index](../README.md)

# Nidhi Seermai — The Trash card and Delete permanently (v1.11.0, in planning)

**Status:** requirements for `v1.11.0`, with the account controls in `V1X-COLUMN-FOOTER.md`. Owner request 2026-12-18 (a screenshot of the Trash page and a four-row card), answered one question at a time: build the new card first and the Delete permanently button after it; the button is labelled **Delete permanently**, not "Purge"; there is **no Empty trash** button; and the note at the top of the page is reworded. Recorded as spec decision 61 in `V1-REQUIREMENTS.md`.

## 1. Why

Today a Trash card has the category and amount on the first row, then one row that holds the details on the left and the Restore button on the right, then the tags. A long note squeezes the button. The owner wants a fixed four-row card with the actions on their own row, Delete permanently at the left and Restore at the right. The app has no way to delete one trashed entry for good: the only purge is the command `nidhi-seermai purge-trash --older-than 30d` (`FR-S3`, README). The button is a new capability, so it has its own requirements and its own PR.

## 2. Items

| Id | Item | Depends on |
|---|---|---|
| NS-093 | The four-row Trash card (TC-1 to TC-6); no new string | S0 |
| T43 | Tamil batch for Delete permanently (4 new rows, 1 changed English row) | S0 |
| NS-094 | Delete permanently on each card (TP-1 to TP-9) | NS-093, T43 |

NS-093 and NS-094 both edit `trash_row.html`, `app.css` and the smoke plan, and NS-094 also adds strings, so they merge one at a time, NS-093 first. Both also merge after NS-091, which is already in flight and edits `app.css`, `en.json`, `ta.json` and the smoke plan.

## 3. Requirements

**The card (NS-093)**

- **TC-1 (MUST)** A Trash card has four rows, top to bottom:
  1. the category at the left and the amount at the right;
  2. the details, muted: the entry date, the note, the payment method and "Deleted {date}", exactly the text shown today;
  3. the project and tags, only when the entry has any, in the existing labels component (`expense_labels`), unchanged;
  4. the actions: **Restore** at the right end. (NS-094 adds **Delete permanently** at the left end.)
- **TC-2 (MUST)** The actions row never shares a line with the details, so a long note wraps inside row 2 and never pushes a button. On a phone (under 480 px) the buttons are laid out as equal halves of the row, each at least 44 px high; with one button (before NS-094) it is full width on a phone and right-aligned from 480 px up.
- **TC-3 (MUST)** The same row markup is used by the page, by Load more and by the htmx swaps, so a restored card, the empty state and the status line (`trash.restored_status`) behave as today. Nothing else on the page changes.
- **TC-4 (MUST)** The Restore button keeps its visible text `trash.restore` and its accessible name `trash.restore_aria`. Reading order matches the visual order: Delete permanently first, then Restore, once NS-094 lands.
- **TC-5 (MUST)** The Ledger rows keep their layout. Only the Trash card changes in this release.
- **TC-6 (MUST)** The card is checked at 1280 px, 768 px and 390 px, in English and Tamil, in light and dark, with a long note, with a long note and several tags, and with no tags; no sideways scroll.

**Delete permanently (NS-094)**

- **TP-1 (MUST)** Each Trash card has a button **Delete permanently** at the left end of row 4, in the quiet style (`secondary outline btn-compact`, the same as Restore), with the existing delete icon. No new icon. The danger colour is not used on the button; it appears only in the confirmation.
- **TP-2 (MUST)** Pressing it opens the in-app confirmation dialog (`hx-confirm`, as every other delete) with the text "Delete {amount} {category}, {date} permanently? It cannot be restored." (`trash.purge_confirm`). Cancel does nothing.
- **TP-3 (MUST)** Confirming sends `POST /trash/{id}/purge`. The handler takes the account from the session, never from the request. A new service method `PurgeEntry(ctx, accountID, id)` deletes the record only when it belongs to that account and is already in the trash (`deleted_at` set); otherwise it returns `ErrNotFound` and the page answers 404, as Restore does for an unknown id. It runs in one transaction.
- **TP-4 (MUST)** What goes with the entry: the record, its receipt file (PocketBase removes it with the record) and its tag links. What does not change: the recurring bill it paid (the bill relation is not cascading, and a bill's history lists only entries that are not deleted), the project, the category and every other entry.
- **TP-5 (MUST)** The htmx response removes the card, writes the status "Deleted permanently: {amount} {category}." (`trash.purged_status`) into `#trash-status` (`role="status"`), and shows the empty state when it was the last card, as Restore does. Without JavaScript the form posts and redirects to `/trash`. There is no undo.
- **TP-6 (MUST)** The note at the top of the page is reworded to "Items stay here until you delete them permanently." (`trash.retention_note`; the approved Tamil is unchanged).
- **TP-7 (MUST)** The command `purge-trash` and its README text are unchanged. A purged entry leaves the backup counts and the trash count; a backup taken before the purge still contains it.
- **TP-8 (MUST)** Tests: the service method (own trashed entry is deleted with its receipt and tag links; an entry that is not in the trash, another account's entry and an unknown id all return not found and change nothing); the handler (en and ta, htmx and plain post, last-card empty state); the cross-account security test set from NS-067 gains the new route; the bill a purged payment belonged to is unchanged.
- **TP-9 (NOT NOW)** An **Empty trash** button, selecting several cards, purging from the Ledger and an undo window are not in this release (owner decision 2026-12-18).

## 4. Tamil

Batch **T43** in `TAMIL-APPROVAL.md`: four new rows (`trash.purge`, `trash.purge_aria`, `trash.purge_confirm`, `trash.purged_status`) and one changed English row (`trash.retention_note`, Tamil unchanged because the approved Tamil already says "until permanently deleted"). The owner approved T43 as written on 2026-12-18; NS-094 is briefed after NS-093 merges. NS-093 adds no string.

## 5. Smoke rows (reserved)

NS-093: 551 to 553 (the four rows with and without tags; a long note at 390 px; Restore still works). NS-094: 554 to 557 (the button and the confirmation; confirm and cancel; the last card; another account cannot reach it). Rows are added by the build PRs.

[↑ Back to Docs Index](../README.md)

# Oorangadi v1.3.0 — Receipts and the CSS base (requirements, draft)

> Status: **approved by the owner on 2026-12-08 as proposed** (spec decisions 38 and 39). Items marked **PROPOSED** are the Operator's defaults, approved as written. Origin: the owner's request of 2026-12-08: show a receipt in a modal instead of a new tab, make downscaling of receipt photos a must, and move from Pico CSS to Blades. The owner accepted the Operator's suggestion: downscale and the modal first, on the current Pico, then the CSS swap as its own PR. This document is spec decisions 38 (receipts) and 39 (CSS base), and **tags moved from `v1.3.0` to `v1.4.0`** (decision 37, `V1X-TAGS.md`). The V1 spec stays authoritative for everything not changed here; this document changes decision 25 (EXIF kept as uploaded) and the 5 MB line in FR-A3.

## 1. Goal

A phone photo of a receipt is usually 3 to 8 MB and today is refused above 5 MB. Make photos upload without the owner resizing them, keep storage small and private, and let the owner look at a receipt without leaving the page. Replace the unmaintained CSS base with a maintained one without changing how the app looks or works.

## 2. Non-goals

- No OCR, no receipts on bills, no zoom, pan or gallery, no multiple receipts per expense.
- No bulk recompression of receipts already stored (they stay as uploaded).
- No HEIC, HEIF or AVIF conversion (pure Go cannot decode them; see RC-1).
- No resizing in the browser in this release (a later option for upload bandwidth; the server stays the authority).
- The CSS swap changes the base file only. No new Blades components, no compact mode, no markup changes.

## 3. Requirements

### 3.1 Receipt downscale (R1, OOR-018)

- **RC-1 (MUST, PROPOSED)** Image uploads of type JPEG, PNG, WebP or GIF are accepted up to **25 MiB** and then processed (RC-2). PDF, HEIC, HEIF and AVIF keep the existing **5 MiB** limit and are stored as uploaded. The type is still decided from the file content, never from the name or declared type.
- **RC-2 (MUST, PROPOSED)** An accepted image is processed by deterministic server code, offline: read its size with `image.DecodeConfig` and refuse it before decoding when it has more than **40 million pixels** or a side over 20000 px; decode it; apply the EXIF orientation of a JPEG; flatten transparency on white; take the first frame of a GIF; if the longer side is over **2000 px**, scale it down to 2000 px (never up) with a high-quality filter, keeping the aspect ratio; encode as **JPEG at quality 85**. Every new image receipt is therefore a JPEG of at most 2000 px with no EXIF, stored as `receipt_<random>.jpg`.
- **RC-3 (MUST)** The stored file must still be at most 5 MiB (the PocketBase field limit stays). If the encoded JPEG is larger, encode once more at quality 75; if it is still larger the upload is refused with the too-large message.
- **RC-4 (MUST)** A file that cannot be decoded is refused with the existing "choose a photo or PDF" error, nothing is stored, and on an edit the old receipt is kept (existing behaviour).
- **RC-5 (MUST)** New image receipts carry no EXIF, so no GPS position is stored. This replaces the "EXIF kept as uploaded" part of decision 25.
- **RC-6 (MUST)** The request body cap for create and update rises from 6 MiB to 26 MiB (25 MiB file plus form fields). Large file parts still spill to temp files above 1 MiB. Every other route keeps its cap.
- **RC-7 (MUST)** Messages: the receipt hint says photos are resized automatically and gives both limits; the too-large message takes the limit as a placeholder (25 MB for photos, 5 MB for the rest); a new message covers a photo with too many pixels. All text goes through the Tamil register.
- **RC-8 (MUST)** No network call and no cgo. `golang.org/x/image` (WebP decoding and scaling) becomes a direct dependency. `github.com/disintegration/imaging` is **not** used, so the TIFF decoder behind the open Dependabot alert stays unreachable.
- **RC-9 (MUST)** The backup zip and the export carry the stored JPEG; manifest sizes and checksums describe the stored bytes. Receipts stored before this release are unchanged.

### 3.2 Receipt viewer modal (R2, OOR-019)

- **RV-1 (MUST)** The Receipt link on an expense row (Ledger, Add page Recent list) and the "view receipt" link in the edit form open a **modal dialog** on the same page. The links no longer use `target="_blank"`. Without JavaScript they still work as plain links to the receipt (same tab).
- **RV-2 (MUST)** `GET /expenses/{id}/receipt/view` returns the dialog as an htmx fragment, with the same account scoping and not-found rules as `GET /expenses/{id}/receipt` (another account's expense, a trashed expense or an expense without a receipt returns the not-found message) and `Cache-Control: private, no-store`. The dialog shows the heading "Receipt" with the expense (amount, category, date), the image as an `<img>` (or a PDF as an `<iframe>` of the receipt route, which already allows same-origin framing), and a footer with **Open in a new tab** and **Download** (`?download=1`).
- **RV-3 (MUST)** The dialog opens with `showModal()`: focus moves into it, the page behind is inert, Escape closes it, a click outside the box closes it, and a visible Close button closes it. Focus returns to the link that opened it. The page does not scroll while it is open (Pico's `.modal-is-open`). On close the dialog is removed from the page, so opening it again fetches again.
- **RV-4 (MUST)** At most about 40 lines of JavaScript in `app.js`; no new vendored file; the CSP stays `script-src 'self'; style-src 'self'`, so sizing comes from classes in `app.css` (the image fits the box, at most 70% of the viewport height; the PDF frame is 70% of the viewport height).
- **RV-5 (MUST)** Accessibility: the dialog is labelled by its heading, the image has alt text naming the expense, the frame has a title, and every control works from the keyboard. VoiceOver rows go into the smoke plan.
- **RV-6 (MUST)** The footer links are always present, because Safari on an iPhone shows only the first page of a PDF in a frame (as far as the Operator knows) and HEIC, HEIF and AVIF images show only in Safari.
- **RV-7** Trash rows and the Dashboard keep showing no receipt link (unchanged).
- **RV-8 (MUST)** About five new strings (close, open in a new tab, download, the dialog heading with the expense, the image alt text), in Tamil batch T20.

### 3.3 CSS base: Pico 2.1.1 to Blades (R3 spike, R4 swap, OOR-020)

Facts checked on 2026-12-08 (blades.dev, the GitHub repository and jsDelivr): Blades is a direct, MIT-licensed fork of Pico with the same `--pico-*` variables, version 3.1.4; it keeps the classic `<details class="dropdown">` that the More menu uses; it ships several files, including `pico.min.css` (72 KB, the Pico core fork), `pico.canonical.min.css` (81 KB) and `blades.min.css` (78 KB, with added components). Its Pico core already defines colours with `light-dark()`, and its default primary colour is blue, not our jade.

- **CB-1 (MUST)** A **spike first** (no merge): in a scratch directory outside the repo, compare the candidate files with our vendored `pico.min.css` (jade theme, v2.1.1) and report: sizes; how variables are defined; whether `light-dark()` or `@layer` appear; which selectors that `app.css` overrides (the nav, `details.dropdown`, buttons, tables, forms, dialogs) changed; and before and after screenshots of ten pages in light and dark at 1280 px and 390 px. The owner then picks the file. The Operator's expectation is the Pico core fork (`pico.min.css`), as the smallest change.
- **CB-2 (MUST)** The swap replaces the one vendored file and its link in `layout.html`. Templates are not changed: no new classes, no new components. Our jade palette moves into `app.css` (about a dozen `--pico-primary*` values for light and dark), loaded after the framework and unlayered, as now.
- **CB-3 (MUST)** Vendored, never a CDN: the file under `internal/web/static/`, a `BLADES-LICENSE` file next to `PICO-LICENSE` (the fork keeps Pico's copyright), a `VENDOR.md` row with the version, licence, source URL and SHA-256, and the "Upstream status" notes updated.
- **CB-4 (MUST)** Browser support is checked, not assumed: the owner's devices (Chrome on macOS, Safari on iPad and iPhone) must render the visual pass below correctly. If a device cannot, the swap stops and is reported. The minimum browser versions are written into `docs/product/UI-DESIGN.md`.
- **CB-5 (MUST)** Acceptance is a visual pass by the owner: the core smoke set plus the Bills and Dashboard rows, in English, Tamil and bilingual, at 1280 px and 390 px, in light and dark. Passing tests are not a substitute.
- **CB-6 (MUST)** The PR is revert-safe: one file and the CSS edits, no data change, and `git revert` restores Pico.

## 4. Pages and routes

| Route | Change | Release |
|---|---|---|
| `GET /expenses/{id}/receipt/view` | new: the receipt dialog fragment | v1.3.0 |
| `POST /expenses`, `POST /expenses/{id}` | larger body cap and server-side image processing | v1.3.0 |
| Ledger, Add (Recent), edit form | the receipt link opens the dialog | v1.3.0 |
| every page | new base CSS file | v1.3.0 |

## 5. Data

No migration. The `receipt` field keeps its 5 MiB maximum, because the limit applies to the processed file. The `ledger_entries` schema, the backup format and the CSV format do not change.

## 6. Other requirements

- **Tamil:** two batches, drafted by the Operator and approved by the owner as written before each build: **T19** (downscale: the changed hint and too-large message, the new pixel-count message) and **T20** (the modal strings, RV-8). No new glossary terms are expected (ரசீது, பதிவிறக்கு and the others exist).
- **Tests:** images are generated in the tests (no real receipts); cover the limits, orientation, transparency, GIF, decode failure, the pixel cap, the 5 MiB result limit, EXIF removal, the unchanged PDF and HEIC rules, and the dialog route's scoping and fragment for an image and a PDF.
- **Smoke plan and seed:** each PR adds its rows; the seed needs no change (it cannot upload files).
- **Spec:** the 5 MB lines in FR-A3 and the data model, decision 25, the route list and a note on the CSS base are updated by the docs PR that approves this document.
- **Agents' tooling:** the spike's screenshots use a scratch directory outside the repo, with pnpm and the cached Playwright browsers, and the directory is removed afterwards (`AGENTS.md`, Tooling).

## 7. Milestones (one item = one branch = one PR)

| Id | Item | Depends on |
|---|---|---|
| R0 | This document approved (2026-12-08); spec decisions 38 and 39; tags relabelled `v1.4.0`; Tamil batch T19 still to approve | owner |
| R1 | OOR-018: receipt downscale (RC-1 to RC-9) with tests, the changed strings, smoke rows | R0 |
| R2 | OOR-019: receipt viewer modal (RV-1 to RV-8), Tamil batch T20 approved first | R1 (shared i18n and register files) |
| R3 | OOR-020 spike: the CSS comparison report (CB-1); no merge; can run beside R1 and R2 | R0 |
| R4 | OOR-020: the CSS swap (CB-2 to CB-6) | R2, R3, owner picks the file |
| R5 | `v1.3.0` release (the steps in `docs/process/release.md`); the owner tags | R1, R2, R4 |

If the owner prefers to release downscale and the modal first and the CSS swap later, R5 splits into `v1.3.0` (R1, R2) and `v1.3.1` or `v1.4.0` for the swap; the swap changes no behaviour, so that is a free choice.

## 8. Decisions (owner, 2026-12-08)

The draft was approved as proposed, so every PROPOSED default stands: 25 MiB upload, 2000 px long edge, JPEG quality 85, always re-encode to JPEG (RC-1 to RC-3); a 40 million pixel cap (RC-2); a frame for PDFs plus the always-visible "Open in a new tab" and "Download" links (RV-2, RV-6); the Blades file is chosen after the spike, the Operator expecting the Pico core fork (CB-1); one `v1.3.0` for all three items, with the option in section 7 to split the swap off; tags move to `v1.4.0`. Recorded as spec decisions 38 and 39.

**Strings.** The existing keys `form.receipt_hint` and `error.receipt.too_large` stay approved and in use until the downscale build. That build adds the new keys of batch T19 (`form.receipt_hint_resize`, `error.receipt.over_max`, `error.receipt.pixels`), switches the templates and code to them, removes the two old keys from `en.json` and `ta.json`, and changes the two old register rows to status `retired`. A key is never given new English in place, because the register guard compares each key's English with `en.json`.

**CSS file chosen (owner, 2026-12-08, after the R3 spike).** The Pico core fork `pico.min.css` from `@sveti/blades@3.1.4`: 71,584 bytes, SHA-256 `b73c43f4864c539f530abe0083b510dd4bccf15bee758a3fa4dc8bb64aef89a9`, MIT. The other two candidates were rejected: `pico.canonical.min.css` is Pico 2.1.1 recompiled with no gain, and `blades.min.css` adds components and CSS features the app does not use. The file uses `light-dark()`, so the browser floor rises (CB-4): **Safari 17.5 (iPhone, iPad, Mac) and Chrome 123**, from Safari 15.4. The owner confirmed that both of their devices run iOS 17.5 or newer; a device older than that must stay on the previous release. The swap needs two changes in `app.css`: the jade palette (11 values for light and dark) and `margin: 0` on `.app-header nav details.dropdown`. The `--pico-card-sectionning-background-color` typo in `app.css` is not fixed in the swap, because fixing it would give the rupee prefix a background it does not have today; it is a backlog item.

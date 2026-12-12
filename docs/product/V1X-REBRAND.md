[↑ Back to Docs Index](../README.md)

# Nidhi Seermai v1.6.0 — Rebrand and minor fixes (requirements)

> Path: `docs/product/V1X-REBRAND.md` · Last verified: 2026-12-11
>
> Status: **owner decisions of 2026-12-11** (spec decision 44), given one at a time in the Operator chat. Items marked **PROPOSED** are the Operator's defaults; the owner approves them by merging this docs PR or names the ones to change.

## 1. Goal

Rename this app from Oorangadi to **Nidhi Seermai** (Wealth Flow), inside the app, in the code and on the iMac deploy, so the Oorangadi name, the awning logo, `svc:oorangadi` and `~/prod-home/oorangadi` are free for the new shop repository (decision 43). Ship a few small fixes from the owner's first days on prod in the same release, `v1.6.0`.

## 2. Non-goals

- No UI or UX redesign. The screens, layout and navigation stay as in `v1.5.0`; the redesign is `v1.7.0` with its own requirements doc.
- No data change: no migration, no change to money handling, no change to the backup format (it stays format 4).
- No change to history: release notes, past spec decisions, completed build-plan rows and past Tamil decisions keep the name Oorangadi (audit record).
- No new just recipe names.

## 3. Owner decisions (2026-12-11)

| # | Decision |
|---|---|
| 1 | v1.6.0 = rebrand plus minor fixes, in the order of section 6; v1.7.0 = UI/UX redesign |
| 2 | Tamil name **நிதி சீர்மை** (two words, matching the English name) |
| 3 | New item ids use `NS-`, continuing the numbers from **NS-041**; OOR-034 to OOR-040 keep their ids |
| 4 | Logo direction **A, rising chevrons**: three white chevrons pointing up on the Parchment accent `#bf5333`, rounded square, the lowest chevron lighter |
| 4b | The sign-in page shows the subtitle **Wealth Flow** under the app name, then the current tagline; the manifest `description` is "Wealth Flow. Every rupee, in its place." |
| 4c | Tamil subtitle **செல்வ ஓட்டம்** |
| 5 | The iMac deploy is renamed in v1.6.0: app home, backups and logs folders, `launchd` label and Tailscale Service |

## 4. Rebrand requirements

### 4.1 In the app and the code (NS-041)

- **RB-1 (MUST)** English name `Nidhi Seermai`, Tamil name `நிதி சீர்மை` everywhere the UI shows the name: `app.name`, `footer.version` and the 13 page titles (Tamil batch T29). The manifest `name` and `short_name` are `Nidhi Seermai`.
- **RB-2 (MUST)** A new key `app.subtitle` ("Wealth Flow" / "செல்வ ஓட்டம்") shown on the sign-in page between the app name and `app.tagline`. The tagline text is unchanged. The manifest `description` is "Wealth Flow. Every rupee, in its place." (English only, as now).
- **RB-3 (MUST)** Go module path `github.com/vteial/nidhi-seermai`; every import follows. The binary is `bin/nidhi-seermai` in the justfile, `just smoke`, `just try`, `just release-check` and `just release-verify`.
- **RB-4 (MUST)** Session cookie `nidhi_seermai_session`. The old cookie is not read, so the owner signs in once after the upgrade. **PROPOSED.**
- **RB-5 (MUST)** Theme key in local storage `nidhi-seermai.theme`. `theme-init.js` reads the new key first; if it is absent and `oorangadi.theme` holds `light` or `dark`, it copies that value to the new key and removes the old one, so the saved choice survives and no flash appears.
- **RB-6 (MUST)** Download names: `nidhi-seermai-backup-<date>.zip`, `nidhi-seermai-<scope>-<date>.csv`, `nidhi-seermai-import-sample.csv`. The backup `manifest.json` field `app` becomes `nidhi-seermai` and its `README.txt` heading "Nidhi Seermai backup"; `format_version` stays 4 and nothing reads `app` back.
- **RB-7 (MUST)** Try worktrees are named `nidhi-seermai-try-<slug>`; the smoke and verify temp folders use a `nidhi-seermai-` prefix. The release-check tag message is "Nidhi Seermai vX.Y.Z".
- **RB-8 (MUST)** Forward-looking docs use the new name: `README.md`, `AGENTS.md` (title; ids `NS-nnn` from NS-041), `NOTICE` (the name Nidhi Seermai, the subtitle, the tagline and the logo; the Oorangadi name now belongs to the separate shop project), `docs/README.md`, `UI-DESIGN.md`, `deploy.md`, `launchd.md`, `backup-restore.md`, `release.md`, the header of `smoke-test.md`, `internal/web/static/brand/README.md`, `VENDOR.md` and source comments. History stays as it is (section 2).
- **RB-9 (MUST)** `grep -ri oorangadi` over code, scripts, templates, assets, tests and forward-looking docs finds only: history files, the theme-key migration in RB-5, the one-time deploy move in RB-14, and the sentence in `NOTICE` and `README.md` that names the separate shop project. The PR lists every remaining line.

### 4.2 Logo and icons (NS-042)

- **RB-10 (MUST)** `logo.svg` and `favicon.svg` (rounded) and `icon-full-bleed.svg` (square) carry direction A: three white stroke chevrons pointing up on `#bf5333`, the lowest at about 55% opacity, `<title>Nidhi Seermai</title>`. Same safety rules as now (no script, style, image or external reference), as `brand_test.go` checks.
- **RB-11 (MUST)** The five PNGs are regenerated exactly as `internal/web/static/brand/README.md` describes (same sources and sizes). Transparent corners on favicon-32, icon-192 and icon-512; opaque on apple-touch-icon and icon-maskable-512. The chevrons stay inside the maskable safe zone (the central 80%).
- **RB-12 (MUST)** The chevrons read at 32 px: the PR shows the favicon at 32 px and at 16 px in light and dark tabs.

### 4.3 Deploy rename (NS-043)

- **RB-13 (MUST)** `scripts/deploy.sh` and `scripts/deploy-selftest.sh` use: app home `~/prod-home/nidhi-seermai`, backups `~/prod-home/_shared/backups/nidhi-seermai`, logs `~/prod-home/_shared/logs/nidhi-seermai`, `launchd` label `local.nidhi-seermai`, binary `run/nidhi-seermai`, Tailscale Service `svc:nidhi-seermai` with URL `https://nidhi-seermai.tail1a4155.ts.net/` in the next-steps text, and environment variables `NIDHI_SEERMAI_PROD_HOME` plus the matching `NIDHI_SEERMAI_*` test hooks. Ports stay: private 9090, staging 8190.
- **RB-14 (MUST)** A one-time move of an existing install, run by the owner on each Mac (iMac private, MacBook staging): `bash scripts/deploy.sh rename-home` (**PROPOSED** name; it is a deploy.sh subcommand, not a just recipe). It refuses unless the old home exists and the new one does not; stops the app; makes a verified copy of `data/` first; moves the app home, backups and logs folders; drops the old `app/` worktree (the next deploy re-creates it); writes the new plist; and prints the remaining hand steps (the `~/Library/LaunchAgents` symlink, the Tailscale Service, removing the old Service) without running `tailscale`. It is covered by the self-test with a temp home and `--dry-run`.
- **RB-15 (MUST)** `docs/process/deploy.md` gets a "Renaming from Oorangadi (v1.6.0)" section with the exact order: `rename-home`, the plist symlink, `just deploy private v1.6.0`, `just deploy-status`, the new Tailscale Service and its approval in the admin console, then removing `svc:oorangadi`. Every step says how to undo it.
- **RB-16 (SHOULD)** After the move the owner removes and re-adds the installed app (new name, icon and URL) and tells the MyHome chat the new private URL.

## 5. Minor fixes (from the backlog)

- **MF-1 (OOR-036, MUST)** An in-app confirmation dialog replaces the browser's `confirm()` box in all 8 places that use `hx-confirm`, by handling the `htmx:confirm` event in `app.js` with a Blades `<dialog>` (like the receipt viewer). The message is the existing approved text. The buttons reuse existing strings: `form.cancel`, and the action's own label (Delete, Skip this cycle, Archive, Undo payment, and so on) passed from the template. Escape and Cancel keep the item; focus returns to the button that opened the dialog. If a new string seems needed, the build stops and asks the owner.
- **MF-2 (OOR-037, MUST)** Deleting a tag with 0 expenses asks nothing; a tag with 1 or more asks with the count, through the MF-1 dialog. This changes TG-8 in `V1X-TAGS.md`.
- **MF-3 (OOR-038, MUST)** Recent on the Add page shows the last **10** expenses added or edited, newest first, by `updated` (owner decision 2026-12-10). The Dashboard Recent card keeps its **5** rows but takes the same order, the last 5 added or edited (owner decision 2026-12-12, spec decision 46). Removing a tag from expenses (`DeleteTag`) does not change their `updated`; a Trash restore counts as an edit. The Ledger keeps sorting by expense date. This changes UI-DESIGN 5.1 ("last 5 entries").
- **MF-4 (OOR-034, MUST)** `TestPaidDueValidationStorageAndQueries` no longer depends on the order of rows with the same `created` time. It ships with MF-3 because MF-3 changes the Recent order the test reads.
- **MF-6 (OOR-035, MUST, decision 45)** Parchment palette v2 in `app.css`: `--pico-primary-focus` and `--pico-secondary-focus` use the solid `focus` role (`#b44c2d` light, `#f4a261` dark); `--pico-form-element-border-color` uses `border_strong` (`#958676` light, `#766b60` dark), in all three palette blocks (light, OS dark, forced dark). `--pico-muted-border-color` stays `border`. Focus ring and field border reach at least 3:1; the drift step of `just validate` passes. Built first, before NS-042.
- **MF-5 (OOR-040, MUST)** Scheduled PocketBase backups: `rename-home` and every deploy copy leave `data/backups` out; `docs/process/backup-restore.md` gets a section on the admin Settings → Backups schedule (set by the owner while the iMac is awake), the number kept (7), and a restore tested on MacBook staging. **Off-machine copy (owner decision 2026-12-12, spec decision 47):** a small script, `scripts/offsite-backup.sh`, copies the newest PocketBase backup zip from the iMac's `data/backups` into an iCloud Drive folder (`~/Library/Mobile Documents/com~apple~CloudDocs/Nidhi Seermai Backups`) once a day, from its own `launchd` agent installed by hand on the iMac. It verifies each copy, keeps the newest 14 copies there, records the last success in `run/OFFSITE`, shows it in `just deploy-status`, and fails loudly (log and non-zero exit) when iCloud Drive is not set up or no backup from the last 36 hours exists. It never creates the iCloud folders itself and never runs `launchctl`; the owner installs and approves it (including the macOS permission prompt). The zip is not encrypted by the app; iCloud's own protection applies.

## 6. Order and milestones

NS-041 goes first because the module rename touches every Go import, so later PRs rebase onto it without conflicts. The minor fixes then run in any order.

| Step | Id | Item | Depends on |
|---|---|---|---|
| P0 | — | This doc, spec decision 44, Tamil batch T29 | owner |
| P1 | NS-041 | Code and in-app identity (RB-1 to RB-9) | P0 |
| P1b | OOR-035 | Parchment palette v2: solid focus ring, stronger field borders (MF-6, decision 45) | NS-041 |
| P2 | NS-042 | Logo and icons (RB-10 to RB-12) | NS-041 |
| P3 | NS-043 | Deploy rename and the one-time move (RB-13 to RB-16) | NS-041 |
| P4a | OOR-036, OOR-037 | Confirmation dialog and the tag delete rule (MF-1, MF-2), one PR | NS-041 |
| P4b | OOR-038, OOR-034 | Recent by last added or edited, and the flaky test (MF-3, MF-4), one PR | NS-041 |
| P5 | OOR-040 | Scheduled backups (MF-5) | NS-043, owner's off-machine choice |
| P6 | — | `v1.6.0` release; the owner tags, runs `rename-home` on both Macs and deploys | all |

## 7. Smoke rows

Each PR adds its rows to `docs/process/smoke-test.md` and lists them on the `v1.6.0` line of the "Which rows to run" table: the new name and subtitle in English and Tamil (sign-in, header, footer, a page title), the theme choice surviving the upgrade, the new download names, the logo at 32 px, the dialog in each of the 8 places, the tag delete rule, Recent after adding a back-dated expense and after an edit, and the move on staging before private.

## 8. Risks

- **Lost theme or session:** covered by RB-4 (one sign-in) and RB-5 (key copied).
- **Deploy move:** a verified data copy comes first (RB-14), staging is moved before private, and the steps say how to undo each one.
- **Old links:** the old private URL stops when `svc:oorangadi` is removed; the installed app and MyHome card are updated (RB-16).
- **GitHub redirect:** `vteial/oorangadi` forwards to this repo only until the shop chat creates its own `vteial/oorangadi`; every clone points `origin` at `vteial/nidhi-seermai` before then.

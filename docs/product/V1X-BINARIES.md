[↑ Back to Docs Index](../README.md)

# Nidhi Seermai — Release binaries for friends and family on Mac and Windows (recorded for planning, not scheduled)

**Status:** requirements, **not scheduled**. Owner decision 2026-12-19: the app will be shared with friends and family, mostly on Mac and Windows, as downloadable binaries attached to the GitHub Release (option 2 of the Operator's list). Signed and notarized installers (option 7) are **deferred for all the owner's projects** (Saranidhi, Arivagam and ArivagamLab, Sidhariyal Almanac and Nidhi Seermai) until all of them are finished, and will be decided once for the four together; nothing in this doc covers it. Recorded as spec decision 67 in `V1-REQUIREMENTS.md`. It will change `docs/process/release.md` (which says there is no release workflow) and the Gates paragraph in `AGENTS.md` when built. The owner re-reviews it when a release is planned.

## 1. Where things are today (read at `af0b359`)

- A release is a tag the owner makes plus a source build. `just release-check` and `just release-verify` are the only release recipes; no binary is attached to a Release. Each Mac builds from the tag with `just deploy`.
- The app builds without CGO (PocketBase uses `modernc.org/sqlite`) and the templates and static files are embedded. On 2026-12-19 the Operator cross-compiled `linux/amd64`, `windows/amd64` and `darwin/amd64` from an Apple silicon Mac with `CGO_ENABLED=0`; all three built, at about 39 MB each. `just release-check` fails a binary of 40 MB or more, so there is little headroom.
- Configuration is **environment variables only** (`PORT`, `BIND`, `PB_DATA_DIR`, `APP_TZ`, `AI_MODE`, and the first-run `ADMIN_*` and `USER_*` values). The binary does not read a `.env` file; `just run` exports it from the shell. A friend who double-clicks a downloaded program has no shell, so this is the main gap (NS-111).
- The default `PB_DATA_DIR` is `./pb_data`, relative to the folder the program is started from. A double-click can start it from anywhere.
- The app is AGPL-3.0, so everyone who receives a binary must be able to get the matching source.

## 2. Scope

**In scope (phase 1):** macOS (Apple silicon and Intel) and Windows (64-bit Intel and AMD), archives on the GitHub Release, checksums, a build attestation, a smoke test on the real operating systems, a way to configure without a shell, and a plain first-run guide.

**Out of scope:** signed or notarized installers and the Apple and Windows signing accounts (deferred for all projects, see above), a `.dmg`, `.pkg` or `.msi`, Homebrew, Scoop, winget, a container image, Linux and Windows on ARM (a matrix line each, added when someone asks), auto-update, and any hosted service.

| Id | Item | Depends on |
|---|---|---|
| NS-110 | The release workflow: build, archive, checksum, attest, smoke on real runners, attach to the Release (BN-1 to BN-9) | NS-111 |
| NS-111 | Configuration without a shell: an optional env file next to the program (BN-10 to BN-13) | S0 |
| NS-112 | The first-run and upgrade guide, shipped in each archive and in `docs/process/install.md` (BN-14 to BN-17) | NS-111 |
| NS-113 | A copy of the data folder before a version change (BN-18, added by decision 68) | NS-111 |
| NS-114 | Change your password in Settings (BN-19, added by decision 68) | S0 |

NS-111 is built first because the archives are only useful once a friend can start the program. NS-110 changes `.github/workflows/`, `release.md`, `AGENTS.md` and `justfile`; NS-111 changes `internal/config` and `.env.example`; they do not share files except the smoke plan and the build plan, so they merge one at a time.

## 3. The release workflow (NS-110)

- **BN-1 (MUST)** The workflow starts when the owner pushes a tag `v*`, never on a branch or a pull request. No agent tags (AGENTS.md). It first requires that the `gates` check for the tagged commit is `success` (the same read `just release-verify` does) and that `AppVersion` in `internal/ui/render.go` equals the tag, and stops otherwise.
- **BN-2 (MUST)** It builds with `CGO_ENABLED=0` and the same flags as `just build` (so the footer shows the version and the commit as it does today) for `darwin/arm64`, `darwin/amd64` and `windows/amd64`. A build of 40 MB or more fails the job, as `just release-check` does.
- **BN-3 (MUST)** Archives: `nidhi-seermai_<version>_macos_arm64.tar.gz`, `..._macos_amd64.tar.gz` and `..._windows_amd64.zip`. Each holds the program (the executable bit set on macOS), `LICENSE`, `NOTICE`, a third-party licence notice generated from the module list, `nidhi-seermai.env.example` and `START-HERE.txt` (NS-112), and a line giving the URL of the tagged source. No `pb_data`, no `.env`, no real data.
- **BN-4 (MUST)** `SHA256SUMS` for all archives is attached to the Release too. The workflow also asks GitHub for a **build attestation** for each archive (public repo, no secret needed), so a friend with the `gh` tool can check where it came from. The guide explains the checksum step in two lines and says it is optional.
- **BN-5 (MUST)** **Smoke test on the real systems.** After the build, the archive for each system is unpacked and run on a native runner (`macos` and `windows`): the program starts with a temporary data folder and invented `.invalid` credentials, `GET /healthz` returns 200 within 30 seconds, the footer shows the tag's version, and the process is stopped. A failing smoke test stops the publish.
- **BN-6 (MUST)** **Publish only by tag.** The job attaches the files to the GitHub Release for the tag, creating a **draft** Release if none exists. The owner publishes it in the browser. The workflow has a manual trigger too, but that trigger is **dry-run only**: it builds and keeps the files as a workflow download and never touches a Release. There is no input that turns a manual run into a publish.
- **BN-7 (MUST)** Permissions: the build jobs have read access only; only the final attach job has `contents: write`, and the attestation step has the extra permissions it needs. Third-party actions are pinned to a full commit.
- **BN-8 (MUST)** `AGENTS.md` and `docs/process/release.md` are updated in the same PR: the owner still tags, the workflow attaches, and the new step in the release list is "publish the draft Release". `just release-verify` also checks that the three archives and `SHA256SUMS` are attached once the Release is published.
- **BN-9 (SHOULD)** A Linux line in the matrix is one more entry; it stays out until someone needs it.

## 4. Configuration without a shell (NS-111)

- **BN-10 (MUST)** At start the program looks for a file named `nidhi-seermai.env` in the folder that holds the executable. If present it is read as `KEY=value` lines (`#` starts a comment, blank lines are ignored, optional surrounding quotes are removed, no `export`, no variable expansion). Only the keys the app already knows are used; others are ignored with one warning that names the key and never its value.
- **BN-11 (MUST)** Order of precedence: a real environment variable wins over the file, and the file wins over the built-in default. So `just run`, `just deploy`, the smoke recipes and the tests behave exactly as today when there is no such file. A missing file is not an error.
- **BN-12 (MUST)** A relative `PB_DATA_DIR` in the file is resolved against the file's folder, not the folder the program was started from, so a double-click always finds the same data. With no file, the default stays `./pb_data` as today.
- **BN-13 (MUST)** On a first start with no user and no first-run credentials the program says so in one plain message that names the file and the keys to set, and exits, instead of starting with no way to sign in. Values and passwords are never logged. `nidhi-seermai.env` is added to `.gitignore`; the example file in the archive has only `.invalid` addresses and obvious placeholder passwords, and the guide tells the user to change them before the first start.

## 5. The guide (NS-112)

- **BN-14 (MUST)** `START-HERE.txt` is plain text of about one page, English, with the steps for macOS and for Windows: unpack, copy `nidhi-seermai.env.example` to `nidhi-seermai.env`, set the e-mail and password lines, start the program, open `http://127.0.0.1:8090`, sign in. The same text is `docs/process/install.md`.
- **BN-15 (MUST)** **The first-open warnings, stated honestly.** The program is not signed in phase 1. On macOS the first open is blocked unless the user right-clicks it and chooses Open, or runs one `xattr -dr com.apple.quarantine <folder>` command. On Windows, SmartScreen shows "Windows protected your PC": More info, then Run anyway. The guide says why (the program is not signed yet), shows how to check the checksum, and tells the user to download only from the GitHub Release page.
- **BN-16 (MUST)** Safety and upkeep: the app listens only on `127.0.0.1` by default and the guide says not to change `BIND` without reading the deploy notes; where the data folder is and that backing it up means copying it while the program is stopped, or using the app's Backup download; how to upgrade (stop, copy the data folder, replace the program, start) and that **a downgrade is not supported** because the database migrates on start; how to start at login (a launchd example exists in `docs/process/launchd.md`; for Windows a Startup-folder shortcut), marked as optional.
- **BN-17 (MUST)** The AGPL notice: each archive says the source is available at the tag's URL and the guide states that anyone who changes the app and offers it over a network must offer their changes too.

## 5a. Two safety items for people without `just deploy` (added by decision 68)

`just deploy` backs up the data folder before every deploy and the owner can change a password in the PocketBase admin screen. A friend with a downloaded binary has neither, so v1.13.0 adds two small items. Both are first written up as requirements here and are refined in the v1.13.0 docs PR before they are briefed.

- **BN-18 (MUST, NS-113)** Before the program applies a pending database migration, it copies the whole data folder (database, receipts and files) to a sibling folder named `pb_data-backup-<UTC time>-from-<old version>`, checks that the copy has the same files and sizes, and **refuses to migrate if the copy fails**, with a message that names the folder and the reason. It logs one line with the new folder's path and says so in the guide. Nothing deletes these copies automatically. When there is nothing to migrate, nothing is copied. Under `just deploy` (which already makes its own verified copy) the copy is not made twice; the brief decides how the program knows. The copy also protects a friend who runs a newer program by mistake and then wants to go back, because a downgrade is not supported (BN-16).
- **BN-19 (MUST, NS-114)** Settings gets a **Change password** card for the signed-in user: current password, new password, new password again; at least 8 characters, as the first-run rule says. The current password is checked first, only the signed-in user's own record is changed, a wrong current password changes nothing and the attempt counts against the same sign-in limiter, and a password change signs the user out of the old session, with a message that says to sign in again. The e-mail address, the PocketBase superuser password and the Test account's separate sign-in are not part of this item. Strings in English and Tamil (batch T48, owner approval before the item is briefed); buttons at least 44 px on a phone; no new JS library.

## 6. Quality and tests

- A table test for the env file reader (comments, quotes, missing file, unknown key, precedence, relative path), and a test that the real environment wins.
- `just validate` keeps its hygiene checks; a new check proves that no archive recipe or workflow packs `pb_data`, `.env` or a file with real data.
- The workflow is exercised by a dry run on a branch before the first real tag, and the first release with binaries is a normal minor release with the usual `release-check` and `release-verify`.

## 7. Open questions and risks

| Item | Note |
|---|---|
| Unsigned warnings | Friends will see the macOS and Windows warnings on first open. The guide explains them, but some people will stop there. Signing is deferred with option 7 for all four projects. |
| Binary size | The binaries are about 39 MB against a 40 MB check. Another dependency or large asset needs a decision about the limit. |
| Support load | Friends and family will ask the owner for help. The guide and the clear first-run message are meant to keep that small. |
| Data loss on a bad upgrade | A distributed binary has no `just deploy` backup. An automatic copy of the data folder before a version change is a good later item; not decided here. |
| Updates | There is no auto-update. A friend must download the new archive. Fine for family; revisit if more people use it. |
| Windows testing | The only Windows test is the smoke run on the hosted runner (BN-5). No Windows machine is known to be available for a manual check, so the first friend who runs it is the real test; ask one to try a pre-release before the first public one. |

[↑ Back to Docs Index](../README.md)

# First-run and upgrade guide

This guide is for friends and family running a downloaded macOS or Windows archive of Nidhi Seermai without `just` or Go.
The archives come with the first Release built by the release workflow; until then, build from source following `README.md`.
`vX.Y.Z` below stands for the version you downloaded.

```text
NIDHI SEERMAI (vX.Y.Z) - START HERE
======================================

1. WHAT THIS IS
===============
Nidhi Seermai is a personal money tracker that runs on your own computer.
Your expenses, categories and receipts stay on this computer.
There is no online account.

2. BEFORE YOU OPEN IT
=====================
Download only from https://github.com/vteial/nidhi-seermai/releases
Pick the archive for your computer:
  macOS Apple silicon: nidhi-seermai_vX.Y.Z_macos_arm64.tar.gz
  macOS Intel:         nidhi-seermai_vX.Y.Z_macos_amd64.tar.gz
  Windows 64-bit:      nidhi-seermai_vX.Y.Z_windows_amd64.zip
This program is not signed yet, which is why the warnings below appear.
Check your download against the matching line in SHA256SUMS on the
Release page:
  macOS:             shasum -a 256 <archive-file>
  Windows PowerShell: Get-FileHash <archive-file> -Algorithm SHA256
Optional (if you have the GitHub CLI tool):
  gh attestation verify <archive-file> --repo vteial/nidhi-seermai

3. SET UP
=========
Unpack the archive into a folder you will keep (not Downloads).
Copy nidhi-seermai.env.example to nidhi-seermai.env in the same folder.
Open nidhi-seermai.env in a plain text editor (TextEdit in plain-text
mode on macOS, or Notepad on Windows).
On Windows, make sure the file is not saved as nidhi-seermai.env.txt
(in Notepad choose Save as type: All Files, or turn on View > Show >
File name extensions in File Explorer to check the name).
Set USER_EMAIL, USER_PASSWORD (at least 8 characters), ADMIN_EMAIL and
ADMIN_PASSWORD. Change the placeholder passwords and keep this file
private. Leave the other lines alone unless you know why.

4. THE FIRST-OPEN WARNING
=========================
Because this is a free, unsigned program, macOS and Windows warn you
before opening it the first time. That is the cost of an unsigned build.

macOS (works on every version): open Terminal and run
  xattr -dr com.apple.quarantine <your-folder>
Or use the system prompt: on macOS 15 and later, after you try to open
the program once and it is blocked, open System Settings > Privacy &
Security > Open Anyway; on macOS 14 and earlier, Control-click the
program and choose Open.

Windows: when "Windows protected your PC" appears, click More info,
then click Run anyway.

5. START IT
===========
The first time, start the program from a terminal so you can read any
message (on Windows a double-click closes the console as it exits).
  macOS:   open Terminal, cd into the folder, run ./nidhi-seermai
  Windows: open PowerShell in the folder, run .\nidhi-seermai.exe
Leave the terminal window open while you use the app; Ctrl+C stops it.
Open http://127.0.0.1:8090 (or the PORT you set) in your browser and
sign in with USER_EMAIL and USER_PASSWORD.
If the program says it cannot start yet, it names the file and the lines
to set. USER_PASSWORD is only used the first time; change it later in
Settings > Change password.

6. YOUR DATA AND BACKUPS
========================
The folder pb_data beside the program holds everything (database and
receipts). Back it up regularly in either of two ways:
  1) Settings > Backup in the app downloads a zip with your entries and
     receipts. It is not encrypted, so keep it somewhere safe.
  2) Stop the program, then copy the whole pb_data folder.

7. UPGRADING
============
1) Stop the program.
2) Copy pb_data to a safe place.
3) Replace only the program file (keep nidhi-seermai.env and pb_data).
4) Start the new program.
If the new version changes the database, the program first copies
pb_data to pb_data-backup-<time>-before-<name> next to it, verifies it,
and refuses to start if the copy fails, telling you why. It never
deletes these copies, so remove old ones by hand when you are sure.
Leave DATA_COPY alone (it is on by default).
A DOWNGRADE IS NOT SUPPORTED: the database changes when the new version
starts. To go back, stop the program, put back the pb_data copy you took
before upgrading, and use the older program.

8. SAFETY
=========
The program listens only on this computer (127.0.0.1). Do not change
BIND to share it on a network unless you have read docs/process/deploy.md
in the source. There is no sync between computers. The ADMIN lines are
for the admin page at /_/ and you can ignore them.

9. START AT LOGIN (OPTIONAL)
============================
macOS: an example is in docs/process/launchd.md in the source.
Windows: press Win+R, type shell:startup, and put a shortcut to
nidhi-seermai.exe in that folder (a console window opens at sign-in).

10. LICENCE AND SOURCE
======================
Nidhi Seermai is licensed under AGPL-3.0 (see LICENSE).
The source for this exact version is at:
  https://github.com/vteial/nidhi-seermai/releases/tag/vX.Y.Z
Anyone who changes the app and offers it over a network must offer
their changes too. The name and logo are not licensed for forks
(see NOTICE).

11. HELP
========
This is a personal project with no support desk. Ask the person who
sent it to you.
```

This text is also shipped as `START-HERE.txt` in each archive (`packaging/START-HERE.txt`); change both together.

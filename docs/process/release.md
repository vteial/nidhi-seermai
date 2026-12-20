[↑ Back to Docs Index](../README.md)

# Nidhi Seermai — Release process

How a version is cut. The owner tags; no agent tags, merges `main` or pushes a tag.

Nidhi Seermai releases are tagged by the owner. Pushing a `vX.Y.Z` tag starts the Release workflow (`.github/workflows/release.yml`), which builds the macOS Apple silicon, macOS Intel and Windows 64-bit archives, generates `SHA256SUMS` and build provenance attestations, smoke-tests each archive on a native runner, and attaches everything to a **draft pre-release** GitHub Release. The owner publishes the draft in the browser.

## Steps

1. **Release PR.** An ordinary PR (branch `release/vX.Y.Z-prep`) that sets `AppVersion` in `internal/ui/render.go` to the new version, adds `docs/releases/vX.Y.Z.md`, and updates `RESUME.md` and the spec status line. The footer shows `AppVersion`, so the tagged commit must already contain it. The owner merges it after review, as for any PR.
2. **Freeze.** From the merge until the tag is made, nothing else merges to `main`. The Operator lists any open PRs and says they are held.
3. **Check.** On a clean `main` equal to `origin/main`, run `just release-check vX.Y.Z`. It checks the branch and tree, that the tag is unused, that `AppVersion` matches, `just validate`, `just smoke` and the binary size, then prints the two tag commands with the commit SHA. It does not tag.
4. **Tag.** The owner runs the two printed commands: an annotated tag on that SHA (`git tag -a`), then `git push origin vX.Y.Z`.
5. **Verify.** Run `just release-verify vX.Y.Z`. It checks that the tag is on origin, annotated and in the history of `origin/main`, that `AppVersion` at the tag matches, that the CI `gates` check passed for that commit, and that a clean build from the tag works. For `v1.13.0` and later, if the Release does not exist yet or is still a draft, it prints a note instead of failing.
6. **Wait for the Release workflow and publish the draft.** Wait for the Release workflow (`.github/workflows/release.yml`) to finish: it builds the three archives, smoke-tests each on its native runner, writes `SHA256SUMS`, records GitHub build attestations, and creates or updates a **draft pre-release** Release using `docs/releases/vX.Y.Z.md` as the notes. Read its result, then publish the draft in the GitHub browser UI (clear **pre-release** only when ready, e.g. after a Windows user has tried the archive). Then run `just release-verify vX.Y.Z` again to confirm the published Release has exactly the three archives and `SHA256SUMS`.
7. **Unfreeze.** Merging resumes. The Operator updates `RESUME.md` if needed.

## Manual dry run

To test the build and smoke steps without tagging or touching a Release, open GitHub > **Actions** > **Release** > **Run workflow** on `main` (there are no inputs). It runs `check`, `build` and `smoke` for all three systems and keeps the archives as workflow artifacts for 7 days. It never runs `publish`, never creates attestations and never creates or modifies a Release.

## If a check fails

Fix it in a normal PR, merge it, and run `just release-check` again. Never move or delete a pushed tag without the owner's say-so; if a tag is wrong, the next patch version fixes it.

## Versions

`vMAJOR.MINOR.PATCH`. Patch for fixes, minor for new features, major when data or behaviour changes in a way that needs a migration note. V1 is `v1.x`; the shop work (V2) is a separate requirements doc and starts a new major version.

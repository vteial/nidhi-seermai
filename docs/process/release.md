[↑ Back to Docs Index](../README.md)

# Nidhi Seermai — Release process

How a version is cut. The owner tags; no agent tags, merges `main` or pushes a tag.

Nidhi Seermai V1 is a local binary that people build from source (`just build`). There is no release workflow, so a tag publishes nothing by itself and no binary is attached to it. That is why there are only two release recipes, both checks, and no packaging or tag recipe.

## Steps

1. **Release PR.** An ordinary PR (branch `release/vX.Y.Z-prep`) that sets `AppVersion` in `internal/ui/render.go` to the new version, adds `docs/releases/vX.Y.Z.md`, and updates `RESUME.md` and the spec status line. The footer shows `AppVersion`, so the tagged commit must already contain it. The owner merges it after review, as for any PR.
2. **Freeze.** From the merge until the tag is made, nothing else merges to `main`. The Operator lists any open PRs and says they are held.
3. **Check.** On a clean `main` equal to `origin/main`, run `just release-check vX.Y.Z`. It checks the branch and tree, that the tag is unused, that `AppVersion` matches, `just validate`, `just smoke` and the binary size, then prints the two tag commands with the commit SHA. It does not tag.
4. **Tag.** The owner runs the two printed commands: an annotated tag on that SHA (`git tag -a`), then `git push origin vX.Y.Z`.
5. **Verify.** Run `just release-verify vX.Y.Z`. It checks that the tag is on origin, annotated and in the history of `origin/main`, that `AppVersion` at the tag matches, that the CI `gates` check passed for that commit, and that a clean build from the tag works.
6. **GitHub Release (optional).** In the GitHub browser UI, create a release from the tag and paste `docs/releases/vX.Y.Z.md` as the notes. No binaries are attached in V1.
7. **Unfreeze.** Merging resumes. The Operator updates `RESUME.md` if needed.

## If a check fails

Fix it in a normal PR, merge it, and run `just release-check` again. Never move or delete a pushed tag without the owner's say-so; if a tag is wrong, the next patch version fixes it.

## Versions

`vMAJOR.MINOR.PATCH`. Patch for fixes, minor for new features, major when data or behaviour changes in a way that needs a migration note. V1 is `v1.x`; the shop work (V2) is a separate requirements doc and starts a new major version.

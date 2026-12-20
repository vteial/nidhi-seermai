[↑ Back to Docs Index](../README.md)

# Nidhi Seermai — Executor brief template and Operator checklist

How an Operator turns one item into a brief, and what it does before and after. `AGENTS.md` says all state lives in git, so every rule an Operator needs is here and not in one surface's memory. This file is a **template and a set of rules**, not a brief: briefs themselves live in chat, never in the repo (`AGENTS.md`, Process).

It applies to every Operator surface (Kiro Crew, Kiro Cloud or Web, Kiro Bot) and every Executor surface (Antigravity Cloud or IDE, VS Code with GitHub Copilot, Kiro IDE). **One Operator per item at a time**: two surfaces never write the same item, brief or file. Whoever is Operator for an item reads `AGENTS.md`, `RESUME.md` (in sections; if it cannot be read in full, say which part was not read) and this file first.

## 0. Who does what (trial from 2026-12-20; the owner ends or changes it)

| Role | Who | Does | Never does |
|---|---|---|---|
| **Owner** | Agni Eialarasu | Decides scope, approves spec decisions and every Tamil string, **assigns each item to one Operator and one Executor**, carries briefs and verdicts between surfaces, runs the local check (`just try`) for UI items, merges (squash, in the browser), tags, deploys, ends the trial. | |
| **Operator A** | Kiro Crew | The items assigned to it in `RESUME.md`; the S0 requirements docs, spec decisions, plan and release prep (P12); Tamil proposals; process docs (`AGENTS.md`, this file). For each of its items: the brief, the review, fix notes, the post-merge tidy. | Merge, tag, push `main`, build the item, post PR comments under the owner's account, touch another Operator's item. |
| **Operator B (trial)** | Kiro Bot | The items assigned to it in `RESUME.md`. For each: the brief, the review (the routine in section 3), fix notes, the post-merge tidy. | The same list, and also: write or change a spec decision, a requirements doc or this file (it proposes the change to the owner instead), or edit lines for an item it does not own. |
| **Executor** | VS Code with GitHub Copilot, Antigravity Cloud or Kiro IDE, as the owner picks per item | Builds one item in one PR against the brief and writes the full report in the PR body. | Re-scope, edit the spec or docs outside the allow-list, merge, tag, start another item. |

**Rules of engagement**

1. **One Operator per item.** The item's Operator of record is named in the brief header and in `RESUME.md` ("Operators per item"). The other Operator does not brief, review, edit docs for, or comment on that item. The owner can ask the other Operator for a **second opinion** on a verdict; it is read-only and goes back to the owner, never to the Executor.
2. **Git is the only shared memory.** The two Operators do not talk to each other. Every handover is a file in the repo, a PR body or a message the owner carries. Neither Operator relies on its own memory for a rule: if a rule is missing here or in `AGENTS.md`, it says so and the owner decides.
3. **Shared files have one writer at a time.** `RESUME.md`, `docs/process/backlog.md`, `docs/process/smoke-test.md`, `docs/process/build-plan.md` and `docs/product/V1-REQUIREMENTS.md` are edited by every item. Before opening a docs PR, run `gh pr list`: if an open PR already touches the same file, wait for it to merge. Each Operator edits only its own item's rows and lines. The feature PR itself may tick its build-plan row and add its own smoke rows, nothing else in those files.
4. **Numbers are reserved in the brief.** Smoke row numbers, backlog ids, decision numbers and Tamil batches are taken from the next free ids in `RESUME.md`. When items run in parallel, the Operator reserves a block for each item (for example rows 577 to 579) and writes the block in the brief and in `RESUME.md` in the same step. Two items never share a block.
5. **"Pushed" means proven.** An Executor's claim that a fix is pushed counts only when `git ls-remote origin refs/heads/<branch>` shows a sha that differs from the one under review. The Operator checks this before starting a re-review.
6. **Where to report.** Each Operator reports to the owner in its own chat: the verdict (`READY` or a numbered fix list), a "Not verified" list, and the owner's checks. Executors report only in the PR body.
7. **Changes to the process** (`AGENTS.md`, this file, the Gates paragraph) go in a docs PR that the owner approves. Either Operator may propose one; Operator A writes it.

## 1. Before writing a brief (Operator checklist)

1. **Read live state, do not trust memory:** `git fetch`, the sha of `origin/main`, `gh pr list` (open PRs), `gh pr view <n>` for anything the brief depends on. Quote what you read.
2. **Release freeze:** if a release tag is pending, nothing merges to `main`. Say so and hold the brief.
3. **The item's source:** the spec decision in `docs/product/V1-REQUIREMENTS.md` section 11, the `docs/product/V1X-*.md` requirements for that item, and its row in `docs/process/backlog.md`. If the requirements do not exist yet, write them first in a docs PR (S0); do not brief from a backlog row alone.
4. **Dependencies and ownership:** every dependency is merged. No open PR already owns a file the brief lists (single-PR rule); if one does, wait or hand the edit to that PR's owner.
5. **Tamil:** an Executor only copies Tamil that is `approved` in `docs/product/TAMIL-APPROVAL.md`. If the item needs a string that is not approved, **do not brief it** until the owner approves the batch. Never invent Tamil.
6. **Ids:** take the next free spec decision, `NS-nnn`, Tamil batch and smoke rows from `RESUME.md` and check them against `main`.
7. **Size:** one item, one branch, one PR. If the brief would need more than about six deliverables or two areas, split it (an engine with tests and no UI first, the screen after).

## 2. The brief

**Format.** One fenced code block, so the dashboard shows a copy button. Inside it, the **FORMATTED** version first and the **RAW** version after it (the same brief as plain text for surfaces that do not render Markdown). Use a four-backtick fence if the brief contains triple backticks. Do not put the formatted part outside the block.

**Sections, in this order:**

1. **Header:** the item id and title, the Executor surface, the repo, the base (a fresh `origin/main`; the Executor reports the sha it branched from; never hardcode a sha that will go stale), the branch (`feat/<id>-<slug>`, `fix/...` or `docs/...`), the source documents (file and section), and the type (feature, test-only, CSS only, docs).
2. **Problem or goal,** with the root cause when it is a defect, and what must not change.
3. **DELIVERABLES,** numbered. Each has **Do** and **Acceptance**. An acceptance is something a reviewer can run or read: an exact command and its expected result, a grep, a measured number, a test name. "Works" is not an acceptance.
4. **FILES THE PR MAY TOUCH:** an allow-list. State what is never touched (production Go, templates, strings, migrations, scripts, docs) when it applies. Always allow the one-row tick of the item in `docs/process/build-plan.md` (`AGENTS.md`: the milestone is ticked in the PR that completes it; there is no tidy PR). If a deliverable seems to need another file, the Executor stops and says so in the PR body.
5. **DO NOT list:** the traps for this item (the neighbouring items, a tempting refactor, a string that is not approved).
6. **RULES:** Go only (no `package.json`, lockfile or `node_modules` in the repo; Node tools only in a scratch directory outside the repo, **pnpm** only, never `npm`, `npx` or `yarn`, never `--force`, never a global install); Playwright reuses the cached browsers; test and fixture e-mails use `.invalid`; no real data, no secrets (the repo is public); Python scripts run on macOS system Python 3.9 (`from __future__ import annotations`); push by explicit branch name; never force-push over another agent's work, never push `main`, never merge, never tag; the owner merges (squash); agents never run `just deploy private`, `just test-reseed private`, `launchctl` or `tailscale`; do not start any other item. If `just` is not installed, run the four plain commands.
7. **VERIFY BY EYE (UI items):** what the owner looks at with `just try`, which smoke rows exist, and the widths to check (390, 768 and 1280 px; English and Tamil; light and dark). A UI PR adds or edits its rows in `docs/process/smoke-test.md` in the same PR. Smoke rows must not state figures that depend on today's date.
8. **PR BODY REQUIREMENTS.** The full report goes in the PR body, never "see chat" or a link to chat. In this order: summary ("Fixes NS-nnn", the type); base sha and `go version`; the deliverables, each with what changed (file and function), the exact command and its pasted output; mutation evidence when the brief asks for it (the mutation diff, the failing output, the revert, the passing output); `git diff --stat origin/main...HEAD`; the gates output (gofmt check, `go vet ./...`, `go test ./...`, `go build ./cmd/server`, and `just validate` where it runs); screenshots with widths for UI items; what was **not** changed; what was **not verified**; deviations and anything the reviewer must decide, or "none"; scratch directories created and removed, or "none".

**Skeleton:**

```text
================ FORMATTED ================

# BRIEF <NS-nnn>: <title> (Executor: <surface>)

Repo: vteial/nidhi-seermai. Base: a fresh origin/main (fetch first; report the sha; if main moves, rebase, never merge main in).
Branch: <feat|fix|docs>/<id>-<slug>. One item = one branch = one PR.
Source: <docs/product/V1X-....md section X, backlog row, spec decision N>.
Type: <feature | test-only | CSS only | docs>. <What does not change.>

## Problem / Goal
<Root cause or goal. What must not change.>

## DELIVERABLES
1. <Title>
   Do: <steps>
   Acceptance: <exact command and expected result / measured number / grep>
2. ...

## FILES THE PR MAY TOUCH
- <path>
- docs/process/build-plan.md (the <NS-nnn> row only)
Nothing else. If a deliverable seems to need another file, STOP and say so in the PR body.

## DO NOT
- <trap 1>

## RULES
<the rules in section 2 item 6, trimmed to what applies>

## VERIFY BY EYE (UI items only)
<what the owner checks with just try; smoke rows; widths, languages, themes>

## PR BODY REQUIREMENTS
<the nine points in section 2 item 8>

================ RAW ================

<the same brief as plain text>
```

## 3. After the PR opens (Operator review)

1. **Read CI live** (`gh pr checks <n>`); quote the result. A CI that is still running is not a pass.
2. **Review in a clean detached worktree** under the scratch directory, built from the PR head, never in the owner's checkout.
3. **Run:** `gofmt -l .`, `go vet ./...`, the targeted tests, then `go test ./...` where time allows. `just validate` can time out in an agent shell; CI is the full gate.
4. **Own mutations:** about three small changes to the new code that the tests must catch (a changed rounding rule, a dropped check, a swapped condition). Restore after each, and say which were run.
5. **Scope check:** the diff touches only the allowed files, and no unrelated data, registry or generated file rides along.
6. **Tamil:** byte-compare every Tamil string in `ta.json` with `TAMIL-APPROVAL.md`.
7. **UI items:** ask for 390 px evidence, measure it yourself where the brief set a number, and name the screenshots you did not open. The owner's `just try` check is required before READY; passing tests do not replace it.
8. **Verdict in chat:** `READY` or a numbered fix list, always with a **Not verified** section and the owner's smoke rows. Do not post PR comments under the owner's account unless asked (`gh` is signed in as `vteial`). A fix note goes to the Executor to push to the **same** branch.
9. **After the owner merges (squash):** confirm `gh pr view <n>` reads `MERGED` before deleting any branch; delete remote branches one per command; sync `main`; remove the worktree; record the result in `backlog.md` and `RESUME.md` in a docs PR (the build-plan tick was already in the feature PR).

## 4. Common mistakes (from earlier items)

- A hardcoded base sha that went stale before the brief was sent.
- Forbidding every docs file while `AGENTS.md` requires the build-plan tick in the same PR.
- An acceptance that no one can check ("the test is not flaky"). Say how: a synthetic test, a count, a measured number.
- Briefing an item that needs unapproved Tamil.
- A requirement copied from a backlog row that has since changed. Read the V1X document.
- Briefing a file that an open PR already owns.
- Letting a build carry unrelated generated or registry changes. Remove them in a separate commit and re-check the scope.
- Two Operators briefing or reviewing the same item.
- An Executor reporting "fixes pushed" while the branch on GitHub had not moved (PR #251, 2026-12-20). Check `git ls-remote` first.
- A fix instruction that guesses the cause ("reduce the padding") without checking the cascade. A rule placed before a same-specificity base rule has no effect; the Operator measures before prescribing a value.
- A smoke-row range left out of the release table in `smoke-test.md` ("Which rows to run").

#!/usr/bin/env bash
# ci-docs-only.sh: decide whether a change touches documentation only.
#
# Reads changed file paths, one per line, from stdin. Exits 0 when the change
# is documentation only (the Go gates may be skipped on a pull request) and 1
# in every other case, including empty input, so any doubt runs the full gates.
#
# Documentation only means every path is under docs/ or is README.md,
# RESUME.md or AGENTS.md, with two exceptions: docs/product/TAMIL-APPROVAL.md
# is read by internal/i18n/register_test.go, and docs/process/install.md is
# read by internal/web/guide_docs_test.go, so a change to either runs the
# gates. If a test starts reading another file under docs/, add it to the
# exception.
#
# Usage: git diff --no-renames --name-only HEAD^1 HEAD | bash scripts/ci-docs-only.sh
# Self test: bash scripts/ci-docs-only.sh --selftest

set -u

is_docs_only() {
    local seen=0 path
    while IFS= read -r path; do
        [ -z "$path" ] && continue
        seen=1
        case "$path" in
            docs/product/TAMIL-APPROVAL.md | docs/process/install.md) return 1 ;;
            */../* | ../* | /*) return 1 ;;
            docs/* | README.md | RESUME.md | AGENTS.md) ;;
            *) return 1 ;;
        esac
    done
    [ "$seen" -eq 1 ]
}

if [ "${1:-}" = "--selftest" ]; then
    fail=0
    check() {
        local want="$1" name="$2" input="$3" got=0
        printf '%s' "$input" | is_docs_only || got=1
        if [ "$got" -eq "$want" ]; then
            echo "ok   $name"
        else
            echo "FAIL $name (want exit $want, got $got)"
            fail=1
        fi
    }
    check 0 "one docs file" $'docs/process/backlog.md\n'
    check 0 "docs, RESUME, README and AGENTS" $'docs/a.md\nRESUME.md\nREADME.md\nAGENTS.md\n'
    check 0 "a nested docs path" $'docs/product/V1X-CONTEXT-PANE.md\n'
    check 1 "empty input runs the gates" ''
    check 1 "only blank lines runs the gates" $'\n\n'
    check 1 "a Go file" $'internal/ui/ui.go\n'
    check 1 "docs plus a Go file" $'docs/a.md\ninternal/ui/ui.go\n'
    check 1 "the Tamil register" $'docs/product/TAMIL-APPROVAL.md\n'
    check 1 "docs plus the Tamil register" $'docs/a.md\ndocs/product/TAMIL-APPROVAL.md\n'
    check 1 "the install guide" $'docs/process/install.md\n'
    check 1 "docs plus the install guide" $'docs/a.md\ndocs/process/install.md\n'
    check 1 "the workflow itself" $'.github/workflows/ci.yml\n'
    check 1 "a script" $'scripts/deploy.sh\n'
    check 1 "go.mod" $'go.mod\n'
    check 1 "a message catalog" $'internal/i18n/messages/en.json\n'
    check 1 "a path that only looks like docs" $'docsx/a.md\n'
    check 1 "a path that climbs out of docs" $'docs/../internal/ui/ui.go\n'
    check 1 "an absolute path" $'/docs/a.md\n'
    check 1 "justfile" $'justfile\n'
    check 1 "a file in a subfolder named README.md" $'internal/README.md\n'
    exit "$fail"
fi

is_docs_only

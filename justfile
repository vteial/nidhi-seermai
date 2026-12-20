# Load .env automatically when present (does not fail if missing).
set dotenv-load

# Limit local Go build/test parallelism to keep memory usage bounded on 16 GB laptops.
export GOFLAGS := env_var_or_default("GOFLAGS", "-p=2")

# Default recipe lists available commands.
default:
    @just --list

# Check local toolchain dependencies, initialize .env if absent, and download Go modules.
setup:
    #!/usr/bin/env bash
    set -euo pipefail
    ver_ge() {
        awk -v a="$1" -v b="$2" 'BEGIN {
            na = split(a, av, "."); nb = split(b, bv, ".");
            n = (na > nb ? na : nb);
            for (i = 1; i <= n; i++) {
                ai = (i <= na ? av[i] + 0 : 0);
                bi = (i <= nb ? bv[i] + 0 : 0);
                if (ai > bi) exit 0;
                if (ai < bi) exit 1;
            }
            exit 0;
        }'
    }

    req_go="$(awk '/^go[[:space:]]+[0-9]/{print $2; exit}' go.mod)"
    missing_go=0

    if command -v go >/dev/null 2>&1; then
        got_go="$(go version | awk '{print $3}' | sed 's/^go//')"
        if ver_ge "$got_go" "$req_go"; then
            echo "go: ok (go${got_go} >= ${req_go})"
        else
            echo "go: MISSING (brew install go) — found go${got_go}, go.mod requires >= ${req_go}"
            missing_go=1
        fi
    else
        echo "go: MISSING (brew install go)"
        missing_go=1
    fi

    if command -v just >/dev/null 2>&1; then
        echo "just: ok ($(just --version))"
    else
        echo "just: MISSING (brew install just)"
    fi

    if command -v git >/dev/null 2>&1; then
        echo "git: ok ($(git --version))"
    else
        echo "git: MISSING (brew install git)"
    fi

    if command -v gh >/dev/null 2>&1; then
        echo "gh: ok ($(gh --version | head -n 1))"
        active_gh="$(gh api user --jq .login 2>/dev/null || true)"
        if [ "$active_gh" != "vteial" ]; then
            echo "WARN: active gh account is '${active_gh:-unknown}', expected vteial (gh auth switch --user vteial)"
        fi
    else
        echo "gh: MISSING (brew install gh)"
    fi

    if [ -f .env ]; then
        echo ".env: ok (already exists; not overwritten)"
    else
        cp .env.example .env
        echo ".env: created from .env.example (edit credentials before first run)"
    fi

    if [ "$missing_go" -ne 0 ]; then
        echo "ERROR: go >= ${req_go} is required." >&2
        exit 1
    fi

    go mod download
    echo "go mod download: ok"

# Build the nidhi-seermai server binary.
build:
    go build -o bin/nidhi-seermai ./cmd/server

# Build and run the server locally (loads .env when present).
run: build
    ./bin/nidhi-seermai

# Run all Go tests.
test:
    go test ./...

# Format all Go source files with gofmt.
fmt:
    gofmt -w .

# Fail if any Go source file is not gofmt-formatted.
fmt-check:
    @unformatted="$(gofmt -l .)"; if [ -n "$unformatted" ]; then echo "Unformatted Go files:"; echo "$unformatted"; exit 1; fi

# Run go vet across all packages.
vet:
    go vet ./...

# Tidy Go module dependencies.
tidy:
    go mod tidy

# Run all CI gates in order.
gates: fmt-check vet test build

# Run CI gates plus local repo hygiene checks.
validate: gates
    #!/usr/bin/env bash
    set -euo pipefail

    tracked_runtime="$(git ls-files pb_data bin)"
    if [ -n "$tracked_runtime" ]; then
        echo "FAIL: tracked files found under pb_data/ or bin/:" >&2
        echo "$tracked_runtime" >&2
        exit 1
    fi
    echo "hygiene (no tracked pb_data/ or bin/): ok"

    tracked_env="$(git ls-files | grep -E '(^|/)\.env(\.|$)' | grep -v -E '^(\.env\.example|\.env\.smoke)$' || true)"
    if [ -n "$tracked_env" ]; then
        echo "FAIL: tracked .env file(s) other than .env.example and .env.smoke:" >&2
        echo "$tracked_env" >&2
        exit 1
    fi
    echo "hygiene (no tracked .env files except .env.example and .env.smoke): ok"

    go mod verify
    echo "hygiene (go mod verify): ok"

    bad_emails=""
    while IFS= read -r file; do
        [ -n "$file" ] || continue
        matches="$(grep -E -o '[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}' "$file" || true)"
        if [ -n "$matches" ]; then
            while IFS= read -r addr; do
                [ -n "$addr" ] || continue
                case "$addr" in
                    *.invalid|*.INVALID) ;;
                    *) bad_emails="${bad_emails}${file}: ${addr}"$'\n' ;;
                esac
            done <<< "$matches"
        fi
    done < <(find . -path ./.git -prune -o -path ./pb_data -prune -o -path ./bin -prune -o \
        \( -name '.env.example' \
        -o -name '.env.smoke' \
        -o -name '*_test.go' \
        -o -path '*/testdata/*' \
        -o -path '*/fixtures/*' \
        -o -name '*fixture*' \
        -o -path './scripts/*.py' \
        -o -path './docs/process/smoke-test.md' \
        \) -type f -print)

    if [ -n "$bad_emails" ]; then
        echo "FAIL: email-looking string(s) not using the .invalid TLD:" >&2
        printf '%s' "$bad_emails" >&2
        exit 1
    fi
    echo "hygiene (fixture/test emails use .invalid): ok"

    # Parchment drift check (decision 42). Last step; not part of gates or CI.
    if [ -f _my_works/design/check_tokens.py ]; then
        python3 _my_works/design/check_tokens.py internal/web/static/app.css
    else
        echo "PARCHMENT CHECK SKIPPED (no _my_works link)"
    fi

# Build and smoke-test the binary on a spare port with a temporary PB_DATA_DIR.
smoke port="8099": build
    #!/usr/bin/env bash
    set -euo pipefail

    tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/nidhi-seermai-smoke.XXXXXX")"
    pid=""
    cleanup() {
        if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
            kill -TERM "$pid" 2>/dev/null || true
            wait "$pid" 2>/dev/null || true
        fi
        rm -rf "$tmp_dir"
    }
    trap cleanup EXIT INT TERM

    PORT="{{port}}" \
    BIND="127.0.0.1" \
    PB_DATA_DIR="$tmp_dir" \
    AUTH_MODE="single" \
    APP_TZ="Asia/Kolkata" \
    AI_MODE="rules" \
    ADMIN_EMAIL="admin@example.invalid" \
    ADMIN_PASSWORD="smoke-admin-password" \
    USER_EMAIL="test-user-0@nidhi.invalid" \
    USER_PASSWORD="smoke-user-password" \
    ./bin/nidhi-seermai >"$tmp_dir/server.log" 2>&1 &
    pid=$!

    status=""
    for _ in $(seq 1 50); do
        status="$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:{{port}}/healthz" || true)"
        if [ "$status" = "200" ]; then
            echo "smoke: ok (HTTP 200 from http://127.0.0.1:{{port}}/healthz)"
            exit 0
        fi
        if ! kill -0 "$pid" 2>/dev/null; then
            echo "FAIL: server exited unexpectedly:" >&2
            cat "$tmp_dir/server.log" >&2
            exit 1
        fi
        sleep 0.2
    done

    echo "FAIL: timed out after 10s waiting for /healthz (last status: ${status:-none})" >&2
    cat "$tmp_dir/server.log" >&2
    exit 1

# Check out a PR number, branch name, or "main" in a sibling worktree and start the server.
# Usage: just try <ref> [port=8091]
try ref port="8091":
    #!/usr/bin/env bash
    set -euo pipefail

    ref="{{ref}}"
    port="{{port}}"

    # --- validate ref ---
    # Must match safe characters only.
    if ! echo "$ref" | grep -qE '^[A-Za-z0-9._/-]+$'; then
        echo "ERROR: ref '${ref}' contains characters that are not allowed." >&2
        echo "  Allowed: letters, digits, . _ / -" >&2
        exit 1
    fi
    # Reject double-dot traversal.
    if echo "$ref" | grep -q '\.\.'; then
        echo "ERROR: ref '${ref}' contains '..' which is not allowed." >&2
        exit 1
    fi
    # Reject leading dash.
    if echo "$ref" | grep -qE '^-'; then
        echo "ERROR: ref '${ref}' starts with '-' which is not allowed." >&2
        exit 1
    fi
    # Reject leading slash.
    if echo "$ref" | grep -qE '^/'; then
        echo "ERROR: ref '${ref}' starts with '/' which is not allowed." >&2
        exit 1
    fi

    # --- derive slug and worktree path ---
    slug="$(echo "$ref" | tr '/' '-')"
    repo_root="$(git rev-parse --show-toplevel)"
    # Resolve the repo parent using cd+pwd (portable; avoids realpath -m which macOS lacks).
    repo_parent="$(cd "$(dirname "$repo_root")" && pwd -P)"
    wt_path="${repo_parent}/nidhi-seermai-try-${slug}"

    # Safety: assert parent is the repo root's parent and basename starts correctly.
    wt_base="$(basename "$wt_path")"
    if ! echo "$wt_base" | grep -qE '^nidhi-seermai-try-'; then
        echo "ERROR: worktree basename '${wt_base}' does not start with 'nidhi-seermai-try-'." >&2
        exit 1
    fi

    # --- check port availability ---
    if (echo '' > /dev/tcp/127.0.0.1/"$port") 2>/dev/null; then
        echo "ERROR: port ${port} is already in use." >&2
        echo "  Stop the server listening on port ${port} and try again." >&2
        echo "  (tip: lsof -ti tcp:${port} | xargs kill  — only if you own the process)" >&2
        exit 1
    fi

    # --- fetch the ref ---
    if echo "$ref" | grep -qE '^[0-9]+$'; then
        echo "Fetching PR #${ref} from origin…"
        if ! git fetch origin "pull/${ref}/head"; then
            echo "ERROR: could not fetch PR #${ref} from origin." >&2
            echo "  Check that PR #${ref} exists and that the remote is reachable." >&2
            exit 1
        fi
    elif [ "$ref" = "main" ]; then
        echo "Fetching main from origin…"
        if ! git fetch origin main; then
            echo "ERROR: could not fetch 'main' from origin." >&2
            exit 1
        fi
    else
        echo "Fetching branch '${ref}' from origin…"
        if ! git fetch origin "$ref"; then
            echo "ERROR: could not fetch branch '${ref}' from origin." >&2
            echo "  Check that the branch exists on origin." >&2
            exit 1
        fi
    fi

    commit_sha="$(git rev-parse FETCH_HEAD)"
    commit_subject="$(git log -1 --format='%s' FETCH_HEAD)"

    # --- set up worktree ---
    # Check if path is a registered worktree of this repo.
    registered=""
    while IFS= read -r line; do
        if [ "$line" = "worktree ${wt_path}" ]; then
            registered="yes"
        fi
    done < <(git worktree list --porcelain)

    if [ -d "$wt_path" ] && [ -z "$registered" ]; then
        echo "ERROR: path '${wt_path}' exists but is NOT a registered worktree of this repo." >&2
        echo "  To remove it manually: rm -rf '${wt_path}'" >&2
        echo "  Then re-run: just try ${ref}" >&2
        exit 1
    fi

    if [ -n "$registered" ]; then
        echo "Worktree exists; updating to ${commit_sha::8}…"
        git -C "$wt_path" checkout --detach "$commit_sha"
        echo "Updated; existing test data kept. Run 'just try-clean ${ref}' for a fresh start."
    else
        echo "Creating worktree at ${wt_path}…"
        git worktree add --detach "$wt_path" "$commit_sha"
    fi

    # --- build in the worktree (do not rely on the target's own justfile) ---
    echo "Building in worktree…"
    (cd "$wt_path" && go build -o bin/nidhi-seermai ./cmd/server)

    # --- read credentials from .env.smoke in the INVOKING repo root ---
    smoke_env="${repo_root}/.env.smoke"
    if [ ! -f "$smoke_env" ]; then
        echo "ERROR: ${smoke_env} not found. It must exist in the invoking repo root." >&2
        exit 1
    fi

    admin_email=""
    admin_password=""
    user_email=""
    user_password=""
    test_user_email=""
    test_user_password=""

    while IFS= read -r envline; do
        envline="${envline%%#*}"   # strip inline comments
        envline="$(echo "$envline" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
        [ -z "$envline" ] && continue
        case "$envline" in
            ADMIN_EMAIL=*)        admin_email="${envline#ADMIN_EMAIL=}" ;;
            ADMIN_PASSWORD=*)     admin_password="${envline#ADMIN_PASSWORD=}" ;;
            USER_EMAIL=*)         user_email="${envline#USER_EMAIL=}" ;;
            USER_PASSWORD=*)      user_password="${envline#USER_PASSWORD=}" ;;
            TEST_USER_EMAIL=*)    test_user_email="${envline#TEST_USER_EMAIL=}" ;;
            TEST_USER_PASSWORD=*) test_user_password="${envline#TEST_USER_PASSWORD=}" ;;
        esac
    done < "$smoke_env"

    if [ -z "$test_user_email" ] || [ -z "$test_user_password" ]; then
        echo "ERROR: TEST_USER_EMAIL and TEST_USER_PASSWORD must both be set in ${smoke_env}." >&2
        exit 1
    fi

    # --- start the server in the background and stop it cleanly on exit/signal ---
    server_pid=""
    stopping=0
    cleanup() {
        if [ "$stopping" -eq 1 ]; then
            return
        fi
        stopping=1
        if [ -n "$server_pid" ] && kill -0 "$server_pid" 2>/dev/null; then
            kill -TERM "$server_pid" 2>/dev/null || true
            wait "$server_pid" 2>/dev/null || true
        fi
    }
    trap cleanup EXIT
    trap 'cleanup; exit 130' INT
    trap 'cleanup; exit 143' TERM

    env \
        ADMIN_EMAIL="$admin_email" \
        ADMIN_PASSWORD="$admin_password" \
        USER_EMAIL="$user_email" \
        USER_PASSWORD="$user_password" \
        TEST_USER_EMAIL="$test_user_email" \
        TEST_USER_PASSWORD="$test_user_password" \
        PORT="$port" \
        BIND="127.0.0.1" \
        PB_DATA_DIR="${wt_path}/pb_data" \
        AUTH_MODE="single" \
        APP_TZ="Asia/Kolkata" \
        AI_MODE="rules" \
        "${wt_path}/bin/nidhi-seermai" &
    server_pid=$!

    # --- poll /healthz up to 30s ---
    ready=0
    status=""
    for _ in $(seq 1 150); do
        if ! kill -0 "$server_pid" 2>/dev/null; then
            set +e
            wait "$server_pid"
            srv_rc=$?
            set -e
            server_pid=""
            echo "ERROR: server exited early with status ${srv_rc}." >&2
            if [ "$srv_rc" -eq 0 ]; then
                exit 1
            fi
            exit "$srv_rc"
        fi
        status="$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:${port}/healthz" || true)"
        if [ "$status" = "200" ]; then
            ready=1
            break
        fi
        sleep 0.2
    done

    if [ "$ready" -ne 1 ]; then
        echo "ERROR: timed out after 30s waiting for http://127.0.0.1:${port}/healthz (last status: ${status:-none})." >&2
        exit 1
    fi

    # --- seed test-user-1 (never abort the server if seeding fails) ---
    seed_status="seeded"
    if ! NS_SEED_USER_EMAIL="$test_user_email" \
         NS_SEED_USER_PASSWORD="$test_user_password" \
         python3 "${repo_root}/scripts/smoke-seed.py" \
             --base "http://127.0.0.1:${port}" \
             --if-empty; then
        seed_status="seeding failed (see warning above)"
        echo "WARNING: automatic seeding failed (for example, this ref may predate NS-077 so ${test_user_email} does not exist). Keeping server running; seed manually with 'just try-seed ${port}'." >&2
    fi

    # --- print banner ---
    echo ""
    echo "┌─────────────────────────────────────────────────────────────────┐"
    echo "│  nidhi-seermai try — ${ref}"
    echo "├─────────────────────────────────────────────────────────────────┤"
    echo "│  URL:          http://127.0.0.1:${port}/"
    echo "│  Admin UI:     http://127.0.0.1:${port}/_/"
    echo "│  Main user:    ${user_email}  /  ${user_password}  (empty, not seeded)"
    echo "│  Test user:    ${test_user_email}  /  ${test_user_password}  (${seed_status})"
    echo "│  Admin:        ${admin_email}  /  ${admin_password}"
    echo "│  Worktree:     ${wt_path}"
    echo "│  Commit:       ${commit_sha::12}  ${commit_subject}"
    echo "│  Cleanup:      just try-clean ${ref}"
    echo "├─────────────────────────────────────────────────────────────────┤"
    echo "│  Ctrl+C to stop the server."
    echo "└─────────────────────────────────────────────────────────────────┘"
    echo ""

    set +e
    wait "$server_pid"
    srv_rc=$?
    set -e
    server_pid=""
    exit "$srv_rc"

# Seed the Test account (TEST_USER_* in .env.smoke by default, never the main user) on a running try-server.
# Creates 61 recent expenses (3 in Trash) + financial-year history, 5 tags, 3 saved filters, 13 bills,
# paid history linked to bills, an archived category, 3 projects, and 3 category budgets.
# Extra flags (--if-empty, --bills-only, --projects-only, --budgets-only, --force) require an explicit port:
# `just try-seed --bills-only` fails (the flag lands in port).
# Usage: just try-seed [port=8091] [flags...]  (e.g. just try-seed 8091 --bills-only, just try-seed 8099 --force)
try-seed port="8091" *flags="":
    python3 scripts/smoke-seed.py --base http://127.0.0.1:{{port}} {{flags}}

# List all try worktrees (basename starts with nidhi-seermai-try-).
try-list:
    #!/usr/bin/env bash
    set -euo pipefail

    found=0
    path=""
    sha=""
    branch=""

    while IFS= read -r line; do
        case "$line" in
            worktree\ *)
                path="${line#worktree }"
                sha=""
                branch=""
                ;;
            HEAD\ *)
                sha="${line#HEAD }"
                ;;
            branch\ *|detached)
                branch="$line"
                ;;
            "")
                base="$(basename "$path")"
                if echo "$base" | grep -qE '^nidhi-seermai-try-'; then
                    found=1
                    short_sha="${sha::12}"
                    has_data=""
                    if [ -d "${path}/pb_data" ]; then
                        has_data="  [pb_data present]"
                    fi
                    echo "${path}  ${short_sha}${has_data}"
                fi
                path=""
                sha=""
                branch=""
                ;;
        esac
    done < <(git worktree list --porcelain; echo "")

    if [ "$found" -eq 0 ]; then
        echo "No try worktrees found."
    fi

# Remove a specific try worktree (just try-clean <ref>) or all of them (just try-clean).
try-clean ref="":
    #!/usr/bin/env bash
    set -euo pipefail

    repo_root="$(git rev-parse --show-toplevel)"
    repo_parent="$(cd "$(dirname "$repo_root")" && pwd -P)"

    # Collect all registered try worktrees from git worktree list --porcelain.
    declare -a registered_paths=()
    path=""
    while IFS= read -r line; do
        case "$line" in
            worktree\ *)
                path="${line#worktree }"
                ;;
            "")
                if [ -n "$path" ]; then
                    base="$(basename "$path")"
                    # Resolve path if it exists, otherwise compare as-is.
                    if [ -d "$path" ]; then
                        resolved="$(cd "$path" && pwd -P)"
                    else
                        resolved="$path"
                    fi
                    resolved_parent="$(dirname "$resolved")"
                    # Only include paths that are registered, match the prefix, and live in the repo parent.
                    if echo "$base" | grep -qE '^nidhi-seermai-try-' && [ "$resolved_parent" = "$repo_parent" ]; then
                        registered_paths+=("$path")
                    fi
                fi
                path=""
                ;;
        esac
    done < <(git worktree list --porcelain; echo "")

    # Determine which paths to remove.
    declare -a targets=()
    if [ -n "{{ref}}" ]; then
        slug="$(echo "{{ref}}" | tr '/' '-')"
        target_path="${repo_parent}/nidhi-seermai-try-${slug}"
        # Check it is registered.
        found_in_registered=0
        for rp in "${registered_paths[@]+"${registered_paths[@]}"}"; do
            # Normalize both for comparison.
            rp_resolved="$rp"
            if [ -d "$rp" ]; then rp_resolved="$(cd "$rp" && pwd -P)"; fi
            tp_resolved="$target_path"
            if [ -d "$target_path" ]; then tp_resolved="$(cd "$target_path" && pwd -P)"; fi
            if [ "$rp_resolved" = "$tp_resolved" ]; then
                found_in_registered=1
                targets+=("$rp")
                break
            fi
        done
        if [ "$found_in_registered" -eq 0 ]; then
            echo "Nothing to clean: no registered try worktree for ref '{{ref}}' found."
            exit 0
        fi
    else
        targets=("${registered_paths[@]+"${registered_paths[@]}"}")
    fi

    if [ "${#targets[@]}" -eq 0 ]; then
        echo "Nothing to clean."
        exit 0
    fi

    removed=0
    for wt in "${targets[@]}"; do
        binary="${wt}/bin/nidhi-seermai"
        if pgrep -f "$binary" >/dev/null 2>&1; then
            echo "REFUSE: a process is running from '${binary}'." >&2
            echo "  Stop the server first (Ctrl+C or kill \$(pgrep -f '${binary}')), then re-run." >&2
            continue
        fi
        echo "Removing worktree: ${wt}"
        git worktree remove --force "$wt"
        removed=$((removed + 1))
    done

    if [ "$removed" -eq 0 ]; then
        echo "Nothing to clean (or all targets are still running)."
    else
        echo "Removed ${removed} worktree(s)."
    fi

# Pre-tag checks for a release. Prints the tag commands; never tags or pushes.
# Usage: just release-check v1.0.0
release-check version:
    #!/usr/bin/env bash
    set -euo pipefail

    version="{{version}}"
    if ! [[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
        echo "FAIL: the version must look like v1.0.0 (got: $version)" >&2
        exit 1
    fi

    if [ "$(git branch --show-current)" != "main" ]; then
        echo "FAIL: not on main" >&2
        exit 1
    fi
    if [ -n "$(git status --porcelain)" ]; then
        echo "FAIL: the working tree is not clean" >&2
        exit 1
    fi
    git fetch -q origin --tags
    if [ "$(git rev-parse HEAD)" != "$(git rev-parse origin/main)" ]; then
        echo "FAIL: local main differs from origin/main (pull or push first)" >&2
        exit 1
    fi
    echo "release-check: main is clean and equal to origin/main"

    if git rev-parse -q --verify "refs/tags/${version}" >/dev/null || [ -n "$(git ls-remote --tags origin "refs/tags/${version}")" ]; then
        echo "FAIL: the tag ${version} already exists" >&2
        exit 1
    fi
    echo "release-check: tag ${version} is unused"

    if ! grep -q "const AppVersion = \"${version}\"" internal/ui/render.go; then
        echo "FAIL: AppVersion in internal/ui/render.go is not ${version}" >&2
        exit 1
    fi
    echo "release-check: AppVersion matches"

    account="$(gh api user -q .login 2>/dev/null || true)"
    if [ "$account" != "vteial" ]; then
        echo "WARN: gh is signed in as '${account}', not vteial"
    fi
    open_prs="$(gh pr list --state open --json number,title -q '.[] | "#\(.number) \(.title)"' 2>/dev/null || true)"
    if [ -n "$open_prs" ]; then
        echo "WARN: open PRs (hold them until the tag is made):"
        echo "$open_prs"
    fi

    just validate
    just smoke

    size="$(wc -c < bin/nidhi-seermai | tr -d ' ')"
    if [ "$size" -ge 40000000 ]; then
        echo "FAIL: the binary is ${size} bytes (limit 40000000)" >&2
        exit 1
    fi
    echo "release-check: binary is ${size} bytes (under 40 MB)"

    sha="$(git rev-parse HEAD)"
    echo
    echo "release-check: ok. Nothing was tagged. To release, run these two commands yourself:"
    echo "  git tag -a ${version} ${sha} -m \"Nidhi Seermai ${version}\""
    echo "  git push origin ${version}"
    echo "Then run: just release-verify ${version}"

# Verify a release after the owner has tagged and pushed it. Read-only.
# Usage: just release-verify v1.0.0
release-verify version:
    #!/usr/bin/env bash
    set -euo pipefail

    version="{{version}}"
    if ! [[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
        echo "FAIL: the version must look like v1.0.0 (got: $version)" >&2
        exit 1
    fi

    git fetch -q origin --tags
    if [ -z "$(git ls-remote --tags origin "refs/tags/${version}")" ]; then
        echo "FAIL: the tag ${version} is not on origin" >&2
        exit 1
    fi
    sha="$(git rev-parse "refs/tags/${version}^{commit}")"
    echo "release-verify: tag ${version} is on origin at ${sha}"

    if [ "$(git cat-file -t "refs/tags/${version}")" != "tag" ]; then
        echo "WARN: ${version} is a lightweight tag (an annotated tag is preferred)"
    fi
    if ! git merge-base --is-ancestor "$sha" origin/main; then
        echo "FAIL: the tagged commit is not in the history of origin/main" >&2
        exit 1
    fi
    echo "release-verify: the tagged commit is on main"

    if ! git show "${sha}:internal/ui/render.go" | grep -q "const AppVersion = \"${version}\""; then
        echo "FAIL: AppVersion at the tag is not ${version}" >&2
        exit 1
    fi
    echo "release-verify: AppVersion at the tag matches"

    repo="$(gh repo view --json nameWithOwner -q .nameWithOwner)"
    gates="$(gh api "repos/${repo}/commits/${sha}/check-runs" -q '.check_runs[] | select(.name=="gates") | .conclusion' | head -n 1)"
    if [ "$gates" != "success" ]; then
        echo "FAIL: the gates check for ${sha} is '${gates}', not success" >&2
        exit 1
    fi
    echo "release-verify: CI gates passed for the tagged commit"

    wt="$(mktemp -d "${TMPDIR:-/tmp}/nidhi-seermai-verify.XXXXXX")"
    cleanup() { git worktree remove --force "$wt" >/dev/null 2>&1 || true; }
    trap cleanup EXIT
    git worktree add -q --detach "$wt" "$sha"
    (cd "$wt" && go build -o bin/nidhi-seermai ./cmd/server)
    size="$(wc -c < "$wt/bin/nidhi-seermai" | tr -d ' ')"
    echo "release-verify: a clean build from the tag works (${size} bytes)"

    # Release assets check for v1.13.0 and later (BN-8). Older versions never attached binaries.
    ver_ge() {
        awk -v a="$1" -v b="$2" 'BEGIN {
            na = split(a, av, "."); nb = split(b, bv, ".");
            n = (na > nb ? na : nb);
            for (i = 1; i <= n; i++) {
                ai = (i <= na ? av[i] + 0 : 0);
                bi = (i <= nb ? bv[i] + 0 : 0);
                if (ai > bi) exit 0;
                if (ai < bi) exit 1;
            }
            exit 0;
        }'
    }

    if ver_ge "${version#v}" "1.13.0"; then
        if ! release_info="$(gh release view "$version" --json isDraft,assets -q '(.isDraft | tostring), (.assets[].name)' 2>/dev/null)"; then
            echo "NOTE: no GitHub Release exists for ${version} yet; wait for the Release workflow to finish and publish the draft, then run just release-verify ${version} again."
        else
            is_draft="$(printf '%s\n' "$release_info" | head -n 1)"
            if [ "$is_draft" = "true" ]; then
                echo "NOTE: Release ${version} is still a draft; wait for the Release workflow if still running, publish the draft in the browser, then run just release-verify ${version} again."
            else
                expected_assets=(
                    "nidhi-seermai_${version}_macos_arm64.tar.gz"
                    "nidhi-seermai_${version}_macos_amd64.tar.gz"
                    "nidhi-seermai_${version}_windows_amd64.zip"
                    "SHA256SUMS"
                )
                actual_assets=()
                while IFS= read -r asset_name; do
                    [ -n "$asset_name" ] && actual_assets+=("$asset_name")
                done < <(printf '%s\n' "$release_info" | tail -n +2)

                missing=()
                for exp in "${expected_assets[@]}"; do
                    found=0
                    for act in "${actual_assets[@]+"${actual_assets[@]}"}"; do
                        if [ "$act" = "$exp" ]; then
                            found=1
                            break
                        fi
                    done
                    if [ "$found" -eq 0 ]; then
                        missing+=("$exp")
                    fi
                done

                extra=()
                for act in "${actual_assets[@]+"${actual_assets[@]}"}"; do
                    found=0
                    for exp in "${expected_assets[@]}"; do
                        if [ "$act" = "$exp" ]; then
                            found=1
                            break
                        fi
                    done
                    if [ "$found" -eq 0 ]; then
                        extra+=("$act")
                    fi
                done

                if [ "${#missing[@]}" -gt 0 ] || [ "${#extra[@]}" -gt 0 ]; then
                    if [ "${#missing[@]}" -gt 0 ]; then
                        echo "FAIL: published Release ${version} is missing asset(s): ${missing[*]}" >&2
                    fi
                    if [ "${#extra[@]}" -gt 0 ]; then
                        echo "FAIL: published Release ${version} has unexpected extra asset(s): ${extra[*]}" >&2
                    fi
                    exit 1
                fi
                echo "release-verify: published Release ${version} has all 4 assets (${expected_assets[*]})"
            fi
        fi
    fi

    echo "release-verify: ok"

# Optional: scan Go dependencies for known vulnerabilities (requires network).
vuln:
    go run golang.org/x/vuln/cmd/govulncheck@latest ./...

# Delete ./pb_data after confirmation (WARNING: permanently deletes all local data).
[confirm]
reset-data:
    #!/usr/bin/env bash
    set -euo pipefail

    repo_root="$(git rev-parse --show-toplevel)"
    target="${repo_root}/pb_data"

    if [ "$(pwd -P)" != "$(cd "$repo_root" && pwd -P)" ]; then
        echo "FAIL: reset-data must be run from the repo root (${repo_root})." >&2
        exit 1
    fi
    if [ -L "$target" ] || [ ! -d "$target" ]; then
        echo "FAIL: ${target} is not a directory inside the repo root." >&2
        exit 1
    fi

    rm -rf "$target"
    echo "reset-data: removed ${target}"

# Remove build artifacts in bin/.
clean:
    rm -rf bin
# Deploy to this machine's own environment (OOR-011). The machine guard refuses the wrong target.
# Usage: just deploy staging | just deploy private v1.1.0 | just deploy staging pull/62/head --dry-run
deploy target ref="" *flags="":
    bash scripts/deploy.sh deploy "{{target}}" "{{ref}}" {{flags}}
# Show this machine, its deploy role, how it was decided and whether the app runs.
deploy-check:
    bash scripts/deploy.sh check
# Show the role, the deployed ref and sha, /healthz and whether the listener is our binary.
deploy-status:
    bash scripts/deploy.sh status
# Stop the deployed app (private: launchctl bootout; staging: the recorded background process).
deploy-stop:
    bash scripts/deploy.sh stop
# Tail the deployed app's logs (private only; staging logs to its terminal).
deploy-logs:
    bash scripts/deploy.sh logs
# Stop-safe verified copy of the deployed data to _shared/backups/nidhi-seermai.
deploy-backup:
    bash scripts/deploy.sh backup
# Wipe and re-seed ONLY the Test account on a running deployed instance after typed confirmation.
test-reseed target *flags="":
    bash scripts/deploy.sh test-reseed "{{target}}" {{flags}}

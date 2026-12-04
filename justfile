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

# Build the oorangadi server binary.
build:
    go build -o bin/oorangadi ./cmd/server

# Build and run the server locally (loads .env when present).
run: build
    ./bin/oorangadi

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

    tracked_env="$(git ls-files | grep -E '(^|/)\.env(\.|$)' | grep -v '^\.env\.example$' || true)"
    if [ -n "$tracked_env" ]; then
        echo "FAIL: tracked .env file(s) other than .env.example:" >&2
        echo "$tracked_env" >&2
        exit 1
    fi
    echo "hygiene (no tracked .env files): ok"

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
    done < <(find . -path ./.git -prune -o -path ./pb_data -prune -o -path ./bin -prune -o \( -name '.env.example' -o -name '*_test.go' -o -path '*/testdata/*' -o -path '*/fixtures/*' -o -name '*fixture*' \) -type f -print)

    if [ -n "$bad_emails" ]; then
        echo "FAIL: email-looking string(s) not using the .invalid TLD:" >&2
        printf '%s' "$bad_emails" >&2
        exit 1
    fi
    echo "hygiene (fixture/test emails use .invalid): ok"

# Build and smoke-test the binary on a spare port with a temporary PB_DATA_DIR.
smoke port="8099": build
    #!/usr/bin/env bash
    set -euo pipefail

    tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/oorangadi-smoke.XXXXXX")"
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
    USER_EMAIL="user@example.invalid" \
    USER_PASSWORD="smoke-user-password" \
    ./bin/oorangadi >"$tmp_dir/server.log" 2>&1 &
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

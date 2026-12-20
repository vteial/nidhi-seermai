#!/usr/bin/env bash
# Smoke-test a packaged Nidhi Seermai release archive (BN-5).
# Usage: scripts/smoke-archive.sh <archive> <version>
# Compatible with macOS bash 3.2 and Git Bash on Windows.
set -euo pipefail

if [ "$#" -ne 2 ]; then
    echo "Usage: $0 <archive> <version>" >&2
    exit 1
fi

archive="$1"
version="$2"

if [ ! -f "$archive" ]; then
    echo "FAIL: archive not found: ${archive}" >&2
    exit 1
fi
if ! echo "$version" | grep -qE '^v[0-9]+\.[0-9]+\.[0-9]+$'; then
    echo "FAIL: version '${version}' must match ^v[0-9]+\\.[0-9]+\\.[0-9]+\$" >&2
    exit 1
fi

archive_dir="$(cd "$(dirname "$archive")" && pwd -P)"
archive_base="$(basename "$archive")"
archive_abs="${archive_dir}/${archive_base}"

is_windows=0
case "$(uname -s 2>/dev/null || echo unknown)" in
    MINGW*|MSYS*|CYGWIN*) is_windows=1 ;;
esac

case "$archive_base" in
    *.zip)
        bin_name="nidhi-seermai.exe"
        ;;
    *.tar.gz)
        bin_name="nidhi-seermai"
        ;;
    *)
        echo "FAIL: unsupported archive extension: ${archive_base} (expected .tar.gz or .zip)" >&2
        exit 1
        ;;
esac

work_dir="$(mktemp -d "${TMPDIR:-/tmp}/nidhi-seermai-smoke-archive.XXXXXX")"
mkdir -p "${work_dir}/unpack" "${work_dir}/other-cwd"

server_pid=""
server_winpid=""

stop_server() {
    local waited=0
    if [ -z "$server_pid" ]; then
        return 0
    fi
    if kill -0 "$server_pid" 2>/dev/null; then
        kill "$server_pid" 2>/dev/null || true
        while [ "$waited" -lt 25 ]; do
            if ! kill -0 "$server_pid" 2>/dev/null; then
                break
            fi
            sleep 0.2
            waited=$((waited + 1))
        done
    fi
    if kill -0 "$server_pid" 2>/dev/null; then
        if [ "$is_windows" -eq 1 ] && command -v taskkill >/dev/null 2>&1; then
            local kpid="${server_winpid:-$server_pid}"
            taskkill //F //PID "$kpid" >/dev/null 2>&1 || true
        fi
        kill -9 "$server_pid" 2>/dev/null || true
    fi
    wait "$server_pid" 2>/dev/null || true
    server_pid=""
    server_winpid=""
}

cleanup() {
    stop_server
    rm -rf "$work_dir"
}
trap cleanup EXIT INT TERM

# Unpack with tar -xf (handles .tar.gz and .zip on macOS and Windows 10+); fall back to unzip, then PowerShell Expand-Archive on Windows.
unpacked=0
tried="tar -xf"
if tar -xf "$archive_abs" -C "${work_dir}/unpack" 2>/dev/null; then
    unpacked=1
elif [ "$bin_name" = "nidhi-seermai.exe" ]; then
    if command -v unzip >/dev/null 2>&1; then
        rm -rf "${work_dir}/unpack"
        mkdir -p "${work_dir}/unpack"
        tried="${tried}, unzip"
        if unzip -q "$archive_abs" -d "${work_dir}/unpack" 2>/dev/null; then
            unpacked=1
        fi
    fi
    if [ "$unpacked" -eq 0 ] && [ "$is_windows" -eq 1 ] && command -v powershell >/dev/null 2>&1 && command -v cygpath >/dev/null 2>&1; then
        rm -rf "${work_dir}/unpack"
        mkdir -p "${work_dir}/unpack"
        tried="${tried}, powershell Expand-Archive"
        win_archive_ps="$(cygpath -w "$archive_abs" | sed "s/'/''/g")"
        win_unpack_ps="$(cygpath -w "${work_dir}/unpack" | sed "s/'/''/g")"
        if powershell -NoProfile -Command "Expand-Archive -LiteralPath '${win_archive_ps}' -DestinationPath '${win_unpack_ps}' -Force" 2>/dev/null; then
            unpacked=1
        fi
    fi
fi
if [ "$unpacked" -ne 1 ]; then
    echo "FAIL: could not unpack archive ${archive_base} (tried: ${tried})" >&2
    exit 1
fi

# Assert exactly one top-level directory.
top_count=0
app_dir=""
for item in "${work_dir}/unpack"/*; do
    [ -e "$item" ] || continue
    top_count=$((top_count + 1))
    app_dir="$item"
done
if [ "$top_count" -ne 1 ] || [ ! -d "$app_dir" ]; then
    echo "FAIL: archive must unpack to exactly one top-level folder (found ${top_count})" >&2
    exit 1
fi

# Refuse forbidden files anywhere inside the unpacked tree.
forbidden="$(find "${work_dir}/unpack" \( -name 'pb_data' -o -name '.env' -o -name '.env.*' -o -name 'nidhi-seermai.env' \) -print)"
if [ -n "$forbidden" ]; then
    echo "FAIL: forbidden file or directory found in archive:" >&2
    echo "$forbidden" >&2
    exit 1
fi

# Assert the 7 required files exist and no extra files exist.
for req in \
    "$bin_name" \
    "LICENSE" \
    "NOTICE" \
    "THIRD-PARTY-NOTICES.txt" \
    "nidhi-seermai.env.example" \
    "START-HERE.txt" \
    "SOURCE.txt"; do
    if [ ! -f "${app_dir}/${req}" ]; then
        echo "FAIL: missing required file in archive: ${req}" >&2
        exit 1
    fi
done

file_count="$(find "$app_dir" -type f | wc -l | tr -d ' ')"
if [ "$file_count" -ne 7 ]; then
    echo "FAIL: expected exactly 7 files in archive folder, found ${file_count}" >&2
    exit 1
fi

dir_count="$(find "$app_dir" -mindepth 1 -type d | wc -l | tr -d ' ')"
if [ "$dir_count" -ne 0 ]; then
    echo "FAIL: expected no subdirectories in archive folder, found ${dir_count}" >&2
    exit 1
fi

if [ "$bin_name" = "nidhi-seermai" ] && [ ! -x "${app_dir}/${bin_name}" ]; then
    echo "FAIL: binary is not executable: ${bin_name}" >&2
    exit 1
fi

if grep -q '@' "${app_dir}/START-HERE.txt"; then
    echo "FAIL: unreplaced '@' placeholder found in START-HERE.txt" >&2
    exit 1
fi

# Copy example env file unchanged beside the program.
cp "${app_dir}/nidhi-seermai.env.example" "${app_dir}/nidhi-seermai.env"

# Extract USER_EMAIL and USER_PASSWORD from nidhi-seermai.env without ever printing them.
read_env_key() {
    local want="$1"
    local file="$2"
    local line key val
    while IFS= read -r line || [ -n "$line" ]; do
        line="$(printf '%s' "$line" | tr -d '\r')"
        case "$line" in
            ""|\#*) continue ;;
            *=*)
                key="${line%%=*}"
                val="${line#*=}"
                if [ "$key" = "$want" ]; then
                    printf '%s' "$val"
                    return 0
                fi
                ;;
        esac
    done < "$file"
    return 1
}

user_email="$(read_env_key USER_EMAIL "${app_dir}/nidhi-seermai.env" || true)"
user_password="$(read_env_key USER_PASSWORD "${app_dir}/nidhi-seermai.env" || true)"
if [ -z "$user_email" ] || [ -z "$user_password" ]; then
    echo "FAIL: nidhi-seermai.env.example is missing USER_EMAIL or USER_PASSWORD" >&2
    exit 1
fi

# Pick a free high port different from the env file's PORT=8090.
pick_port() {
    if command -v python3 >/dev/null 2>&1; then
        python3 -c '
import socket
while True:
    s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    s.bind(("127.0.0.1", 0))
    p = s.getsockname()[1]
    s.close()
    if p != 8090:
        print(p)
        break
'
        return $?
    fi
    if command -v python >/dev/null 2>&1; then
        python -c '
import socket
while True:
    s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    s.bind(("127.0.0.1", 0))
    p = s.getsockname()[1]
    s.close()
    if p != 8090:
        print(p)
        break
'
        return $?
    fi
    local p
    for p in $(seq 18400 18500); do
        if ! (echo '' > /dev/tcp/127.0.0.1/"$p") 2>/dev/null; then
            echo "$p"
            return 0
        fi
    done
    return 1
}

port="$(pick_port)"
if [ -z "$port" ] || [ "$port" = "8090" ]; then
    echo "FAIL: could not pick a free high port other than 8090" >&2
    exit 1
fi

# Start binary from a DIFFERENT cwd with a real PORT env var (must override PORT=8090 in env file).
(
    cd "${work_dir}/other-cwd"
    unset BIND PB_DATA_DIR AUTH_MODE APP_TZ AI_MODE \
        ADMIN_EMAIL ADMIN_PASSWORD USER_EMAIL USER_PASSWORD \
        TEST_USER_EMAIL TEST_USER_PASSWORD DATA_COPY
    export PORT="$port"
    exec "${app_dir}/${bin_name}" >"${work_dir}/server.log" 2>&1
) &
server_pid=$!
if [ "$is_windows" -eq 1 ] && [ -r "/proc/${server_pid}/winpid" ]; then
    server_winpid="$(tr -d '\r\n' < "/proc/${server_pid}/winpid" 2>/dev/null || true)"
fi

base_url="http://127.0.0.1:${port}"

# Poll GET /healthz for up to 30 seconds.
ready=0
status=""
for _ in $(seq 1 150); do
    if ! kill -0 "$server_pid" 2>/dev/null; then
        echo "FAIL: server exited early before becoming healthy" >&2
        cat "${work_dir}/server.log" >&2 || true
        exit 1
    fi
    status="$(curl -s -o /dev/null -w '%{http_code}' "${base_url}/healthz" || true)"
    if [ "$status" = "200" ]; then
        ready=1
        break
    fi
    sleep 0.2
done

if [ "$ready" -ne 1 ]; then
    echo "FAIL: timed out after 30s waiting for ${base_url}/healthz (last status: ${status:-none})" >&2
    cat "${work_dir}/server.log" >&2 || true
    exit 1
fi

# GET /login must return 200 and show "Nidhi Seermai <version>".
login_body="${work_dir}/login.html"
login_status="$(curl -sS -o "$login_body" -w '%{http_code}' "${base_url}/login")"
if [ "$login_status" != "200" ]; then
    echo "FAIL: GET /login returned HTTP ${login_status}, expected 200" >&2
    exit 1
fi
expected_footer="Nidhi Seermai ${version}"
if ! grep -qF "$expected_footer" "$login_body"; then
    echo "FAIL: GET /login does not contain '${expected_footer}'" >&2
    exit 1
fi

# POST /login with the example file's credentials via curl stdin config (never prints secrets or cookies).
post_headers="${work_dir}/login-headers.txt"
post_status="$(
    {
        printf 'data-urlencode = "email=%s"\n' "$user_email"
        printf 'data-urlencode = "password=%s"\n' "$user_password"
    } | curl -sS -o /dev/null -D "$post_headers" -w '%{http_code}' -X POST -K - "${base_url}/login"
)"
if [ "$post_status" != "303" ]; then
    echo "FAIL: POST /login returned HTTP ${post_status}, expected 303" >&2
    exit 1
fi
if ! grep -qi '^set-cookie:' "$post_headers"; then
    echo "FAIL: POST /login did not set a session cookie" >&2
    exit 1
fi

# pb_data/data.db must exist beside the program and nowhere else under work_dir.
if [ ! -f "${app_dir}/pb_data/data.db" ]; then
    echo "FAIL: expected ${app_dir}/pb_data/data.db to exist beside the program" >&2
    exit 1
fi
if [ -e "${work_dir}/other-cwd/pb_data" ]; then
    echo "FAIL: pb_data was created in cwd instead of beside the program" >&2
    exit 1
fi
db_matches="$(find "$work_dir" -name 'data.db' -print)"
db_count="$(printf '%s\n' "$db_matches" | grep -c . || true)"
if [ "$db_count" -ne 1 ]; then
    echo "FAIL: expected exactly 1 data.db beside the program, found ${db_count}" >&2
    exit 1
fi

stop_server

echo "smoke-archive: ok (${archive_base}, ${version}, port=${port}, healthz=200, login=200, post-login=303, cookie=set, pb_data=beside-binary)"

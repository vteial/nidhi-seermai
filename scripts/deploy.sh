#!/usr/bin/env bash
# Nidhi Seermai deploy tool (OOR-011, renamed in NS-043). Run through `just`, or directly:
#   bash scripts/deploy.sh deploy <staging|private> [ref] [--dry-run]
#   bash scripts/deploy.sh test-reseed <staging|private> [--dry-run]
#   bash scripts/deploy.sh rename-home [--dry-run]   (one-time move from the old "oorangadi" names)
#   bash scripts/deploy.sh check | status | stop | logs | backup
#   bash scripts/deploy.sh offsite-install [--dry-run]   (private only; writes the iCloud copy agent plist)
# Docs: docs/process/deploy.md. Works with macOS /bin/bash 3.2.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
REPO="$(cd "$SCRIPT_DIR/.." && pwd -P)"

LABEL="local.nidhi-seermai"
STAGING_PORT=8190
PRIVATE_PORT=9090
MAX_BINARY_BYTES=40000000
MIN_FREE_KB_MARGIN=204800 # 200 MB beyond the data copy, for the build and logs
APP_KEYS="PORT AUTH_MODE APP_TZ AI_MODE ADMIN_EMAIL ADMIN_PASSWORD USER_EMAIL USER_PASSWORD TEST_USER_EMAIL TEST_USER_PASSWORD"

say() { printf '%s\n' "$*"; }
warn() { printf 'WARN: %s\n' "$*" >&2; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }
step() { printf '\n[%s] %s\n' "$1" "$2"; }

# ---------------------------------------------------------------- old variable names

# The variables were renamed from OORANGADI_* to NIDHI_SEERMAI_* (NS-043). There is no fallback:
# an old test variable that was silently ignored could point a run at the REAL home.
for _old in $(env | sed -n 's/^\(OORANGADI_[A-Za-z0-9_]*\)=.*/\1/p'); do
    die "$_old is no longer used. Set NIDHI_SEERMAI_${_old#OORANGADI_} instead (the variables were renamed in v1.6.0). Nothing was run."
done

# ---------------------------------------------------------------- paths / test mode

REAL_PROD_HOME="${HOME}/prod-home"

# canon_path <path>: physical path (symlinks resolved) of the nearest existing part, plus the rest.
# A symlink as the last component is followed even when its target does not exist yet.
canon_path() {
    local p="$1" n=0 t d c
    while [ -L "$p" ] && [ "$n" -lt 20 ]; do
        t="$(readlink "$p")"
        case "$t" in /*) p="$t" ;; *) p="$(dirname "$p")/$t" ;; esac
        n=$((n + 1))
    done
    if [ -d "$p" ]; then (cd -P "$p" && pwd -P); return; fi
    d="$(dirname "$p")"
    c="$(canon_path "$d")"
    if [ "$c" = "/" ]; then printf '/%s\n' "$(basename "$p")"; else printf '%s/%s\n' "$c" "$(basename "$p")"; fi
}

# under_tmp <canonical path>: true when it lies below the system temp folder ($TMPDIR, /tmp, /private/tmp).
under_tmp() {
    local c="$1" r cr home_c
    home_c="$(canon_path "$HOME")"
    for r in "${TMPDIR:-}" /tmp /private/tmp; do
        [ -n "$r" ] && [ -d "$r" ] || continue
        cr="$(cd -P "$r" && pwd -P)"
        [ "$cr" = "/" ] && continue
        [ "$cr" = "$home_c" ] && continue
        case "$c" in "$cr"/*) return 0 ;; esac
    done
    return 1
}

PH="$REAL_PROD_HOME"
TEST_MODE=0
if [ -n "${NIDHI_SEERMAI_PROD_HOME:-}" ]; then
    PH="$NIDHI_SEERMAI_PROD_HOME"
    while [ "${#PH}" -gt 1 ] && [ "${PH%/}" != "$PH" ]; do PH="${PH%/}"; done
    case "$PH" in /*) ;; *) die "NIDHI_SEERMAI_PROD_HOME must be an absolute path (got '$PH')" ;; esac
    case "$PH" in
        *//*|*/./*|*/.|*/../*|*/..)
            die "NIDHI_SEERMAI_PROD_HOME ('$PH') must not contain '//', '/./' or '..'; give the plain folder path" ;;
    esac
    canon_ph="$(canon_path "$PH")"
    canon_real="$(canon_path "$REAL_PROD_HOME")"
    if [ "$canon_ph" = "$canon_real" ]; then
        PH="$REAL_PROD_HOME" # an alias of the real folder: it is the real folder, no test mode
    elif under_tmp "$canon_ph"; then
        TEST_MODE=1
    else
        warn "NIDHI_SEERMAI_PROD_HOME ($PH) is outside the system temp folder: used as the prod home, but test hooks are ignored"
    fi
fi
valid_port() {
    case "$1" in ''|*[!0-9]*) return 1 ;; esac
    [ "$1" -ge 1 ] && [ "$1" -le 65535 ]
}
if [ "$TEST_MODE" -eq 0 ]; then
    for v in NIDHI_SEERMAI_FAKE_HW_MODEL NIDHI_SEERMAI_FAKE_HOSTNAME NIDHI_SEERMAI_SKIP_LAUNCHD NIDHI_SEERMAI_TEST_NO_EXEC NIDHI_SEERMAI_TEST_PRIVATE_PORT NIDHI_SEERMAI_TEST_STAGING_PORT NIDHI_SEERMAI_TEST_CONFIRM_REPLY; do
        if [ -n "${!v:-}" ]; then
            warn "$v is set but ignored: test hooks work only when NIDHI_SEERMAI_PROD_HOME is a folder under the system temp directory that is not the real ${REAL_PROD_HOME}"
            unset "$v"
        fi
    done
else
    if [ -n "${NIDHI_SEERMAI_TEST_PRIVATE_PORT:-}" ]; then
        valid_port "$NIDHI_SEERMAI_TEST_PRIVATE_PORT" || die "NIDHI_SEERMAI_TEST_PRIVATE_PORT must be a port number 1..65535 (got '$NIDHI_SEERMAI_TEST_PRIVATE_PORT')"
        PRIVATE_PORT="$NIDHI_SEERMAI_TEST_PRIVATE_PORT"
    fi
    if [ -n "${NIDHI_SEERMAI_TEST_STAGING_PORT:-}" ]; then
        valid_port "$NIDHI_SEERMAI_TEST_STAGING_PORT" || die "NIDHI_SEERMAI_TEST_STAGING_PORT must be a port number 1..65535 (got '$NIDHI_SEERMAI_TEST_STAGING_PORT')"
        STAGING_PORT="$NIDHI_SEERMAI_TEST_STAGING_PORT"
    fi
fi
ROOT="$PH/nidhi-seermai"
APP="$ROOT/app"
DATA="$ROOT/data"
ENVDIR="$ROOT/env"
ENVF="$ENVDIR/.env"
RUN="$ROOT/run"
SHARED="$PH/_shared"
BKP="$SHARED/backups/nidhi-seermai"
LOGS="$SHARED/logs/nidhi-seermai"
PLIST_DIR="$SHARED/launchd"
PLIST="$PLIST_DIR/$LABEL.plist"
OFFSITE_LABEL="local.nidhi-seermai.offsite"
OFFSITE_PLIST="$PLIST_DIR/$OFFSITE_LABEL.plist"
OFFSITE_STATUS="$RUN/OFFSITE"
ROLE_FILE="$SHARED/machine-role"
# The pre-v1.6.0 names, used only by `rename-home`.
OLD_ROOT="$PH/oorangadi"
OLD_BKP="$SHARED/backups/oorangadi"
OLD_LOGS="$SHARED/logs/oorangadi"
OLD_LABEL="local.oorangadi"

# ---------------------------------------------------------------- machine guard

hw_model() {
    if [ "$TEST_MODE" -eq 1 ] && [ -n "${NIDHI_SEERMAI_FAKE_HW_MODEL:-}" ]; then
        printf '%s' "$NIDHI_SEERMAI_FAKE_HW_MODEL"
    else
        sysctl -n hw.model 2>/dev/null || printf 'unknown'
    fi
}
host_name() {
    if [ "$TEST_MODE" -eq 1 ] && [ -n "${NIDHI_SEERMAI_FAKE_HOSTNAME:-}" ]; then
        printf '%s' "$NIDHI_SEERMAI_FAKE_HOSTNAME"
    else
        scutil --get LocalHostName 2>/dev/null || hostname -s 2>/dev/null || printf 'unknown'
    fi
}

ROLE=""
ROLE_HOW=""
ROLE_ERR=""
# Sets ROLE and ROLE_HOW, or ROLE_ERR (no role). Never creates anything.
resolve_role() {
    ROLE=""; ROLE_HOW=""; ROLE_ERR=""
    local model word
    model="$(hw_model)"
    if [ -e "$ROLE_FILE" ]; then
        word="$(tr -d '[:space:]' < "$ROLE_FILE" 2>/dev/null || true)"
        case "$word" in
            staging|private) ROLE="$word"; ROLE_HOW="role file $ROLE_FILE" ;;
            *) ROLE_ERR="The role file $ROLE_FILE must hold the single word 'staging' or 'private' (found '$word'). Fix it by hand." ;;
        esac
        return 0
    fi
    case "$model" in
        iMac*) ROLE="private"; ROLE_HOW="hw.model '$model' (starts with iMac); no role file at $ROLE_FILE" ;;
        MacBook*) ROLE="staging"; ROLE_HOW="hw.model '$model' (starts with MacBook); no role file at $ROLE_FILE" ;;
        *) ROLE_ERR="No role for this machine: hw.model '$model' is neither iMac* nor MacBook*, and there is no role file. Create one by hand: mkdir -p '$SHARED' && echo staging > '$ROLE_FILE'  (or 'private')." ;;
    esac
}

guard_fail() {
    printf 'REFUSED: %s\n' "$1" >&2
    exit 2
}

# Resolves the role or refuses (exit 2). Used by every command except `check`.
guard_role() {
    resolve_role
    if [ -n "$ROLE_ERR" ]; then
        guard_fail "This machine ($(host_name), $(hw_model)): $ROLE_ERR"
    fi
}

guard_target() {
    local target="$1" where
    guard_role
    if [ "$target" != "$ROLE" ]; then
        if [ "$target" = "private" ]; then where="the private-prod machine"; else where="the staging machine"; fi
        guard_fail "This machine ($(host_name), $(hw_model)) is role '$ROLE' (decided by $ROLE_HOW). 'deploy $target' runs only on $where. Run 'just deploy $ROLE' here instead. To change this machine's role, edit $ROLE_FILE by hand (one word: staging or private); no flag overrides the guard."
    fi
}

# ---------------------------------------------------------------- helpers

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

check_go() {
    local gomod="$1" req got
    command -v go >/dev/null 2>&1 || die "go is not installed (brew install go)"
    req="$(awk '/^go[[:space:]]+[0-9]/{print $2; exit}' "$gomod")"
    got="$(go version | awk '{print $3}' | sed 's/^go//')"
    ver_ge "$got" "$req" || die "go $got found, but go.mod requires at least $req"
    say "  go $got (go.mod requires >= $req)"
}

validate_ref() {
    local ref="$1"
    printf '%s' "$ref" | grep -qE '^[A-Za-z0-9._/-]+$' || die "ref '$ref' has characters that are not allowed (letters, digits, . _ / - only)"
    case "$ref" in
        *..*) die "ref '$ref' contains '..'" ;;
        -*) die "ref '$ref' starts with '-'" ;;
        /*) die "ref '$ref' starts with '/'" ;;
    esac
}

env_get() { # key -> value from env/.env (last wins), empty if absent
    [ -f "$ENVF" ] || return 0
    local v
    v="$(awk -F= -v k="$1" '$1 == k { sub(/^[^=]*=/, ""); v = $0 } END { print v }' "$ENVF" | tr -d '\r')"
    v="$(printf '%s' "$v" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')"
    case "$v" in
        \"*\") v="${v#\"}"; v="${v%\"}" ;;
        \'*\') v="${v#\'}"; v="${v%\'}" ;;
    esac
    printf '%s\n' "$v"
}

env_has_active_key() { # key -> 0 if an uncommented KEY= line exists in env/.env
    [ -f "$ENVF" ] || return 1
    grep -qE "^[[:space:]]*$1=" "$ENVF"
}

env_has_placeholders() {
    [ -f "$ENVF" ] || return 1
    awk '
        /^[[:space:]]*#/ || /^[[:space:]]*$/ { next }
        /change-me/ { found = 1; exit }
        /^[[:space:]]*TEST_USER_EMAIL=/ { next }
        /\.invalid/ { found = 1; exit }
        END { exit(found ? 0 : 1) }
    ' "$ENVF"
}

lower_ascii() { printf '%s' "$1" | tr '[:upper:]' '[:lower:]'; }

append_staging_test_keys() {
    local has_newline=1
    if [ -s "$ENVF" ] && [ -n "$(tail -c 1 "$ENVF" 2>/dev/null || true)" ]; then
        has_newline=0
    fi
    {
        [ "$has_newline" -eq 1 ] || printf '\n'
        printf '# Test account (NS-087): seeded after each deploy. passpass is for staging only.\n'
        printf 'TEST_USER_EMAIL=test-user-1@nidhi.invalid\n'
        printf 'TEST_USER_PASSWORD=passpass\n'
    } >> "$ENVF"
}

# validate_test_env_msg <target>: prints error message if TEST_USER_* in env/.env is invalid; empty otherwise.
validate_test_env_msg() {
    local target="$1" test_email test_pw user_email admin_email
    [ -f "$ENVF" ] || return 0
    test_email="$(env_get TEST_USER_EMAIL)"
    test_pw="$(env_get TEST_USER_PASSWORD)"
    [ -z "$test_email" ] && [ -z "$test_pw" ] && return 0
    if [ -n "$test_email" ] && [ -z "$test_pw" ]; then
        printf '%s' "TEST_USER_EMAIL is set in $ENVF, but TEST_USER_PASSWORD is missing or empty. Set TEST_USER_PASSWORD (at least 8 characters) or remove TEST_USER_EMAIL."
        return 0
    fi
    if [ -z "$test_email" ] && [ -n "$test_pw" ]; then
        printf '%s' "TEST_USER_PASSWORD is set in $ENVF, but TEST_USER_EMAIL is missing or empty. Set TEST_USER_EMAIL or remove TEST_USER_PASSWORD."
        return 0
    fi
    user_email="$(env_get USER_EMAIL)"
    admin_email="$(env_get ADMIN_EMAIL)"
    if [ -n "$user_email" ] && [ "$(lower_ascii "$test_email")" = "$(lower_ascii "$user_email")" ]; then
        printf '%s' "TEST_USER_EMAIL in $ENVF equals USER_EMAIL ($test_email). Set TEST_USER_EMAIL to a distinct address (for example test-user-1@nidhi.invalid)."
        return 0
    fi
    if [ -n "$admin_email" ] && [ "$(lower_ascii "$test_email")" = "$(lower_ascii "$admin_email")" ]; then
        printf '%s' "TEST_USER_EMAIL in $ENVF equals ADMIN_EMAIL ($test_email). Set TEST_USER_EMAIL to a distinct address (for example test-user-1@nidhi.invalid)."
        return 0
    fi
    if [ "${#test_pw}" -lt 8 ]; then
        printf '%s' "TEST_USER_PASSWORD in $ENVF has fewer than 8 characters. Set TEST_USER_PASSWORD to at least 8 characters."
        return 0
    fi
    if [ "$target" = "private" ] && [ "$test_pw" = "passpass" ]; then
        printf '%s' "TEST_USER_PASSWORD in $ENVF cannot be 'passpass' on private. Set TEST_USER_PASSWORD to a real password (at least 8 characters)."
        return 0
    fi
}

# seed_test_account <port>: seeds test-user-1 after /healthz when both TEST keys are set.
# Never fails a deploy and never stops the app. Never prints the password.
seed_test_account() {
    local port="$1" email pw script seed_out="" seed_rc=0
    email="$(env_get TEST_USER_EMAIL)"
    pw="$(env_get TEST_USER_PASSWORD)"
    if [ -z "$email" ] || [ -z "$pw" ]; then
        say "  test account: skipped (not configured)"
        return 0
    fi
    script="$APP/scripts/smoke-seed.py"
    if [ ! -f "$script" ]; then
        say "  test account: skipped (no scripts/smoke-seed.py in the deployed ref)"
        return 0
    fi
    if ! grep -q -- '--if-empty' "$script"; then
        say "  test account: skipped, the deployed ref has no --if-empty"
        return 0
    fi
    if ! command -v python3 >/dev/null 2>&1; then
        warn "test account seeding failed (python3 not found)"
        say "  test account: skipped (python3 not found)"
        return 0
    fi
    set +e
    seed_out="$(NS_SEED_USER_EMAIL="$email" NS_SEED_USER_PASSWORD="$pw" python3 "$script" --base "http://127.0.0.1:${port}" --if-empty 2>&1)"
    seed_rc=$?
    set -e
    if [ -n "$seed_out" ]; then
        printf '%s\n' "$seed_out" | sed 's/^/  /'
    fi
    if [ "$seed_rc" -ne 0 ]; then
        warn "test account seeding failed (exit $seed_rc)"
        say "  test account: skipped (seeding failed, exit $seed_rc)"
        return 0
    fi
    case "$seed_out" in
        *"already seeded: nothing written"*)
            say "  test account: already seeded $email" ;;
        *)
            say "  test account: seeded $email" ;;
    esac
}

listener_pid() { lsof -nP -iTCP:"$1" -sTCP:LISTEN -t 2>/dev/null | head -n 1 || true; }
# exe_of <pid>: the executable path of a process. The kernel's text mapping via lsof first
# (not influenced by argv or env -i), then `ps -o comm=` as a fallback.
exe_of() {
    local exe
    exe="$(lsof -nP -a -p "$1" -d txt -Fn 2>/dev/null | awk '/^n/ {print substr($0, 2); exit}' || true)"
    [ -n "$exe" ] || exe="$(ps -o comm= -p "$1" 2>/dev/null || true)"
    printf '%s' "$exe"
}
pid_is_ours() {
    local exe want
    exe="$(exe_of "$1")"
    [ -n "$exe" ] || return 1
    want="$(canon_path "$RUN/nidhi-seermai")"
    [ "$exe" = "$want" ] || [ "$exe" = "$RUN/nidhi-seermai" ]
}
ours_pid() { # echo pid if our binary listens on port $1
    local pid
    pid="$(listener_pid "$1")"
    if [ -n "$pid" ] && pid_is_ours "$pid"; then printf '%s' "$pid"; fi
}

role_port() { if [ "$1" = "private" ]; then printf '%s' "$PRIVATE_PORT"; else printf '%s' "$STAGING_PORT"; fi; }
effective_port() { # target
    local p
    p="$(env_get PORT)"
    printf '%s' "${p:-$(role_port "$1")}"
}

lctl() {
    if [ "$TEST_MODE" -eq 1 ]; then
        if [ "${NIDHI_SEERMAI_SKIP_LAUNCHD:-}" != "1" ]; then
            die "test mode (NIDHI_SEERMAI_PROD_HOME is set) never calls launchctl unless NIDHI_SEERMAI_SKIP_LAUNCHD=1 is set, which skips it"
        fi
        say "  (test mode: skipped launchctl $*)"
        return 0
    fi
    launchctl "$@"
}
launchd_skipped() { [ "$TEST_MODE" -eq 1 ]; }
gui_domain() { printf 'gui/%s' "$(id -u)"; }
agent_loaded() {
    launchd_skipped && return 1
    launchctl print "$(gui_domain)/$LABEL" >/dev/null 2>&1
}

wait_gone() { # port, seconds
    local i
    for i in $(seq 1 "$2"); do
        [ -z "$(ours_pid "$1")" ] && return 0
        sleep 1
    done
    return 1
}

# Stops the app for target $1 on port $2. Never uses SIGKILL.
stop_app() {
    local target="$1" port="$2" pid
    if [ "$target" = "private" ]; then
        lctl bootout "$(gui_domain)/$LABEL" >/dev/null 2>&1 || true
    fi
    pid="$(ours_pid "$port")"
    if [ -n "$pid" ]; then
        say "  stopping our binary (pid $pid) on port $port"
        kill -TERM "$pid" 2>/dev/null || true
        wait_gone "$port" 15 || die "pid $pid did not exit within 15 s; stop it by hand, then run again"
    fi
}

# The data copies (deploy, backup, rename-home) leave out the top-level data/backups folder: it holds
# PocketBase's own scheduled backup zips, which have their own offsite copy (OOR-040). These helpers
# count and size a data folder WITHOUT it. The same helpers run on the copy, which has no such folder.
dir_bytes() {
    if [ "$(uname)" = "Darwin" ]; then
        find "$1" -path "$1/backups" -prune -o -type f -exec stat -f %z {} + 2>/dev/null | awk '{s += $1} END {print s + 0}'
    else
        find "$1" -path "$1/backups" -prune -o -type f -exec stat -c %s {} + 2>/dev/null | awk '{s += $1} END {print s + 0}'
    fi
}
file_count() { find "$1" -path "$1/backups" -prune -o -type f -print | wc -l | tr -d ' '; }
# data_size_kb <data dir>: du -sk of every top-level entry except backups, summed.
data_size_kb() {
    local e k total=0
    for e in "$1"/* "$1"/.[!.]* "$1"/..?*; do
        [ -e "$e" ] || [ -L "$e" ] || continue
        [ "$(basename "$e")" = "backups" ] && continue
        k="$(du -sk "$e" 2>/dev/null | awk '{print $1}')"
        total=$((total + ${k:-0}))
    done
    printf '%s' "$total"
}
file_mode() { if [ "$(uname)" = "Darwin" ]; then stat -f %Lp "$1"; else stat -c %a "$1"; fi; }
dir_has_content() { [ -d "$1" ] && [ -n "$(find "$1" -mindepth 1 -print -quit 2>/dev/null)" ]; }
utc_stamp() { date -u +%Y%m%dT%H%M%SZ; }
slugify() { printf '%s' "$1" | tr -c 'A-Za-z0-9._\n-' '-' | sed 's/^-*//; s/-*$//' | cut -c1-40; }

# copy_data_verified <suffix>: copies data/ to the backups folder; sets BACKUP_DIR.
# data/backups is left out (no rsync): each other top-level entry, dot files included, is copied
# with cp -Rp into a new empty folder, and the count and bytes are compared without data/backups.
BACKUP_DIR=""
copy_data_verified() {
    local suffix="$1" dest sc dc ss ds
    dest="$BKP/pb_data-$(utc_stamp)-$suffix"
    [ -e "$dest" ] && die "backup target $dest already exists"
    mkdir -p "$BKP"
    local e mode copy_ok=1
    mkdir "$dest" || die "could not create $dest"
    mode="$(file_mode "$DATA" 2>/dev/null || true)"
    [ -n "$mode" ] && chmod "$mode" "$dest" 2>/dev/null || true
    for e in "$DATA"/* "$DATA"/.[!.]* "$DATA"/..?*; do
        [ -e "$e" ] || [ -L "$e" ] || continue
        [ "$(basename "$e")" = "backups" ] && continue
        cp -Rp "$e" "$dest/" || { copy_ok=0; break; }
    done
    if [ "$copy_ok" -ne 1 ]; then
        mv "$dest" "$dest.INCOMPLETE" 2>/dev/null || true
        die "backup copy failed. The app is STOPPED and was not restarted. Nothing was deleted. Decide by hand (check disk space, then rerun)."
    fi
    sc="$(file_count "$DATA")"; dc="$(file_count "$dest")"
    ss="$(dir_bytes "$DATA")"; ds="$(dir_bytes "$dest")"
    if [ "$sc" != "$dc" ] || [ "$ss" != "$ds" ]; then
        mv "$dest" "$dest.INCOMPLETE" 2>/dev/null || true
        die "backup verification failed (files $sc vs $dc, bytes $ss vs $ds). Copy kept as $dest.INCOMPLETE. The app is STOPPED and was not restarted."
    fi
    BACKUP_DIR="$dest"
    say "  backup: $dest ($dc files, $ds bytes, verified; data/backups left out)"
    local n
    n="$(find "$BKP" -mindepth 1 -maxdepth 1 -name 'pb_data-*' | wc -l | tr -d ' ')"
    if [ "$n" -gt 20 ]; then
        warn "$n backups in $BKP; nothing is deleted automatically, prune by hand when ready"
    fi
}

# check_disk <data dir>: refuses unless there is room for one copy of the data plus a margin.
check_disk() {
    local probe="$PH" data_kb=0 need_kb avail_kb
    while [ ! -d "$probe" ]; do probe="$(dirname "$probe")"; done
    [ -d "$1" ] && data_kb="$(data_size_kb "$1")"
    need_kb=$((data_kb + MIN_FREE_KB_MARGIN))
    avail_kb="$(df -Pk "$probe" | awk 'NR==2 {print $4}')"
    [ "$avail_kb" -ge "$need_kb" ] || die "not enough disk on $probe: ${avail_kb} KB free, need about ${need_kb} KB (data ${data_kb} KB plus margin)"
    say "  disk: ${avail_kb} KB free, need about ${need_kb} KB"
}

health_poll() { # port, seconds -> 0 when /healthz answers 200
    local port="$1" secs="$2" i body
    for i in $(seq 1 "$secs"); do
        if body="$(curl -fsS -m 2 "http://127.0.0.1:${port}/healthz" 2>/dev/null)"; then
            say "  healthz: ok (http://127.0.0.1:${port}/healthz -> $body)"
            return 0
        fi
        sleep 1
    done
    return 1
}

xml_escape() { printf '%s' "$1" | sed -e 's/&/\&amp;/g' -e 's/</\&lt;/g' -e 's/>/\&gt;/g'; }

write_start_sh() {
    local tmp="$RUN/start.sh.new"
    {
        echo '#!/bin/bash'
        echo '# Generated by scripts/deploy.sh. Do not edit; deploy rewrites it.'
        echo '# Starts Nidhi Seermai with a CLEAN environment: only HOME, PATH and the allowed keys'
        echo '# from the env file reach the app. No caller variable, repo .env or GOFLAGS leaks in.'
        echo 'set -eu'
        printf 'ENV_FILE=%q\n' "$ENVF"
        printf 'DATA_DIR=%q\n' "$DATA"
        printf 'RUN_DIR=%q\n' "$RUN"
        printf 'ALLOWED=" %s "\n' "$APP_KEYS"
        cat <<'BODY'
args=()
if [ -f "$ENV_FILE" ]; then
    while IFS= read -r line || [ -n "$line" ]; do
        line="${line%$'\r'}"
        case "$line" in ''|'#'*) continue ;; esac
        key="${line%%=*}"
        val="${line#*=}"
        case "$ALLOWED" in *" $key "*) ;; *) continue ;; esac
        case "$val" in
            \"*\") val="${val#\"}"; val="${val%\"}" ;;
            \'*\') val="${val#\'}"; val="${val%\'}" ;;
        esac
        args+=("$key=$val")
    done < "$ENV_FILE"
fi
args+=("BIND=127.0.0.1" "PB_DATA_DIR=$DATA_DIR" "DATA_COPY=off")
echo "$$" > "$RUN_DIR/nidhi-seermai.pid"
exec env -i HOME="$HOME" PATH="/usr/bin:/bin:/usr/sbin:/sbin" "${args[@]}" "$RUN_DIR/nidhi-seermai"
BODY
    } > "$tmp"
    chmod 755 "$tmp"
    mv "$tmp" "$RUN/start.sh"
}

write_plist() {
    mkdir -p "$PLIST_DIR" "$LOGS"
    cat > "$PLIST" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>${LABEL}</string>
  <key>ProgramArguments</key>
  <array>
    <string>$(xml_escape "$RUN/start.sh")</string>
  </array>
  <key>WorkingDirectory</key>
  <string>$(xml_escape "$RUN")</string>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>$(xml_escape "$LOGS/stdout.log")</string>
  <key>StandardErrorPath</key>
  <string>$(xml_escape "$LOGS/stderr.log")</string>
</dict>
</plist>
EOF
}

# ---------------------------------------------------------------- ref resolution

TAG_RE='^v[0-9]+\.[0-9]+\.[0-9]+$'
RESOLVED_SHA=""
RESOLVED_DESC=""
FETCH_NOTE=""

fetch_all() {
    say "  git fetch --tags origin"
    git -C "$REPO" fetch -q --tags origin || die "git fetch failed"
}

tag_ok_for_private() { # tag -> prints reason on failure, returns 1
    local tag="$1" sha
    git -C "$REPO" rev-parse -q --verify "refs/tags/$tag" >/dev/null 2>&1 || { echo "tag $tag does not exist locally"; return 1; }
    [ "$(git -C "$REPO" cat-file -t "refs/tags/$tag")" = "tag" ] || { echo "tag $tag is lightweight; private needs an annotated tag"; return 1; }
    sha="$(git -C "$REPO" rev-parse "refs/tags/$tag^{commit}")"
    git -C "$REPO" rev-parse -q --verify refs/remotes/origin/main >/dev/null 2>&1 || { echo "origin/main is not known here"; return 1; }
    git -C "$REPO" merge-base --is-ancestor "$sha" refs/remotes/origin/main || { echo "tag $tag is not in the history of origin/main"; return 1; }
    git -C "$REPO" show "${sha}:internal/ui/render.go" 2>/dev/null | grep -q "const AppVersion = \"${tag}\"" || { echo "AppVersion at $tag is not $tag (release-verify would fail too)"; return 1; }
    return 0
}

resolve_private() { # ref (may be empty)
    local ref="$1" tag why t
    if [ -z "$ref" ]; then
        tag=""
        for t in $(git -C "$REPO" tag --merged refs/remotes/origin/main -l 'v[0-9]*.[0-9]*.[0-9]*' --sort=-v:refname 2>/dev/null); do
            printf '%s' "$t" | grep -qE "$TAG_RE" || continue
            [ "$(git -C "$REPO" cat-file -t "refs/tags/$t")" = "tag" ] || continue
            tag="$t"; break
        done
        [ -n "$tag" ] || die "no annotated vX.Y.Z tag reachable from origin/main was found"
        ref="$tag"
    fi
    if [ "$ref" = "main" ]; then
        # The fetched origin/main is what is deployed; the local main branch is not consulted.
        git -C "$REPO" rev-parse -q --verify refs/remotes/origin/main >/dev/null 2>&1 || die "origin/main is not known here"
        RESOLVED_SHA="$(git -C "$REPO" rev-parse refs/remotes/origin/main)"
        RESOLVED_DESC="main"
        warn "deploying origin/main to private: this may be an unreleased commit. A tagged release is the normal choice."
        return 0
    fi
    printf '%s' "$ref" | grep -qE "$TAG_RE" || die "private deploys only an annotated vX.Y.Z tag in origin/main, or 'main' (the fetched origin/main) (got '$ref')"
    if ! why="$(tag_ok_for_private "$ref")"; then die "$why"; fi
    RESOLVED_SHA="$(git -C "$REPO" rev-parse "refs/tags/$ref^{commit}")"
    RESOLVED_DESC="$ref"
}

resolve_staging() { # ref (may be empty), dry
    local ref="$1" dry="$2"
    if [ -z "$ref" ]; then ref="origin/main"; fi
    if printf '%s' "$ref" | grep -qE '^pull/[0-9]+/head$'; then
        if [ "$dry" -eq 1 ]; then
            RESOLVED_SHA=""; RESOLVED_DESC="$ref"; FETCH_NOTE="would fetch $ref from origin"
            return 0
        fi
        git -C "$REPO" fetch -q origin "$ref" || die "could not fetch $ref from origin"
        RESOLVED_SHA="$(git -C "$REPO" rev-parse "FETCH_HEAD^{commit}")"
        RESOLVED_DESC="$ref"
        return 0
    fi
    local cand
    for cand in "refs/remotes/origin/$ref" "refs/remotes/$ref" "refs/tags/$ref"; do
        if git -C "$REPO" rev-parse -q --verify "$cand^{commit}" >/dev/null 2>&1; then
            RESOLVED_SHA="$(git -C "$REPO" rev-parse "$cand^{commit}")"
            RESOLVED_DESC="$ref"
            return 0
        fi
    done
    if RESOLVED_SHA="$(git -C "$REPO" rev-parse -q --verify "$ref^{commit}" 2>/dev/null)"; then
        RESOLVED_DESC="$ref"
        return 0
    fi
    die "cannot resolve ref '$ref' (branch, tag, commit or pull/<N>/head)"
}

# ---------------------------------------------------------------- deploy

cmd_deploy() {
    local target="" ref="" dry=0 a
    for a in "$@"; do
        case "$a" in
            --dry-run) dry=1 ;;
            --*) die "unknown flag '$a' (only --dry-run exists)" ;;
            "") ;;
            *) if [ -z "$target" ]; then target="$a"; elif [ -z "$ref" ]; then ref="$a"; else die "too many arguments"; fi ;;
        esac
    done
    case "$target" in staging|private) ;; *) die "usage: just deploy <staging|private> [ref] [--dry-run]" ;; esac

    step "1/9" "Guard"
    guard_target "$target"
    say "  this machine: $(host_name), $(hw_model); role '$ROLE' via $ROLE_HOW"
    say "  prod home: $PH"
    [ "$dry" -eq 1 ] && say "  DRY RUN: nothing is created, fetched, built, stopped or started"
    [ -n "$ref" ] && validate_ref "$ref"

    local port
    port="$(effective_port "$target")"
    step "2/9" "Preconditions"
    command -v bash >/dev/null && say "  bash $BASH_VERSION"
    command -v git >/dev/null 2>&1 || die "git is not installed"
    command -v curl >/dev/null 2>&1 || die "curl is not installed"
    command -v lsof >/dev/null 2>&1 || die "lsof is not installed"
    check_go "$REPO/go.mod"
    if [ "$target" = "private" ] && [ "$port" != "$PRIVATE_PORT" ]; then
        die "env/.env sets PORT=$port; the private target uses $PRIVATE_PORT. Fix $ENVF by hand."
    fi
    local lp
    lp="$(listener_pid "$port")"
    if [ -n "$lp" ]; then
        if pid_is_ours "$lp"; then
            say "  port $port is held by our own binary (pid $lp); it will be replaced"
        else
            die "port $port is held by another process (pid $lp: $(exe_of "$lp")). Stop it first."
        fi
    else
        say "  port $port is free"
    fi
    check_disk "$DATA"

    step "3/9" "Fetch and check out the ref"
    if [ "$dry" -eq 1 ]; then
        say "  would run: git fetch --tags origin (skipped in dry run; using local refs)"
    else
        fetch_all
    fi
    if [ "$target" = "private" ]; then resolve_private "$ref"; else resolve_staging "$ref" "$dry"; fi
    if [ -n "$RESOLVED_SHA" ]; then
        say "  ref: $RESOLVED_DESC -> $RESOLVED_SHA"
    else
        say "  ref: $RESOLVED_DESC ($FETCH_NOTE)"
    fi
    if [ "$dry" -eq 1 ]; then
        say "  would: create the layout under $ROOT and $SHARED if missing"
        say "  would: git worktree add --detach $APP <sha> (or git -C $APP checkout --detach <sha>)"
    else
        mkdir -p "$APP" "$DATA" "$ENVDIR" "$RUN" "$BKP" "$LOGS" "$PLIST_DIR"
        rmdir "$APP" 2>/dev/null || true
        chmod 700 "$ENVDIR"
        if [ -e "$APP" ]; then
            local c1 c2
            c1="$(git -C "$APP" rev-parse --path-format=absolute --git-common-dir 2>/dev/null || true)"
            c2="$(git -C "$REPO" rev-parse --path-format=absolute --git-common-dir)"
            [ -n "$c1" ] && [ "$c1" = "$c2" ] || die "$APP exists but is not a worktree of $REPO. Move it away by hand."
            git -C "$APP" checkout -q --detach "$RESOLVED_SHA"
        else
            git -C "$REPO" worktree add -q --detach "$APP" "$RESOLVED_SHA"
        fi
        say "  worktree $APP at $(git -C "$APP" rev-parse --short HEAD)"
        check_go "$APP/go.mod"
    fi

    step "4/9" "Build"
    local short="${RESOLVED_SHA:0:7}"
    if [ "$dry" -eq 1 ]; then
        say "  would: (cd $APP && go build -o $RUN/nidhi-seermai.new ./cmd/server), then require size < $MAX_BINARY_BYTES bytes"
    else
        trap 'rm -f "$RUN/nidhi-seermai.new" "$RUN/start.sh.new"' EXIT
        (cd "$APP" && go build -o "$RUN/nidhi-seermai.new" ./cmd/server) || die "go build failed; the running app was not touched"
        local size
        size="$(wc -c < "$RUN/nidhi-seermai.new" | tr -d ' ')"
        [ "$size" -lt "$MAX_BINARY_BYTES" ] || die "binary is $size bytes (limit $MAX_BINARY_BYTES)"
        say "  built $RUN/nidhi-seermai.new ($size bytes)"
    fi

    step "5/9" "Environment file"
    local test_env_err=""
    if [ "$dry" -eq 1 ]; then
        if [ -f "$ENVF" ]; then
            say "  $ENVF exists"
            if [ "$target" = "staging" ] && ! env_has_active_key TEST_USER_EMAIL && ! env_has_active_key TEST_USER_PASSWORD; then
                say "  would append TEST_USER_EMAIL and TEST_USER_PASSWORD to $ENVF (staging)"
            fi
            if env_has_placeholders; then
                if [ "$target" = "private" ]; then say "  private would REFUSE: placeholders (.invalid / change-me) remain in it"; else say "  staging would warn about placeholder credentials"; fi
            fi
            test_env_err="$(validate_test_env_msg "$target")"
            if [ -n "$test_env_err" ]; then
                say "  would REFUSE: $test_env_err"
            fi
        else
            if [ "$target" = "staging" ]; then
                say "  would create $ENVF from .env.example (mode 600; PORT=$port, BIND=127.0.0.1, PB_DATA_DIR=$DATA) and append TEST_USER_EMAIL and TEST_USER_PASSWORD"
            else
                say "  would create $ENVF from .env.example (mode 600; PORT=$port, BIND=127.0.0.1, PB_DATA_DIR=$DATA)"
                say "  private would then REFUSE until you edit the placeholder credentials"
            fi
        fi
    else
        if [ ! -f "$ENVF" ]; then
            [ -f "$APP/.env.example" ] || die "$APP/.env.example is missing"
            (
                umask 077
                PORT_V="$port" PBDIR_V="$DATA" awk '
                    /^PORT=/ { print "PORT=" ENVIRON["PORT_V"]; next }
                    /^BIND=/ { print "BIND=127.0.0.1"; next }
                    /^PB_DATA_DIR=/ { print "PB_DATA_DIR=" ENVIRON["PBDIR_V"]; next }
                    { print }
                ' "$APP/.env.example" > "$ENVF"
            )
            if [ "$target" = "staging" ]; then
                append_staging_test_keys
            fi
            chmod 600 "$ENVF"
            say "  created $ENVF (mode 600) from .env.example"
        else
            if [ "$target" = "staging" ] && ! env_has_active_key TEST_USER_EMAIL && ! env_has_active_key TEST_USER_PASSWORD; then
                append_staging_test_keys
                say "  appended TEST_USER_EMAIL and TEST_USER_PASSWORD to $ENVF (staging)"
            fi
        fi
        chmod 600 "$ENVF"
        if [ "$target" = "staging" ] && [ "$port" != "$STAGING_PORT" ]; then warn "env/.env sets PORT=$port (staging default is $STAGING_PORT)"; fi
        [ "$(env_get BIND)" = "127.0.0.1" ] || [ -z "$(env_get BIND)" ] || warn "BIND in $ENVF is not 127.0.0.1; start.sh forces 127.0.0.1 anyway"
        if env_has_placeholders; then
            if [ "$target" = "private" ]; then
                die "$ENVF still has placeholder values (.invalid or change-me). Edit it by hand (admin and user email and password), then run 'just deploy private ${RESOLVED_DESC}' again. The running app was not touched."
            fi
            warn "placeholder credentials in $ENVF (fine for staging, never for private)"
        fi
        test_env_err="$(validate_test_env_msg "$target")"
        if [ -n "$test_env_err" ]; then
            die "$test_env_err The running app was not touched."
        fi
    fi

    step "6/9" "Stop the app and back up the data"
    local suffix
    suffix="$(slugify "${RESOLVED_DESC:-ref}")"
    if [ "$dry" -eq 1 ]; then
        if [ "$target" = "private" ]; then say "  would: launchctl bootout $(gui_domain)/$LABEL (ignore 'not loaded')"; fi
        say "  would: stop our binary if it listens on port $port"
        if dir_has_content "$DATA"; then
            say "  would: cp -Rp each entry of $DATA except backups/ into $BKP/pb_data-<UTC>-$suffix and verify file count and bytes (without data/backups)"
        else
            say "  data/ is empty or absent: no backup needed"
        fi
    else
        stop_app "$target" "$port"
        if dir_has_content "$DATA"; then
            copy_data_verified "$suffix"
        else
            say "  data/ is empty: no backup needed"
        fi
    fi

    step "7/9" "Swap the binary"
    if [ "$dry" -eq 1 ]; then
        say "  would: mv run/nidhi-seermai run/nidhi-seermai.prev; mv run/nidhi-seermai.new run/nidhi-seermai; write run/DEPLOYED"
    else
        [ -f "$RUN/nidhi-seermai" ] && mv -f "$RUN/nidhi-seermai" "$RUN/nidhi-seermai.prev"
        mv -f "$RUN/nidhi-seermai.new" "$RUN/nidhi-seermai"
        {
            echo "ref=$RESOLVED_DESC"
            echo "sha=$short"
            echo "time=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
            echo "target=$target"
        } > "$RUN/DEPLOYED"
        write_start_sh
        say "  run/nidhi-seermai in place; run/DEPLOYED and run/start.sh written"
    fi

    step "8/9" "Start"
    if [ "$target" = "private" ]; then
        if [ "$dry" -eq 1 ]; then
            say "  would: render $PLIST and run launchctl bootstrap $(gui_domain) <plist>"
            say "  would: poll http://127.0.0.1:$port/healthz for up to 30 s"
            if [ -n "$(env_get TEST_USER_EMAIL)" ] && [ -n "$(env_get TEST_USER_PASSWORD)" ]; then
                say "  would seed $(env_get TEST_USER_EMAIL) after the health check"
            else
                say "  no test account configured"
            fi
        else
            write_plist
            if command -v plutil >/dev/null 2>&1; then plutil -lint "$PLIST" >/dev/null || die "the rendered plist is invalid: $PLIST"; fi
            say "  plist: $PLIST"
            if launchd_skipped; then
                say "  (test mode: launchd skipped, no start, no health check, and no seeding)"
            else
                lctl bootstrap "$(gui_domain)" "$PLIST" || die "launchctl bootstrap failed. Check: launchctl print $(gui_domain)/$LABEL"
                if ! health_poll "$port" 30; then
                    warn "no healthy /healthz within 30 s. Last stderr lines:"
                    tail -n 15 "$LOGS/stderr.log" 2>/dev/null >&2 || true
                    print_next_steps "$target" "$port"
                    die "the app did not become healthy"
                fi
                seed_test_account "$port"
                if [ ! -e "$HOME/Library/LaunchAgents/$LABEL.plist" ]; then
                    warn "$HOME/Library/LaunchAgents/$LABEL.plist does not exist: the agent will NOT start at your next login. Symlink it by hand (see below)."
                fi
            fi
        fi
        print_next_steps "$target" "$port"
    else
        if [ "$dry" -eq 1 ]; then
            say "  would: start $RUN/start.sh in the background, poll http://127.0.0.1:$port/healthz for up to 30 s"
            local dry_email=""
            if [ ! -f "$ENVF" ] || ( ! env_has_active_key TEST_USER_EMAIL && ! env_has_active_key TEST_USER_PASSWORD ); then
                dry_email="test-user-1@nidhi.invalid"
            elif [ -n "$(env_get TEST_USER_EMAIL)" ] && [ -n "$(env_get TEST_USER_PASSWORD)" ]; then
                dry_email="$(env_get TEST_USER_EMAIL)"
            fi
            if [ -n "$dry_email" ]; then
                say "  would seed $dry_email after the health check"
            else
                say "  no test account configured"
            fi
            say "  would: wait for the app (Ctrl+C stops it)"
            print_next_steps "$target" "$port"
        else
            print_next_steps "$target" "$port"
            say ""
            say "Starting in the background on http://127.0.0.1:$port/ (Ctrl+C stops it)"
            local bg="" test_no_exec=0
            if [ "${NIDHI_SEERMAI_TEST_NO_EXEC:-}" = "1" ] && [ "$TEST_MODE" -eq 1 ]; then
                test_no_exec=1
            fi
            staging_cleanup_bg() {
                local rc=0
                trap - INT TERM EXIT
                if [ -n "$bg" ] && kill -0 "$bg" 2>/dev/null; then
                    kill -TERM "$bg" 2>/dev/null || true
                    set +e
                    wait "$bg" 2>/dev/null
                    rc=$?
                    set -e
                fi
                rm -f "$RUN/nidhi-seermai.new" "$RUN/start.sh.new"
                exit "$rc"
            }
            trap 'staging_cleanup_bg' INT TERM
            if [ "$test_no_exec" -eq 1 ]; then
                "$RUN/start.sh" >"$RUN/test-app.log" 2>&1 &
            else
                "$RUN/start.sh" &
            fi
            bg=$!
            if ! health_poll "$port" 30; then
                kill -TERM "$bg" 2>/dev/null || true
                wait "$bg" 2>/dev/null || true
                trap - INT TERM EXIT
                if [ "$test_no_exec" -eq 1 ] && [ -f "$RUN/test-app.log" ]; then
                    tail -n 15 "$RUN/test-app.log" >&2 || true
                fi
                die "the app did not become healthy"
            fi
            seed_test_account "$port"
            if [ "$test_no_exec" -eq 1 ]; then
                kill -TERM "$bg" 2>/dev/null || true
                wait "$bg" 2>/dev/null || true
                trap - INT TERM EXIT
                rm -f "$RUN/nidhi-seermai.new" "$RUN/start.sh.new"
                say "  (test mode: stopped the app again)"
                exit 0
            fi
            trap - EXIT
            local app_rc=0
            set +e
            wait "$bg"
            app_rc=$?
            set -e
            trap - INT TERM
            exit "$app_rc"
        fi
    fi
}

print_next_steps() {
    local target="$1" port="$2"
    step "9/9" "Next steps"
    if [ "$target" = "private" ]; then
        cat <<EOF
Run the Tailscale steps by hand (this script never runs tailscale):
  tailscale serve --service=svc:nidhi-seermai --https=443 127.0.0.1:${port}
  tailscale serve status
  The one-time tag and Service setup is in docs/process/deploy.md (Tailscale section).
  URL: https://nidhi-seermai.tail1a4155.ts.net/
  Tailnet-only. NEVER run 'tailscale funnel' (it publishes the app to the internet).
  Keep BIND=127.0.0.1.
To start the agent at login, symlink the plist once:
  ln -s "$PLIST" "\$HOME/Library/LaunchAgents/$LABEL.plist"
Logs: just deploy-logs   Status: just deploy-status   Stop: just deploy-stop

Rollback (by hand; migrations only move forward):
  1. just deploy-stop
  2. Restore the data copy made at this deploy: ${BACKUP_DIR:-(none; data/ was empty)}
     e.g. mv "$DATA" "$DATA.bad" && cp -Rp "${BACKUP_DIR:-<backup>}" "$DATA"
  3. Put the previous binary back: cp "$RUN/nidhi-seermai.prev" "$RUN/nidhi-seermai"
     (or run 'just deploy private <previous tag>')
  4. launchctl bootstrap $(gui_domain) "$PLIST"
  If the new version did not migrate (the copy equals the live data), a plain
  'just deploy private <previous tag>' is enough.
EOF
        if [ -z "$(env_get TEST_USER_EMAIL)" ] && [ -z "$(env_get TEST_USER_PASSWORD)" ]; then
            say "Test account: not configured (optional). To enable it, add TEST_USER_EMAIL and TEST_USER_PASSWORD to $ENVF (see docs/process/test-accounts.md)."
        fi
    else
        cat <<EOF
Staging runs on http://127.0.0.1:${port}/ (logs go to this terminal).
Stop: Ctrl+C, or 'just deploy-stop' from another terminal.
EOF
    fi
}

# ---------------------------------------------------------------- other commands

cmd_check() {
    resolve_role
    say "host:       $(host_name)"
    say "hw.model:   $(hw_model)"
    if [ -n "$ROLE_ERR" ]; then
        say "role:       NONE"
        say "             $ROLE_ERR"
    else
        say "role:       $ROLE"
        say "decided by: $ROLE_HOW"
    fi
    say "prod home:  $PH$([ "$TEST_MODE" -eq 1 ] && echo '  (TEST MODE)')"
    local t
    for t in staging private; do
        if [ -n "$ROLE" ] && [ "$ROLE" = "$t" ]; then say "deploy $t: allowed here"; else say "deploy $t: REFUSED here"; fi
    done
    if [ -n "$ROLE" ]; then
        local port pid
        port="$(effective_port "$ROLE")"
        pid="$(listener_pid "$port")"
        if [ -z "$pid" ]; then say "app:        not running (nothing on port $port)"
        elif pid_is_ours "$pid"; then say "app:        running (our binary, pid $pid, port $port)"
        else say "app:        port $port is held by another process (pid $pid)"; fi
        if [ "$ROLE" = "private" ]; then
            if launchd_skipped; then say "launchd:    not queried in test mode"
            elif agent_loaded; then say "launchd:    $LABEL is loaded"
            else say "launchd:    $LABEL is not loaded"; fi
        fi
    fi
}

cmd_status() {
    guard_role
    say "role:     $ROLE (via $ROLE_HOW)"
    if [ -f "$RUN/DEPLOYED" ]; then
        say "deployed: $(tr '\n' ' ' < "$RUN/DEPLOYED")"
    else
        say "deployed: nothing recorded ($RUN/DEPLOYED is absent)"
    fi
    local port pid body
    port="$(effective_port "$ROLE")"
    if body="$(curl -fsS -m 3 "http://127.0.0.1:${port}/healthz" 2>/dev/null)"; then
        say "healthz:  ok on port $port -> $body"
    else
        say "healthz:  no answer on port $port"
    fi
    pid="$(listener_pid "$port")"
    if [ -z "$pid" ]; then say "listener: nothing on port $port"
    elif pid_is_ours "$pid"; then say "listener: our binary (pid $pid)"
    else say "listener: NOT our binary (pid $pid: $(exe_of "$pid"))"; fi
    if [ "$ROLE" = "private" ]; then offsite_status_line; fi
}

# age_text <seconds>: "5 min", "3 h", "2 d".
age_text() {
    local s="$1"
    [ "$s" -lt 0 ] && s=0
    if [ "$s" -lt 3600 ]; then printf '%s min' $((s / 60))
    elif [ "$s" -lt 172800 ]; then printf '%s h' $((s / 3600))
    else printf '%s d' $((s / 86400)); fi
}

# The offsite: line of `status` (private only), from run/OFFSITE written by scripts/offsite-backup.sh.
offsite_status_line() {
    local line mt age
    if [ ! -s "$OFFSITE_STATUS" ]; then say "offsite:  never ran ($OFFSITE_STATUS is absent)"; return 0; fi
    line="$(head -n 1 "$OFFSITE_STATUS" | tr -d '\r')"
    if [ "$(uname)" = "Darwin" ]; then mt="$(stat -f %m "$OFFSITE_STATUS")"; else mt="$(stat -c %Y "$OFFSITE_STATUS")"; fi
    age=$(( $(date +%s) - mt ))
    case "$line" in
        "ok "*)
            if [ "$age" -ge 129600 ]; then say "offsite:  $line  (last run $(age_text "$age") ago: STALE, the scheduled run has not happened)"
            else say "offsite:  $line  (last run $(age_text "$age") ago)"; fi ;;
        "FAILED "*) say "offsite:  $line  (last run $(age_text "$age") ago)" ;;
        *) say "offsite:  UNREADABLE status: $line" ;;
    esac
}

cmd_stop() {
    guard_role
    local port pid
    port="$(effective_port "$ROLE")"
    if [ "$ROLE" = "private" ]; then
        lctl bootout "$(gui_domain)/$LABEL" 2>&1 || say "  (agent was not loaded)"
        if [ -n "$(ours_pid "$port")" ]; then wait_gone "$port" 15 || die "the app still listens on $port"; fi
        say "private: stopped (launchd agent unloaded). Start again with 'just deploy private'."
        return 0
    fi
    pid=""
    [ -f "$RUN/nidhi-seermai.pid" ] && pid="$(tr -d '[:space:]' < "$RUN/nidhi-seermai.pid")"
    if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null && pid_is_ours "$pid"; then
        kill -TERM "$pid"
        wait_gone "$port" 15 || die "pid $pid did not exit within 15 s"
        say "staging: stopped pid $pid"
    else
        say "staging: no recorded background process; staging runs in the foreground, stop it with Ctrl+C in its terminal."
    fi
}

cmd_logs() {
    guard_role
    if [ "$ROLE" = "private" ]; then
        [ -e "$LOGS/stdout.log" ] || [ -e "$LOGS/stderr.log" ] || die "no logs yet under $LOGS"
        exec tail -n 50 -F "$LOGS/stdout.log" "$LOGS/stderr.log"
    fi
    say "staging: the app logs to the terminal where 'just deploy staging' runs; there is no log file."
}

cmd_backup() {
    guard_role
    local port was_loaded=0
    port="$(effective_port "$ROLE")"
    dir_has_content "$DATA" || { say "nothing to back up: $DATA is empty or absent"; return 0; }
    if [ "$ROLE" = "private" ]; then
        agent_loaded && was_loaded=1
        lctl bootout "$(gui_domain)/$LABEL" >/dev/null 2>&1 || true
        if [ -n "$(ours_pid "$port")" ]; then wait_gone "$port" 15 || die "the app still listens on $port"; fi
    else
        [ -z "$(ours_pid "$port")" ] || die "staging backup needs the app stopped (run 'just deploy-stop' or press Ctrl+C in its terminal)"
    fi
    copy_data_verified "manual"
    if [ "$ROLE" = "private" ] && [ "$was_loaded" -eq 1 ]; then
        lctl bootstrap "$(gui_domain)" "$PLIST" || die "backup done, but restarting failed: launchctl bootstrap $(gui_domain) $PLIST"
        health_poll "$port" 30 || warn "the app did not answer /healthz within 30 s"
    fi
}

# ---------------------------------------------------------------- offsite-install (OOR-040)

offsite_plist_body() {
    cat <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>${OFFSITE_LABEL}</string>
  <key>ProgramArguments</key>
  <array>
    <string>/bin/bash</string>
    <string>$(xml_escape "$APP/scripts/offsite-backup.sh")</string>
  </array>
  <key>StartCalendarInterval</key>
  <array>
    <dict>
      <key>Hour</key>
      <integer>11</integer>
      <key>Minute</key>
      <integer>30</integer>
    </dict>
    <dict>
      <key>Hour</key>
      <integer>18</integer>
      <key>Minute</key>
      <integer>30</integer>
    </dict>
  </array>
  <key>RunAtLoad</key>
  <false/>
  <key>StandardOutPath</key>
  <string>$(xml_escape "$LOGS/offsite.out.log")</string>
  <key>StandardErrorPath</key>
  <string>$(xml_escape "$LOGS/offsite.err.log")</string>
</dict>
</plist>
EOF
}

cmd_offsite_install() {
    local dry=0 a
    for a in "$@"; do
        case "$a" in
            --dry-run) dry=1 ;;
            *) die "usage: deploy.sh offsite-install [--dry-run]" ;;
        esac
    done
    guard_role
    if [ "$ROLE" != "private" ]; then
        guard_fail "This machine ($(host_name), $(hw_model)) is role '$ROLE' (decided by $ROLE_HOW). 'offsite-install' runs only on the private-prod machine (the iMac)."
    fi
    say "prod home: $PH"
    say "script:    $APP/scripts/offsite-backup.sh (the script of the deployed ref)"
    if [ ! -f "$APP/scripts/offsite-backup.sh" ]; then
        if [ "$dry" -eq 1 ]; then
            warn "$APP/scripts/offsite-backup.sh does not exist yet: the real run would refuse. Deploy a ref that has it first (just deploy private <tag>)."
        else
            die "$APP/scripts/offsite-backup.sh does not exist: deploy a ref that has it first (just deploy private <tag>). Nothing was written."
        fi
    fi
    if [ "$dry" -eq 1 ]; then
        say "DRY RUN: nothing is written."
        say "would: write $OFFSITE_PLIST (label $OFFSITE_LABEL), then plutil -lint it"
        say "---- plist ----"
        offsite_plist_body
        say "---- end ----"
    else
        mkdir -p "$PLIST_DIR" "$LOGS"
        offsite_plist_body > "$OFFSITE_PLIST"
        if command -v plutil >/dev/null 2>&1; then plutil -lint "$OFFSITE_PLIST" >/dev/null || die "the rendered plist is invalid: $OFFSITE_PLIST"; fi
        say "wrote $OFFSITE_PLIST"
    fi
    cat <<EOF

Hand steps (this script runs none of them). Do them on the iMac, in this order:
  1. ln -s "$OFFSITE_PLIST" "\$HOME/Library/LaunchAgents/$OFFSITE_LABEL.plist"
  2. launchctl bootstrap gui/\$(id -u) "\$HOME/Library/LaunchAgents/$OFFSITE_LABEL.plist"
  3. bash "$APP/scripts/offsite-backup.sh"
     Run this once by hand in Terminal, so macOS shows its permission prompt for iCloud Drive. Choose Allow.
  4. just deploy-status     (the offsite: line should say ok)
The agent then runs at 11:30 and 18:30 local time. PocketBase makes the zip itself: set its schedule in
the admin screen first (docs/process/deploy.md, "Offsite backup copy (iMac only)").

Undo, in this order:
  launchctl bootout gui/\$(id -u)/$OFFSITE_LABEL
  rm "\$HOME/Library/LaunchAgents/$OFFSITE_LABEL.plist"
  rm "$OFFSITE_PLIST"
EOF
}

# ---------------------------------------------------------------- rename-home (NS-043)

# Moves done so far by rename-home, one "src|dst" per line, so a failure can print the undo.
MOVES_DONE=""
note_move() { MOVES_DONE="${MOVES_DONE}${1}|${2}"$'\n'; }
print_undo() {
    local src dst
    {
        if [ -z "$MOVES_DONE" ]; then
            echo "rename-home stopped before moving anything."
        else
            echo "rename-home stopped part-way. Moves already done, and the command that undoes each (run them in this order):"
            printf '%s' "$MOVES_DONE" | awk '{l[NR]=$0} END{for(i=NR;i>=1;i--) print l[i]}' | while IFS='|' read -r src dst; do
                printf "  mv '%s' '%s'\n" "$dst" "$src"
            done
        fi
        echo "The verified data copy in $BKP stays either way."
    } >&2
}
rh_die() { print_undo; die "$1"; }

# rh_move <src> <dst>: mv, recording it. Never overwrites: an existing dst is a failure.
rh_move() {
    if [ -e "$2" ] || [ -L "$2" ]; then rh_die "cannot move '$1': '$2' already exists"; fi
    mv "$1" "$2" || rh_die "mv '$1' '$2' failed"
    note_move "$1" "$2"
    say "  moved $1 -> $2"
}
# rh_merge <src> <dst>: move the folder; when dst exists, move src's entries into it (no overwrite).
rh_merge() {
    local src="$1" dst="$2" e name
    if [ ! -e "$dst" ] && [ ! -L "$dst" ]; then rh_move "$src" "$dst"; return 0; fi
    [ -d "$dst" ] || rh_die "'$dst' exists and is not a folder"
    for e in "$src"/* "$src"/.[!.]*; do
        [ -e "$e" ] || [ -L "$e" ] || continue
        name="$(basename "$e")"
        rh_move "$e" "$dst/$name"
    done
    rmdir "$src" 2>/dev/null || warn "$src is not empty after the merge; left in place"
}

old_pid_is_ours() { # pid: is it the OLD binary of the old home?
    local exe want
    exe="$(exe_of "$1")"
    [ -n "$exe" ] || return 1
    want="$(canon_path "$OLD_ROOT/run/oorangadi")"
    [ "$exe" = "$want" ] || [ "$exe" = "$OLD_ROOT/run/oorangadi" ]
}

# registered_worktree <path>: prints the path git has registered for it (raw or canonical), if any.
registered_worktree() {
    local want_c wt
    want_c="$(canon_path "$1")"
    git -C "$REPO" worktree list --porcelain 2>/dev/null | sed -n 's/^worktree //p' | while IFS= read -r wt; do
        if [ "$wt" = "$1" ] || [ "$wt" = "$want_c" ]; then printf '%s\n' "$wt"; break; fi
    done
}

cmd_rename_home() {
    local dry=0 a
    for a in "$@"; do
        case "$a" in
            --dry-run) dry=1 ;;
            *) die "usage: deploy.sh rename-home [--dry-run]" ;;
        esac
    done

    step "1/8" "Guard and preconditions"
    guard_role
    say "  this machine: $(host_name), $(hw_model); role '$ROLE' via $ROLE_HOW"
    say "  prod home: $PH"
    [ "$dry" -eq 1 ] && say "  DRY RUN: nothing is copied, moved, stopped or written"
    command -v git >/dev/null 2>&1 || die "git is not installed"
    command -v lsof >/dev/null 2>&1 || die "lsof is not installed"
    [ -d "$OLD_ROOT" ] || die "nothing to rename: $OLD_ROOT does not exist"
    if [ -e "$ROOT" ] || [ -L "$ROOT" ]; then
        die "$ROOT already exists: already renamed or half-done; look before you retry. Nothing was changed."
    fi
    say "  old home: $OLD_ROOT"
    say "  new home: $ROOT (absent, as required)"

    # The port comes from the OLD env file when it sets one, as deploy does with the new one.
    local port saved_envf="$ENVF"
    ENVF="$OLD_ROOT/env/.env"
    port="$(effective_port "$ROLE")"
    ENVF="$saved_envf"

    local lp
    lp="$(listener_pid "$port")"
    if [ -n "$lp" ]; then
        if old_pid_is_ours "$lp"; then
            if [ "$ROLE" = "staging" ]; then
                die "the old app (pid $lp) listens on port $port. Press Ctrl+C in the staging terminal, then run this again. Nothing was changed."
            fi
            say "  port $port is held by the OLD binary (pid $lp); the launchd agent $OLD_LABEL will be booted out first"
        else
            die "port $port is held by another process (pid $lp: $(exe_of "$lp")). Stop it first. Nothing was changed."
        fi
    else
        say "  port $port is free"
    fi
    check_disk "$OLD_ROOT/data"

    local has_data=0
    if dir_has_content "$OLD_ROOT/data"; then has_data=1; fi

    step "2/8" "Stop the old agent (private only)"
    if [ "$ROLE" = "private" ]; then
        if [ "$dry" -eq 1 ]; then
            say "  would: launchctl bootout $(gui_domain)/$OLD_LABEL (ignore 'not loaded')"
            say "  would: wait until port $port is free"
        else
            lctl bootout "$(gui_domain)/$OLD_LABEL" >/dev/null 2>&1 || true
            local i
            for i in $(seq 1 15); do
                [ -z "$(listener_pid "$port")" ] && break
                sleep 1
            done
            lp="$(listener_pid "$port")"
            if [ -n "$lp" ]; then
                if old_pid_is_ours "$lp"; then
                    die "the old app (pid $lp) still listens on port $port after bootout. Stop it by hand, then run this again. Nothing was moved."
                fi
                die "port $port is held by another process (pid $lp: $(exe_of "$lp")). Nothing was moved."
            fi
            say "  port $port is free"
        fi
    else
        say "  staging runs in the foreground; nothing to stop (port $port is free)"
    fi

    step "3/8" "Verified copy of the data"
    if [ "$has_data" -eq 1 ]; then
        if [ "$dry" -eq 1 ]; then
            say "  would: mkdir -p $BKP"
            say "  would: cp -Rp each entry of $OLD_ROOT/data except backups/ into $BKP/pb_data-<UTC>-manual and verify file count and bytes (without data/backups)"
        else
            local save_data="$DATA"
            DATA="$OLD_ROOT/data"
            copy_data_verified "manual"
            DATA="$save_data"
        fi
    else
        say "  data/ is empty or absent: no copy needed"
        if [ "$dry" -eq 1 ]; then say "  would: mkdir -p $BKP"; else mkdir -p "$BKP"; fi
    fi

    step "4/8" "Move the folders"
    if [ "$dry" -eq 1 ]; then
        say "  would: mv $OLD_ROOT $ROOT"
        if [ -d "$OLD_BKP" ]; then say "  would: move the entries of $OLD_BKP into $BKP (never overwriting a name), then remove the empty $OLD_BKP"; else say "  $OLD_BKP is absent: nothing to move"; fi
        if [ -d "$OLD_LOGS" ]; then say "  would: mv $OLD_LOGS $LOGS (or merge into it if it exists)"; else say "  $OLD_LOGS is absent: nothing to move"; fi
    else
        rh_move "$OLD_ROOT" "$ROOT"
        if [ -d "$OLD_BKP" ]; then rh_merge "$OLD_BKP" "$BKP"; else say "  $OLD_BKP is absent: nothing to move"; fi
        if [ -d "$OLD_LOGS" ]; then
            mkdir -p "$(dirname "$LOGS")"
            rh_merge "$OLD_LOGS" "$LOGS"
        else
            say "  $OLD_LOGS is absent: nothing to move"
        fi
    fi

    step "5/8" "Drop the old app/ worktree"
    local old_app="$OLD_ROOT/app" reg
    reg="$(registered_worktree "$old_app")"
    if [ "$dry" -eq 1 ]; then
        if [ -n "$reg" ]; then say "  would: git -C $REPO worktree remove --force $reg"; else say "  no worktree is registered at $old_app"; fi
        if [ -L "$old_app" ]; then
            say "  would: refuse to remove $APP ($old_app is a symlink)"
        elif [ -e "$old_app" ]; then
            say "  would: remove the leftover folder $APP (the next deploy re-creates it)"
        fi
    else
        if [ -n "$reg" ]; then
            git -C "$REPO" worktree remove --force "$reg" || rh_die "git worktree remove --force '$reg' failed"
            say "  worktree $reg removed (git worktree prune was not run)"
        else
            say "  no worktree is registered at $old_app"
        fi
        if [ -L "$APP" ]; then
            rh_die "refusing to remove $APP: it is a symlink. Look at it and remove it by hand."
        elif [ -e "$APP" ]; then
            [ "$(canon_path "$APP")" = "$(canon_path "$ROOT")/app" ] || rh_die "refusing to remove $APP: it does not resolve to a plain folder inside $ROOT. Look at it and remove it by hand."
            rm -rf "$APP" || rh_die "could not remove the leftover folder $APP"
            say "  removed the leftover folder $APP"
        fi
    fi

    step "6/8" "Rename the binary files and drop start.sh"
    local suf
    for suf in "" ".prev" ".pid"; do
        if [ "$dry" -eq 1 ]; then
            if [ -e "$OLD_ROOT/run/oorangadi$suf" ]; then say "  would: mv run/oorangadi$suf run/nidhi-seermai$suf"; fi
        else
            if [ -e "$RUN/oorangadi$suf" ]; then
                if [ -e "$RUN/nidhi-seermai$suf" ]; then rh_die "$RUN/nidhi-seermai$suf already exists; not overwriting"; fi
                mv "$RUN/oorangadi$suf" "$RUN/nidhi-seermai$suf" || rh_die "could not rename $RUN/oorangadi$suf"
                say "  renamed run/oorangadi$suf -> run/nidhi-seermai$suf"
            fi
        fi
    done
    if [ "$dry" -eq 1 ]; then
        if [ -e "$OLD_ROOT/run/start.sh" ]; then say "  would: delete run/start.sh (the next deploy writes a new one)"; fi
        say "  env/.env stays untouched"
    else
        if [ -e "$RUN/start.sh" ]; then
            rm -f "$RUN/start.sh" || rh_die "could not delete $RUN/start.sh"
            say "  deleted run/start.sh (the next deploy writes a new one)"
        fi
        say "  env/.env left untouched"
    fi

    step "7/8" "Plist (private only)"
    if [ "$ROLE" = "private" ]; then
        if [ "$dry" -eq 1 ]; then
            say "  would: remove $PLIST_DIR/$OLD_LABEL.plist"
            say "  would: write $PLIST (label $LABEL)"
        else
            rm -f "$PLIST_DIR/$OLD_LABEL.plist" || rh_die "could not remove $PLIST_DIR/$OLD_LABEL.plist"
            write_plist || rh_die "could not write $PLIST"
            if command -v plutil >/dev/null 2>&1; then plutil -lint "$PLIST" >/dev/null || rh_die "the rendered plist is invalid: $PLIST"; fi
            say "  plist: $PLIST"
        fi
    else
        say "  staging has no plist"
    fi

    step "8/8" "Hand steps (this script runs none of them)"
    if [ "$ROLE" = "private" ]; then
        say "The app is DOWN from rename-home until the next deploy, and the old URL keeps pointing at nothing."
    else
        say "The app is DOWN from rename-home until the next deploy."
    fi
    say "Do these by hand, in this order:"
    if [ "$ROLE" = "private" ]; then
        cat <<EOF
  1. Replace the LaunchAgents symlink (the old one now dangles):
       rm "\$HOME/Library/LaunchAgents/$OLD_LABEL.plist"
       ln -s "$PLIST" "\$HOME/Library/LaunchAgents/$LABEL.plist"
  2. just deploy private v1.7.0
  3. just deploy-status
  4. The new Tailscale Service (by hand, never by this script):
       tailscale serve --service=svc:nidhi-seermai --https=443 127.0.0.1:${PRIVATE_PORT}
     then approve it in the admin console (Services, nidhi-seermai).
     URL: https://nidhi-seermai.tail1a4155.ts.net/
  5. Remove svc:oorangadi LAST, once the new URL works.
  6. Remove and re-add the installed app (new name, icon, URL) and tell the MyHome chat the new URL.
EOF
    else
        cat <<EOF
  1. just deploy staging main
  2. just deploy-status
  Details and how to undo each step: docs/process/deploy.md ("Renaming from Oorangadi (v1.6.0)").
EOF
    fi
    say ""
    if [ "$dry" -eq 1 ]; then say "DRY RUN done: nothing was changed."; else say "rename-home done."; fi
}

# ---------------------------------------------------------------- test-reseed (NS-087)

cmd_test_reseed() {
    local target="" dry=0 a
    for a in "$@"; do
        case "$a" in
            --dry-run) dry=1 ;;
            --*) die "unknown flag '$a' (only --dry-run exists)" ;;
            "") ;;
            *) if [ -z "$target" ]; then target="$a"; else die "too many arguments"; fi ;;
        esac
    done
    case "$target" in staging|private) ;; *) die "usage: just test-reseed <staging|private> [--dry-run]" ;; esac

    guard_target "$target"
    say "this machine: $(host_name), $(hw_model); role '$ROLE' via $ROLE_HOW"
    say "prod home:    $PH"

    local port
    port="$(effective_port "$target")"
    if [ "$dry" -eq 1 ]; then
        say "DRY RUN: nothing is changed and no network call is made (no backup is taken)"
        say "would check: $ENVF has TEST_USER_EMAIL, TEST_USER_PASSWORD, ADMIN_EMAIL and ADMIN_PASSWORD"
        say "would check: http://127.0.0.1:${port}/healthz answers 200 and the listener is our binary ($RUN/nidhi-seermai)"
        say "would check: $APP/scripts/test-reseed.py exists"
        say "would run: test-reseed.py --base http://127.0.0.1:${port} --plan"
        say "would require typed confirmation: '$target'"
        say "would run: test-reseed.py --base http://127.0.0.1:${port} --yes-wipe"
        return 0
    fi

    command -v python3 >/dev/null 2>&1 || die "python3 is not installed"
    command -v curl >/dev/null 2>&1 || die "curl is not installed"
    command -v lsof >/dev/null 2>&1 || die "lsof is not installed"
    [ -f "$ENVF" ] || die "$ENVF does not exist; run 'just deploy $target' first"

    local test_email test_pw admin_email admin_pw
    test_email="$(env_get TEST_USER_EMAIL)"
    test_pw="$(env_get TEST_USER_PASSWORD)"
    admin_email="$(env_get ADMIN_EMAIL)"
    admin_pw="$(env_get ADMIN_PASSWORD)"
    if [ -z "$test_email" ] || [ -z "$test_pw" ]; then
        die "TEST_USER_EMAIL and TEST_USER_PASSWORD must both be set in $ENVF"
    fi
    if [ -z "$admin_email" ] || [ -z "$admin_pw" ]; then
        die "ADMIN_EMAIL and ADMIN_PASSWORD must both be set in $ENVF"
    fi

    curl -fsS -m 3 "http://127.0.0.1:${port}/healthz" >/dev/null 2>&1 || die "app is not answering /healthz on http://127.0.0.1:${port}/healthz; start it first"
    [ -n "$(ours_pid "$port")" ] || die "listener on port $port is not our binary ($RUN/nidhi-seermai)"
    [ -f "$APP/scripts/test-reseed.py" ] || die "the deployed ref predates NS-087; run just deploy $target first"

    NS_RESEED_ADMIN_EMAIL="$admin_email" \
    NS_RESEED_ADMIN_PASSWORD="$admin_pw" \
    NS_SEED_USER_EMAIL="$test_email" \
    NS_SEED_USER_PASSWORD="$test_pw" \
    python3 "$APP/scripts/test-reseed.py" --base "http://127.0.0.1:${port}" --plan

    local reply=""
    if [ "$TEST_MODE" -eq 1 ] && [ "${NIDHI_SEERMAI_TEST_CONFIRM_REPLY+set}" = "set" ]; then
        reply="$NIDHI_SEERMAI_TEST_CONFIRM_REPLY"
    else
        [ -t 0 ] || die "test-reseed requires an interactive terminal for typed confirmation (stdin is not a terminal). Nothing was changed."
        printf "Type '%s' to wipe and re-seed ONLY the Test account (no backup is taken): " "$target"
        if ! IFS= read -r reply; then
            say "Aborted. Nothing was changed."
            exit 1
        fi
    fi
    if [ "$reply" != "$target" ]; then
        say "Aborted. Nothing was changed."
        exit 1
    fi

    NS_RESEED_ADMIN_EMAIL="$admin_email" \
    NS_RESEED_ADMIN_PASSWORD="$admin_pw" \
    NS_SEED_USER_EMAIL="$test_email" \
    NS_SEED_USER_PASSWORD="$test_pw" \
    python3 "$APP/scripts/test-reseed.py" --base "http://127.0.0.1:${port}" --yes-wipe
}

# ---------------------------------------------------------------- main

cmd="${1:-}"
[ $# -gt 0 ] && shift
case "$cmd" in
    deploy) cmd_deploy "$@" ;;
    test-reseed) cmd_test_reseed "$@" ;;
    check) cmd_check ;;
    status) cmd_status ;;
    stop) cmd_stop ;;
    logs) cmd_logs ;;
    backup) cmd_backup ;;
    rename-home) cmd_rename_home "$@" ;;
    offsite-install) cmd_offsite_install "$@" ;;
    *) die "usage: deploy.sh deploy <staging|private> [ref] [--dry-run] | test-reseed <staging|private> [--dry-run] | rename-home [--dry-run] | offsite-install [--dry-run] | check | status | stop | logs | backup" ;;
esac

#!/usr/bin/env bash
# Self-test for scripts/deploy.sh (OOR-011). Run by hand: bash scripts/deploy-selftest.sh
# Not part of `just gates`, CI or `just validate`.
#
# Safety: everything happens under one temp folder. Prod home is a temp folder (NIDHI_SEERMAI_PROD_HOME),
# the repo is cloned into the temp folder (with a local bare "origin"), launchctl is never called
# (NIDHI_SEERMAI_SKIP_LAUNCHD=1), tailscale is never called, and ~/prod-home is never touched.
# Needs no fixed ports: picks two free ports and exports NIDHI_SEERMAI_TEST_STAGING_PORT / NIDHI_SEERMAI_TEST_PRIVATE_PORT.
# Test emails use .invalid or the reserved .test TLD.
set -uo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
TMP_BASE="${TMPDIR:-/tmp}"; TMP_BASE="${TMP_BASE%/}" # deploy.sh refuses "//" in NIDHI_SEERMAI_PROD_HOME
T="$(mktemp -d "$TMP_BASE/nidhi-seermai-deploy-selftest.XXXXXX")"
case "$T" in */nidhi-seermai-deploy-selftest.*) ;; *) echo "unexpected temp dir $T" >&2; exit 1 ;; esac
PASS=0
FAIL=0
BGPIDS=""

cleanup() {
    local p
    for p in $BGPIDS; do kill -TERM "$p" 2>/dev/null || true; done
    rm -rf "$T"
    echo "selftest: removed temp folder $T"
}
trap cleanup EXIT

ok() { PASS=$((PASS + 1)); printf 'PASS  %s\n' "$1"; }
bad() { FAIL=$((FAIL + 1)); printf 'FAIL  %s\n' "$1"; [ -n "${2:-}" ] && printf '      %s\n' "$2"; return 0; }
expect() { # description, condition-exit-code (0 = pass), detail
    if [ "$2" -eq 0 ]; then ok "$1"; else bad "$1" "${3:-}"; fi
}

pick_free_ports() {
    if command -v python3 >/dev/null 2>&1; then
        python3 -c '
import socket
picked, socks = [], []
try:
    while len(picked) < 2:
        s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        s.bind(("127.0.0.1", 0))
        p = s.getsockname()[1]
        if p in (8190, 9090) or p in picked:
            s.close()
            continue
        socks.append(s)
        picked.append(p)
    print(picked[0], picked[1])
finally:
    for s in socks:
        s.close()
'
        return $?
    fi
    local p found="" count=0
    for p in $(seq 18190 18300); do
        [ "$p" = "8190" ] || [ "$p" = "9090" ] && continue
        if [ -z "$(lsof -nP -iTCP:"$p" -sTCP:LISTEN -t 2>/dev/null | head -n 1)" ]; then
            found="${found:+$found }$p"
            count=$((count + 1))
            [ "$count" -eq 2 ] && { printf '%s\n' "$found"; return 0; }
        fi
    done
    return 1
}

read -r TEST_STAGING_PORT TEST_PRIVATE_PORT <<EOF
$(pick_free_ports)
EOF
if [ -z "${TEST_STAGING_PORT:-}" ] || [ -z "${TEST_PRIVATE_PORT:-}" ]; then
    echo "could not pick two free test ports" >&2
    exit 1
fi
export NIDHI_SEERMAI_TEST_STAGING_PORT="$TEST_STAGING_PORT"
export NIDHI_SEERMAI_TEST_PRIVATE_PORT="$TEST_PRIVATE_PORT"

echo "selftest: temp folder $T (ports staging=$TEST_STAGING_PORT private=$TEST_PRIVATE_PORT)"
git clone -q --bare "$REPO" "$T/origin.git" || exit 1
OM="$(git -C "$REPO" rev-parse refs/remotes/origin/main 2>/dev/null || git -C "$REPO" rev-parse main)"
git -C "$T/origin.git" update-ref refs/heads/main "$OM"
git clone -q "$T/origin.git" "$T/work" || exit 1
cp "$REPO/scripts/deploy.sh" "$T/work/scripts/deploy.sh"
DEPLOY="$T/work/scripts/deploy.sh"
HEAD_SHA="$(git -C "$REPO" rev-parse HEAD)"
WT_BEFORE="$(git -C "$T/work" worktree list | wc -l | tr -d ' ')"

# D <prod-home> <hw-model> args...  (runs the deploy script in test mode)
D() {
    local home="$1" model="$2"
    shift 2
    env NIDHI_SEERMAI_PROD_HOME="$home" NIDHI_SEERMAI_FAKE_HW_MODEL="$model" NIDHI_SEERMAI_FAKE_HOSTNAME=selftest-host \
        NIDHI_SEERMAI_SKIP_LAUNCHD=1 NIDHI_SEERMAI_TEST_NO_EXEC=1 bash "$DEPLOY" "$@"
}
MAC="MacBookPro17,1"
IMAC="iMac20,1"
is_empty() { [ -z "$(find "$1" -mindepth 1 -print -quit 2>/dev/null)" ]; }
# dsnap <folder>: one hash over the names and contents of every file below it.
dsnap() { (cd "$1" && find . -type f -exec shasum -a 256 {} + 2>/dev/null | sort | shasum -a 256 | cut -d' ' -f1); }
# no_backups_copy <label> <copy> <data>: the copy has no backups/ and matches data/ without its backups/.
no_backups_copy() {
    local label="$1" copy="$2" data="$3" sc dc sb db
    [ ! -e "$copy/backups" ]; expect "$label: the copy has NO backups folder" "$?" "$(ls -A "$copy")"
    sc="$(find "$data" -path "$data/backups" -prune -o -type f -print | wc -l | tr -d ' ')"
    dc="$(find "$copy" -type f | wc -l | tr -d ' ')"
    sb="$(find "$data" -path "$data/backups" -prune -o -type f -exec cat {} + | wc -c | tr -d ' ')"
    db="$(find "$copy" -type f -exec cat {} + | wc -c | tr -d ' ')"
    [ "$sc" = "$dc" ] && [ "$sb" = "$db" ] && [ "$dc" -gt 0 ]; expect "$label: counts and bytes match the data without backups ($dc files, $db bytes)" "$?" "src $sc/$sb copy $dc/$db"
    [ -f "$copy/.hidden-dotfile" ]; expect "$label: dot files are copied" "$?"
}

echo "--- guard"
H="$T/h1"; mkdir -p "$H"
out="$(D "$H" "$MAC" deploy staging --dry-run 2>&1)"; rc=$?
expect "staging allowed with model $MAC" "$rc" "rc=$rc"
out="$(D "$H" "$MAC" deploy private --dry-run 2>&1)"; rc=$?
expect "private refused with model $MAC (exit 2)" "$([ "$rc" -eq 2 ] && echo 0 || echo 1)" "rc=$rc"
case "$out" in *"role 'staging'"*"hw.model"*"runs only on the private-prod machine"*"by hand"*) r=0 ;; *) r=1 ;; esac
expect "refusal names the role, how it was decided, and the by-hand rule" "$r" "$out"
is_empty "$H"; expect "home still empty after a refusal (guard runs before any folder is created)" "$?"
out="$(D "$H" "$IMAC" deploy private --dry-run 2>&1)"; rc=$?
expect "private allowed with model $IMAC" "$rc" "rc=$rc"
out="$(D "$H" "$IMAC" deploy staging --dry-run 2>&1)"; rc=$?
expect "staging refused with model $IMAC (exit 2)" "$([ "$rc" -eq 2 ] && echo 0 || echo 1)" "rc=$rc"
is_empty "$H"; expect "home still empty after the second refusal" "$?"
out="$(D "$H" "Macmini9,1" deploy staging 2>&1)"; rc=$?
expect "unknown model refused (exit 2)" "$([ "$rc" -eq 2 ] && echo 0 || echo 1)" "rc=$rc"
case "$out" in *"machine-role"*) r=0 ;; *) r=1 ;; esac
expect "unknown-model message says how to create the role file" "$r"
is_empty "$H"; expect "home still empty after the unknown-model refusal" "$?"

mkdir -p "$H/_shared"
echo staging > "$H/_shared/machine-role"
D "$H" "Macmini9,1" deploy staging --dry-run >/dev/null 2>&1; rc=$?
expect "role file 'staging' lets an unknown model deploy staging" "$rc"
echo private > "$H/_shared/machine-role"
D "$H" "$MAC" deploy private --dry-run >/dev/null 2>&1; rc=$?
expect "role file 'private' overrides a MacBook model (private allowed)" "$rc"
D "$H" "$MAC" deploy staging --dry-run >/dev/null 2>&1; rc=$?
expect "role file 'private' overrides a MacBook model (staging refused)" "$([ "$rc" -eq 2 ] && echo 0 || echo 1)" "rc=$rc"
echo "banana" > "$H/_shared/machine-role"
D "$H" "$MAC" deploy staging --dry-run >/dev/null 2>&1; rc=$?
expect "invalid role file refused (staging, exit 2)" "$([ "$rc" -eq 2 ] && echo 0 || echo 1)" "rc=$rc"
D "$H" "$IMAC" deploy private --dry-run >/dev/null 2>&1; rc=$?
expect "invalid role file refused (private, exit 2)" "$([ "$rc" -eq 2 ] && echo 0 || echo 1)" "rc=$rc"
D "$H" "$MAC" status >/dev/null 2>&1; rc=$?
expect "status also refuses with an invalid role file" "$([ "$rc" -eq 2 ] && echo 0 || echo 1)" "rc=$rc"

echo "--- test hooks cannot be unlocked by aliases of the real prod home"
# A HOME-like folder inside the temp dir. Its prod-home is the "real" one for these cases and is NEVER created.
FH="$T/fakehome"; mkdir -p "$FH"
ln -s "$FH/prod-home" "$T/reallink"
alias_case() { # label, NIDHI_SEERMAI_PROD_HOME value
    local o c
    o="$(env HOME="$FH" NIDHI_SEERMAI_PROD_HOME="$2" NIDHI_SEERMAI_FAKE_HW_MODEL=iMac20,1 NIDHI_SEERMAI_FAKE_HOSTNAME=fake-imac \
        NIDHI_SEERMAI_SKIP_LAUNCHD=1 NIDHI_SEERMAI_TEST_NO_EXEC=1 bash "$DEPLOY" deploy private --dry-run 2>&1)"
    # Pass: the fake hostname never took effect, and the value was refused or the fake was ignored.
    if [[ "$o" != *fake-imac* && ( "$o" == *"must not contain"* || "$o" == *"is set but ignored"* ) ]]; then c=0; else c=1; fi
    expect "alias $1 gets no fake iMac" "$c" "$o"
    [ ! -e "$FH/prod-home" ]; expect "alias $1 created nothing at the real prod-home" "$?"
}
alias_case 'HOME//prod-home' "$FH//prod-home"
alias_case 'HOME/prod-home/../prod-home' "$FH/prod-home/../prod-home"
alias_case 'HOME/prod-home/./' "$FH/prod-home/./"
alias_case 'HOME/prod-home/' "$FH/prod-home/"
alias_case 'a symlink to the real folder' "$T/reallink"
o="$(env HOME="$FH" NIDHI_SEERMAI_PROD_HOME="$T/plain-temp-home" NIDHI_SEERMAI_FAKE_HW_MODEL=iMac20,1 NIDHI_SEERMAI_FAKE_HOSTNAME=fake-imac bash "$DEPLOY" deploy private --dry-run 2>&1)"; rc=$?
expect "control: a plain temp folder is still a test home (fake iMac honoured)" "$([ "$rc" -eq 0 ] && [[ "$o" == *fake-imac* ]] && echo 0 || echo 1)" "$o"
o="$(env HOME="$FH" NIDHI_SEERMAI_PROD_HOME="$T/reallink" bash "$DEPLOY" deploy staging --dry-run 2>&1)"
[[ "$o" == *"NIDHI_SEERMAI_TEST_PRIVATE_PORT is set but ignored"* && "$o" == *"NIDHI_SEERMAI_TEST_STAGING_PORT is set but ignored"* ]]
expect "port test hooks are ignored with a warning outside test mode" "$?" "$o"

echo "--- dry run"
H="$T/h2"; mkdir -p "$H"
out="$(D "$H" "$MAC" deploy staging --dry-run 2>&1)"; rc=$?
expect "dry run exits 0" "$rc" "$out"
case "$out" in *"would"*"[8/9]"*) r=0 ;; *) r=1 ;; esac
expect "dry run prints the steps" "$r"
is_empty "$H"; expect "dry run writes nothing" "$?"
[ "$(git -C "$T/work" worktree list | wc -l | tr -d ' ')" = "$WT_BEFORE" ]; expect "dry run adds no worktree" "$?"

echo "--- real staging deploy (builds the current HEAD $HEAD_SHA)"
H="$T/hs"; mkdir -p "$H"
out="$(PB_DATA_DIR="$T/leak-data" USER_PASSWORD="leakpw-selftest-123" D "$H" "$MAC" deploy staging "$HEAD_SHA" 2>&1)"; rc=$?
expect "staging deploy exits 0" "$rc" "$out"
case "$out" in *"healthz: ok"*) r=0 ;; *) r=1 ;; esac
expect "staging deploy reached /healthz" "$r"
case "$out" in *"test account: seeded"*) r=0 ;; *) r=1 ;; esac
expect "staging first deploy output shows 'test account: seeded'" "$r" "$out"
R="$H/nidhi-seermai"
for d in app data env run; do [ -d "$R/$d" ]; expect "layout: $d/ exists" "$?"; done
for d in launchd backups/nidhi-seermai logs; do [ -d "$H/_shared/$d" ]; expect "layout: _shared/$d exists" "$?"; done
[ "$(stat -f %Lp "$R/env/.env" 2>/dev/null || stat -c %a "$R/env/.env")" = "600" ]; expect "env/.env is mode 600" "$?"
grep -q "^BIND=127.0.0.1" "$R/env/.env"; expect "env/.env has BIND=127.0.0.1" "$?"
grep -q "^PB_DATA_DIR=$R/data$" "$R/env/.env"; expect "env/.env points PB_DATA_DIR at data/" "$?"
grep -qx "TEST_USER_EMAIL=test-user-1@nidhi.invalid" "$R/env/.env" && grep -qx "TEST_USER_PASSWORD=passpass" "$R/env/.env"
expect "staging first deploy wrote TEST_USER_EMAIL and TEST_USER_PASSWORD=passpass to env/.env" "$?" "$(cat "$R/env/.env")"
grep -q "^target=staging" "$R/run/DEPLOYED" && grep -q "^sha=${HEAD_SHA:0:7}" "$R/run/DEPLOYED"; expect "run/DEPLOYED records target and sha" "$?"
[ -x "$R/run/nidhi-seermai" ] && [ -x "$R/run/start.sh" ]; expect "run/nidhi-seermai and run/start.sh exist" "$?"
[ ! -e "$T/leak-data" ]; expect "the caller's PB_DATA_DIR was not used (no leak-data folder)" "$?"
is_empty "$R/data"; [ $? -ne 0 ]; expect "the app wrote its data under data/" "$?"

# The real binary starts through start.sh (the clean-environment proof uses a stub binary below).
env PB_DATA_DIR="$T/leak-data" USER_PASSWORD="leakpw-selftest-123" GOFLAGS="-p=7" "$R/run/start.sh" >"$T/start.log" 2>&1 &
pid=$!; BGPIDS="$BGPIDS $pid"
up=1
for _ in $(seq 1 30); do curl -fsS -m 2 "http://127.0.0.1:${TEST_STAGING_PORT}/healthz" >/dev/null 2>&1 && { up=0; break; }; sleep 1; done
expect "start.sh brings the real app up" "$up" "$(tail -n 5 "$T/start.log")"
rest_counts="$(python3 -c '
import json, sys, urllib.request
base = sys.argv[1]
def count_entries(email, pw):
    req = urllib.request.Request(
        f"{base}/api/collections/users/auth-with-password",
        data=json.dumps({"identity": email, "password": pw}).encode(),
        headers={"Content-Type": "application/json"},
    )
    with urllib.request.urlopen(req) as r:
        auth = json.loads(r.read())
    tok = auth["token"]
    acc = auth["record"]["account"]
    req2 = urllib.request.Request(
        f"{base}/api/collections/ledger_entries/records?filter=account%3D%27{acc}%27&perPage=1",
        headers={"Authorization": f"Bearer {tok}"},
    )
    with urllib.request.urlopen(req2) as r2:
        return json.loads(r2.read())["totalItems"]
print(count_entries("user@example.invalid", "change-me-user-pass"), count_entries("test-user-1@nidhi.invalid", "passpass"))
' "http://127.0.0.1:${TEST_STAGING_PORT}" 2>&1)"
rc=$?
read -r main_n1 test_n1 <<EOF
${rest_counts:- -1 -1}
EOF
expect "REST check: main user has 0 entries and test-user-1 has entries ($rest_counts)" "$([ "$rc" -eq 0 ] && [ "$main_n1" = "0" ] && [ "$test_n1" -gt 0 ] 2>/dev/null && echo 0 || echo 1)" "$rest_counts"
kill -TERM "$pid" 2>/dev/null; wait "$pid" 2>/dev/null
[ ! -e "$T/leak-data" ]; expect "the real app did not use the caller's PB_DATA_DIR" "$?"

echo "--- second staging deploy makes a backup and skips already-seeded test account"
before_count="$(find "$R/data" -type f | wc -l | tr -d ' ')"
out="$(D "$H" "$MAC" deploy staging "$HEAD_SHA" 2>&1)"; rc=$?
expect "second deploy exits 0" "$rc" "$out"
case "$out" in *"already seeded"*) r=0 ;; *) r=1 ;; esac
expect "second staging deploy prints 'already seeded'" "$r" "$out"
nb="$(find "$H/_shared/backups/nidhi-seermai" -mindepth 1 -maxdepth 1 -name 'pb_data-*' | wc -l | tr -d ' ')"
[ "$nb" = "1" ]; expect "one backup folder was made" "$?" "found $nb"
bdir="$(find "$H/_shared/backups/nidhi-seermai" -mindepth 1 -maxdepth 1 -name 'pb_data-*' | head -n 1)"
[ "$(find "$bdir" -type f | wc -l | tr -d ' ')" = "$before_count" ]; expect "backup file count matches data ($before_count)" "$?"
[ -x "$R/run/nidhi-seermai.prev" ]; expect "previous binary kept as nidhi-seermai.prev" "$?"
"$R/run/start.sh" >"$T/start-c2.log" 2>&1 &
pid=$!; BGPIDS="$BGPIDS $pid"
for _ in $(seq 1 30); do curl -fsS -m 2 "http://127.0.0.1:${TEST_STAGING_PORT}/healthz" >/dev/null 2>&1 && break; sleep 1; done
test_n2="$(python3 -c '
import json, sys, urllib.request
base = sys.argv[1]
req = urllib.request.Request(f"{base}/api/collections/users/auth-with-password", data=json.dumps({"identity": "test-user-1@nidhi.invalid", "password": "passpass"}).encode(), headers={"Content-Type": "application/json"})
auth = json.loads(urllib.request.urlopen(req).read())
tok, acc = auth["token"], auth["record"]["account"]
req2 = urllib.request.Request(f"{base}/api/collections/ledger_entries/records?filter=account%3D%27{acc}%27&perPage=1", headers={"Authorization": f"Bearer {tok}"})
print(json.loads(urllib.request.urlopen(req2).read())["totalItems"])
' "http://127.0.0.1:${TEST_STAGING_PORT}" 2>/dev/null || echo -1)"
[ "$test_n2" = "$test_n1" ]; expect "second staging deploy leaves test-user-1 entry count unchanged ($test_n2 == $test_n1)" "$?"
kill -TERM "$pid" 2>/dev/null; wait "$pid" 2>/dev/null
D "$H" "$MAC" backup >/dev/null 2>&1; rc=$?
expect "manual backup works while the app is stopped" "$rc"
out="$(D "$H" "$MAC" status 2>&1)"
[[ "$out" == *"role:     staging"* && "$out" == *"deployed: ref="* ]]; expect "status reports the role and the deployed ref" "$?" "$out"

echo "--- clean environment, ownership, stop and backup guard (stub binary, no ps)"
# The stub is a tiny Go program: it writes its environment to env-dump.txt next to itself and serves /healthz.
mkdir -p "$T/stub"
cat > "$T/stub/main.go" <<'GOEOF'
package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

func main() {
	exe, _ := os.Executable()
	dump := filepath.Join(filepath.Dir(exe), "env-dump.txt")
	_ = os.WriteFile(dump, []byte(strings.Join(os.Environ(), "\n")+"\n"), 0o600)
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"status":"ok"}`) })
	go func() { _ = http.ListenAndServe(net.JoinHostPort(os.Getenv("BIND"), os.Getenv("PORT")), mux) }()
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGTERM, syscall.SIGINT)
	<-c
}
GOEOF
(cd "$T/stub" && go build -o "$T/stubbin" main.go) || { echo "could not build the stub binary" >&2; exit 1; }
cp "$T/stubbin" "$R/run/nidhi-seermai"
printf '\nDATA_COPY=on\n' >> "$R/env/.env"
grep -q 'DATA_COPY=off' "$R/run/start.sh"; expect "start.sh sets DATA_COPY=off" "$?" "$(cat "$R/run/start.sh")"
env PB_DATA_DIR="$T/leak-data" USER_PASSWORD="leakpw-selftest-123" GOFLAGS="-p=7" ADMIN_PASSWORD_LEAK=x "$R/run/start.sh" >"$T/start2.log" 2>&1 &
pid=$!; BGPIDS="$BGPIDS $pid"
up=1
for _ in $(seq 1 30); do curl -fsS -m 2 "http://127.0.0.1:${TEST_STAGING_PORT}/healthz" >/dev/null 2>&1 && { up=0; break; }; sleep 1; done
expect "stub app is up through start.sh" "$up" "$(tail -n 5 "$T/start2.log")"
DUMP="$R/run/env-dump.txt"
[ -s "$DUMP" ]; expect "the stub wrote its environment to a file" "$?"
grep -qx "PB_DATA_DIR=$R/data" "$DUMP" && grep -qx "BIND=127.0.0.1" "$DUMP"; expect "the app sees PB_DATA_DIR and BIND=127.0.0.1 from the wrapper" "$?" "$(cat "$DUMP" 2>/dev/null)"
grep -qx "DATA_COPY=off" "$DUMP" && ! grep -qx "DATA_COPY=on" "$DUMP"; expect "start.sh forces DATA_COPY=off and ignores DATA_COPY=on in env/.env" "$?" "$(cat "$DUMP" 2>/dev/null)"
if grep -q "leakpw-selftest-123\|leak-data\|GOFLAGS\|ADMIN_PASSWORD_LEAK" "$DUMP"; then r=1; else r=0; fi
expect "the app does NOT see the caller's PB_DATA_DIR, USER_PASSWORD, GOFLAGS or other variables" "$r" "$(cat "$DUMP" 2>/dev/null)"
extra="$(sed 's/=.*//' "$DUMP" | grep -v '^$' | grep -v -x -E 'HOME|PATH|PORT|BIND|PB_DATA_DIR|DATA_COPY|AUTH_MODE|APP_TZ|AI_MODE|ADMIN_EMAIL|ADMIN_PASSWORD|USER_EMAIL|USER_PASSWORD|TEST_USER_EMAIL|TEST_USER_PASSWORD' || true)"
[ -z "$extra" ]; expect "the app environment holds only HOME, PATH and the allowed keys" "$?" "$extra"
grep -qx "TEST_USER_EMAIL=test-user-1@nidhi.invalid" "$DUMP" && grep -qx "TEST_USER_PASSWORD=passpass" "$DUMP"
expect "start.sh passes TEST_USER_EMAIL and TEST_USER_PASSWORD to the app" "$?" "$(cat "$DUMP" 2>/dev/null)"
out="$(D "$H" "$MAC" backup 2>&1)"; rc=$?
expect "staging backup is refused while the app runs" "$([ "$rc" -ne 0 ] && [[ "$out" == *"stopped"* ]] && echo 0 || echo 1)" "$out"
out="$(D "$H" "$MAC" status 2>&1)"
[[ "$out" == *"listener: our binary"* ]]; expect "status sees our binary on the port" "$?" "$out"
out="$(D "$H" "$MAC" deploy staging --dry-run 2>&1)"; rc=$?
expect "a dry run accepts a port held by our own binary" "$rc" "$out"
out="$(D "$H" "$MAC" stop 2>&1)"; rc=$?
expect "deploy-stop stops the recorded staging process" "$rc" "$out"
sleep 1
kill -0 "$pid" 2>/dev/null; expect "the staging process is gone after stop" "$([ $? -ne 0 ] && echo 0 || echo 1)"
wait "$pid" 2>/dev/null
if command -v python3 >/dev/null 2>&1; then
    python3 -m http.server "$TEST_STAGING_PORT" --bind 127.0.0.1 >/dev/null 2>&1 &
    fpid=$!; BGPIDS="$BGPIDS $fpid"
    for _ in $(seq 1 20); do curl -fsS -m 2 "http://127.0.0.1:${TEST_STAGING_PORT}/" >/dev/null 2>&1 && break; sleep 0.5; done
    out="$(D "$H" "$MAC" deploy staging --dry-run 2>&1)"; rc=$?
    expect "a port held by another process is refused" "$([ "$rc" -ne 0 ] && [[ "$out" == *"another process"* ]] && echo 0 || echo 1)" "$out"
    out="$(D "$H" "$MAC" status 2>&1)"
    [[ "$out" == *"NOT our binary"* ]]; expect "status says a foreign listener is not our binary" "$?" "$out"
    kill -TERM "$fpid" 2>/dev/null; wait "$fpid" 2>/dev/null
else
    echo "SKIP  python3 not found; skipping the foreign-listener tests"
fi

echo "--- private refusals"
LATEST_TAG=""
for t in $(git -C "$T/work" tag --merged refs/remotes/origin/main -l 'v[0-9]*.[0-9]*.[0-9]*' --sort=-v:refname 2>/dev/null); do
    printf '%s' "$t" | grep -qE '^v[0-9]+\.[0-9]+\.[0-9]+$' || continue
    [ "$(git -C "$T/work" cat-file -t "refs/tags/$t")" = "tag" ] || continue
    LATEST_TAG="$t"; break
done
[ -n "$LATEST_TAG" ]; expect "setup: clone has an annotated tag on origin/main ($LATEST_TAG)" "$?"
HP="$T/hp"; mkdir -p "$HP"
out="$(D "$HP" "$IMAC" deploy private --dry-run 2>&1)"; rc=$?
expect "private default ref is the latest annotated tag on origin/main ($LATEST_TAG)" "$([ "$rc" -eq 0 ] && [ -n "$LATEST_TAG" ] && [[ "$out" == *"ref: $LATEST_TAG"* ]] && echo 0 || echo 1)" "$out"
[[ "$out" == *"port $TEST_PRIVATE_PORT is free"* ]]
expect "private dry-run uses the test private port ($TEST_PRIVATE_PORT)" "$?" "$out"

if [ -n "$(lsof -nP -iTCP:9090 -sTCP:LISTEN -t 2>/dev/null | head -n 1)" ]; then
    echo "SKIP  port 9090 is busy; skipping the busy-9090 independence test"
else
    mkdir -p "$T/dummy9090"
    cp "$T/stubbin" "$T/dummy9090/stubbin"
    env BIND=127.0.0.1 PORT=9090 "$T/dummy9090/stubbin" >/dev/null 2>&1 &
    dpid=$!; BGPIDS="$BGPIDS $dpid"
    d_up=1
    for _ in $(seq 1 20); do
        if [ -n "$(lsof -nP -iTCP:9090 -sTCP:LISTEN -t 2>/dev/null | head -n 1)" ]; then d_up=0; break; fi
        sleep 0.2
    done
    expect "setup: dummy listener bound real port 9090" "$d_up"
    HI="$T/hp-busy9090"; mkdir -p "$HI"
    out="$(D "$HI" "$IMAC" deploy private --dry-run 2>&1)"; rc=$?
    expect "private dry-run passes while real port 9090 is busy" "$([ "$rc" -eq 0 ] && [[ "$out" == *"port $TEST_PRIVATE_PORT is free"* ]] && echo 0 || echo 1)" "$out"
    kill -TERM "$dpid" 2>/dev/null || true
    wait "$dpid" 2>/dev/null || true
fi
out="$(D "$HP" "$IMAC" deploy private feat/some-branch 2>&1)"; rc=$?
expect "private refuses a branch name" "$([ "$rc" -ne 0 ] && echo 0 || echo 1)" "$out"
out="$(D "$HP" "$IMAC" deploy private "$OM" 2>&1)"; rc=$?
expect "private refuses an untagged commit" "$([ "$rc" -ne 0 ] && echo 0 || echo 1)" "$out"
[ ! -e "$HP/nidhi-seermai/app" ]; expect "refusals created no worktree" "$?"
(
    cd "$T/work" && git checkout -q -f --detach origin/main &&
    git -c user.name=selftest -c user.email=selftest@example.invalid commit -q --allow-empty -m "selftest tag target" &&
    git -c user.name=selftest -c user.email=selftest@example.invalid tag -a v9.9.9 -m "selftest" &&
    git push -q origin HEAD:refs/heads/main refs/tags/v9.9.9
) >/dev/null 2>&1
cp "$REPO/scripts/deploy.sh" "$DEPLOY" # the checkout above may have removed it
out="$(D "$HP" "$IMAC" deploy private v9.9.9 2>&1)"; rc=$?
expect "private refuses a tag whose AppVersion differs" "$([ "$rc" -ne 0 ] && echo 0 || echo 1)" "$out"
case "$out" in *AppVersion*) r=0 ;; *) r=1 ;; esac
expect "the refusal names AppVersion" "$r" "$out"
git -C "$T/work" branch -f main origin/main~1 >/dev/null 2>&1
OM2="$(git -C "$T/work" rev-parse origin/main)"
[ "$(git -C "$T/work" rev-parse main)" != "$OM2" ]; expect "setup: local main is behind origin/main" "$?"
out="$(D "$HP" "$IMAC" deploy private main --dry-run 2>&1)"; rc=$?
expect "private 'main' succeeds with local main behind and deploys origin/main" "$([ "$rc" -eq 0 ] && [[ "$out" == *"ref: main -> $OM2"* ]] && echo 0 || echo 1)" "$out"

echo "--- private placeholders and managed files"
out="$(D "$HP" "$IMAC" deploy private v1.1.0 2>&1)"; rc=$?
expect "private refuses placeholder credentials on first run" "$([ "$rc" -ne 0 ] && echo 0 || echo 1)" "$out"
case "$out" in *"placeholder"*) r=0 ;; *) r=1 ;; esac
expect "the refusal says to edit env/.env" "$r"
[ "$(stat -f %Lp "$HP/nidhi-seermai/env/.env" 2>/dev/null || stat -c %a "$HP/nidhi-seermai/env/.env")" = "600" ]; expect "private env/.env is mode 600" "$?"
grep -qx "PORT=$TEST_PRIVATE_PORT" "$HP/nidhi-seermai/env/.env"; expect "private env/.env records test private port ($TEST_PRIVATE_PORT)" "$?"
[ ! -e "$HP/nidhi-seermai/run/nidhi-seermai" ] && [ ! -e "$HP/nidhi-seermai/run/nidhi-seermai.new" ]; expect "nothing was swapped in and no temp binary is left" "$?"
sed -i.bak -e 's/^ADMIN_EMAIL=.*/ADMIN_EMAIL=selftest-admin@selftest.test/' \
    -e 's/^ADMIN_PASSWORD=.*/ADMIN_PASSWORD=selftest-admin-secret/' \
    -e 's/^USER_EMAIL=.*/USER_EMAIL=selftest-user@selftest.test/' \
    -e 's/^USER_PASSWORD=.*/USER_PASSWORD=selftest-user-secret/' "$HP/nidhi-seermai/env/.env"
rm -f "$HP/nidhi-seermai/env/.env.bak"
out="$(D "$HP" "$IMAC" deploy private v1.1.0 2>&1)"; rc=$?
expect "private deploy of v1.1.0 completes once credentials are real" "$rc" "$out"
[[ "$out" == *"no seeding"* ]] && [[ "$out" == *"docs/process/test-accounts.md"* ]]
expect "private without TEST keys skips seeding and prints the test-accounts.md hint" "$?" "$out"
P="$HP/_shared/launchd/local.nidhi-seermai.plist"
[ -f "$P" ] && plutil -lint "$P" >/dev/null 2>&1; expect "plist rendered and passes plutil -lint" "$?"
if grep -qi "password\|EnvironmentVariables" "$P"; then r=1; else r=0; fi
expect "plist holds no credentials and no environment" "$r"
grep -q "<key>KeepAlive</key>" "$P" && grep -q "<key>RunAtLoad</key>" "$P" && grep -q "$HP/nidhi-seermai/run/start.sh" "$P"; expect "plist runs start.sh with RunAtLoad and KeepAlive" "$?"
grep -q "^target=private" "$HP/nidhi-seermai/run/DEPLOYED" && grep -q "^ref=v1.1.0" "$HP/nidhi-seermai/run/DEPLOYED"; expect "private DEPLOYED records ref v1.1.0" "$?"
echo "selftest-data" > "$HP/nidhi-seermai/data/selftest.txt"
out="$(D "$HP" "$IMAC" backup 2>&1)"; rc=$?
expect "private backup makes a verified -manual copy (launchd skipped)" "$([ "$rc" -eq 0 ] && ls "$HP/_shared/backups/nidhi-seermai" | grep -q -- '-manual$' && echo 0 || echo 1)" "$out"
echo "--- data/backups is left out of the deploy and backup copies (OOR-040)"
HD="$HP/nidhi-seermai/data"
mkdir -p "$HD/backups" "$HD/sub"
echo "zip one" > "$HD/backups/@auto_pb_backup_20261201053000.zip"
echo "zip two, longer" > "$HD/backups/pb_backup_20261202053000.zip"
echo "dot" > "$HD/.hidden-dotfile"
echo "sub" > "$HD/sub/x.txt"
bk_before="$(dsnap "$HD/backups")"
BKD="$HP/_shared/backups/nidhi-seermai"
ls "$BKD" > "$T/bk-list-0"
out="$(D "$HP" "$IMAC" deploy private v1.1.0 --dry-run 2>&1)"
[[ "$out" == *"except backups/"* ]]; expect "deploy dry run says the copy leaves out backups/" "$?" "$out"
out="$(D "$HP" "$IMAC" deploy private v1.1.0 2>&1)"; rc=$?
expect "deploy with a data/backups folder exits 0" "$rc" "$out"
newb="$(ls "$BKD" | grep -vxF -f "$T/bk-list-0" | head -n 1)"
[ -n "$newb" ]; expect "deploy made a new data copy" "$?"
no_backups_copy "deploy" "$BKD/$newb" "$HD"
[[ "$out" == *"data/backups left out"* ]]; expect "deploy says data/backups was left out" "$?"
[ "$(dsnap "$HD/backups")" = "$bk_before" ]; expect "deploy: the live data/backups is untouched" "$?"
ls "$BKD" > "$T/bk-list-1"
out="$(D "$HP" "$IMAC" backup 2>&1)"; rc=$?
expect "deploy-backup with a data/backups folder exits 0" "$rc" "$out"
newb="$(ls "$BKD" | grep -vxF -f "$T/bk-list-1" | head -n 1)"
[ -n "$newb" ]; expect "deploy-backup made a new data copy" "$?"
no_backups_copy "deploy-backup" "$BKD/$newb" "$HD"
[ "$(dsnap "$HD/backups")" = "$bk_before" ]; expect "deploy-backup: the live data/backups is untouched" "$?"

out="$(D "$HP" "$IMAC" deploy private --dry-run 2>&1)"; rc=$?
expect "private default ref now picks v9.9.9 and is refused (AppVersion mismatch)" "$([ "$rc" -ne 0 ] && [[ "$out" == *v9.9.9* ]] && echo 0 || echo 1)" "$out"
sed -i.bak -e "s/^PORT=.*/PORT=9099/" "$HP/nidhi-seermai/env/.env"
rm -f "$HP/nidhi-seermai/env/.env.bak"
out="$(D "$HP" "$IMAC" deploy private --dry-run 2>&1)"; rc=$?
expect "private refuses env/.env PORT differing from effective private port ($TEST_PRIVATE_PORT)" "$([ "$rc" -ne 0 ] && [[ "$out" == *"sets PORT=9099; the private target uses $TEST_PRIVATE_PORT"* ]] && echo 0 || echo 1)" "$out"

echo "--- rename-home (NS-043): old oorangadi names -> nidhi-seermai"
# Shims record any call to launchctl or tailscale. The test never expects one.
SHIM="$T/shim"; SHIMLOG="$T/shim-calls.log"
mkdir -p "$SHIM"; : > "$SHIMLOG"
for s in launchctl tailscale; do
    printf '#!/bin/sh\necho "%s $*" >> "%s"\nexit 0\n' "$s" "$SHIMLOG" > "$SHIM/$s"
    chmod 755 "$SHIM/$s"
done
RN_OLDPATH="$PATH"
PATH="$SHIM:$PATH"

# snap <home>: names and content hashes of everything under it (byte-identical check).
snap() {
    {
        (cd "$1" && find . -print | sort)
        (cd "$1" && find . -type f -exec shasum -a 256 {} + 2>/dev/null | sort)
    } | shasum -a 256
}
tree_bytes() { find "$1" -type f -exec cat {} + 2>/dev/null | wc -c | tr -d ' '; }

# mk_old <home> <port>: an OLD (pre-v1.6.0) layout with a registered app worktree.
mk_old() {
    local h="$1" port="$2" r="$1/oorangadi"
    mkdir -p "$r/data/sub" "$r/env" "$r/run" "$h/_shared/launchd" "$h/_shared/backups/oorangadi/pb_data-20250101T000000Z-old" "$h/_shared/logs/oorangadi"
    echo "row one" > "$r/data/data.db"
    echo "row two, a little longer" > "$r/data/sub/aux.txt"
    echo "log" > "$r/data/logs.db"
    printf 'PORT=%s\nBIND=127.0.0.1\nADMIN_EMAIL=old-admin@selftest.test\n' "$port" > "$r/env/.env"
    echo "old binary stub" > "$r/run/oorangadi"
    echo "old previous stub" > "$r/run/oorangadi.prev"
    echo "12345" > "$r/run/oorangadi.pid"
    echo "old start" > "$r/run/start.sh"
    echo "ref=v1.5.0" > "$r/run/DEPLOYED"
    echo "<plist>local.oorangadi</plist>" > "$h/_shared/launchd/local.oorangadi.plist"
    echo "old backup file" > "$h/_shared/backups/oorangadi/pb_data-20250101T000000Z-old/data.db"
    echo "old out" > "$h/_shared/logs/oorangadi/stdout.log"
    git -C "$T/work" worktree add -q --detach "$r/app" HEAD
}
wt_registered() { git -C "$T/work" worktree list | grep -qF "$(basename "$1")/oorangadi/app"; }

for role in staging private; do
    if [ "$role" = "staging" ]; then model="$MAC"; port="$TEST_STAGING_PORT"; else model="$IMAC"; port="$TEST_PRIVATE_PORT"; fi
    H="$T/rn-$role"; mkdir -p "$H"
    mk_old "$H" "$port"
    R="$H/nidhi-seermai"
    files_before="$(find "$H/oorangadi/data" -type f | wc -l | tr -d ' ')"
    bytes_before="$(tree_bytes "$H/oorangadi/data")"
    env_before="$(cat "$H/oorangadi/env/.env")"

    s1="$(snap "$H")"
    out="$(D "$H" "$model" rename-home --dry-run 2>&1)"; rc=$?
    expect "rename-home $role: --dry-run exits 0" "$rc" "$out"
    [[ "$out" == *"would: mv $H/oorangadi $R"* && "$out" == *"would: git -C"*"worktree remove --force"* ]]
    expect "rename-home $role: --dry-run prints 'would:' for the steps" "$?" "$out"
    [ "$(snap "$H")" = "$s1" ]; expect "rename-home $role: --dry-run leaves the old tree byte-identical" "$?"
    [ ! -e "$R" ] && [ ! -e "$H/_shared/backups/nidhi-seermai" ] && [ ! -e "$H/_shared/logs/nidhi-seermai" ]
    expect "rename-home $role: --dry-run creates no new folders" "$?"
    wt_registered "$H"; expect "rename-home $role: --dry-run keeps the worktree registered" "$?"

    out="$(D "$H" "$model" rename-home 2>&1)"; rc=$?
    expect "rename-home $role: real run exits 0" "$rc" "$out"
    [ ! -e "$H/oorangadi" ] && [ ! -e "$H/_shared/backups/oorangadi" ] && [ ! -e "$H/_shared/logs/oorangadi" ]
    expect "rename-home $role: old root, old backups and old logs are gone" "$?"
    [ "$(find "$R/data" -type f | wc -l | tr -d ' ')" = "$files_before" ] && [ "$(tree_bytes "$R/data")" = "$bytes_before" ]
    expect "rename-home $role: new home has data/ with the same file count ($files_before) and bytes ($bytes_before)" "$?"
    bk="$(find "$H/_shared/backups/nidhi-seermai" -mindepth 1 -maxdepth 1 -name 'pb_data-*-manual' | head -n 1)"
    [ -n "$bk" ] && [ "$(find "$bk" -type f | wc -l | tr -d ' ')" = "$files_before" ] && [ "$(tree_bytes "$bk")" = "$bytes_before" ]
    expect "rename-home $role: a verified copy of data/ exists in the new backups folder" "$?" "$bk"
    [ -f "$H/_shared/backups/nidhi-seermai/pb_data-20250101T000000Z-old/data.db" ]
    expect "rename-home $role: old backups were merged into the new backups folder" "$?"
    [ -f "$H/_shared/logs/nidhi-seermai/stdout.log" ]; expect "rename-home $role: old logs moved to the new logs folder" "$?"
    [ -f "$R/run/nidhi-seermai" ] && [ -f "$R/run/nidhi-seermai.prev" ] && [ -f "$R/run/nidhi-seermai.pid" ] && [ ! -e "$R/run/oorangadi" ] && [ ! -e "$R/run/oorangadi.prev" ] && [ ! -e "$R/run/oorangadi.pid" ]
    expect "rename-home $role: run/nidhi-seermai (+ .prev, .pid) exist and run/oorangadi* do not" "$?"
    [ ! -e "$R/run/start.sh" ]; expect "rename-home $role: the old run/start.sh is deleted" "$?"
    [ "$(cat "$R/env/.env")" = "$env_before" ]; expect "rename-home $role: env/.env is untouched" "$?"
    ! wt_registered "$H"; expect "rename-home $role: the old app worktree is no longer registered" "$?"
    [ ! -e "$R/app" ]; expect "rename-home $role: no leftover app/ folder" "$?"
    if [ "$role" = "private" ]; then
        P2="$H/_shared/launchd/local.nidhi-seermai.plist"
        [ -f "$P2" ] && [ ! -e "$H/_shared/launchd/local.oorangadi.plist" ]
        expect "rename-home private: the new plist exists and the old one is gone" "$?"
        grep -q "<string>local.nidhi-seermai</string>" "$P2" && grep -q "$R/run/start.sh" "$P2" && grep -q "$H/_shared/logs/nidhi-seermai/stdout.log" "$P2" && ! grep -q "oorangadi" "$P2"
        expect "rename-home private: the new plist has the new label and paths" "$?"
        plutil -lint "$P2" >/dev/null 2>&1; expect "rename-home private: the new plist passes plutil -lint" "$?"
    else
        [ ! -e "$H/_shared/launchd/local.nidhi-seermai.plist" ]; expect "rename-home staging: no plist is written" "$?"
    fi
    [[ "$out" == *"DOWN"* && "$out" == *"svc:nidhi-seermai"* || "$role" = "staging" ]]
    expect "rename-home $role: output says the app is down and names the new Service (private)" "$?"

    if [ "$role" = "staging" ]; then
        out="$(D "$H" "$model" deploy staging "$HEAD_SHA" 2>&1)"; rc=$?
        expect "rename-home staging: a deploy after a good rename-home is not refused" "$([[ "$out" == *"worktree $R/app at"* && "$out" != *"not a worktree"* ]] && echo 0 || echo 1)" "$out"
        # The stub data/ is not a real database, so the app itself cannot start here; only the worktree step matters.
    fi
    s2="$(snap "$H")"
    out="$(D "$H" "$model" rename-home 2>&1)"; rc=$?
    expect "rename-home $role: a second run refuses (old home gone)" "$([ "$rc" -ne 0 ] && [[ "$out" == *"nothing to rename"* ]] && echo 0 || echo 1)" "$out"
    [ "$(snap "$H")" = "$s2" ]; expect "rename-home $role: the refused second run changed nothing" "$?"
done

# ROOT already exists: refuse, change nothing.
for role in staging private; do
    if [ "$role" = "staging" ]; then model="$MAC"; port="$TEST_STAGING_PORT"; else model="$IMAC"; port="$TEST_PRIVATE_PORT"; fi
    H="$T/rn-exists-$role"; mkdir -p "$H"
    mk_old "$H" "$port"
    mkdir -p "$H/nidhi-seermai/data"; echo keep > "$H/nidhi-seermai/data/keep.txt"
    s1="$(snap "$H")"
    out="$(D "$H" "$model" rename-home 2>&1)"; rc=$?
    expect "rename-home $role: refuses when the new home already exists" "$([ "$rc" -ne 0 ] && [[ "$out" == *"already renamed or half-done"* ]] && echo 0 || echo 1)" "$out"
    [ "$(snap "$H")" = "$s1" ]; expect "rename-home $role: the new-home refusal changed nothing" "$?"
    out="$(D "$H" "$model" rename-home --dry-run 2>&1)"; rc=$?
    expect "rename-home $role: --dry-run refuses too when the new home exists" "$([ "$rc" -ne 0 ] && echo 0 || echo 1)" "$out"
done

# A symlinked app/ is never deleted: refuse and name the path.
H="$T/rn-applink"; mkdir -p "$H" "$T/rn-applink-target"
mk_old "$H" "$TEST_STAGING_PORT"
git -C "$T/work" worktree remove --force "$H/oorangadi/app"
echo keep > "$T/rn-applink-target/keep.txt"
ln -s "$T/rn-applink-target" "$H/oorangadi/app"
out="$(D "$H" "$MAC" rename-home 2>&1)"; rc=$?
expect "rename-home: a symlinked app/ is refused and the path is named" "$([ "$rc" -ne 0 ] && [[ "$out" == *"refusing to remove $H/nidhi-seermai/app"*"symlink"* ]] && echo 0 || echo 1)" "$out"
[ -L "$H/nidhi-seermai/app" ] && [ -f "$T/rn-applink-target/keep.txt" ]; expect "rename-home: the symlink and its target are untouched" "$?"
[[ "$out" == *"mv '$H/nidhi-seermai' '$H/oorangadi'"* ]]; expect "rename-home: the refusal after the move prints the undo mv" "$?" "$out"

# data/backups is left out of the rename-home copy; the folder itself moves with the data.
H="$T/rn-nobk"; mkdir -p "$H"
mk_old "$H" "$TEST_STAGING_PORT"
mkdir -p "$H/oorangadi/data/backups"
echo "zip one" > "$H/oorangadi/data/backups/@auto_pb_backup_20261201053000.zip"
echo "zip two, longer" > "$H/oorangadi/data/backups/pb_backup_20261202053000.zip"
echo "dot" > "$H/oorangadi/data/.hidden-dotfile"
bk_before="$(dsnap "$H/oorangadi/data/backups")"
out="$(D "$H" "$MAC" rename-home --dry-run 2>&1)"
[[ "$out" == *"except backups/"* ]]; expect "rename-home dry run says the copy leaves out backups/" "$?" "$out"
out="$(D "$H" "$MAC" rename-home 2>&1)"; rc=$?
expect "rename-home with a data/backups folder exits 0" "$rc" "$out"
bk="$(find "$H/_shared/backups/nidhi-seermai" -mindepth 1 -maxdepth 1 -name 'pb_data-*-manual' | head -n 1)"
[ -n "$bk" ]; expect "rename-home made the -manual data copy" "$?"
no_backups_copy "rename-home" "$bk" "$H/nidhi-seermai/data"
[ "$(dsnap "$H/nidhi-seermai/data/backups")" = "$bk_before" ]; expect "rename-home: data/backups moved with the data, untouched" "$?"

# Old home missing: refuse.
H="$T/rn-missing"; mkdir -p "$H"
out="$(D "$H" "$MAC" rename-home 2>&1)"; rc=$?
expect "rename-home: refuses when the old home is missing" "$([ "$rc" -ne 0 ] && [[ "$out" == *"nothing to rename"* ]] && echo 0 || echo 1)" "$out"
is_empty "$H"; expect "rename-home: the missing-old-home refusal created nothing" "$?"

# A refused role: rename-home runs the same machine guard as deploy.
H="$T/rn-guard"; mkdir -p "$H"
D "$H" "Macmini9,1" rename-home >/dev/null 2>&1; rc=$?
expect "rename-home: an unknown machine is refused by the guard (exit 2)" "$([ "$rc" -eq 2 ] && echo 0 || echo 1)" "rc=$rc"
is_empty "$H"; expect "rename-home: the guard refusal created nothing" "$?"

# Something else listens on the role's port.
if command -v python3 >/dev/null 2>&1; then
    for role in staging private; do
        if [ "$role" = "staging" ]; then model="$MAC"; port="$TEST_STAGING_PORT"; else model="$IMAC"; port="$TEST_PRIVATE_PORT"; fi
        H="$T/rn-busy-$role"; mkdir -p "$H"
        mk_old "$H" "$port"
        python3 -m http.server "$port" --bind 127.0.0.1 >/dev/null 2>&1 &
        fpid=$!; BGPIDS="$BGPIDS $fpid"
        for _ in $(seq 1 20); do curl -fsS -m 2 "http://127.0.0.1:${port}/" >/dev/null 2>&1 && break; sleep 0.5; done
        s1="$(snap "$H")"
        out="$(D "$H" "$model" rename-home 2>&1)"; rc=$?
        expect "rename-home $role: refuses when another process listens on port $port" "$([ "$rc" -ne 0 ] && [[ "$out" == *"another process"* ]] && echo 0 || echo 1)" "$out"
        [ "$(snap "$H")" = "$s1" ]; expect "rename-home $role: the busy-port refusal changed nothing" "$?"
        kill -TERM "$fpid" 2>/dev/null; wait "$fpid" 2>/dev/null
    done
    # Staging, the OLD binary listens: say to press Ctrl+C.
    H="$T/rn-oldbin"; mkdir -p "$H"
    mk_old "$H" "$TEST_STAGING_PORT"
    cp "$T/stubbin" "$H/oorangadi/run/oorangadi" && chmod 755 "$H/oorangadi/run/oorangadi"
    env BIND=127.0.0.1 PORT="$TEST_STAGING_PORT" "$H/oorangadi/run/oorangadi" >/dev/null 2>&1 &
    opid=$!; BGPIDS="$BGPIDS $opid"
    for _ in $(seq 1 20); do curl -fsS -m 2 "http://127.0.0.1:${TEST_STAGING_PORT}/healthz" >/dev/null 2>&1 && break; sleep 0.5; done
    s1="$(snap "$H")"
    out="$(D "$H" "$MAC" rename-home 2>&1)"; rc=$?
    expect "rename-home staging: the old binary on the port is refused with 'press Ctrl+C'" "$([ "$rc" -ne 0 ] && [[ "$out" == *"Ctrl+C in the staging terminal"* ]] && echo 0 || echo 1)" "$out"
    [ "$(snap "$H")" = "$s1" ]; expect "rename-home staging: the old-binary refusal changed nothing" "$?"
    kill -0 "$opid" 2>/dev/null; expect "rename-home staging: the old process was not killed" "$?"
    kill -TERM "$opid" 2>/dev/null; wait "$opid" 2>/dev/null
else
    echo "SKIP  python3 not found; skipping the rename-home busy-port tests"
fi

# Old variable names are refused, never silently ignored.
H="$T/rn-oldvar"; mkdir -p "$H"
out="$(env OORANGADI_PROD_HOME="$H" bash "$DEPLOY" check 2>&1)"; rc=$?
expect "an old OORANGADI_PROD_HOME makes the script die and name NIDHI_SEERMAI_PROD_HOME" "$([ "$rc" -ne 0 ] && [[ "$out" == *"NIDHI_SEERMAI_PROD_HOME"* ]] && echo 0 || echo 1)" "$out"
out="$(env NIDHI_SEERMAI_PROD_HOME="$H" OORANGADI_FAKE_HW_MODEL=iMac20,1 bash "$DEPLOY" check 2>&1)"; rc=$?
expect "an old OORANGADI_FAKE_HW_MODEL next to a new home is refused too" "$([ "$rc" -ne 0 ] && [[ "$out" == *"NIDHI_SEERMAI_FAKE_HW_MODEL"* ]] && echo 0 || echo 1)" "$out"
is_empty "$H"; expect "the old-variable refusals created nothing" "$?"

echo "--- offsite-backup.sh (OOR-040): temp HOME, temp prod home, never the real iCloud folder"
OFFSCRIPT="$REPO/scripts/offsite-backup.sh"
OS="$T/offsite"; mkdir -p "$OS"
ICL="Library/Mobile Documents/com~apple~CloudDocs"
# mk_off <name> [noicloud]: a fresh temp HOME (OH) and temp prod home (OP) with one source zip.
mk_off() {
    OH="$OS/$1/home"; OP="$OS/$1/ph"
    mkdir -p "$OH" "$OP/nidhi-seermai/data/backups" "$OP/nidhi-seermai/run" "$OP/_shared/logs/nidhi-seermai"
    [ "${2:-}" = "noicloud" ] || mkdir -p "$OH/$ICL"
    head -c 4096 /dev/urandom > "$OP/nidhi-seermai/data/backups/@auto_pb_backup_20261213053000.zip"
    ODEST="$OH/$ICL/Nidhi Seermai Backups"
    OSTAT="$OP/nidhi-seermai/run/OFFSITE"
    OLOG="$OP/_shared/logs/nidhi-seermai/offsite.log"
}
# O <model> args...: run the offsite script against $OH and $OP.
O() {
    local model="$1"; shift
    env HOME="$OH" NIDHI_SEERMAI_PROD_HOME="$OP" NIDHI_SEERMAI_FAKE_HW_MODEL="$model" bash "$OFFSCRIPT" "$@"
}
SRCZIP="@auto_pb_backup_20261213053000.zip"

mk_off good
out="$(O "$IMAC" 2>&1)"; rc=$?
expect "offsite: a good run exits 0" "$rc" "$out"
cmp -s "$OP/nidhi-seermai/data/backups/$SRCZIP" "$ODEST/$SRCZIP"; expect "offsite: the copy has the same bytes" "$?"
[ "$(shasum -a 256 < "$OP/nidhi-seermai/data/backups/$SRCZIP")" = "$(shasum -a 256 < "$ODEST/$SRCZIP")" ]; expect "offsite: the copy has the same sha256" "$?"
want12="$(shasum -a 256 "$ODEST/$SRCZIP" | cut -c1-12)"
grep -Eq "^ok [0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:]{8}Z $SRCZIP $want12 4096$" "$OSTAT"; expect "offsite: run/OFFSITE is 'ok <UTC> <file> <12 hex> <bytes>'" "$?" "$(cat "$OSTAT")"
[ "$(wc -l < "$OSTAT" | tr -d ' ')" = "1" ]; expect "offsite: run/OFFSITE is one line" "$?"
[ "$(grep -c '^ok ' "$OLOG")" = "1" ]; expect "offsite: offsite.log got the same line" "$?"
find "$OH/$ICL" -name '*.partial' | grep -q .; expect "offsite: no .partial file is left after success" "$([ $? -ne 0 ] && echo 0 || echo 1)"
d1="$(dsnap "$ODEST")"; m1="$(stat -f %m "$ODEST/$SRCZIP" 2>/dev/null || stat -c %Y "$ODEST/$SRCZIP")"
out="$(O "$IMAC" 2>&1)"; rc=$?
expect "offsite: the second run exits 0" "$rc" "$out"
m2="$(stat -f %m "$ODEST/$SRCZIP" 2>/dev/null || stat -c %Y "$ODEST/$SRCZIP")"
[ "$(dsnap "$ODEST")" = "$d1" ] && [ "$m1" = "$m2" ] && [[ "$out" == *"nothing to copy"* ]]; expect "offsite: the second run is a no-op" "$?" "$out"
grep -q "^ok " "$OSTAT"; expect "offsite: OFFSITE still says ok after the second run" "$?"
[ "$(grep -c '^ok ' "$OLOG")" = "2" ]; expect "offsite: the second run was logged" "$?"
ls "$OP/nidhi-seermai/run" | grep -q 'OFFSITE.tmp'; expect "offsite: no temp status file is left" "$([ $? -ne 0 ] && echo 0 || echo 1)"

mk_off noicl noicloud
s_h="$(snap "$OH")"
out="$(O "$IMAC" 2>&1)"; rc=$?
expect "offsite: no iCloud Drive parent folder exits 2" "$([ "$rc" -eq 2 ] && [[ "$out" == *"iCloud Drive is not set up for this user"* ]] && echo 0 || echo 1)" "rc=$rc $out"
[ "$(snap "$OH")" = "$s_h" ] && is_empty "$OH"; expect "offsite: nothing was created under the HOME folder" "$?"
grep -q "^FAILED .* iCloud Drive is not set up for this user$" "$OSTAT"; expect "offsite: OFFSITE says FAILED for the missing iCloud Drive" "$?" "$(cat "$OSTAT" 2>/dev/null)"

mk_off stg
s_p="$(snap "$OP")"; s_h="$(snap "$OH")"
out="$(O "$MAC" 2>&1)"; rc=$?
expect "offsite: the staging role exits 2" "$([ "$rc" -eq 2 ] && [[ "$out" == *"REFUSED"* ]] && echo 0 || echo 1)" "rc=$rc $out"
[ "$(snap "$OP")" = "$s_p" ] && [ "$(snap "$OH")" = "$s_h" ] && [ ! -e "$ODEST" ]; expect "offsite: the staging refusal changed nothing" "$?"

mk_off nozip
rm -f "$OP/nidhi-seermai/data/backups/"*.zip
out="$(O "$IMAC" 2>&1)"; rc=$?
expect "offsite: no zip exits 3" "$([ "$rc" -eq 3 ] && echo 0 || echo 1)" "rc=$rc $out"
grep -q "^FAILED .* no backup zip" "$OSTAT"; expect "offsite: no zip writes FAILED" "$?" "$(cat "$OSTAT" 2>/dev/null)"
[ ! -e "$ODEST" ]; expect "offsite: no zip creates no destination folder" "$?"

mk_off stale
old_ts="$(date -v-3d +%Y%m%d%H%M 2>/dev/null || date -d '3 days ago' +%Y%m%d%H%M)"
touch -t "$old_ts" "$OP/nidhi-seermai/data/backups/$SRCZIP"
out="$(O "$IMAC" 2>&1)"; rc=$?
expect "offsite: a 3-day-old zip exits 3" "$([ "$rc" -eq 3 ] && echo 0 || echo 1)" "rc=$rc $out"
[ -f "$ODEST/$SRCZIP" ] && cmp -s "$OP/nidhi-seermai/data/backups/$SRCZIP" "$ODEST/$SRCZIP"; expect "offsite: the stale zip was still copied" "$?"
grep -q "^FAILED .* newest backup is stale (7[0-9] h)$" "$OSTAT"; expect "offsite: OFFSITE says the newest backup is stale (N h)" "$?" "$(cat "$OSTAT" 2>/dev/null)"
out="$(O "$IMAC" 2>&1)"; rc=$?
expect "offsite: a stale zip that is already copied still exits 3" "$([ "$rc" -eq 3 ] && echo 0 || echo 1)" "rc=$rc"

mk_off keep
mkdir -p "$ODEST/x_pb_backup_dir.zip" "$ODEST/some-folder"
echo "inside" > "$ODEST/some-folder/pb_backup_inside.zip"
echo "mine" > "$ODEST/notes.txt"
i=1
while [ "$i" -le 16 ]; do
    f="$ODEST/pb_backup_202601$(printf %02d "$i").zip"
    echo "old $i" > "$f"; touch -t "202601$(printf %02d "$i")1200" "$f"
    i=$((i + 1))
done
out="$(O "$IMAC" 2>&1)"; rc=$?
expect "offsite: a run with 16 old copies exits 0" "$rc" "$out"
n_match="$(find "$ODEST" -maxdepth 1 -type f -name '*pb_backup_*.zip' | wc -l | tr -d ' ')"
[ "$n_match" = "14" ]; expect "offsite: exactly 14 matching files remain" "$?" "found $n_match"
[ ! -e "$ODEST/pb_backup_20260101.zip" ] && [ ! -e "$ODEST/pb_backup_20260102.zip" ] && [ ! -e "$ODEST/pb_backup_20260103.zip" ] && [ -f "$ODEST/pb_backup_20260104.zip" ] && [ -f "$ODEST/pb_backup_20260116.zip" ] && [ -f "$ODEST/$SRCZIP" ]
expect "offsite: the oldest 3 matching files were deleted, the newest kept" "$?"
[ -f "$ODEST/notes.txt" ] && [ -d "$ODEST/x_pb_backup_dir.zip" ] && [ -f "$ODEST/some-folder/pb_backup_inside.zip" ]
expect "offsite: the non-matching file and the folders are untouched" "$?"
[ -f "$OP/nidhi-seermai/data/backups/$SRCZIP" ]; expect "offsite: the source zip is untouched" "$?"

mk_off fail
CPSHIM="$T/cpshim"; mkdir -p "$CPSHIM"
printf '#!/bin/sh\nhead -c 3 "$2" > "$3"\n' > "$CPSHIM/cp"; chmod 755 "$CPSHIM/cp"
out="$(env PATH="$CPSHIM:$PATH" HOME="$OH" NIDHI_SEERMAI_PROD_HOME="$OP" NIDHI_SEERMAI_FAKE_HW_MODEL="$IMAC" bash "$OFFSCRIPT" 2>&1)"; rc=$?
expect "offsite: a copy that does not verify exits 4" "$([ "$rc" -eq 4 ] && echo 0 || echo 1)" "rc=$rc $out"
grep -q "^FAILED .* did not verify" "$OSTAT"; expect "offsite: a failed verify writes FAILED" "$?" "$(cat "$OSTAT" 2>/dev/null)"
[ -z "$(find "$ODEST" -mindepth 1 -print)" ]; expect "offsite: a failed verify leaves no .partial and no final file" "$?" "$(ls -A "$ODEST")"

mk_off dry
s_p="$(snap "$OP")"; s_h="$(snap "$OH")"
out="$(O "$IMAC" --dry-run 2>&1)"; rc=$?
expect "offsite: --dry-run exits 0" "$rc" "$out"
[ "$(snap "$OP")" = "$s_p" ] && [ "$(snap "$OH")" = "$s_h" ] && [ ! -e "$ODEST" ] && [ ! -e "$OSTAT" ] && [ ! -e "$OLOG" ]
expect "offsite: --dry-run changes nothing (no folder, no copy, no status, no log)" "$?"
[[ "$out" == *"would: copy"* ]]; expect "offsite: --dry-run says what it would do" "$?" "$out"

mk_off arg
s_p="$(snap "$OP")"
out="$(O "$IMAC" --bogus 2>&1)"; rc=$?
expect "offsite: an unknown argument gives usage and exit 2" "$([ "$rc" -eq 2 ] && [[ "$out" == *"usage:"* ]] && echo 0 || echo 1)" "rc=$rc $out"
[ "$(snap "$OP")" = "$s_p" ] && [ ! -e "$ODEST" ]; expect "offsite: the usage error changed nothing" "$?"

mk_off outside
s_h="$(snap "$OH")"
out="$(env HOME="$OH" NIDHI_SEERMAI_PROD_HOME="/usr/local/selftest-not-temp" NIDHI_SEERMAI_FAKE_HW_MODEL="$IMAC" bash "$OFFSCRIPT" --dry-run 2>&1)"; rc=$?
[[ "$out" == *"ignored"* && "$out" == *"$OH/prod-home"* ]] || [[ "$out" == *"ignored"* && "$rc" -eq 2 ]]; expect "offsite: a prod home outside the temp folder is ignored with a warning" "$?" "$out"
[ ! -e /usr/local/selftest-not-temp ]; expect "offsite: nothing was created at the ignored prod home" "$?"
[ "$(snap "$OH")" = "$s_h" ]; expect "offsite: the ignored-home dry run created nothing under HOME" "$?"

echo "--- offsite-install and the offsite: status line (OOR-040)"
mk_off inst
APPD="$OP/nidhi-seermai/app"; mkdir -p "$APPD/scripts"; cp "$OFFSCRIPT" "$APPD/scripts/offsite-backup.sh"
OPL="$OP/_shared/launchd/local.nidhi-seermai.offsite.plist"
s_p="$(snap "$OP")"
out="$(D "$OP" "$IMAC" offsite-install --dry-run 2>&1)"; rc=$?
expect "offsite-install --dry-run exits 0" "$rc" "$out"
[ "$(snap "$OP")" = "$s_p" ] && [ ! -e "$OPL" ]; expect "offsite-install --dry-run writes nothing" "$?"
[[ "$out" == *"would: write $OPL"* ]]; expect "offsite-install --dry-run says what it would write" "$?" "$out"
out="$(D "$OP" "$IMAC" offsite-install 2>&1)"; rc=$?
expect "offsite-install exits 0" "$rc" "$out"
[ -f "$OPL" ] && plutil -lint "$OPL" >/dev/null 2>&1; expect "offsite plist exists and passes plutil -lint" "$?"
pl() { plutil -extract "$1" raw -o - "$OPL" 2>/dev/null; }
[ "$(pl Label)" = "local.nidhi-seermai.offsite" ]; expect "offsite plist has the label local.nidhi-seermai.offsite" "$?" "$(pl Label)"
[ "$(pl ProgramArguments.0)" = "/bin/bash" ] && [ "$(pl ProgramArguments.1)" = "$APPD/scripts/offsite-backup.sh" ]; expect "offsite plist runs /bin/bash on the deployed script" "$?" "$(pl ProgramArguments.1)"
[ "$(pl StartCalendarInterval)" = "2" ] && [ "$(pl StartCalendarInterval.0.Hour)" = "11" ] && [ "$(pl StartCalendarInterval.0.Minute)" = "30" ] && [ "$(pl StartCalendarInterval.1.Hour)" = "18" ] && [ "$(pl StartCalendarInterval.1.Minute)" = "30" ]
expect "offsite plist has two calendar entries: 11:30 and 18:30" "$?"
[ "$(pl RunAtLoad)" = "false" ]; expect "offsite plist has RunAtLoad false" "$?" "$(pl RunAtLoad)"
[ "$(pl StandardOutPath)" = "$OP/_shared/logs/nidhi-seermai/offsite.out.log" ] && [ "$(pl StandardErrorPath)" = "$OP/_shared/logs/nidhi-seermai/offsite.err.log" ]; expect "offsite plist logs go to offsite.out.log and offsite.err.log in the logs folder" "$?"
[[ "$out" == *"launchctl bootstrap"* && "$out" == *"launchctl bootout"* && "$out" == *"offsite-backup.sh"* && "$out" == *"just deploy-status"* && "$out" == *"Allow"* ]]; expect "offsite-install prints the hand steps and the undo" "$?" "$out"
[ ! -e "$OH/Library/LaunchAgents" ] && [ ! -e "$HOME/Library/LaunchAgents/local.nidhi-seermai.offsite.plist" ]; expect "offsite-install did not install a symlink" "$?"

mk_off instfail
s_p="$(snap "$OP")"
out="$(D "$OP" "$IMAC" offsite-install 2>&1)"; rc=$?
expect "offsite-install refuses when the deployed ref has no offsite script" "$([ "$rc" -ne 0 ] && [[ "$out" == *"does not exist"* ]] && echo 0 || echo 1)" "$out"
[ "$(snap "$OP")" = "$s_p" ]; expect "offsite-install: that refusal wrote nothing" "$?"

mk_off instmac
mkdir -p "$OP/nidhi-seermai/app/scripts"; cp "$OFFSCRIPT" "$OP/nidhi-seermai/app/scripts/"
s_p="$(snap "$OP")"
out="$(D "$OP" "$MAC" offsite-install 2>&1)"; rc=$?
expect "offsite-install is refused on staging (exit 2)" "$([ "$rc" -eq 2 ] && echo 0 || echo 1)" "rc=$rc $out"
[ "$(snap "$OP")" = "$s_p" ]; expect "offsite-install: the staging refusal wrote nothing" "$?"
out="$(D "$OP" "$MAC" offsite-install --dry-run 2>&1)"; rc=$?
expect "offsite-install --dry-run is refused on staging too" "$([ "$rc" -eq 2 ] && echo 0 || echo 1)" "rc=$rc"
out="$(D "$OP" "$IMAC" offsite-install --bogus 2>&1)"; rc=$?
expect "offsite-install rejects an unknown flag" "$([ "$rc" -ne 0 ] && [[ "$out" == *"usage"* ]] && echo 0 || echo 1)" "$out"

mk_off stat
out="$(D "$OP" "$IMAC" status 2>&1)"
[[ "$out" == *"offsite:  never ran"* ]]; expect "status (private): offsite: never ran" "$?" "$out"
echo "ok 2026-12-13T05:31:07Z @auto_pb_backup_20261213053000.zip 3f9a1c0d2b7e 372736" > "$OP/nidhi-seermai/run/OFFSITE"
out="$(D "$OP" "$IMAC" status 2>&1)"
[[ "$out" == *"offsite:  ok 2026-12-13T05:31:07Z @auto_pb_backup_20261213053000.zip 3f9a1c0d2b7e 372736"*"ago"* ]]; expect "status (private): offsite: ok line with its age" "$?" "$out"
touch -t "$old_ts" "$OP/nidhi-seermai/run/OFFSITE"
out="$(D "$OP" "$IMAC" status 2>&1)"
[[ "$out" == *"offsite:  ok "*"STALE"* ]]; expect "status (private): an ok line from days ago is flagged STALE" "$?" "$out"
echo "FAILED 2026-12-13T05:31:07Z iCloud Drive is not set up for this user" > "$OP/nidhi-seermai/run/OFFSITE"
out="$(D "$OP" "$IMAC" status 2>&1)"
[[ "$out" == *"offsite:  FAILED 2026-12-13T05:31:07Z iCloud Drive is not set up for this user"* ]]; expect "status (private): offsite: FAILED line" "$?" "$out"
out="$(D "$OP" "$MAC" status 2>&1)"; rc=$?
[[ "$out" != *"offsite:"* ]]; expect "status (staging): no offsite line" "$?" "$out"

[ ! -s "$SHIMLOG" ]; expect "no launchctl or tailscale was ever run by the rename-home or offsite tests" "$?" "$(cat "$SHIMLOG")"
PATH="$RN_OLDPATH"

echo "--- NS-087: existing env/.env append, bad-env refusals, seeding failure, test-reseed, SIGTERM"
# Case 3: existing env/.env without TEST keys gets block appended exactly once across two deploys.
HE="$T/hs-exist"; mkdir -p "$HE/nidhi-seermai/env" "$HE/nidhi-seermai/data"
chmod 700 "$HE/nidhi-seermai/env"
cat > "$HE/nidhi-seermai/env/.env" <<EOF
PORT=$TEST_STAGING_PORT
BIND=127.0.0.1
PB_DATA_DIR=$HE/nidhi-seermai/data
AUTH_MODE=single
APP_TZ=Asia/Kolkata
AI_MODE=rules
ADMIN_EMAIL=admin@example.invalid
ADMIN_PASSWORD=change-me-admin-pass
USER_EMAIL=user@example.invalid
USER_PASSWORD=change-me-user-pass
# TEST_USER_EMAIL=commented@nidhi.invalid
EOF
chmod 600 "$HE/nidhi-seermai/env/.env"
out="$(D "$HE" "$MAC" deploy staging "$HEAD_SHA" 2>&1)"; rc=$?
expect "existing env/.env without TEST keys: first staging deploy exits 0" "$rc" "$out"
[[ "$out" == *"appended TEST_USER_EMAIL and TEST_USER_PASSWORD"* ]] && [[ "$out" == *"test account: seeded"* ]]
expect "existing env/.env: first deploy prints append notice and seeds" "$?" "$out"
c_em="$(grep -c '^TEST_USER_EMAIL=' "$HE/nidhi-seermai/env/.env" || true)"
c_pw="$(grep -c '^TEST_USER_PASSWORD=' "$HE/nidhi-seermai/env/.env" || true)"
[ "$c_em" = "1" ] && [ "$c_pw" = "1" ] && [ "$(stat -f %Lp "$HE/nidhi-seermai/env/.env" 2>/dev/null || stat -c %a "$HE/nidhi-seermai/env/.env")" = "600" ]
expect "existing env/.env: block appended once and mode 600 preserved" "$?"
out="$(D "$HE" "$MAC" deploy staging "$HEAD_SHA" 2>&1)"; rc=$?
expect "existing env/.env: second staging deploy exits 0" "$rc" "$out"
c_em2="$(grep -c '^TEST_USER_EMAIL=' "$HE/nidhi-seermai/env/.env" || true)"
c_pw2="$(grep -c '^TEST_USER_PASSWORD=' "$HE/nidhi-seermai/env/.env" || true)"
[ "$c_em2" = "1" ] && [ "$c_pw2" = "1" ] && [[ "$out" == *"already seeded"* ]]
expect "existing env/.env: second deploy is idempotent (still 1 block, already seeded)" "$?" "$out"

# Case 6: private bad-env refusals leave running app and data/ untouched.
HPT="$T/hp-test"; mkdir -p "$HPT/nidhi-seermai/env" "$HPT/nidhi-seermai/data"
chmod 700 "$HPT/nidhi-seermai/env"
write_priv_env() {
    cat > "$HPT/nidhi-seermai/env/.env" <<EOF
PORT=$TEST_PRIVATE_PORT
BIND=127.0.0.1
PB_DATA_DIR=$HPT/nidhi-seermai/data
AUTH_MODE=single
APP_TZ=Asia/Kolkata
AI_MODE=rules
ADMIN_EMAIL=priv-admin@selftest.test
ADMIN_PASSWORD=priv-admin-secret
USER_EMAIL=priv-user@selftest.test
USER_PASSWORD=priv-user-secret
$1
EOF
    chmod 600 "$HPT/nidhi-seermai/env/.env"
}
write_priv_env "TEST_USER_EMAIL=test-user-1@nidhi.invalid
TEST_USER_PASSWORD=priv-test-secret"
out="$(D "$HPT" "$IMAC" deploy private main 2>&1)"; rc=$?
expect "private with .invalid TEST_USER_EMAIL and good password passes placeholder check" "$rc" "$out"
# Start the app on TEST_PRIVATE_PORT so we can prove refusals leave it running and data/ untouched.
"$HPT/nidhi-seermai/run/start.sh" >"$T/priv-run.log" 2>&1 &
ppid=$!; BGPIDS="$BGPIDS $ppid"
for _ in $(seq 1 30); do curl -fsS -m 2 "http://127.0.0.1:${TEST_PRIVATE_PORT}/healthz" >/dev/null 2>&1 && break; sleep 1; done
priv_data_snap="$(dsnap "$HPT/nidhi-seermai/data")"
priv_refusal_case() {
    local label="$1" extra_env="$2" want="$3"
    write_priv_env "$extra_env"
    out="$(D "$HPT" "$IMAC" deploy private main 2>&1)"; rc=$?
    [ "$rc" -ne 0 ] && [[ "$out" == *"$want"* ]]
    expect "private refusal ($label)" "$?" "rc=$rc $out"
    kill -0 "$ppid" 2>/dev/null && curl -fsS -m 2 "http://127.0.0.1:${TEST_PRIVATE_PORT}/healthz" >/dev/null 2>&1
    expect "private refusal ($label): running app untouched" "$?"
    [ "$(dsnap "$HPT/nidhi-seermai/data")" = "$priv_data_snap" ]
    expect "private refusal ($label): data/ unchanged" "$?"
}
priv_refusal_case "passpass" "TEST_USER_EMAIL=test-user-1@nidhi.invalid
TEST_USER_PASSWORD=passpass" "passpass"
priv_refusal_case "change-me" "TEST_USER_EMAIL=test-user-1@nidhi.invalid
TEST_USER_PASSWORD=change-me-test-pass" "placeholder"
priv_refusal_case "equals USER_EMAIL" "TEST_USER_EMAIL=PRIV-USER@SELFTEST.TEST
TEST_USER_PASSWORD=priv-test-secret" "USER_EMAIL"
priv_refusal_case "only one key" "TEST_USER_EMAIL=test-user-1@nidhi.invalid" "TEST_USER_PASSWORD"
kill -TERM "$ppid" 2>/dev/null; wait "$ppid" 2>/dev/null

# Case 7: staging bad-env refusals leave running app and data/ untouched.
HST="$T/hs-badenv"; mkdir -p "$HST"
D "$HST" "$MAC" deploy staging "$HEAD_SHA" >/dev/null 2>&1
"$HST/nidhi-seermai/run/start.sh" >"$T/stg-badenv.log" 2>&1 &
spid=$!; BGPIDS="$BGPIDS $spid"
for _ in $(seq 1 30); do curl -fsS -m 2 "http://127.0.0.1:${TEST_STAGING_PORT}/healthz" >/dev/null 2>&1 && break; sleep 1; done
stg_data_snap="$(dsnap "$HST/nidhi-seermai/data")"
write_stg_env() {
    cat > "$HST/nidhi-seermai/env/.env" <<EOF
PORT=$TEST_STAGING_PORT
BIND=127.0.0.1
PB_DATA_DIR=$HST/nidhi-seermai/data
AUTH_MODE=single
APP_TZ=Asia/Kolkata
AI_MODE=rules
ADMIN_EMAIL=admin@example.invalid
ADMIN_PASSWORD=change-me-admin-pass
USER_EMAIL=user@example.invalid
USER_PASSWORD=change-me-user-pass
$1
EOF
    chmod 600 "$HST/nidhi-seermai/env/.env"
}
stg_refusal_case() {
    local label="$1" extra_env="$2" want="$3"
    write_stg_env "$extra_env"
    out="$(D "$HST" "$MAC" deploy staging "$HEAD_SHA" 2>&1)"; rc=$?
    [ "$rc" -ne 0 ] && [[ "$out" == *"$want"* ]]
    expect "staging refusal ($label)" "$?" "rc=$rc $out"
    kill -0 "$spid" 2>/dev/null && curl -fsS -m 2 "http://127.0.0.1:${TEST_STAGING_PORT}/healthz" >/dev/null 2>&1
    expect "staging refusal ($label): running app untouched" "$?"
    [ "$(dsnap "$HST/nidhi-seermai/data")" = "$stg_data_snap" ]
    expect "staging refusal ($label): data/ unchanged" "$?"
}
stg_refusal_case "only one key" "TEST_USER_EMAIL=test-user-1@nidhi.invalid" "TEST_USER_PASSWORD"
stg_refusal_case "equals USER_EMAIL" "TEST_USER_EMAIL=USER@EXAMPLE.INVALID
TEST_USER_PASSWORD=passpass" "USER_EMAIL"
stg_refusal_case "short password" "TEST_USER_EMAIL=test-user-1@nidhi.invalid
TEST_USER_PASSWORD=short7" "8 characters"
kill -TERM "$spid" 2>/dev/null; wait "$spid" 2>/dev/null

# Case 8: seeding failure is a warning and deploy still ends healthy.
(
    cd "$T/work" && git checkout -q -f --detach "$HEAD_SHA" &&
    cat > scripts/smoke-seed.py <<'PYEOF'
# --if-empty
import sys
print("simulated seed failure")
sys.exit(1)
PYEOF
    git -c user.name=selftest -c user.email=selftest@example.invalid commit -q -am "selftest failing seed" &&
    git tag seed-fail-tag &&
    git push -q origin refs/tags/seed-fail-tag
) >/dev/null 2>&1
cp "$REPO/scripts/deploy.sh" "$DEPLOY"
HSF="$T/hs-seedfail"; mkdir -p "$HSF"
out="$(D "$HSF" "$MAC" deploy staging seed-fail-tag 2>&1)"; rc=$?
[ "$rc" -eq 0 ] && [[ "$out" == *"healthz: ok"* ]] && [[ "$out" == *"WARN: test account seeding failed"* ]]
expect "seeding failure warns and deploy still finishes healthy (exit 0)" "$?" "rc=$rc $out"

# Case 9: test-reseed end-to-end, refusals, and main-account safety.
HR="$T/hs-reseed"; mkdir -p "$HR"
D "$HR" "$MAC" deploy staging "$HEAD_SHA" >/dev/null 2>&1
out="$(D "$HR" "$IMAC" test-reseed staging 2>&1)"; rc=$?
expect "test-reseed: wrong role refused (exit 2)" "$([ "$rc" -eq 2 ] && [[ "$out" == *"REFUSED"* ]] && echo 0 || echo 1)" "rc=$rc $out"
out="$(D "$HR" "$MAC" test-reseed staging --dry-run 2>&1)"; rc=$?
[ "$rc" -eq 0 ] && [[ "$out" == *"DRY RUN"* ]] && [[ "$out" == *"would run: test-reseed.py"* ]]
expect "test-reseed --dry-run succeeds with no running app (no network call)" "$?" "$out"

"$HR/nidhi-seermai/run/start.sh" >"$T/reseed-app.log" 2>&1 &
rpid=$!; BGPIDS="$BGPIDS $rpid"
for _ in $(seq 1 30); do curl -fsS -m 2 "http://127.0.0.1:${TEST_STAGING_PORT}/healthz" >/dev/null 2>&1 && break; sleep 1; done

# Add one entry to the main account and record Test account entry IDs before reseed.
main_entry_id="$(python3 -c '
import json, sys, urllib.request
base = sys.argv[1]
def auth(email, pw):
    req = urllib.request.Request(f"{base}/api/collections/users/auth-with-password", data=json.dumps({"identity": email, "password": pw}).encode(), headers={"Content-Type": "application/json"})
    return json.loads(urllib.request.urlopen(req).read())
ma = auth("user@example.invalid", "change-me-user-pass")
mtok, macc = ma["token"], ma["record"]["account"]
cats = json.loads(urllib.request.urlopen(urllib.request.Request(f"{base}/api/collections/categories/records?filter=account%3D%27{macc}%27&perPage=1", headers={"Authorization": f"Bearer {mtok}"})).read())["items"]
rec = json.loads(urllib.request.urlopen(urllib.request.Request(f"{base}/api/collections/ledger_entries/records", data=json.dumps({
    "account": macc, "direction": "out", "amount_minor": 12300, "currency": "INR",
    "category": cats[0]["id"], "occurred_on": "2026-12-10 00:00:00.000Z", "note": "main-keep-me",
    "source": "manual", "created_by": ma["record"]["id"]
}).encode(), headers={"Content-Type": "application/json", "Authorization": f"Bearer {mtok}"})).read())
print(rec["id"])
' "http://127.0.0.1:${TEST_STAGING_PORT}")"
[ -n "$main_entry_id" ]; expect "setup: added one entry to main account ($main_entry_id)" "$?"

test_ids_before="$(python3 -c '
import json, sys, urllib.request
base = sys.argv[1]
a = json.loads(urllib.request.urlopen(urllib.request.Request(f"{base}/api/collections/users/auth-with-password", data=json.dumps({"identity": "test-user-1@nidhi.invalid", "password": "passpass"}).encode(), headers={"Content-Type": "application/json"})).read())
tok, acc = a["token"], a["record"]["account"]
r = json.loads(urllib.request.urlopen(urllib.request.Request(f"{base}/api/collections/ledger_entries/records?filter=account%3D%27{acc}%27&perPage=10", headers={"Authorization": f"Bearer {tok}"})).read())
print(r["totalItems"], ",".join(sorted(x["id"] for x in r["items"][:5])))
' "http://127.0.0.1:${TEST_STAGING_PORT}")"

out="$(D "$HR" "$MAC" test-reseed staging </dev/null 2>&1)"; rc=$?
[ "$rc" -ne 0 ] && [[ "$out" == *"terminal"* ]]
expect "test-reseed without terminal or hook refuses" "$?" "rc=$rc $out"

out="$(NIDHI_SEERMAI_TEST_CONFIRM_REPLY="wrong" D "$HR" "$MAC" test-reseed staging 2>&1)"; rc=$?
[ "$rc" -eq 1 ] && [[ "$out" == *"Aborted. Nothing was changed."* ]]
expect "test-reseed with wrong confirmation word aborts (exit 1)" "$?" "rc=$rc $out"

# Main user credentials to test-reseed.py must exit 3 and delete nothing.
out="$(NS_RESEED_ADMIN_EMAIL=admin@example.invalid NS_RESEED_ADMIN_PASSWORD=change-me-admin-pass \
    NS_SEED_USER_EMAIL=user@example.invalid NS_SEED_USER_PASSWORD=change-me-user-pass \
    python3 "$REPO/scripts/test-reseed.py" --base "http://127.0.0.1:${TEST_STAGING_PORT}" --yes-wipe 2>&1)"; rc=$?
[ "$rc" -eq 3 ]; expect "test-reseed.py with main user credentials exits 3" "$?" "rc=$rc $out"

# Non-loopback --base must exit 1.
out="$(python3 "$REPO/scripts/test-reseed.py" --base "http://example.invalid:8190" --plan 2>&1)"; rc=$?
[ "$rc" -eq 1 ]; expect "test-reseed.py with non-loopback --base exits 1" "$?" "rc=$rc $out"

# Correct confirmation word wipes and re-seeds ONLY Test account.
out="$(NIDHI_SEERMAI_TEST_CONFIRM_REPLY="staging" D "$HR" "$MAC" test-reseed staging 2>&1)"; rc=$?
expect "test-reseed with typed 'staging' exits 0" "$rc" "$out"

after_check="$(python3 -c '
import json, sys, urllib.request
base, main_id = sys.argv[1], sys.argv[2]
def auth(email, pw):
    req = urllib.request.Request(f"{base}/api/collections/users/auth-with-password", data=json.dumps({"identity": email, "password": pw}).encode(), headers={"Content-Type": "application/json"})
    return json.loads(urllib.request.urlopen(req).read())
ma = auth("user@example.invalid", "change-me-user-pass")
mtok, macc = ma["token"], ma["record"]["account"]
mr = json.loads(urllib.request.urlopen(urllib.request.Request(f"{base}/api/collections/ledger_entries/records?filter=account%3D%27{macc}%27&perPage=10", headers={"Authorization": f"Bearer {mtok}"})).read())
ta = auth("test-user-1@nidhi.invalid", "passpass")
ttok, tacc = ta["token"], ta["record"]["account"]
tr = json.loads(urllib.request.urlopen(urllib.request.Request(f"{base}/api/collections/ledger_entries/records?filter=account%3D%27{tacc}%27&perPage=10", headers={"Authorization": f"Bearer {ttok}"})).read())
main_ok = (mr["totalItems"] == 1 and mr["items"][0]["id"] == main_id)
print(int(main_ok), tr["totalItems"], ",".join(sorted(x["id"] for x in tr["items"][:5])))
' "http://127.0.0.1:${TEST_STAGING_PORT}" "$main_entry_id" 2>&1)"
read -r main_ok test_after_total test_ids_after <<EOF
${after_check:-0 0 none}
EOF
read -r test_before_total test_ids_before_list <<EOF
${test_ids_before:-0 none}
EOF
[ "$main_ok" = "1" ]; expect "test-reseed kept the main account entry intact (count=1, same id)" "$?" "$after_check"
[ "$test_after_total" = "$test_before_total" ] && [ "$test_ids_after" != "$test_ids_before_list" ]
expect "test-reseed replaced Test account entries with fresh IDs ($test_after_total entries)" "$?" "$test_ids_before -> $after_check"
kill -TERM "$rpid" 2>/dev/null; wait "$rpid" 2>/dev/null

# Case 10: SIGTERM to staging deploy process stops the app and leaves nothing listening.
H10="$T/hs-sigterm"; mkdir -p "$H10"
env NIDHI_SEERMAI_PROD_HOME="$H10" NIDHI_SEERMAI_FAKE_HW_MODEL="$MAC" NIDHI_SEERMAI_FAKE_HOSTNAME=selftest-host \
    NIDHI_SEERMAI_TEST_STAGING_PORT="$TEST_STAGING_PORT" \
    bash "$DEPLOY" deploy staging "$HEAD_SHA" >"$T/sigterm-deploy.log" 2>&1 &
dpid=$!; BGPIDS="$BGPIDS $dpid"
sig_ready=1
for _ in $(seq 1 60); do
    if grep -q "test account:" "$T/sigterm-deploy.log" 2>/dev/null; then
        sig_ready=0; break
    fi
    sleep 0.5
done
expect "staging deploy without TEST_NO_EXEC started and seeded" "$sig_ready" "$(tail -n 20 "$T/sigterm-deploy.log")"
kill -TERM "$dpid" 2>/dev/null || true
wait "$dpid" 2>/dev/null || true
sleep 0.5
[ -z "$(lsof -nP -iTCP:"$TEST_STAGING_PORT" -sTCP:LISTEN -t 2>/dev/null || true)" ]
expect "SIGTERM to staging deploy stops the app and leaves nothing listening" "$?" "$(cat "$T/sigterm-deploy.log")"

echo
echo "selftest: $PASS passed, $FAIL failed"
[ "$FAIL" -eq 0 ]

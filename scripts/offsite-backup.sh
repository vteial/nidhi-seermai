#!/usr/bin/env bash
# Nidhi Seermai offsite backup copy (OOR-040, spec decision 47). Private role (the iMac) only.
#   bash scripts/offsite-backup.sh [--dry-run]
# Copies the newest PocketBase backup zip from <prod home>/nidhi-seermai/data/backups to the iCloud
# Drive folder "Nidhi Seermai Backups", verified, then keeps the newest 14 there. The owner sets the
# PocketBase schedule in the admin screen; docs/process/deploy.md ("Offsite backup copy") has the setup.
# Works with macOS /bin/bash 3.2. No network, no launchctl, no tailscale.
#
# Writes only: the destination leaf folder, $ROOT/run/OFFSITE and $LOGS/offsite.log.
# Exit codes: 0 ok | 2 refusal or setup problem | 3 no or stale backup | 4 copy or verify failed.
set -euo pipefail

KEEP=14
STALE_HOURS=36
DEST_PARENT_REL="Library/Mobile Documents/com~apple~CloudDocs"
DEST_LEAF="Nidhi Seermai Backups"

say() { printf '%s\n' "$*"; }
warn() { printf 'WARN: %s\n' "$*" >&2; }
refuse() { printf 'REFUSED: %s\n' "$1" >&2; exit 2; }
usage() { printf 'usage: offsite-backup.sh [--dry-run]\n' >&2; exit 2; }

DRY=0
for a in "$@"; do
    case "$a" in
        --dry-run) DRY=1 ;;
        *) usage ;;
    esac
done

# ---------------------------------------------------------------- prod home and role (same rules as deploy.sh)

REAL_PROD_HOME="${HOME}/prod-home"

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
    cand="$NIDHI_SEERMAI_PROD_HOME"
    while [ "${#cand}" -gt 1 ] && [ "${cand%/}" != "$cand" ]; do cand="${cand%/}"; done
    ok_home=1
    case "$cand" in /*) ;; *) ok_home=0 ;; esac
    case "$cand" in *//*|*/./*|*/.|*/../*|*/..) ok_home=0 ;; esac
    if [ "$ok_home" -eq 1 ]; then
        canon_c="$(canon_path "$cand")"
        if [ "$canon_c" = "$(canon_path "$REAL_PROD_HOME")" ] || ! under_tmp "$canon_c"; then ok_home=0; fi
    fi
    if [ "$ok_home" -eq 1 ]; then
        PH="$cand"
        TEST_MODE=1
    else
        warn "NIDHI_SEERMAI_PROD_HOME ('$NIDHI_SEERMAI_PROD_HOME') is not a plain absolute path under the system temp folder: ignored, the real $REAL_PROD_HOME is used"
    fi
fi
if [ "$TEST_MODE" -eq 0 ] && [ -n "${NIDHI_SEERMAI_FAKE_HW_MODEL:-}" ]; then
    warn "NIDHI_SEERMAI_FAKE_HW_MODEL is set but ignored: test hooks work only with a temp NIDHI_SEERMAI_PROD_HOME"
    unset NIDHI_SEERMAI_FAKE_HW_MODEL
fi

ROOT="$PH/nidhi-seermai"
SRC="$ROOT/data/backups"
RUN="$ROOT/run"
STATUS="$RUN/OFFSITE"
LOGS="$PH/_shared/logs/nidhi-seermai"
LOGF="$LOGS/offsite.log"
ROLE_FILE="$PH/_shared/machine-role"
DEST_PARENT="$HOME/$DEST_PARENT_REL"
DEST="$DEST_PARENT/$DEST_LEAF"

hw_model() {
    if [ "$TEST_MODE" -eq 1 ] && [ -n "${NIDHI_SEERMAI_FAKE_HW_MODEL:-}" ]; then
        printf '%s' "$NIDHI_SEERMAI_FAKE_HW_MODEL"
    else
        sysctl -n hw.model 2>/dev/null || printf 'unknown'
    fi
}

resolve_role() { # prints the role word, or nothing when there is none
    local word model
    if [ -e "$ROLE_FILE" ]; then
        word="$(tr -d '[:space:]' < "$ROLE_FILE" 2>/dev/null || true)"
        case "$word" in staging|private) printf '%s' "$word" ;; esac
        return 0
    fi
    model="$(hw_model)"
    case "$model" in
        iMac*) printf 'private' ;;
        MacBook*) printf 'staging' ;;
    esac
}

ROLE="$(resolve_role)"
[ "$ROLE" = "private" ] || refuse "offsite-backup.sh runs only on the private-prod machine (this machine's role: '${ROLE:-none}'; model '$(hw_model)'). Nothing was done."
command -v shasum >/dev/null 2>&1 || refuse "shasum is not available"

# ---------------------------------------------------------------- helpers

utc_now() { date -u +%Y-%m-%dT%H:%M:%SZ; }
mtime_of() { if [ "$(uname)" = "Darwin" ]; then stat -f %m "$1"; else stat -c %Y "$1"; fi; }
size_of() { wc -c < "$1" | tr -d ' '; }
sha_of() { shasum -a 256 "$1" | cut -c1-64; }

# record <exit code> <status text>: print and log the status line, write run/OFFSITE atomically, exit.
record() {
    local code="$1" line="$2" tmp
    say "$line"
    if [ "$DRY" -eq 0 ]; then
        {
            mkdir -p "$RUN" "$LOGS" &&
                tmp="$RUN/OFFSITE.tmp.$$" &&
                printf '%s\n' "$line" > "$tmp" &&
                mv -f "$tmp" "$STATUS" &&
                printf '%s\n' "$line" >> "$LOGF"
        } || warn "could not write $STATUS or $LOGF"
    else
        say "  (dry run: $STATUS and $LOGF not written)"
    fi
    exit "$code"
}
fail() { record "$1" "FAILED $(utc_now) $2"; }

# ---------------------------------------------------------------- checks

if [ ! -d "$DEST_PARENT" ]; then
    # Nothing under the home folder is created; only the status line and log in the prod home.
    fail 2 "iCloud Drive is not set up for this user"
fi
if [ -L "$DEST" ] || { [ -e "$DEST" ] && [ ! -d "$DEST" ]; }; then
    fail 2 "the destination $DEST exists and is not a plain folder"
fi

newest=""
if [ -d "$SRC" ]; then
    for f in "$SRC"/*.zip; do
        [ -f "$f" ] && [ ! -L "$f" ] || continue
        # Later name wins a tie (the glob is sorted), so the newest timestamp in the name wins.
        if [ -z "$newest" ] || ! [ "$newest" -nt "$f" ]; then newest="$f"; fi
    done
fi
[ -n "$newest" ] || fail 3 "no backup zip in $SRC"

NAME="$(basename "$newest")"
SRC_SIZE="$(size_of "$newest")"
SRC_SHA="$(sha_of "$newest")"
AGE_H=$(( ($(date +%s) - $(mtime_of "$newest")) / 3600 ))
STALE=0
[ "$AGE_H" -ge "$STALE_HOURS" ] && STALE=1
STALE_MSG="newest backup is stale (${AGE_H} h)"

say "source:      $newest ($SRC_SIZE bytes, ${AGE_H} h old)"
say "destination: $DEST"

verifies() { # <file>: same size and sha256 as the source zip
    [ -f "$1" ] && [ "$(size_of "$1")" = "$SRC_SIZE" ] && [ "$(sha_of "$1")" = "$SRC_SHA" ]
}

finish_ok() {
    if [ "$STALE" -eq 1 ]; then fail 3 "$STALE_MSG"; fi
    record 0 "ok $(utc_now) $NAME ${SRC_SHA:0:12} $SRC_SIZE"
}

# Already there and good: do nothing but refresh the status.
if [ -d "$DEST" ] && verifies "$DEST/$NAME"; then
    say "$NAME is already in the destination and verifies: nothing to copy"
    finish_ok
fi

# ---------------------------------------------------------------- retention list (also used by the dry run)

# old_files: matching regular files in the destination that retention would delete (the copy just made is kept).
old_files() {
    local n i=0
    [ -d "$DEST" ] || return 0
    ls -1t "$DEST" 2>/dev/null | while IFS= read -r n; do
        case "$n" in *pb_backup_*.zip) ;; *) continue ;; esac
        [ -f "$DEST/$n" ] && [ ! -L "$DEST/$n" ] || continue
        [ "$n" = "$NAME" ] && continue
        i=$((i + 1))
        # The copy counts as one of the KEEP, so KEEP-1 others stay.
        [ "$i" -gt $((KEEP - 1)) ] && printf '%s\n' "$n"
    done
    return 0
}

if [ "$DRY" -eq 1 ]; then
    say "would: create the folder $DEST if missing (mkdir, never -p)"
    say "would: copy $NAME to $NAME.partial, verify size and sha256, rename to $NAME"
    n_old="$(old_files | wc -l | tr -d ' ')"
    say "would: delete $n_old older matching file(s) beyond the newest $KEEP"
    [ "$STALE" -eq 1 ] && say "would: end with FAILED, $STALE_MSG"
    say "dry run: nothing was changed"
    exit 0
fi

# ---------------------------------------------------------------- copy

if [ ! -d "$DEST" ]; then
    mkdir "$DEST" || fail 2 "could not create $DEST"
    say "created $DEST"
fi
PARTIAL="$DEST/$NAME.partial"
if ! cp -p "$newest" "$PARTIAL"; then
    rm -f "$PARTIAL"
    fail 4 "copy of $NAME failed"
fi
if ! verifies "$PARTIAL"; then
    rm -f "$PARTIAL"
    fail 4 "copy of $NAME did not verify (size or sha256 differs); the partial file was removed"
fi
if ! mv -f "$PARTIAL" "$DEST/$NAME"; then
    rm -f "$PARTIAL"
    fail 4 "could not rename $NAME.partial to $NAME"
fi
say "copied $NAME ($SRC_SIZE bytes, sha256 verified)"

# ---------------------------------------------------------------- retention

old_files | while IFS= read -r n; do
    [ -n "$n" ] || continue
    rm -f -- "$DEST/$n" && say "retention: removed $n"
done

finish_ok

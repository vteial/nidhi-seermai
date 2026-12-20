#!/usr/bin/env bash
# Generate THIRD-PARTY-NOTICES.txt for ./cmd/server targeting GOOS/GOARCH (BN-3).
# Compatible with macOS bash 3.2. Writes the full notice text to stdout.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
cd "$repo_root"

goos="${GOOS:-$(go env GOOS)}"
goarch="${GOARCH:-$(go env GOARCH)}"

main_mod="$(go list -m)"
if [ -z "$main_mod" ]; then
    echo "FAIL: could not determine main Go module" >&2
    exit 1
fi

tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/nidhi-seermai-notices.XXXXXX")"
cleanup() {
    rm -rf "$tmp_dir"
}
trap cleanup EXIT

raw_mods="$tmp_dir/mods-raw.txt"
uniq_mods="$tmp_dir/mods-uniq.txt"

CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
    go list -deps -f '{{with .Module}}{{.Path}} {{.Version}} {{.Dir}}{{end}}' ./cmd/server \
    > "$raw_mods"

LC_ALL=C sort -u "$raw_mods" > "$uniq_mods"

printf 'NIDHI SEERMAI - THIRD-PARTY NOTICES\n'
printf '===================================\n\n'
printf 'Target: %s/%s\n' "$goos" "$goarch"
printf 'Nidhi Seermai itself is licensed under AGPL-3.0 (see LICENSE).\n'
printf 'This file reproduces the licence notices for the Go modules,\n'
printf 'the Go standard library, and the vendored static assets linked into\n'
printf 'this build.\n'

mod_count=0
while IFS=' ' read -r mod_path mod_ver mod_dir; do
    [ -z "$mod_path" ] && continue
    [ "$mod_path" = "$main_mod" ] && continue

    if [ -z "${mod_dir:-}" ] || [ ! -d "$mod_dir" ]; then
        echo "FAIL: module directory missing for ${mod_path} ${mod_ver:-unknown} (${mod_dir:-empty})" >&2
        exit 1
    fi

    found=0
    printf '\n========================================================================\n'
    printf 'Go module: %s %s\n' "$mod_path" "$mod_ver"
    printf '========================================================================\n'

    for candidate in LICENSE LICENSE.md LICENSE.txt COPYING NOTICE; do
        lic_file="${mod_dir}/${candidate}"
        if [ -f "$lic_file" ]; then
            found=$((found + 1))
            printf '\n--- %s ---\n\n' "$candidate"
            cat "$lic_file"
            printf '\n'
        fi
    done

    if [ "$found" -eq 0 ]; then
        echo "FAIL: no licence file found for module ${mod_path} ${mod_ver} (${mod_dir})" >&2
        exit 1
    fi

    mod_count=$((mod_count + 1))
done < "$uniq_mods"

if [ "$mod_count" -eq 0 ]; then
    echo "FAIL: no external Go modules found for ${goos}/${goarch}" >&2
    exit 1
fi

goroot="$(go env GOROOT)"
go_lic="${goroot}/LICENSE"
if [ ! -f "$go_lic" ] && [ -f "$(dirname "$goroot")/LICENSE" ]; then
    # Homebrew installs GOROOT at <prefix>/libexec and keeps LICENSE at <prefix>/LICENSE.
    go_lic="$(dirname "$goroot")/LICENSE"
fi
if [ ! -f "$go_lic" ]; then
    echo "FAIL: Go standard library licence not found at ${goroot}/LICENSE" >&2
    exit 1
fi

printf '\n========================================================================\n'
printf 'Go standard library (%s)\n' "$(go version | awk '{print $3}')"
printf '========================================================================\n\n'
cat "$go_lic"
printf '\n'

for asset_lic in \
    "internal/web/static/BLADES-LICENSE" \
    "internal/web/static/HTMX-LICENSE" \
    "internal/web/static/LUCIDE-LICENSE" \
    "internal/web/static/PICO-LICENSE" \
    "internal/web/static/fonts/NOTO-SANS-TAMIL-LICENSE"; do
    if [ ! -f "${repo_root}/${asset_lic}" ]; then
        echo "FAIL: vendored static-asset licence not found: ${asset_lic}" >&2
        exit 1
    fi
    printf '\n========================================================================\n'
    printf 'Vendored static asset: %s\n' "$asset_lic"
    printf '========================================================================\n\n'
    cat "${repo_root}/${asset_lic}"
    printf '\n'
done

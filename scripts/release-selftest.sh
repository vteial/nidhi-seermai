#!/usr/bin/env bash
# End-to-end self-test for scripts/third-party-notices.sh, package-release.sh and smoke-archive.sh.
# Run by hand: bash scripts/release-selftest.sh
# Not part of `just gates`, CI or `just validate`.
# Compatible with macOS bash 3.2.
set -uo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
cd "$repo_root"

tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/nidhi-seermai-release-selftest.XXXXXX")"
pass=0
fail=0

cleanup() {
    rm -rf "$tmp_dir"
    echo "release-selftest: removed temp folder ${tmp_dir}"
}
trap cleanup EXIT INT TERM

ok() {
    pass=$((pass + 1))
    printf 'PASS  %s\n' "$1"
}

bad() {
    fail=$((fail + 1))
    printf 'FAIL  %s\n' "$1"
    if [ -n "${2:-}" ]; then
        printf '      %s\n' "$2"
    fi
}

expect_zero() {
    if [ "$2" -eq 0 ]; then
        ok "$1"
    else
        bad "$1" "${3:-exit=$2}"
    fi
}

expect_nonzero() {
    if [ "$2" -ne 0 ]; then
        ok "$1"
    else
        bad "$1" "${3:-unexpectedly exited 0}"
    fi
}

goos="$(go env GOOS)"
goarch="$(go env GOARCH)"
case "${goos}/${goarch}" in
    darwin/arm64|darwin/amd64)
        os_label="macos"
        bin_name="nidhi-seermai"
        ext="tar.gz"
        ;;
    windows/amd64)
        os_label="windows"
        bin_name="nidhi-seermai.exe"
        ext="zip"
        ;;
    *)
        echo "FAIL: unsupported host platform ${goos}/${goarch}" >&2
        exit 1
        ;;
esac

app_version="$(sed -n 's/^const AppVersion = "\(.*\)"$/\1/p' internal/ui/render.go | head -n 1)"
if [ -z "$app_version" ]; then
    echo "FAIL: could not read AppVersion from internal/ui/render.go" >&2
    exit 1
fi

echo "release-selftest: host=${goos}/${goarch} version=${app_version} temp=${tmp_dir}"

echo "--- third-party-notices.sh"
notices_file="${tmp_dir}/THIRD-PARTY-NOTICES.txt"
notices_err="$(GOOS="$goos" GOARCH="$goarch" bash "${repo_root}/scripts/third-party-notices.sh" >"$notices_file" 2>&1)"
rc=$?
expect_zero "third-party-notices.sh exits 0 for ${goos}/${goarch}" "$rc" "$notices_err"

missing_assets=0
for asset_lic in \
    "internal/web/static/BLADES-LICENSE" \
    "internal/web/static/HTMX-LICENSE" \
    "internal/web/static/LUCIDE-LICENSE" \
    "internal/web/static/PICO-LICENSE" \
    "internal/web/static/fonts/NOTO-SANS-TAMIL-LICENSE"; do
    if ! grep -qF "Vendored static asset: ${asset_lic}" "$notices_file"; then
        missing_assets=1
    fi
done
expect_zero "third-party-notices.sh includes all 5 vendored static-asset licences" "$missing_assets" "one or more asset licences missing"

grep -q '^Go standard library ' "$notices_file"
expect_zero "third-party-notices.sh includes Go standard library licence" "$?"

echo "--- package-release.sh"
out_dir="${tmp_dir}/out"
mkdir -p "$out_dir"
pkg_out="$(bash "${repo_root}/scripts/package-release.sh" "$app_version" "$goos" "$goarch" "$out_dir" 2>&1)"
rc=$?
expect_zero "package-release.sh builds ${goos}/${goarch} ${app_version}" "$rc" "$pkg_out"

folder_name="nidhi-seermai_${app_version}_${os_label}_${goarch}"
archive_path="${out_dir}/${folder_name}.${ext}"
if [ -f "$archive_path" ]; then
    ok "archive created: ${folder_name}.${ext}"
else
    bad "archive created: ${folder_name}.${ext}" "missing at ${archive_path}"
fi

unpack_check="${tmp_dir}/unpack-check"
mkdir -p "$unpack_check"
tar -xf "$archive_path" -C "$unpack_check" 2>/dev/null
rc=$?
expect_zero "archive unpacks cleanly" "$rc"

if [ -d "${unpack_check}/${folder_name}" ]; then
    fcount="$(find "${unpack_check}/${folder_name}" -type f | wc -l | tr -d ' ')"
    if [ "$fcount" -eq 7 ]; then
        ok "archive folder contains exact 7 files"
    else
        bad "archive folder contains exact 7 files" "found ${fcount}"
    fi
    if [ "$goos" = "darwin" ]; then
        [ -x "${unpack_check}/${folder_name}/${bin_name}" ]
        expect_zero "macOS binary has executable bit set" "$?"
    fi
    if [ -f "${unpack_check}/${folder_name}/START-HERE.txt" ]; then
        at_left="$(grep -c '@' "${unpack_check}/${folder_name}/START-HERE.txt" || true)"
        if [ "$at_left" -eq 0 ]; then
            ok "START-HERE.txt has no unreplaced '@' placeholders"
        else
            bad "START-HERE.txt has no unreplaced '@' placeholders" "found ${at_left}"
        fi
    else
        bad "START-HERE.txt present in archive" "missing"
    fi
    if [ -f "${unpack_check}/${folder_name}/SOURCE.txt" ] && grep -qF "releases/tag/${app_version}" "${unpack_check}/${folder_name}/SOURCE.txt"; then
        ok "SOURCE.txt points to tag ${app_version}"
    else
        bad "SOURCE.txt points to tag ${app_version}"
    fi
    forb="$(find "$unpack_check" \( -name 'pb_data' -o -name '.env' -o -name 'nidhi-seermai.env' \) -print)"
    if [ -z "$forb" ]; then
        ok "archive contains no pb_data, .env, or nidhi-seermai.env"
    else
        bad "archive contains no pb_data, .env, or nidhi-seermai.env" "$forb"
    fi
fi

echo "--- package-release.sh negative cases"
wrong_ver="v9.9.9"
if [ "$app_version" = "$wrong_ver" ]; then
    wrong_ver="v8.8.8"
fi
bad_ver_out="$(bash "${repo_root}/scripts/package-release.sh" "$wrong_ver" "$goos" "$goarch" "$out_dir" 2>&1)"
rc=$?
expect_nonzero "wrong version (${wrong_ver}) refused" "$rc" "$bad_ver_out"
case "$bad_ver_out" in
    *"$wrong_ver"*"$app_version"*|*"$app_version"*"$wrong_ver"*)
        ok "wrong version error names both '${wrong_ver}' and '${app_version}'"
        ;;
    *)
        bad "wrong version error names both '${wrong_ver}' and '${app_version}'" "$bad_ver_out"
        ;;
esac

oversize_out="$(NS_MAX_BINARY_BYTES=1000 bash "${repo_root}/scripts/package-release.sh" "$app_version" "$goos" "$goarch" "$out_dir" 2>&1)"
rc=$?
expect_nonzero "forced oversize (NS_MAX_BINARY_BYTES=1000) refused" "$rc" "$oversize_out"

bad_target_out="$(bash "${repo_root}/scripts/package-release.sh" "$app_version" linux amd64 "$out_dir" 2>&1)"
rc=$?
expect_nonzero "unsupported target (linux/amd64) refused" "$rc" "$bad_target_out"

echo "--- smoke-archive.sh"
smoke_out="$(bash "${repo_root}/scripts/smoke-archive.sh" "$archive_path" "$app_version" 2>&1)"
rc=$?
expect_zero "smoke-archive.sh passes on valid host archive" "$rc" "$smoke_out"

echo "--- smoke-archive.sh negative cases"
repack_archive() {
    local src_parent="$1"
    local top_name="$2"
    local dst="$3"
    if [ "$ext" = "tar.gz" ]; then
        COPYFILE_DISABLE=1 tar -czf "$dst" -C "$src_parent" "$top_name"
    else
        (cd "$src_parent" && zip -X -q -r "$dst" "$top_name")
    fi
}

# Case 1: missing START-HERE.txt
miss_dir="${tmp_dir}/broken-missing"
mkdir -p "$miss_dir"
tar -xf "$archive_path" -C "$miss_dir" 2>/dev/null
rm -f "${miss_dir}/${folder_name}/START-HERE.txt"
miss_arch="${tmp_dir}/broken-missing.${ext}"
repack_archive "$miss_dir" "$folder_name" "$miss_arch"
miss_out="$(bash "${repo_root}/scripts/smoke-archive.sh" "$miss_arch" "$app_version" 2>&1)"
rc=$?
expect_nonzero "smoke-archive.sh fails on archive missing START-HERE.txt" "$rc" "$miss_out"

# Case 2: mismatched version on /login footer
ver_out="$(bash "${repo_root}/scripts/smoke-archive.sh" "$archive_path" "$wrong_ver" 2>&1)"
rc=$?
expect_nonzero "smoke-archive.sh fails when /login version does not match ${wrong_ver}" "$rc" "$ver_out"

# Case 3: forbidden nidhi-seermai.env inside archive
env_dir="${tmp_dir}/broken-env"
mkdir -p "$env_dir"
tar -xf "$archive_path" -C "$env_dir" 2>/dev/null
cp "${env_dir}/${folder_name}/nidhi-seermai.env.example" "${env_dir}/${folder_name}/nidhi-seermai.env"
env_arch="${tmp_dir}/broken-env.${ext}"
repack_archive "$env_dir" "$folder_name" "$env_arch"
env_out="$(bash "${repo_root}/scripts/smoke-archive.sh" "$env_arch" "$app_version" 2>&1)"
rc=$?
expect_nonzero "smoke-archive.sh fails on archive containing nidhi-seermai.env" "$rc" "$env_out"

echo ""
echo "release-selftest: ${pass} passed, ${fail} failed"
if [ "$fail" -ne 0 ]; then
    exit 1
fi

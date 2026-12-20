#!/usr/bin/env bash
# Build and package a single Nidhi Seermai release archive (BN-1, BN-2, BN-3).
# Usage: scripts/package-release.sh <version> <goos> <goarch> <outdir>
# Compatible with macOS bash 3.2.
set -euo pipefail

if [ "$#" -ne 4 ]; then
    echo "Usage: $0 <version> <goos> <goarch> <outdir>" >&2
    exit 1
fi

version="$1"
goos="$2"
goarch="$3"
outdir="$4"

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
cd "$repo_root"

# BN-1: version must be vMAJOR.MINOR.PATCH and match AppVersion in internal/ui/render.go.
if ! echo "$version" | grep -qE '^v[0-9]+\.[0-9]+\.[0-9]+$'; then
    echo "FAIL: version '${version}' must match ^v[0-9]+\\.[0-9]+\\.[0-9]+\$" >&2
    exit 1
fi

app_version="$(sed -n 's/^const AppVersion = "\(.*\)"$/\1/p' internal/ui/render.go | head -n 1)"
if [ -z "$app_version" ]; then
    echo "FAIL: could not read const AppVersion from internal/ui/render.go" >&2
    exit 1
fi
if [ "$version" != "$app_version" ]; then
    echo "FAIL: requested version '${version}' does not match AppVersion '${app_version}' in internal/ui/render.go" >&2
    exit 1
fi

# Validate allowed target triples.
case "${goos}/${goarch}" in
    darwin/arm64)
        os_label="macos"
        bin_name="nidhi-seermai"
        ext="tar.gz"
        ;;
    darwin/amd64)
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
        echo "FAIL: unsupported target '${goos}/${goarch}' (allowed: darwin/arm64, darwin/amd64, windows/amd64)" >&2
        exit 1
        ;;
esac

max_bytes="${NS_MAX_BINARY_BYTES:-40000000}"
if ! echo "$max_bytes" | grep -qE '^[0-9]+$'; then
    echo "FAIL: NS_MAX_BINARY_BYTES must be a non-negative integer (got: '${max_bytes}')" >&2
    exit 1
fi

mkdir -p "$outdir"
outdir_abs="$(cd "$outdir" && pwd -P)"

work_dir="$(mktemp -d "${TMPDIR:-/tmp}/nidhi-seermai-pkg.XXXXXX")"
cleanup() {
    rm -rf "$work_dir"
}
trap cleanup EXIT

# BN-2: same flags as `just build` (no ldflags) inside the git checkout so VCS revision embeds.
CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build -o "${work_dir}/${bin_name}" ./cmd/server

bin_size="$(wc -c < "${work_dir}/${bin_name}" | tr -d ' ')"
if [ "$bin_size" -ge "$max_bytes" ]; then
    echo "FAIL: ${goos}/${goarch} binary is ${bin_size} bytes (limit: ${max_bytes})" >&2
    exit 1
fi

folder_name="nidhi-seermai_${version}_${os_label}_${goarch}"
stage_dir="${work_dir}/stage/${folder_name}"
mkdir -p "$stage_dir"

# 1. Program binary
cp "${work_dir}/${bin_name}" "${stage_dir}/${bin_name}"
if [ "$goos" = "darwin" ]; then
    chmod 0755 "${stage_dir}/${bin_name}"
fi

# 2-3. Project licences
cp "${repo_root}/LICENSE" "${stage_dir}/LICENSE"
cp "${repo_root}/NOTICE" "${stage_dir}/NOTICE"

# 4. Generated third-party notices
GOOS="$goos" GOARCH="$goarch" bash "${repo_root}/scripts/third-party-notices.sh" > "${stage_dir}/THIRD-PARTY-NOTICES.txt"

# 5. Env example
cp "${repo_root}/nidhi-seermai.env.example" "${stage_dir}/nidhi-seermai.env.example"

# 6. START-HERE.txt with @VERSION@ replaced and verified
sed "s/@VERSION@/${version}/g" "${repo_root}/packaging/START-HERE.txt" > "${stage_dir}/START-HERE.txt"
if grep -q '@' "${stage_dir}/START-HERE.txt"; then
    echo "FAIL: unreplaced '@' placeholder found in START-HERE.txt" >&2
    exit 1
fi

# 7. SOURCE.txt (AGPL-3.0 source pointer)
cat > "${stage_dir}/SOURCE.txt" <<EOF
Source for this version: https://github.com/vteial/nidhi-seermai/releases/tag/${version}
Licence: AGPL-3.0, see LICENSE
EOF

archive_name="${folder_name}.${ext}"
archive_path="${outdir_abs}/${archive_name}"
rm -f "$archive_path"

if [ "$ext" = "tar.gz" ]; then
    if tar --version 2>/dev/null | grep -qi 'GNU tar'; then
        tar --owner=0 --group=0 --numeric-owner -czf "$archive_path" -C "${work_dir}/stage" "$folder_name"
    else
        COPYFILE_DISABLE=1 tar --no-xattrs --no-mac-metadata --uid 0 --gid 0 --numeric-owner -czf "$archive_path" -C "${work_dir}/stage" "$folder_name"
    fi
else
    (cd "${work_dir}/stage" && zip -X -q -r "$archive_path" "$folder_name")
fi

# Verify archive contents: no forbidden files, single top-level folder, exact 7 files.
listing_file="${work_dir}/listing.txt"
if [ "$ext" = "tar.gz" ]; then
    tar -tzf "$archive_path" > "$listing_file"
else
    unzip -Z1 "$archive_path" > "$listing_file"
fi

expected_list="${work_dir}/expected.txt"
actual_list="${work_dir}/actual.txt"
cat <<EOF | LC_ALL=C sort > "$expected_list"
${folder_name}/${bin_name}
${folder_name}/LICENSE
${folder_name}/NOTICE
${folder_name}/SOURCE.txt
${folder_name}/START-HERE.txt
${folder_name}/THIRD-PARTY-NOTICES.txt
${folder_name}/nidhi-seermai.env.example
EOF

: > "$actual_list"
while IFS= read -r entry; do
    [ -z "$entry" ] && continue
    case "$entry" in
        "${folder_name}/")
            continue
            ;;
        "${folder_name}"/*)
            ;;
        *)
            echo "FAIL: archive entry outside top-level folder '${folder_name}/': ${entry}" >&2
            exit 1
            ;;
    esac

    base="$(basename "$entry")"
    case "$entry" in
        *pb_data*|*/.env|*/.env.*|*/nidhi-seermai.env)
            echo "FAIL: forbidden entry in archive: ${entry}" >&2
            exit 1
            ;;
    esac
    case "$base" in
        ._*)
            echo "FAIL: macOS metadata entry in archive: ${entry}" >&2
            exit 1
            ;;
    esac

    # Reject nested subdirectories.
    case "$entry" in
        */)
            echo "FAIL: unexpected subdirectory in archive: ${entry}" >&2
            exit 1
            ;;
    esac

    printf '%s\n' "$entry" >> "$actual_list"
done < "$listing_file"

LC_ALL=C sort "$actual_list" -o "$actual_list"
if ! diff -u "$expected_list" "$actual_list" >&2; then
    echo "FAIL: archive contents do not match the expected 7 files" >&2
    exit 1
fi

archive_size="$(wc -c < "$archive_path" | tr -d ' ')"
echo "package-release: ${archive_name} (archive ${archive_size} bytes, binary ${bin_size} bytes)"

#!/usr/bin/env bash
# Check actual GoReleaser archives, native package extraction, and both CLIs.
set -euo pipefail
shopt -s nullglob
root=$(realpath "${1:?GoReleaser output directory}")
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
for platform in linux_amd64 linux_arm64 linux_armv6 linux_armv7 darwin_amd64 darwin_arm64 windows_amd64 windows_arm64; do
  suffix=tar.gz; [[ "$platform" != windows_* ]] || suffix=zip
  files=("$root"/git-tag-inc_*_"$platform"."$suffix")
  [[ ${#files[@]} == 1 ]]
  mkdir -p "$work/$platform"
  if [[ "$suffix" == zip ]]; then
    unzip -q "${files[0]}" -d "$work/$platform"
    for exe in git-tag-inc git-tag-cmp; do test -s "$work/$platform/$exe.exe"; done
  else
    tar -xzf "${files[0]}" -C "$work/$platform"
    for exe in git-tag-inc git-tag-cmp; do test -x "$work/$platform/$exe"; done
  fi
  for exe in git-tag-inc git-tag-cmp; do test -s "$work/$platform/man/$exe.1"; done
  test -s "$work/$platform/LICENSE"
  test -s "$work/$platform/readme.md"
done
# Native installation from the emitted Debian package (without privileged writes).
debs=("$root"/git-tag-inc_*_linux_amd64.deb)
[[ ${#debs[@]} == 1 ]]
dpkg-deb -x "${debs[0]}" "$work/deb"
for exe in git-tag-inc git-tag-cmp; do
  test -x "$work/deb/usr/bin/$exe"
  cmp "$work/linux_amd64/$exe" "$work/deb/usr/bin/$exe"
done
for bin in "$work/linux_amd64" "$work/deb/usr/bin"; do
  "$bin/git-tag-inc" --version
  "$bin/git-tag-cmp" v1.3.11 lt v1.3.12
  test "$("$bin/git-tag-cmp" v1.3.11 lt v1.3.12)" = true
done

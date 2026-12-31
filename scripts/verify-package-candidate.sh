#!/usr/bin/env bash
# Verify this application's multi-binary package contract before publication.
set -euo pipefail
candidate=$(realpath "${1:?candidate directory}")
tag=${2:?release tag}
# Historical archives were intentionally missing man pages; new releases include both.
require_manpages=${3:-true}
cd "$candidate"
index=pull-packager-index.json
jq -e --arg tag "$tag" '
  .version == 1 and .repository == "arran4/git-tag-inc" and .tag == $tag and
  ([.files[].target] | unique == ["arch","cask","chocolatey","ebuild","nix","scoop","winget"]) and
  ([.files[].asset] | length == (unique | length)) and
  all(.files[]; (.asset | test("^[A-Za-z0-9][A-Za-z0-9_.+-]*$")) and (.sha256 | test("^[a-f0-9]{64}$")))
' "$index" >/dev/null
while IFS=$'\t' read -r hash asset; do
  printf '%s  %s\n' "$hash" "$asset" | sha256sum --check --strict
done < <(jq -r '.files[] | [.sha256,.asset] | @tsv' "$index")
ebuild=$(jq -er '.files[] | select(.target == "ebuild") | .asset' "$index")
! grep -Fq 'linux_armv6.tar.gz' "$ebuild"
grep -Fq 'linux_armv7.tar.gz' "$ebuild"
grep -Fq 'linux_arm64.tar.gz' "$ebuild"
for exe in git-tag-inc git-tag-cmp; do
  grep -Fq "dobin \"$exe\"" "$ebuild"
  grep -Fq "binary \"$exe\"" git-tag-inc-cask.rb
  grep -Fq "\$pkgdir/usr/bin/$exe\"" git-tag-inc-PKGBUILD
  grep -Fq "\$out/bin/$exe\"" git-tag-inc.nix
  jq -e --arg exe "$exe.exe" '.bin | index($exe) != null' git-tag-inc.json >/dev/null
  grep -Fq "RelativeFilePath: \"$exe.exe\"" arran4.git-tag-inc-winget.installer.yaml
  grep -Fq "PortableCommandAlias: \"$exe\"" arran4.git-tag-inc-winget.installer.yaml
  grep -Fq "Join-Path \$toolsDir '$exe.exe'" git-tag-inc-chocolatey-install.ps1
  if [[ "$require_manpages" == true ]]; then
    grep -Fq "doman \"man/$exe.1\"" "$ebuild"
  fi
done
bash -n "$ebuild"
bash -n git-tag-inc-PKGBUILD

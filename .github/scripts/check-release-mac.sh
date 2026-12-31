#!/bin/bash
# check-release-mac.sh TAG DIR: the two Mac binaries a post-release job got
# from this run's signing job (an Actions artifact) must be the published
# ones. Each one's SHA-256 must equal its line of the release's
# SHA256SUMS.txt and the digest the releases API gives for the published
# asset. Any difference, or a missing line or digest, fails the job.
#
# The only release asset it downloads is SHA256SUMS.txt: downloading the
# binaries would add to the public download counter. The Mac counterpart of
# check-release-exe.ps1.
#
#   ./.github/scripts/check-release-mac.sh v0.30.0 "$RUNNER_TEMP/signed"
set -euo pipefail

tag=${1:?usage: check-release-mac.sh TAG DIR}
dir=${2:?usage: check-release-mac.sh TAG DIR}
repo=${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is not set}

sums=$(mktemp -d)
gh release download "$tag" --repo "$repo" --pattern SHA256SUMS.txt --dir "$sums"
assets=$(gh api "repos/$repo/releases/tags/$tag" --jq '.assets[] | "\(.name) \(.digest)"')

for f in rosmarops-macos-apple-silicon rosmarops-macos-intel; do
  [ -f "$dir/$f" ] || { echo "no $f from the signing job"; exit 1; }
  got=$(shasum -a 256 "$dir/$f" | cut -d' ' -f1)
  want=$(sed -n -E "s/^([0-9a-f]{64})[[:space:]]+\*?$f\$/\1/p" "$sums/SHA256SUMS.txt")
  [ -n "$want" ] || { echo "SHA256SUMS.txt of $tag has no $f line"; exit 1; }
  digest=$(printf '%s\n' "$assets" | sed -n "s/^$f //p")
  [[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]] || { echo "the published $f of $tag has no SHA-256 digest ('$digest')"; exit 1; }
  published=${digest#sha256:}
  [ "$got" = "$want" ] || { echo "$f SHA-256 $got does not match SHA256SUMS.txt ($want)"; exit 1; }
  [ "$got" = "$published" ] || { echo "$f SHA-256 $got does not match the published asset's digest ($published)"; exit 1; }
  echo "$f $got = SHA256SUMS.txt = published asset digest"
done

#!/bin/bash
# macos-gatekeeper.sh DIR VERSION
#
# Checks the two Mac binaries in DIR as a person gets them from the
# browser. Each one is marked as downloaded (the com.apple.quarantine
# attribute a browser writes) and made executable. Then:
#   - Gatekeeper must accept it as notarised: spctl answers «accepted» with
#     «source=Notarized Developer ID»;
#   - codesign --verify --strict must pass;
#   - the binary of this runner's processor must run and print
#     «rosmarops version VERSION». The other one is checked with spctl and
#     codesign only.
#
# spctl is asked first with --type execute. Gatekeeper may refuse a bare
# command-line tool under that type as not an app. Then it is asked with the
# form Apple's developer technical support documents for code that is not an
# app: --type open --context context:primary-signature. A bare binary cannot
# carry the notarisation ticket, so Gatekeeper looks it up online. That
# lookup can lag a little behind the notary, hence the retries.
#
# On any failure the script prints spctl's and codesign's output and exits 1.
set -uo pipefail

dir=${1:?usage: macos-gatekeeper.sh DIR VERSION}
version=${2:?usage: macos-gatekeeper.sh DIR VERSION}

case "$(uname -m)" in
  arm64) native=rosmarops-macos-apple-silicon ;;
  x86_64) native=rosmarops-macos-intel ;;
  *) echo "unknown processor: $(uname -m)"; exit 1 ;;
esac
echo "runner: $(sw_vers -productVersion) $(uname -m); runs $native"

notarised() { # spctl's output says accepted and notarised
  printf '%s\n' "$1" | grep -q ': accepted$' && printf '%s\n' "$1" | grep -qx 'source=Notarized Developer ID'
}

bad=0
for f in rosmarops-macos-apple-silicon rosmarops-macos-intel; do
  p="$(cd "$dir" && pwd)/$f"
  echo "== $f"
  if [ ! -f "$p" ]; then echo "$f: missing"; bad=1; continue; fi
  shasum -a 256 "$p"
  xattr -w com.apple.quarantine "0081;$(printf %x "$(date +%s)");Safari;" "$p"
  echo "quarantine: $(xattr -p com.apple.quarantine "$p")"
  chmod +x "$p"

  accepted=""
  for i in 1 2 3 4 5; do
    echo "-- spctl --assess --type execute -vv (try $i)"
    out=$(spctl --assess --type execute -vv "$p" 2>&1)
    echo "$out"
    if notarised "$out"; then accepted="--type execute"; break; fi
    echo "-- spctl --assess --type open --context context:primary-signature -vv (try $i)"
    out=$(spctl --assess --type open --context context:primary-signature -vv "$p" 2>&1)
    echo "$out"
    if notarised "$out"; then accepted="--type open --context context:primary-signature"; break; fi
    [ "$i" -lt 5 ] && sleep 30
  done
  if [ -n "$accepted" ]; then
    echo "$f: Gatekeeper accepts it as notarised (spctl $accepted)"
  else
    echo "$f: Gatekeeper does not accept it as notarised with either type"
    bad=1
  fi

  echo "-- codesign --verify --strict --verbose=2"
  if out=$(codesign --verify --strict --verbose=2 "$p" 2>&1); then
    echo "$out"
  else
    echo "$out"
    echo "$f: codesign does not verify it"
    bad=1
  fi

  if [ "$f" = "$native" ]; then
    echo "-- $f --version"
    # Only stdout is compared: the program logs to stderr (for example the
    # language it chose), which is shown apart but is not the version line.
    errf=$(mktemp)
    out=$("$p" --version 2>"$errf")
    rc=$?
    echo "stdout: $out (exit $rc)"
    if [ -s "$errf" ]; then echo "stderr:"; cat "$errf"; fi
    rm -f "$errf"
    # ${version} in braces: macOS's bash reads a non-ASCII character right
    # after a bare $version as part of the name.
    if [ "$rc" -ne 0 ] || [ "$out" != "rosmarops version $version" ]; then
      echo "$f: --version did not print «rosmarops version ${version}»"
      bad=1
    fi
  fi
done

if [ "$bad" -ne 0 ]; then
  echo "Gatekeeper check failed"
  exit 1
fi
echo "Gatekeeper check passed"

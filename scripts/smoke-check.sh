#!/bin/sh
# Checks an installed kuberito binary without a Docker engine (GitHub's macOS runners have none).
# Usage: scripts/smoke-check.sh <path to kuberito> <version without v>
# Used by .github/workflows/release.yml (linux/amd64 archive) and install-smoke.yml after each
# install path (brew, go install, tarball). The lab itself needs Docker: ci.yml runs it on Linux.
set -eu

bin="${1:?path to kuberito}"
version="${2:?version}"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

fail() { echo "smoke: $*" >&2; exit 1; }

# 1. The version matches the release.
got="$("$bin" --version)"
[ "$got" = "kuberito version ${version}" ] || fail "--version printed '$got', want 'kuberito version ${version}'"
echo "ok --version: $got"

# 2. env prints the lab kubeconfig under the lab home, creates the home owner-only and never
#    touches ~/.kube (HOME points to an empty directory).
mkdir "$work/home"
out="$(HOME="$work/home" KUBERITO_HOME="" "$bin" env)"
printf '%s' "$out" | grep -q "export KUBECONFIG=\"$work/home/.kuberito/kubeconfig\"" ||
  fail "env printed '$out', want the kubeconfig under $work/home/.kuberito"
printf '%s' "$out" | grep -q "kuberito-source, kuberito-target" || fail "env without the lab contexts: $out"
case "$(ls -ld "$work/home/.kuberito")" in drwx------*) ;; *) fail "lab home is not owner-only: $(ls -ld "$work/home/.kuberito")" ;; esac
[ ! -e "$work/home/.kube" ] || fail "env created ~/.kube"
echo "ok env (lab home 0700, ~/.kube untouched)"

# 3. down refuses to delete anything without --yes, before talking to Docker.
if HOME="$work/home" "$bin" down > "$work/down.out" 2>&1; then fail "down without --yes exited 0"; fi
grep -q -- "--yes" "$work/down.out" || fail "down without --yes did not ask for it: $(cat "$work/down.out")"
echo "ok down without --yes refuses"

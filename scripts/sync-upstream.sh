#!/usr/bin/env bash
#
# sync-upstream.sh <envoy-tag>
#
# Re-imports the Go half of Envoy's golang HTTP filter contrib at the given
# tag, rewrites the import paths, and replays patches/.
#
#   scripts/sync-upstream.sh v1.38.2
#
# The C ABI in api/api.h has to match the Envoy binary that dlopen()s the
# plugin, so this is run whenever the backplane's Envoy moves.

set -euo pipefail

tag="${1:?usage: sync-upstream.sh <envoy-tag>, e.g. v1.38.2}"

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
module="github.com/apoxy-dev/envoy-go-sdk"

# Files under api/ and http/ that are ours, not upstream's. The copy below is
# delete-then-copy so it cannot leave a file upstream deleted behind, which
# means these have to be restored afterwards.
sdk_owned=(
  http/envoy_stub.go
  http/filter_panic_test.go
  http/lifetime_test.go
  http/metric_test.go
  http/panic_info_test.go
  http/shim_test.go
  http/stream_info_test.go
)

# --- fetch -------------------------------------------------------------------
# Resolve the tag to a module cache directory. This needs a module context, so
# use a throwaway one rather than perturbing ours.
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

cd "${tmp}"
go mod init envoy-sync-tmp >/dev/null
src="$(GOFLAGS=-mod=mod go mod download -json "github.com/envoyproxy/envoy@${tag}" |
  sed -n 's/.*"Dir": "\(.*\)".*/\1/p')"

if [ -z "${src}" ] || [ ! -d "${src}" ]; then
  echo "could not resolve github.com/envoyproxy/envoy@${tag} to a directory" >&2
  exit 1
fi
echo "upstream: ${src}"

contrib="${src}/contrib/golang"

# --- copy --------------------------------------------------------------------
cd "${root}"
rm -rf api api_impl utils http
mkdir -p api api_impl utils http

cp "${contrib}/common/go/api/"*.go "${contrib}/common/go/api/api.h" api/
cp "${contrib}/common/go/api_impl/"*.go api_impl/
cp "${contrib}/common/go/utils/"*.go utils/
cp "${contrib}/filters/http/source/go/pkg/http/"*.go http/

# The module cache is read-only.
chmod -R u+w api api_impl utils http

# --- rewrite -----------------------------------------------------------------
# sed -i takes an argument on BSD and not on GNU; write to a temp and move.
rewrite() {
  local f="$1"
  shift
  sed "$@" "${f}" >"${f}.tmp" && mv "${f}.tmp" "${f}"
}

for f in api/*.go api_impl/*.go utils/*.go http/*.go; do
  rewrite "${f}" \
    -e "s|github.com/envoyproxy/envoy/contrib/golang/common/go/api_impl|${module}/api_impl|g" \
    -e "s|github.com/envoyproxy/envoy/contrib/golang/common/go/api|${module}/api|g" \
    -e "s|github.com/envoyproxy/envoy/contrib/golang/common/go/utils|${module}/utils|g"
done

# Upstream nests the http package six levels below contrib/golang; here api/ is
# a sibling of http/, so the cgo include path collapses.
for f in http/*.go; do
  rewrite "${f}" \
    -e 's|#cgo CFLAGS: -I\.\./\.\./\.\./\.\./\.\./\.\./common/go/api -I\.\./api|#cgo CFLAGS: -I../api|'
done

# --- restore ours ------------------------------------------------------------
git checkout HEAD -- "${sdk_owned[@]}"

# --- patch -------------------------------------------------------------------
echo "${tag}" >UPSTREAM

for p in patches/*.patch; do
  [ -e "${p}" ] || continue
  echo "applying ${p}"
  git apply "${p}"
done

cat <<EOF

Synced to ${tag}. Next:

  1. go mod tidy               # upstream may have moved its own deps
  2. make test
  3. make build-example check-example
  4. Read the api/api.h diff. A changed struct or prototype is an ABI break:
     every plugin has to be rebuilt against this tag and cannot be mixed with
     an Envoy built from another one.
  5. git commit, then tag ${tag}-apoxy.1

If a patch failed to apply, fix the conflict by hand and regenerate it:

  git diff HEAD -- api/filter.go http/filter.go > patches/0001-histogram-metric.patch
EOF

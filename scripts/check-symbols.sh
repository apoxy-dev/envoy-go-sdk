#!/usr/bin/env bash
#
# check-symbols.sh <artifact> <undefined|defined>
#
# Asserts how the envoyGo* C callbacks are bound in a built plugin artifact.
#
#   undefined  the artifact expects Envoy to supply them -- a real plugin
#   defined    the artifact carries the envoystub no-ops -- a test binary
#
# A plugin built with the stubs linked in loads fine and does nothing, because
# every callback into Envoy silently succeeds. That is the failure this guards,
# and it replaces the hand-rolled `nm` step each plugin Dockerfile used to carry.

set -euo pipefail

artifact="${1:?usage: check-symbols.sh <artifact> <undefined|defined>}"
expect="${2:?usage: check-symbols.sh <artifact> <undefined|defined>}"

# The http package calls 34 callbacks; require most of them so a linker that
# drops or renames a handful is still caught, without pinning an exact list
# that a new Envoy tag would churn.
min_symbols=30

if [ "$(uname -s)" = "Darwin" ]; then
  list_undefined() { nm -u "$1"; }
  list_defined() { nm -gU "$1"; }
else
  list_undefined() { nm -D --undefined-only "$1"; }
  list_defined() { nm -D --defined-only "$1"; }
fi

# Mach-O prefixes symbols with an underscore; strip it so both platforms
# compare on the bare C name.
envoy_symbols() {
  awk '{print $NF}' | sed 's/^_//' | grep '^envoyGoFilter\|^envoyGoConfig' | sort -u || true
}

undefined="$(list_undefined "${artifact}" | envoy_symbols)"
defined="$(list_defined "${artifact}" | envoy_symbols)"

# The plugin's own //export entry points (envoyGoFilterOnHttpHeader and
# friends) are always defined -- they are what Envoy calls in. Only the
# callbacks the plugin makes into Envoy are in question.
callbacks_defined="$(printf '%s\n' "${defined}" | grep -v 'OnHttp\|NewHttpPluginConfig\|DestroyHttpPluginConfig\|MergeHttpPluginConfig\|RequestSemaDec\|CleanUp' || true)"

count() { printf '%s\n' "$1" | grep -c . || true; }

case "${expect}" in
undefined)
  if [ "$(count "${undefined}")" -lt "${min_symbols}" ]; then
    echo "FAIL: ${artifact} has $(count "${undefined}") undefined envoyGo* symbols, want >= ${min_symbols}" >&2
    echo "      a plugin must import these from Envoy, not carry them" >&2
    exit 1
  fi
  if [ -n "${callbacks_defined}" ]; then
    echo "FAIL: ${artifact} DEFINES Envoy callbacks -- the envoystub no-ops leaked into a plugin build:" >&2
    printf '  %s\n' ${callbacks_defined} >&2
    exit 1
  fi
  echo "ok: ${artifact} leaves $(count "${undefined}") envoyGo* callbacks undefined"
  ;;
defined)
  if [ -n "${undefined}" ]; then
    echo "FAIL: ${artifact} was built -tags envoystub but still leaves callbacks undefined:" >&2
    printf '  %s\n' ${undefined} >&2
    exit 1
  fi
  if [ "$(count "${callbacks_defined}")" -lt "${min_symbols}" ]; then
    echo "FAIL: ${artifact} defines $(count "${callbacks_defined}") envoyGo* callbacks, want >= ${min_symbols}" >&2
    exit 1
  fi
  echo "ok: ${artifact} defines $(count "${callbacks_defined}") envoyGo* callbacks from the stub"
  ;;
*)
  echo "usage: check-symbols.sh <artifact> <undefined|defined>" >&2
  exit 2
  ;;
esac

# envoy-go-sdk

The Go half of Envoy's [golang HTTP filter][contrib] contrib, extracted into a
standalone module so Apoxy EdgeFunction plugins can depend on a tagged
artifact instead of pinning the whole Envoy source tree.

```go
import (
    "github.com/apoxy-dev/envoy-go-sdk/api"
    "github.com/apoxy-dev/envoy-go-sdk/http"
)
```

| package     | upstream                                        |
| ----------- | ----------------------------------------------- |
| `api/`      | `contrib/golang/common/go/api` (+ `api.h`)      |
| `api_impl/` | `contrib/golang/common/go/api_impl`             |
| `utils/`    | `contrib/golang/common/go/utils`                |
| `http/`     | `contrib/golang/filters/http/source/go/pkg/http`|

The tree is upstream verbatim apart from rewritten import paths, a collapsed
cgo include path, and the diffs in [`patches/`](patches/). `UPSTREAM` records
the Envoy tag it currently tracks.

## Versioning

A plugin is a `.so` that Envoy `dlopen()`s, and `api/api.h` is the C ABI
between them. A struct layout or prototype that differs from the Envoy binary
loading the plugin is not a compile error, it is a segfault or silent memory
corruption at runtime.

So module tags carry the Envoy tag they were cut from:

```
v1.36.1-apoxy.1     # Envoy v1.36.1, first Apoxy revision
v1.36.1-apoxy.2     # same ABI, SDK-side fix
v1.40.2-apoxy.1     # Envoy v1.40.2 -- every plugin must be rebuilt
```

Pin the tag that matches the backplane's Envoy. Never mix.

## Build tags: `envoystub`

The Envoy callbacks the `http` package calls (`envoyGoFilterHttpContinue` and
33 others) are supplied by the Envoy process at `dlopen()` time. A test binary
has no Envoy, so without help it links and then dies on a null PC.

`http/envoy_stub.go` defines all of them as no-ops behind `//go:build
envoystub`:

```sh
go build -buildmode=c-shared -o plugin.so .   # production: NO tag, ever
go test -race -tags envoystub ./...           # tests: opt in
```

The tag is opt-**in** on purpose. The obvious design — stubs on by default,
excluded by a `cshared` tag in the Dockerfile — fails open: a Dockerfile that
forgets the tag ships a plugin whose stubs shadow the real Envoy callbacks, so
the filter loads cleanly and does nothing. Opting in means a production build
passes no tag at all and cannot contain a stub.

`make check-example` asserts both directions with `nm`, which is what each
plugin's Dockerfile used to do by hand.

One consequence worth knowing if you edit the stub: it lives in package
`http`, whose cgo preamble includes `api.h`. cgo concatenates every file's
preamble into `_cgo_export.c`, so a stub whose signature does not match the
`api.h` prototype is a `conflicting types` compile error. That is deliberate —
the C compiler checks the stubs against the ABI for us.

## Metrics

Envoy stats reach Prometheus through Envoy's own `/stats` endpoint, with
`envoy_` prepended and `.` mapped to `_`. Stats carry **no labels**, so every
dimension has to be baked into the name, and only from a closed vocabulary —
never from request or config data, or the stats scope grows without bound.

Define metrics once, in `Parse`, and hold them on the config:

```go
type config struct {
    requests api.CounterMetric
    latency  api.HistogramMetric
}

func (p *parser) Parse(_ *anypb.Any, callbacks api.ConfigCallbackHandler) (interface{}, error) {
    if callbacks == nil {
        return &config{}, nil // route-level config: no callbacks
    }
    return &config{
        requests: callbacks.DefineCounterMetric("example.requests_total"),
        latency:  callbacks.DefineHistogramMetric("example.decode_headers_duration_us"),
    }, nil
}

func (f *filter) DecodeHeaders(header api.RequestHeaderMap, endStream bool) api.StatusType {
    start := time.Now()
    f.config.requests.Increment(1)
    // ...
    f.config.latency.Record(uint64(time.Since(start).Microseconds()))
    return api.Continue
}
```

`HistogramMetric` is `Record`-only. `Increment` and `Get` exist on counters and
gauges because the C++ side implements them for those types; for a histogram
they would cross the ABI and do nothing.

Upstream has never wired the histogram up on the Go side (`// TODO Histogram`
in `ConfigCallbacks`) even though `FilterConfig::defineMetric` and
`recordMetric` have handled `MetricType::Histogram` for releases. That gap is
[`patches/0001-histogram-metric.patch`](patches/0001-histogram-metric.patch).

See [`example/`](example/) for a filter that compiles.

## From Envoy 1.36 to 1.40

`api/api.h` has one new function,
`envoyGoFilterHttpSetDrainConnectionUponCompletion`. No struct, enum value or
other prototype changed. Plugins compile without source changes, unless they
have their own type (for example a test mock) for `StreamInfo` or `HttpCAPI`.

- `StreamInfo` has two new methods: `DrainConnectionUponCompletion` and
  `DownstreamSslConnection`. The second one uses value ids that Envoy 1.36 does
  not know. Envoy stops its process when it gets an unknown id.
- `SetUpstreamOverrideHost` from a goroutine now obeys `strict`. Envoy 1.36
  always used `false` there.
- `FilterState().SetString` ignores the state type. A second write to a
  read-only key is no longer an error.
- `SendLocalReply` and `Continue` only post their work to the worker thread,
  also when a callback calls them. This is the same in Envoy 1.36 and in 1.40
  with [envoyproxy/envoy#50040](https://github.com/envoyproxy/envoy/pull/50040).
  Thus a callback must return `LocalReply` after `SendLocalReply`. If it returns
  `Continue`, the request goes to the next filter before Envoy sends the reply.
  Do not read the response state directly after the call: it is not set yet.

## Destroyed streams

Envoy before 1.38 can call a plugin for a stream that it already destroyed, for
example when a POST body is buffered and the next filter answers at once. The
plugin then dereferenced a nil request and stopped the Envoy process
([envoyproxy/envoy#44320](https://github.com/envoyproxy/envoy/issues/44320)).

[`patches/0002-destroyed-stream.patch`](patches/0002-destroyed-stream.patch)
adds the nil checks from
[envoyproxy/envoy#44429](https://github.com/envoyproxy/envoy/pull/44429) with
two differences, because that change also relies on C++ checks. Envoy before
1.38 does not have these checks. Envoy 1.40.2 has them in
`continueStatusInternal`, but not in `doData` after a 413 reply, and not in
`doTrailer` after it gives the buffered body to the next filter. Thus the
patch stays:

- The data callback returns `LocalReply`, not `Continue`, so Envoy stops.
- The trailer callback does not create a second request for the stream. That
  request would stay in the request map, and a later stream whose C request has
  the same address would use its filter.

## Syncing a new Envoy tag

```sh
scripts/sync-upstream.sh v1.40.2
go mod tidy
make test build-example check-example
```

The script re-copies the four packages from the module cache, rewrites import
paths, restores the SDK-owned files, writes `UPSTREAM`, and replays
`patches/*.patch`. Read the `api/api.h` diff before committing: any change
there is an ABI break, and every plugin has to be rebuilt and re-pinned.

If a patch conflicts, resolve it by hand and regenerate:

```sh
git diff HEAD -- api/filter.go http/filter.go > patches/0001-histogram-metric.patch
```

## Licence

Apache 2.0, inherited from Envoy. See [`LICENSE`](LICENSE) and
[`NOTICE`](NOTICE).

[contrib]: https://www.envoyproxy.io/docs/envoy/latest/configuration/http/http_filters/golang_filter

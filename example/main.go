// Command example is a minimal Envoy golang HTTP filter, built as a shared
// library and dlopen()ed by Envoy.
//
// It exists to prove two things stay true:
//
//   - the SDK builds -buildmode=c-shared with no build tags, and
//   - the resulting artifact leaves every envoyGo* symbol UNDEFINED, i.e. the
//     envoystub no-ops are not in it.
//
// `make check-example` asserts both, plus the inverse for -tags envoystub.
package main

import (
	"strconv"
	"time"

	"github.com/apoxy-dev/envoy-go-sdk/api"
	"github.com/apoxy-dev/envoy-go-sdk/http"

	"google.golang.org/protobuf/types/known/anypb"
)

const filterName = "example"

// An Envoy stat carries no labels, so every dimension has to be baked into the
// name -- and only from a closed vocabulary, never from request data, or the
// stats scope grows without bound. Envoy's Prometheus formatter prepends
// `envoy_`, so these surface as envoy_example_requests_total and
// envoy_example_decode_headers_duration_us.
const (
	metricRequests       = "example.requests_total"
	metricDecodeDuration = "example.decode_headers_duration_us"
)

// config holds the metric handles. They are defined once, at config parse
// time, and shared by every request the filter chain serves.
type config struct {
	requests       api.CounterMetric
	decodeDuration api.HistogramMetric
}

type parser struct{}

// Parse is called with a non-nil callbacks for a filter-level config and a nil
// one for a route-level config, so metrics can only be defined when it is set.
func (p *parser) Parse(_ *anypb.Any, callbacks api.ConfigCallbackHandler) (interface{}, error) {
	if callbacks == nil {
		return &config{}, nil
	}
	return &config{
		requests:       callbacks.DefineCounterMetric(metricRequests),
		decodeDuration: callbacks.DefineHistogramMetric(metricDecodeDuration),
	}, nil
}

func (p *parser) Merge(parentConfig interface{}, childConfig interface{}) interface{} {
	return childConfig
}

type filter struct {
	api.PassThroughStreamFilter

	callbacks api.FilterCallbackHandler
	config    *config
}

func (f *filter) DecodeHeaders(header api.RequestHeaderMap, endStream bool) api.StatusType {
	start := time.Now()

	if f.config.requests != nil {
		f.config.requests.Increment(1)
	}
	header.Set("x-example-path-len", strconv.Itoa(len(header.Path())))

	if f.config.decodeDuration != nil {
		f.config.decodeDuration.Record(uint64(time.Since(start).Microseconds()))
	}
	return api.Continue
}

func filterFactory(c interface{}, callbacks api.FilterCallbackHandler) api.StreamFilter {
	conf, ok := c.(*config)
	if !ok {
		panic("unexpected config type")
	}
	return &filter{callbacks: callbacks, config: conf}
}

func init() {
	http.RegisterHttpFilterFactoryAndConfigParser(filterName, filterFactory, &parser{})
}

// main is required by -buildmode=c-shared and is never called.
func main() {}

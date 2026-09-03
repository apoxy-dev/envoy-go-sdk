//go:build envoystub

package http

import (
	"testing"
	"unsafe"

	"github.com/apoxy-dev/envoy-go-sdk/api"
)

// httpConfig is what Envoy hands a plugin's ConfigParser, so it has to satisfy
// the full ConfigCallbacks surface -- including DefineHistogramMetric.
var _ api.ConfigCallbacks = (*httpConfig)(nil)

// recordingCAPI captures the metric calls the SDK makes. The embedded nil
// interface means any method this test does not exercise panics rather than
// silently returning a zero value.
type recordingCAPI struct {
	api.HttpCAPI

	definedType api.MetricType
	definedName string
	recordedID  uint32
	recorded    []uint64
}

const fakeMetricID uint32 = 0xbee2

func (c *recordingCAPI) HttpDefineMetric(_ unsafe.Pointer, metricType api.MetricType, name string) uint32 {
	c.definedType = metricType
	c.definedName = name
	return fakeMetricID
}

func (c *recordingCAPI) HttpRecordMetric(_ unsafe.Pointer, metricID uint32, value uint64) {
	c.recordedID = metricID
	c.recorded = append(c.recorded, value)
}

func withRecordingCAPI(t *testing.T) *recordingCAPI {
	t.Helper()
	prev := cAPI
	rec := &recordingCAPI{}
	SetHttpCAPI(rec)
	t.Cleanup(func() { SetHttpCAPI(prev) })
	return rec
}

// The Go constant is the wire value the C++ FilterConfig::defineMetric switches
// on (MetricType::Histogram), so pin it.
func TestHistogramMetricTypeIsTwo(t *testing.T) {
	if api.Histogram != 2 {
		t.Fatalf("api.Histogram = %d, want 2", api.Histogram)
	}
}

func TestDefineHistogramMetricPassesHistogramType(t *testing.T) {
	rec := withRecordingCAPI(t)

	cfg := &httpConfig{}
	m := cfg.DefineHistogramMetric("upstream_rq_time_ms")

	if rec.definedType != api.Histogram {
		t.Errorf("metric type = %d, want %d (api.Histogram)", rec.definedType, api.Histogram)
	}
	if rec.definedName != "upstream_rq_time_ms" {
		t.Errorf("metric name = %q, want %q", rec.definedName, "upstream_rq_time_ms")
	}
	if m == nil {
		t.Fatal("DefineHistogramMetric returned nil")
	}
}

func TestHistogramMetricRecord(t *testing.T) {
	rec := withRecordingCAPI(t)

	m := (&httpConfig{}).DefineHistogramMetric("upstream_rq_time_ms")
	m.Record(17)
	m.Record(4200)

	if rec.recordedID != fakeMetricID {
		t.Errorf("recorded against metric id %#x, want %#x", rec.recordedID, fakeMetricID)
	}
	if len(rec.recorded) != 2 || rec.recorded[0] != 17 || rec.recorded[1] != 4200 {
		t.Errorf("recorded = %v, want [17 4200]", rec.recorded)
	}
}

// Counters and gauges are readable, histograms are not: the C++ side only
// handles Counter and Gauge in getMetric/incrementMetric, so HistogramMetric
// deliberately exposes Record alone.
func TestHistogramMetricIsRecordOnly(t *testing.T) {
	var m api.HistogramMetric = &histogramMetric{}
	if _, ok := m.(interface{ Get() uint64 }); ok {
		t.Error("HistogramMetric should not expose Get; the C++ side ignores it")
	}
	if _, ok := m.(interface{ Increment(int64) }); ok {
		t.Error("HistogramMetric should not expose Increment; the C++ side ignores it")
	}
}

// Same path, but through the real cgo capi against the envoystub no-ops. This
// is the check that the stub's C prototypes are callable, not just compilable.
func TestDefineHistogramMetricThroughStubbedCAPI(t *testing.T) {
	m := (&httpConfig{}).DefineHistogramMetric("stubbed")
	m.Record(1)
}

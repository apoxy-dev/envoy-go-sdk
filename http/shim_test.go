//go:build envoystub

package http

import (
	"runtime"
	"testing"

	"github.com/apoxy-dev/envoy-go-sdk/api"
)

const testConfigID = 0xc0f1

type countingFilter struct {
	api.PassThroughStreamFilter
	data, trailers, destroyed int
}

func (f *countingFilter) DecodeData(api.BufferInstance, bool) api.StatusType {
	f.data++
	return api.Continue
}

func (f *countingFilter) EncodeData(api.BufferInstance, bool) api.StatusType {
	f.data++
	return api.Continue
}

func (f *countingFilter) DecodeTrailers(api.RequestTrailerMap) api.StatusType {
	f.trailers++
	return api.Continue
}

func (f *countingFilter) EncodeTrailers(api.ResponseTrailerMap) api.StatusType {
	f.trailers++
	return api.Continue
}

func (f *countingFilter) OnDestroy(api.DestroyReason) { f.destroyed++ }

// newOf allocates the type of a cgo pointer, because a test file cannot import "C".
func newOf[T any](*T) *T { return new(T) }

// TestCallbacksOnDestroyedStream makes the calls that Envoy can make after it
// destroys a stream from inside a continue callback.
func TestCallbacksOnDestroyedStream(t *testing.T) {
	const (
		liveStream      = false
		destroyedStream = true
	)
	cases := []struct {
		name       string
		isEncoding bool
		state      int
		destroy    bool
		want       api.StatusType
		wantCalls  int
	}{
		{"decode data, live", false, ProcessingData, liveStream, api.Continue, 1},
		{"encode data, live", true, ProcessingData, liveStream, api.Continue, 1},
		{"decode trailers, live", false, ProcessingTrailer, liveStream, api.Continue, 1},
		{"encode trailers, live", true, ProcessingTrailer, liveStream, api.Continue, 1},
		{"decode data, destroyed", false, ProcessingData, destroyedStream, api.LocalReply, 0},
		{"encode data, destroyed", true, ProcessingData, destroyedStream, api.LocalReply, 0},
		{"decode trailers, destroyed", false, ProcessingTrailer, destroyedStream, api.LocalReply, 0},
		{"encode trailers, destroyed", true, ProcessingTrailer, destroyedStream, api.LocalReply, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			Requests.initialize(1)
			t.Cleanup(Requests.Clear)

			var filters []*countingFilter
			RegisterHttpFilterFactoryAndConfigParser("", func(interface{}, api.FilterCallbackHandler) api.StreamFilter {
				f := &countingFilter{}
				filters = append(filters, f)
				return f
			}, NullParser)
			configCache.Store(uint64(testConfigID), nil)
			t.Cleanup(func() { configCache.Delete(uint64(testConfigID)) })

			req := newOf((&httpRequest{}).req)
			req.configId = testConfigID
			s := newOf((&processState{}).processState)
			s.req = req

			s.state = ProcessingHeader
			if got := api.StatusType(envoyGoFilterOnHttpHeader(s, 0, 0, 0)); got != api.Continue {
				t.Fatalf("headers returned %d, want %d", got, api.Continue)
			}
			// A finalizer that runs later would read cAPI while another test replaces it.
			goReq := getRequest(req)
			t.Cleanup(func() { runtime.SetFinalizer(goReq, nil) })
			if tc.isEncoding {
				s = newOf(s)
				s.req, s.is_encoding = req, 1
				s.state = ProcessingHeader
				envoyGoFilterOnHttpHeader(s, 0, 0, 0)
			}
			if tc.destroy {
				envoyGoFilterOnHttpDestroy(req, uint64(api.Normal))
				if filters[0].destroyed != 1 {
					t.Fatalf("filter destroyed %d times, want 1", filters[0].destroyed)
				}
			}

			s.state = convertTo(s.state, tc.state)
			var got uint64
			if tc.state == ProcessingData {
				got = envoyGoFilterOnHttpData(s, 0, 0, 0)
			} else {
				got = envoyGoFilterOnHttpHeader(s, 1, 0, 0)
			}

			if api.StatusType(got) != tc.want {
				t.Errorf("status = %d, want %d", got, tc.want)
			}
			if calls := filters[0].data + filters[0].trailers; calls != tc.wantCalls {
				t.Errorf("filter calls = %d, want %d", calls, tc.wantCalls)
			}
			if len(filters) != 1 {
				t.Errorf("%d requests created for one stream, want 1", len(filters))
			}
			if tc.destroy {
				if getRequest(req) != nil {
					t.Error("destroyed stream has a request again")
				}
				errorLogs := stubErrorLogs.Load()
				envoyGoRequestSemaDec(req)
				envoyGoFilterOnHttpStreamComplete(req)
				envoyGoFilterOnHttpDestroy(req, uint64(api.Normal))
				if filters[0].destroyed != 1 {
					t.Errorf("filter destroyed %d times, want 1", filters[0].destroyed)
				}
				// These callbacks recover and log a panic, so a nil request shows only in the log.
				if n := stubErrorLogs.Load() - errorLogs; n != 0 {
					t.Errorf("%d errors logged for a destroyed stream, want 0", n)
				}
			}
		})
	}
}

// convertTo converts v to the cgo integer type of the first argument.
func convertTo[T ~int32](_ T, v int) T { return T(v) }

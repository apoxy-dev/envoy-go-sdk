//go:build envoystub

package http

import (
	"testing"
	"time"
	"unsafe"

	"github.com/apoxy-dev/envoy-go-sdk/api"
)

// notInGoCAPI is Envoy for a goroutine that calls Continue too late.
type notInGoCAPI struct {
	api.HttpCAPI

	replies []string
}

func (c *notInGoCAPI) HttpContinue(unsafe.Pointer, uint64) { panic(errNotInGo) }

func (c *notInGoCAPI) HttpSendPanicReply(_ unsafe.Pointer, details string) {
	c.replies = append(c.replies, details)
}

// TestPanicOfGoroutineReachesWorker lets a goroutine of the plugin panic while the
// Envoy worker thread calls the filter. Run it with -race.
func TestPanicOfGoroutineReachesWorker(t *testing.T) {
	cases := []struct {
		name  string
		state int
		call  func(*httpRequest) uint64
	}{
		{"headers", ProcessingHeader, func(r *httpRequest) uint64 {
			return envoyGoFilterOnHttpHeader(r.decodingState.processState.processState, 0, 0, 0)
		}},
		{"data", ProcessingData, func(r *httpRequest) uint64 {
			return envoyGoFilterOnHttpData(r.decodingState.processState.processState, 0, 0, 0)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			Requests.initialize(1)
			t.Cleanup(Requests.Clear)
			prev := cAPI
			t.Cleanup(func() { SetHttpCAPI(prev) })
			c := &notInGoCAPI{HttpCAPI: prev}
			SetHttpCAPI(c)

			cReq := newOf((&httpRequest{}).req)
			s := newOf((&processState{}).processState)
			s.req, s.state = cReq, convertTo(s.state, tc.state)
			req := &httpRequest{req: cReq, httpFilter: &countingFilter{}}
			req.decodingState.request = req
			req.encodingState.request = req
			req.decodingState.processState.processState = s
			if err := Requests.StoreReq(cReq, req); err != nil {
				t.Fatal(err)
			}

			done := make(chan struct{})
			go func() {
				defer close(done)
				defer req.decodingState.RecoverPanic()
				req.decodingState.Continue(api.Continue)
			}()

			deadline := time.Now().Add(10 * time.Second)
			for api.StatusType(tc.call(req)) != api.LocalReply {
				if time.Now().After(deadline) {
					t.Fatal("the worker did not see the panic of the goroutine")
				}
			}
			<-done

			// Envoy now encodes the 500 reply. It must go through without a second reply.
			es := newOf(s)
			es.req, es.state, es.is_encoding = cReq, convertTo(es.state, ProcessingHeader), 1
			if got := api.StatusType(envoyGoFilterOnHttpHeader(es, 0, 0, 0)); got != api.Continue {
				t.Errorf("headers of the 500 reply returned %d, want %d", got, api.Continue)
			}
			if len(c.replies) != 1 || c.replies[0] != errNotInGo {
				t.Errorf("panic replies = %q, want one %q", c.replies, errNotInGo)
			}
		})
	}
}

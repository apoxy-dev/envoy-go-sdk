//go:build envoystub

package http

import (
	"runtime"
	"testing"

	"github.com/apoxy-dev/envoy-go-sdk/api"
)

type destroyPanicFilter struct{ api.PassThroughStreamFilter }

func (*destroyPanicFilter) OnDestroy(api.DestroyReason) { panic("destroy") }

// TestPluginPanicEndsOnlyTheStream lets the plugin panic where the SDK had no recovery
// or did not clean up. A panic that the SDK does not recover stops this test process.
func TestPluginPanicEndsOnlyTheStream(t *testing.T) {
	cases := []struct {
		name        string
		factory     api.StreamFilterFactory
		noConfig    bool
		want        api.StatusType
		wantReplies int
	}{
		{"factory panics", func(interface{}, api.FilterCallbackHandler) api.StreamFilter {
			panic("factory")
		}, false, api.LocalReply, 1},
		{"config is deleted", PassThroughFactory, true, api.LocalReply, 1},
		{"factory returns nil", func(interface{}, api.FilterCallbackHandler) api.StreamFilter {
			return nil
		}, false, api.LocalReply, 1},
		{"factory returns a nil pointer", func(interface{}, api.FilterCallbackHandler) api.StreamFilter {
			return (*destroyPanicFilter)(nil)
		}, false, api.LocalReply, 1},
		{"OnDestroy panics", func(interface{}, api.FilterCallbackHandler) api.StreamFilter {
			return &destroyPanicFilter{}
		}, false, api.Continue, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			Requests.initialize(1)
			t.Cleanup(Requests.Clear)
			prev := cAPI
			t.Cleanup(func() { SetHttpCAPI(prev) })
			c := &notInGoCAPI{HttpCAPI: prev}
			SetHttpCAPI(c)
			RegisterHttpFilterFactoryAndConfigParser("", tc.factory, NullParser)
			if !tc.noConfig {
				configCache.Store(uint64(testConfigID), nil)
				t.Cleanup(func() { configCache.Delete(uint64(testConfigID)) })
			}

			req := newOf((&httpRequest{}).req)
			req.configId = testConfigID
			s := newOf((&processState{}).processState)
			s.req, s.state = req, convertTo(s.state, ProcessingHeader)

			if got := api.StatusType(envoyGoFilterOnHttpHeader(s, 0, 0, 0)); got != tc.want {
				t.Errorf("headers returned %d, want %d", got, tc.want)
			}
			enc := newOf((&processState{}).processState)
			enc.req, enc.is_encoding, enc.state = req, 1, convertTo(enc.state, ProcessingHeader)
			if got := api.StatusType(envoyGoFilterOnHttpHeader(enc, 0, 0, 0)); got != api.Continue {
				t.Errorf("headers of the reply returned %d, want %d", got, api.Continue)
			}
			// A finalizer that runs later would read cAPI while another test replaces it.
			runtime.SetFinalizer(getRequest(req), nil)
			if len(c.replies) != tc.wantReplies {
				t.Errorf("panic replies = %q, want %d", c.replies, tc.wantReplies)
			}

			envoyGoFilterOnHttpDestroy(req, uint64(api.Normal))
			if getRequest(req) != nil {
				t.Error("the request stays in memory after the stream ended")
			}
		})
	}
}

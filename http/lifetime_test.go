//go:build envoystub

package http

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/apoxy-dev/envoy-go-sdk/api"
)

// collectGarbage returns after the finalizers of all unreachable objects ran.
func collectGarbage() {
	forceGCFinalizer()
	forceGCFinalizer() // The first call can return before the last finalizer of its cycle.
}

func newRequestWithFinalizer(freed *atomic.Bool) *httpRequest {
	r := &httpRequest{req: newOf((&httpRequest{}).req)}
	r.decodingState.request = r
	r.encodingState.request = r
	r.encodingState.processState = newOf((&processState{}).processState)
	r.cond.L = &r.waitingLock
	runtime.SetFinalizer(r, func(*httpRequest) { freed.Store(true) })
	return r
}

// TestObjectIsAliveDuringCCall runs the garbage collector inside each C call, when the
// call is the last use of the object. The real finalizer would free the C memory that the
// call uses.
func TestObjectIsAliveDuringCCall(t *testing.T) {
	c := cAPI
	state := func(call func(unsafe.Pointer)) func(*atomic.Bool) {
		return func(freed *atomic.Bool) {
			call(unsafe.Pointer(&newRequestWithFinalizer(freed).encodingState))
		}
	}
	request := func(call func(unsafe.Pointer)) func(*atomic.Bool) {
		return func(freed *atomic.Bool) { call(unsafe.Pointer(newRequestWithFinalizer(freed))) }
	}
	config := func(call func(unsafe.Pointer)) func(*atomic.Bool) {
		return func(freed *atomic.Bool) {
			cfg := &httpConfig{config: newOf((&httpConfig{}).config)}
			runtime.SetFinalizer(cfg, func(*httpConfig) { freed.Store(true) })
			call(unsafe.Pointer(cfg))
		}
	}
	cases := []struct {
		name string
		run  func(*atomic.Bool)
	}{
		{"Continue", state(func(s unsafe.Pointer) { c.HttpContinue(s, 0) })},
		{"SendLocalReply", state(func(s unsafe.Pointer) { c.HttpSendLocalReply(s, 200, "b", nil, 0, "d") })},
		{"SendPanicReply", state(func(s unsafe.Pointer) { c.HttpSendPanicReply(s, "d") })},
		{"AddData", state(func(s unsafe.Pointer) { c.HttpAddData(s, nil, false) })},
		{"InjectData", state(func(s unsafe.Pointer) { c.HttpInjectData(s, nil) })},
		{"GetHeader", state(func(s unsafe.Pointer) { c.HttpGetHeader(s, "k") })},
		{"CopyHeaders", state(func(s unsafe.Pointer) { c.HttpCopyHeaders(s, 0, 0) })},
		{"SetHeader", state(func(s unsafe.Pointer) { c.HttpSetHeader(s, "k", "v", false) })},
		{"RemoveHeader", state(func(s unsafe.Pointer) { c.HttpRemoveHeader(s, "k") })},
		{"GetBuffer", state(func(s unsafe.Pointer) { c.HttpGetBuffer(s, 0, 1) })},
		{"DrainBuffer", state(func(s unsafe.Pointer) { c.HttpDrainBuffer(s, 0, 1) })},
		{"SetBufferHelper", state(func(s unsafe.Pointer) { c.HttpSetBufferHelper(s, 0, "v", api.SetBuffer) })},
		{"SetBytesBufferHelper", state(func(s unsafe.Pointer) { c.HttpSetBytesBufferHelper(s, 0, nil, api.SetBuffer) })},
		{"CopyTrailers", state(func(s unsafe.Pointer) { c.HttpCopyTrailers(s, 0, 0) })},
		{"SetTrailer", state(func(s unsafe.Pointer) { c.HttpSetTrailer(s, "k", "v", false) })},
		{"RemoveTrailer", state(func(s unsafe.Pointer) { c.HttpRemoveTrailer(s, "k") })},
		{"SetUpstreamOverrideHost", state(func(s unsafe.Pointer) { c.HttpSetUpstreamOverrideHost(s, "h", true) })},

		{"ClearRouteCache", request(func(r unsafe.Pointer) { c.ClearRouteCache(r, false) })},
		{"GetStringValue", request(func(r unsafe.Pointer) { c.HttpGetStringValue(r, ValueRouteName) })},
		{"GetIntegerValue", request(func(r unsafe.Pointer) { c.HttpGetIntegerValue(r, ValueProtocol) })},
		{"GetDynamicMetadata", request(func(r unsafe.Pointer) { c.HttpGetDynamicMetadata(r, "f") })},
		{"SetDynamicMetadata", request(func(r unsafe.Pointer) { c.HttpSetDynamicMetadata(r, "f", "k", "v") })},
		{"SetStringFilterState", request(func(r unsafe.Pointer) { c.HttpSetStringFilterState(r, "k", "v", 0, 0, 0) })},
		{"GetStringFilterState", request(func(r unsafe.Pointer) { c.HttpGetStringFilterState(r, "k") })},
		{"GetStringProperty", request(func(r unsafe.Pointer) { c.HttpGetStringProperty(r, "k") })},
		{"GetStringSecret", request(func(r unsafe.Pointer) { c.HttpGetStringSecret(r, "k") })},
		{"SetDrainConnection", request(func(r unsafe.Pointer) { c.HttpSetDrainConnectionUponCompletion(r) })},

		{"IncrementMetric", config(func(m unsafe.Pointer) { c.HttpIncrementMetric(m, 1, 1) })},
		{"GetMetric", config(func(m unsafe.Pointer) { c.HttpGetMetric(m, 1) })},
		{"RecordMetric", config(func(m unsafe.Pointer) { c.HttpRecordMetric(m, 1, 1) })},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var freed atomic.Bool
			calls := 0
			t.Cleanup(func() { stubHook = nil })
			stubHook = func() int {
				calls++
				collectGarbage()
				if freed.Load() {
					t.Error("object freed during the C call")
				}
				return 0
			}
			tc.run(&freed)
			if calls != 1 {
				t.Fatalf("%d C calls, want 1", calls)
			}
			collectGarbage()
			if !freed.Load() {
				t.Error("object not freed after the C call, so this test proves nothing")
			}
		})
	}
}

// TestYieldingCallOfDestroyedStream lets a goroutine wait for the worker thread, and
// destroys the stream before the worker thread gives the result.
func TestYieldingCallOfDestroyedStream(t *testing.T) {
	type result struct {
		value string
		ok    bool
	}
	cases := []struct {
		name string
		call func(r *httpRequest, key string) result
		// Envoy copies the other keys before its C function returns.
		keepsKey bool
		want     result
	}{
		// The panic is the same as for a stream that ended before the call.
		{"property", func(r *httpRequest, key string) (res result) {
			defer func() {
				if e := recover(); e != nil {
					res = result{fmt.Sprint("panic: ", e), false}
				}
			}()
			v, err := r.GetProperty(key)
			return result{v, err == nil}
		}, true, result{"panic: " + errFilterDestroyed, false}},
		{"secret", func(r *httpRequest, key string) result {
			v, ok := r.GetGenericSecret(key)
			return result{v, ok}
		}, false, result{"", false}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called := make(chan struct{})
			t.Cleanup(func() { stubHook = nil })
			stubHook = func() int { close(called); return stubYield }

			var freed, keyFreed atomic.Bool
			r := newRequestWithFinalizer(&freed)
			got := make(chan result)
			go func() {
				key := new([64]byte)
				runtime.SetFinalizer(key, func(*[64]byte) { keyFreed.Store(true) })
				got <- tc.call(r, unsafe.String(&key[0], len(key)))
			}()
			<-called
			time.Sleep(10 * time.Millisecond) // The goroutine now waits. If not, the test only sees less.
			collectGarbage()
			if tc.keepsKey && keyFreed.Load() {
				t.Error("key freed before the worker thread read it")
			}
			r.resumeWaitCallback()
			if g := <-got; g != tc.want {
				t.Errorf("result = %+v, want %+v", g, tc.want)
			}
			collectGarbage()
			if !keyFreed.Load() {
				t.Error("key not freed after the call, so this test proves nothing")
			}
		})
	}
}

// TestEachCCallKeepsItsObject finds a C call that the table above does not have.
func TestEachCCallKeepsItsObject(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "capi_impl.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	// ownerOf gives x for the argument unsafe.Pointer(x.field).
	ownerOf := func(arg ast.Expr) string {
		if conv, ok := arg.(*ast.CallExpr); ok && len(conv.Args) == 1 {
			if sel, ok := conv.Args[0].(*ast.SelectorExpr); ok {
				if x, ok := sel.X.(*ast.Ident); ok {
					return x.Name
				}
			}
		}
		return ""
	}
	checked := 0
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name == "HttpFinalize" { // It is the finalizer.
			continue
		}
		owner, kept := "", map[string]bool{}
		ast.Inspect(fn, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch x := sel.X.(type) {
			case *ast.Ident:
				if x.Name == "C" && strings.HasPrefix(sel.Sel.Name, "envoyGo") {
					owner = ownerOf(call.Args[0])
				}
				if x.Name == "runtime" && sel.Sel.Name == "KeepAlive" {
					if arg, ok := call.Args[0].(*ast.Ident); ok {
						kept[arg.Name] = true
					}
				}
			case *ast.SelectorExpr: // defer req.mutex.Unlock()
				if id, ok := x.X.(*ast.Ident); ok && sel.Sel.Name == "Unlock" {
					kept[id.Name] = true
				}
			}
			return true
		})
		if owner == "" {
			continue
		}
		checked++
		if !kept[owner] {
			t.Errorf("%s does not keep %s alive during its C call", fn.Name.Name, owner)
		}
	}
	if checked < 29 {
		t.Errorf("%d C calls found, want 29 or more", checked)
	}
}

//go:build envoystub

// No-op definitions for every Envoy C callback the http package calls.
//
// A plugin .so is dlopen()ed by Envoy, which supplies these symbols; a test
// binary has no Envoy to link against, so `go test` would fail to link (or
// link and then segfault through a null PLT entry on darwin's
// -undefined,dynamic_lookup). Building the tests with -tags envoystub
// satisfies the linker with stubs that do nothing.
//
// The tag is opt-IN on purpose. Production builds pass no tag at all, so a
// stub can never be accidentally linked into a shipping .so and silently
// shadow the real Envoy callbacks. `make check-example` asserts both
// directions.
//
// The signatures below must match api/api.h exactly. cgo concatenates the
// preambles of every file in the package into _cgo_export.c, so api.h's
// declarations and the definitions generated from these //export directives
// land in the same translation unit; any mismatch is a "conflicting types"
// compile error rather than a silent ABI break. (This is why the same stub
// works with bare no-argument functions when it lives in a plugin's own
// package main, which never includes api.h.)

package http

/*
#include <stdlib.h>
#include <stdint.h>

#include "api.h"
*/
import "C"

import (
	"sync/atomic"
	"unsafe"

	"github.com/apoxy-dev/envoy-go-sdk/api"
)

// stubErrorLogs counts the messages at level error or higher.
var stubErrorLogs atomic.Int64

// stubHook, if it is set, runs in each stub that returns a status, and gives the status.
var stubHook func() int

// stubYield is the status for "the worker thread gives the result later".
const stubYield = int(C.CAPIYield)

func stubStatus() C.CAPIStatus {
	if stubHook == nil {
		return C.CAPIOK
	}
	return C.CAPIStatus(stubHook())
}

/* Decode/encode phase: pointer to processState. */

//export envoyGoFilterHttpContinue
func envoyGoFilterHttpContinue(s unsafe.Pointer, status C.int) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpSendLocalReply
func envoyGoFilterHttpSendLocalReply(s unsafe.Pointer, responseCode C.int, bodyTextData unsafe.Pointer,
	bodyTextLen C.int, headers unsafe.Pointer, headersNum C.int, grpcStatus C.longlong,
	detailsData unsafe.Pointer, detailsLen C.int) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpSendPanicReply
func envoyGoFilterHttpSendPanicReply(s unsafe.Pointer, detailsData unsafe.Pointer, detailsLen C.int) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpAddData
func envoyGoFilterHttpAddData(s unsafe.Pointer, data unsafe.Pointer, dataLen C.int, isStreaming C.bool) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpInjectData
func envoyGoFilterHttpInjectData(s unsafe.Pointer, data unsafe.Pointer, dataLen C.int) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpGetHeader
func envoyGoFilterHttpGetHeader(s unsafe.Pointer, keyData unsafe.Pointer, keyLen C.int,
	valueData *C.uint64_t, valueLen *C.int) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpCopyHeaders
func envoyGoFilterHttpCopyHeaders(s unsafe.Pointer, strs unsafe.Pointer, buf unsafe.Pointer) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpSetHeaderHelper
func envoyGoFilterHttpSetHeaderHelper(s unsafe.Pointer, keyData unsafe.Pointer, keyLen C.int,
	valueData unsafe.Pointer, valueLen C.int, action C.headerAction) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpRemoveHeader
func envoyGoFilterHttpRemoveHeader(s unsafe.Pointer, keyData unsafe.Pointer, keyLen C.int) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpGetBuffer
func envoyGoFilterHttpGetBuffer(s unsafe.Pointer, buffer C.uint64_t, value unsafe.Pointer) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpDrainBuffer
func envoyGoFilterHttpDrainBuffer(s unsafe.Pointer, buffer C.uint64_t, length C.uint64_t) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpSetBufferHelper
func envoyGoFilterHttpSetBufferHelper(s unsafe.Pointer, buffer C.uint64_t, data unsafe.Pointer,
	length C.int, action C.bufferAction) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpCopyTrailers
func envoyGoFilterHttpCopyTrailers(s unsafe.Pointer, strs unsafe.Pointer, buf unsafe.Pointer) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpSetTrailer
func envoyGoFilterHttpSetTrailer(s unsafe.Pointer, keyData unsafe.Pointer, keyLen C.int,
	value unsafe.Pointer, valueLen C.int, action C.headerAction) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpRemoveTrailer
func envoyGoFilterHttpRemoveTrailer(s unsafe.Pointer, keyData unsafe.Pointer, keyLen C.int) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpSetUpstreamOverrideHost
func envoyGoFilterHttpSetUpstreamOverrideHost(s unsafe.Pointer, hostData unsafe.Pointer,
	hostLen C.int, strict C.bool) C.CAPIStatus {
	return stubStatus()
}

/* Request scoped, phase independent: pointer to httpRequest. */

//export envoyGoFilterHttpClearRouteCache
func envoyGoFilterHttpClearRouteCache(r unsafe.Pointer, refresh C.bool) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpGetStringValue
func envoyGoFilterHttpGetStringValue(r unsafe.Pointer, id C.int, valueData *C.uint64_t, valueLen *C.int) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpGetIntegerValue
func envoyGoFilterHttpGetIntegerValue(r unsafe.Pointer, id C.int, value *C.uint64_t) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpGetDynamicMetadata
func envoyGoFilterHttpGetDynamicMetadata(r unsafe.Pointer, nameData unsafe.Pointer, nameLen C.int,
	valueData *C.uint64_t, valueLen *C.int) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpSetDynamicMetadata
func envoyGoFilterHttpSetDynamicMetadata(r unsafe.Pointer, nameData unsafe.Pointer, nameLen C.int,
	keyData unsafe.Pointer, keyLen C.int, bufData unsafe.Pointer, bufLen C.int) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpFinalize
func envoyGoFilterHttpFinalize(r unsafe.Pointer, reason C.int) {
}

//export envoyGoFilterHttpSetStringFilterState
func envoyGoFilterHttpSetStringFilterState(r unsafe.Pointer, keyData unsafe.Pointer, keyLen C.int,
	valueData unsafe.Pointer, valueLen C.int, stateType C.int, lifeSpan C.int,
	streamSharing C.int) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpGetStringFilterState
func envoyGoFilterHttpGetStringFilterState(r unsafe.Pointer, keyData unsafe.Pointer, keyLen C.int,
	valueData *C.uint64_t, valueLen *C.int) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpGetStringProperty
func envoyGoFilterHttpGetStringProperty(r unsafe.Pointer, keyData unsafe.Pointer, keyLen C.int,
	valueData *C.uint64_t, valueLen *C.int, rc *C.int) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpGetStringSecret
func envoyGoFilterHttpGetStringSecret(r unsafe.Pointer, keyData unsafe.Pointer, keyLen C.int,
	valueData *C.uint64_t, valueLen *C.int) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpSetDrainConnectionUponCompletion
func envoyGoFilterHttpSetDrainConnectionUponCompletion(r unsafe.Pointer) C.CAPIStatus {
	return stubStatus()
}

/* Request independent. */

//export envoyGoFilterLog
func envoyGoFilterLog(level C.uint32_t, messageData unsafe.Pointer, messageLen C.int) {
	if api.LogType(level) >= api.Error {
		stubErrorLogs.Add(1)
	}
}

//export envoyGoFilterLogLevel
func envoyGoFilterLogLevel() C.uint32_t {
	return 0
}

/* Config scoped: pointer to httpConfig. */

//export envoyGoConfigHttpFinalize
func envoyGoConfigHttpFinalize(c unsafe.Pointer) {
}

//export envoyGoFilterHttpDefineMetric
func envoyGoFilterHttpDefineMetric(c unsafe.Pointer, metricType C.uint32_t, nameData unsafe.Pointer,
	nameLen C.int, metricID *C.uint32_t) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpIncrementMetric
func envoyGoFilterHttpIncrementMetric(c unsafe.Pointer, metricID C.uint32_t, offset C.int64_t) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpGetMetric
func envoyGoFilterHttpGetMetric(c unsafe.Pointer, metricID C.uint32_t, value *C.uint64_t) C.CAPIStatus {
	return stubStatus()
}

//export envoyGoFilterHttpRecordMetric
func envoyGoFilterHttpRecordMetric(c unsafe.Pointer, metricID C.uint32_t, value C.uint64_t) C.CAPIStatus {
	return stubStatus()
}

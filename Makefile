SHELL := /usr/bin/env bash

# c-shared produces a .so on linux and a .dylib on darwin. Envoy only ever
# loads the .so; the darwin build is a smoke test that the SDK compiles and
# links, which is what a laptop can check.
UNAME_S := $(shell uname -s)
ifeq ($(UNAME_S),Darwin)
LIB_EXT := dylib
else
LIB_EXT := so
endif

EXAMPLE_LIB      := example/libexample.$(LIB_EXT)
EXAMPLE_STUB_LIB := example/libexample-envoystub.$(LIB_EXT)

.PHONY: all test build-example check-example clean

all: test build-example check-example

# vet runs with -unsafeptr=false: the upstream C-ABI code round-trips C
# pointers through uintptr (unsafe.String((*byte)(unsafe.Pointer(uintptr(
# valueData))), ...)), which is exactly what the unsafeptr check exists to
# flag. Patching vendored upstream code to please vet is not worth it.
#
# Tests need -tags envoystub, otherwise the Envoy callbacks the http package
# calls are unresolved and the test binary dies on a null PC.
test:
	go vet -unsafeptr=false -tags envoystub ./...
	go test -race -tags envoystub ./...

# No build tag, on purpose: a shipping plugin must not contain the stubs.
build-example:
	cd example && go build -buildmode=c-shared -o $(notdir $(EXAMPLE_LIB)) .
	cd example && go build -tags envoystub -buildmode=c-shared -o $(notdir $(EXAMPLE_STUB_LIB)) .

# Replaces the per-Dockerfile nm guard: assert the stubs are absent from a
# plugin build and present in a tagged one.
check-example: build-example
	scripts/check-symbols.sh $(EXAMPLE_LIB) undefined
	scripts/check-symbols.sh $(EXAMPLE_STUB_LIB) defined

clean:
	rm -f example/libexample*.so example/libexample*.dylib example/libexample*.h

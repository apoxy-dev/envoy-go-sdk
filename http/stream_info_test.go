//go:build envoystub

package http

import (
	"reflect"
	"testing"
	"unsafe"

	"github.com/apoxy-dev/envoy-go-sdk/api"
)

// valueCAPI answers the value calls by id and counts the drain calls.
type valueCAPI struct {
	api.HttpCAPI

	integers map[int]uint64
	strings  map[int]string
	drained  int
}

func (c *valueCAPI) HttpGetIntegerValue(_ unsafe.Pointer, id int) (uint64, bool) {
	v, ok := c.integers[id]
	return v, ok
}

func (c *valueCAPI) HttpGetStringValue(_ unsafe.Pointer, id int) (string, bool) {
	v, ok := c.strings[id]
	return v, ok
}

func (c *valueCAPI) HttpSetDrainConnectionUponCompletion(unsafe.Pointer) { c.drained++ }

func TestStreamInfoOfEnvoy140(t *testing.T) {
	prev := cAPI
	t.Cleanup(func() { SetHttpCAPI(prev) })
	c := &valueCAPI{integers: map[int]uint64{ValueSslConnectionExists: 0}}
	SetHttpCAPI(c)

	info := &streamInfo{request: &httpRequest{}}
	info.DrainConnectionUponCompletion()
	if c.drained != 1 {
		t.Errorf("drain calls = %d, want 1", c.drained)
	}
	if ssl := info.DownstreamSslConnection(); ssl != nil {
		t.Errorf("connection without TLS returned %v, want nil", ssl)
	}

	// The ids are those of "enum class EnvoyValue" in Envoy.
	c.integers = map[int]uint64{100: 1, 101: 1, 103: 0x1301}
	c.strings = map[int]string{111: "TLSv1.3", 116: "spiffe://a\x00spiffe://b"}
	ssl := info.DownstreamSslConnection()
	if ssl == nil {
		t.Fatal("connection with TLS returned nil")
	}
	if !ssl.PeerCertificatePresented() || ssl.PeerCertificateValidated() {
		t.Error("want a peer certificate that is presented and not validated")
	}
	if id, ok := ssl.CiphersuiteId(); id != 0x1301 || !ok {
		t.Errorf("cipher suite = %#x, %v", id, ok)
	}
	if v := ssl.TlsVersion(); v != "TLSv1.3" {
		t.Errorf("TLS version = %q", v)
	}
	if got, want := ssl.UriSanPeerCertificate(), []string{"spiffe://a", "spiffe://b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("URI SANs = %q, want %q", got, want)
	}
	if got := ssl.DnsSansPeerCertificate(); got != nil {
		t.Errorf("DNS SANs = %q, want nil", got)
	}
}

// TestDrainThroughStubbedCAPI makes sure that the new C function links.
func TestDrainThroughStubbedCAPI(t *testing.T) {
	(&streamInfo{request: &httpRequest{}}).DrainConnectionUponCompletion()
}

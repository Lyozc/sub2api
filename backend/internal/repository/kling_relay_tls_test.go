package repository

import (
	"context"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestKlingPrivateRelayTLS(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.TLS == nil {
			t.Error("expected HTTPS model request")
		}
		w.WriteHeader(204)
	}))
	defer server.Close()
	// The standard httptest leaf includes two IPs. Explicitly verify that
	// ambiguous certificates cannot enable the IP-based redirect.
	_, err := parseKlingRelayTLS(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	require.Error(t, err)
	roots := server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	relay := &klingRelayTLS{host: "127.0.0.1", roots: roots}
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != "127.0.0.1:8443" {
			t.Error("unexpected dial")
		}
		return new(net.Dialer).DialContext(ctx, network, server.Listener.Addr().String())
	}}}
	req, _ := http.NewRequest("GET", "http://127.0.0.1:8020/v1/models", nil)
	secured, target, err := relay.upgrade(client, req)
	require.NoError(t, err)
	require.Equal(t, "https://127.0.0.1:8443/v1/models", target.URL.String())
	require.Equal(t, "http", req.URL.Scheme)
	resp, err := secured.Do(target)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, 204, resp.StatusCode)
	require.Nil(t, client.Transport.(*http.Transport).TLSClientConfig)
}

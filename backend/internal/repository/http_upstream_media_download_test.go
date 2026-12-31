package repository

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestHTTPUpstreamMediaDownloadWaitsPastResponseHeaderTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(1500 * time.Millisecond):
			w.WriteHeader(http.StatusOK)
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(server.Close)
	cfg := &config.Config{}
	cfg.Gateway.ResponseHeaderTimeout = 1
	upstream := NewHTTPUpstream(cfg)
	get := func(profile service.HTTPUpstreamProfile) (*http.Response, error) {
		req, err := http.NewRequestWithContext(service.WithHTTPUpstreamProfile(t.Context(), profile), http.MethodGet, server.URL, nil)
		require.NoError(t, err)
		return upstream.Do(req, "", 1, 1)
	}

	_, err := get(service.HTTPUpstreamProfileDefault)
	require.Error(t, err, "other requests keep the configured header timeout")
	// A relay download may assemble the file before its first byte; the
	// caller's context bounds that wait instead.
	resp, err := get(service.HTTPUpstreamProfileMediaDownload)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.NoError(t, resp.Body.Close())

	// Separate clients, so alternating profiles never rebuild each other.
	s, ok := upstream.(*httpUpstreamService)
	require.True(t, ok)
	s.mu.RLock()
	defer s.mu.RUnlock()
	require.Len(t, s.clients, 2)
}

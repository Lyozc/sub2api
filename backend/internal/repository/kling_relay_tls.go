package repository

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// Optional, deployment-local trust anchor for a single private relay. The leaf's
// sole IP SAN identifies the existing :8020 origin. No other client trusts it.
type klingRelayTLS struct {
	host  string
	roots *x509.CertPool
}

func parseKlingRelayTLS(raw []byte) (*klingRelayTLS, error) {
	block, _ := pem.Decode(raw)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, errors.New("invalid Kling relay certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil || cert.IsCA || len(cert.IPAddresses) != 1 {
		return nil, errors.New("Kling relay requires an end-entity certificate with one IP address")
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return &klingRelayTLS{host: cert.IPAddresses[0].String(), roots: pool}, nil
}

var localKlingRelay = sync.OnceValues(func() (*klingRelayTLS, error) {
	binary, err := os.Executable()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(binary), "resources", "kling-relay.crt"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parseKlingRelayTLS(raw)
})

func (relay *klingRelayTLS) upgrade(client *http.Client, req *http.Request) (*http.Client, *http.Request, error) {
	if relay == nil || req.URL.Scheme != "http" || req.URL.Host != net.JoinHostPort(relay.host, "8020") {
		return client, req, nil
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport.DialTLSContext != nil || transport.DialTLS != nil {
		return nil, nil, errors.New("Kling relay transport cannot enforce TLS")
	}
	secured := transport.Clone()
	secured.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: relay.roots}
	secured.DisableKeepAlives = true
	clone := *client
	clone.Transport = secured
	clone.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	target := req.Clone(req.Context())
	target.URL.Scheme = "https"
	target.URL.Host = net.JoinHostPort(relay.host, "8443")
	target.Host = target.URL.Host
	return &clone, target, nil
}

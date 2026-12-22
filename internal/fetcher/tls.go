package fetcher

import "crypto/tls"

// BuildTLSConfig returns the TLS profile used by the fetcher transport.
// TLS 1.2 is the floor; ALPN advertises HTTP/2 first, then HTTP/1.1.
func BuildTLSConfig() *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		CurvePreferences: []tls.CurveID{
			tls.X25519,
			tls.CurveP256,
			tls.CurveP384,
		},
		NextProtos: []string{"h2", "http/1.1"},
	}
}

package services

import (
	"strings"
	"testing"
)

// prd.connectSrc entra em connect-src; sem ele, a CSP fica como antes.
func TestBuildCSPConnectSrc(t *testing.T) {
	p := buildCSP(cspInput{connectSrc: []string{" https://api.murkio.com ", ""}})
	if !strings.Contains(p, "connect-src https://api.murkio.com") {
		t.Fatalf("connect-src ausente: %s", p)
	}

	plain := buildCSP(cspInput{})
	if strings.Contains(plain, "connect-src") {
		t.Fatalf("sem connectSrc não deveria haver connect-src: %s", plain)
	}
}

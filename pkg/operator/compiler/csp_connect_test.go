package compiler

import (
	"strings"
	"testing"
)

func TestBuildCSPConnectSrc(t *testing.T) {
	p := buildCSP(cspInput{connectSrc: []string{" https://api.murkio.com ", ""}})
	if !strings.Contains(p, "connect-src https://api.murkio.com") {
		t.Fatalf("connect-src missing: %s", p)
	}

	plain := buildCSP(cspInput{})
	if strings.Contains(plain, "connect-src") {
		t.Fatalf("without connectSrc there should be no connect-src: %s", plain)
	}
}

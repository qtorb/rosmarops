//go:build windows || linux

package localscan

import "testing"

func TestCorporateSuffix(t *testing.T) {
	for s, want := range map[string]bool{
		"": false, "lan": false, "home": false, "fritz.box": false, "home.arpa": false,
		"localdomain.": false, "LAN": false,
		"corp.example.com": true, "ad.contoso.local": true, "x.fritz.box": true, "example.org": true,
	} {
		if got := corporateSuffix(s); got != want {
			t.Errorf("corporateSuffix(%q) = %v", s, got)
		}
	}
}

package requestmeta

import (
	"net/netip"
	"testing"
)

func TestNetwork(t *testing.T) {
	for address, want := range map[string]string{
		"203.0.113.9":          "203.0.113.9",
		"::ffff:203.0.113.9":   "203.0.113.9",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::/64",
		"2001:db8:1:2::1":      "2001:db8:1:2::/64",
		"2001:db8:1:3::1":      "2001:db8:1:3::/64",
		"fe80::1%en0":          "fe80::/64",
	} {
		if got := (Meta{IP: netip.MustParseAddr(address)}).Network(); got != want {
			t.Errorf("%s = %s, want %s", address, got, want)
		}
	}
	if (Meta{}).Network() == "" {
		t.Error("an unknown address is limited too")
	}
}

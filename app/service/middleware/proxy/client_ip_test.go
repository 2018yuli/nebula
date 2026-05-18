package proxy

import "testing"

func TestNormalizeForwardedIP(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "plain ipv4", raw: "192.168.10.10", want: "192.168.10.10"},
		{name: "plain ipv6", raw: "2001:db8::1", want: "2001:db8::1"},
		{name: "x-forwarded-for chain", raw: "192.168.10.10, 10.0.0.1", want: "192.168.10.10"},
		{name: "host port ipv4", raw: "192.168.10.10:8080", want: "192.168.10.10"},
		{name: "host port ipv6", raw: "[2001:db8::1]:443", want: "2001:db8::1"},
		{name: "trim spaces", raw: "  192.168.10.10  ", want: "192.168.10.10"},
		{name: "invalid value", raw: "unknown", want: ""},
		{name: "empty", raw: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeForwardedIP(tt.raw); got != tt.want {
				t.Fatalf("normalizeForwardedIP(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestForwardedClientIPNilRequest(t *testing.T) {
	if got := forwardedClientIP(nil); got != "" {
		t.Fatalf("forwardedClientIP(nil) = %q, want empty", got)
	}
}

package collector

import (
	"fmt"
	"testing"
)

func TestAddresses(t *testing.T) {
	for _, tt := range []struct {
		in   []string
		port uint16
		want string
	}{
		{[]string{":443"}, 0, "[*:443]"},
		{[]string{"443", "[::]:443", "*:443"}, 80, "[*:443 :::443]"},
		{[]string{"10.8.0.1", "[::1]"}, 80, "[10.8.0.1:80 ::1:80]"},
		{[]string{"10.8.0.1"}, 0, "[]"},
		{[]string{"10.8.0.1:443", "example.com:443"}, 0, "[]"},
		{[]string{"10.8.0.1:443", ""}, 0, "[]"},
		{[]string{"10.8.0.1:443", ":8000-8010"}, 0, "[]"},
		{[]string{"10.8.0.1:443", "unix:/run/x.sock"}, 80, "[]"},
		{[]string{"10.8.0.1:443", ":443/udp"}, 0, "[]"},
		{[]string{":::443"}, 0, "[:::443]"},
		{nil, 80, "[]"},
	} {
		var got []string
		for _, e := range Addresses(tt.in, tt.port) {
			got = append(got, fmt.Sprintf("%s:%d", e.Host, e.Port))
		}
		if fmt.Sprint(got) != tt.want {
			t.Errorf("%q: got %v, want %s", tt.in, got, tt.want)
		}
	}
	many := make([]string, 100)
	for i := range many {
		many[i] = fmt.Sprintf("10.0.0.1:%d", i+1)
	}
	if Addresses(many, 0) != nil {
		t.Error("too many addresses are kept")
	}
}

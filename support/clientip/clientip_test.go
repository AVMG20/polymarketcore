package clientip

import (
	"net/http/httptest"
	"testing"
)

func TestOfPrefersCloudflareThenTheFirstForwardedEntryThenThePeer(t *testing.T) {
	cases := []struct {
		cf, xff, remote, want string
	}{
		{"203.0.113.7", "198.51.100.1, 172.68.0.1", "10.0.0.2:1234", "203.0.113.7"},
		{"", "198.51.100.1, 172.68.0.1", "10.0.0.2:1234", "198.51.100.1"},
		{"", " 2001:db8::1 , 172.68.0.1", "10.0.0.2:1234", "2001:db8::1"},
		{"not-an-ip", "garbage, 172.68.0.1", "10.0.0.2:1234", "10.0.0.2"},
		{"", "", "[::ffff:192.0.2.9]:80", "192.0.2.9"},
		{"", "", "pipe", ""},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.cf != "" {
			r.Header.Set("CF-Connecting-IP", c.cf)
		}
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := Of(r); got != c.want {
			t.Errorf("Of(cf=%q xff=%q remote=%q) = %q, want %q", c.cf, c.xff, c.remote, got, c.want)
		}
	}
}

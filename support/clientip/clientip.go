// Package clientip finds the visitor's address behind Cloudflare and
// bitploy's proxy. The framework's trusted-proxy rule takes the right-most
// X-Forwarded-For entry, which there is a Cloudflare edge address shared by
// many visitors, so per-visitor limits key on this instead.
package clientip

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// Of is CF-Connecting-IP when set, else the left-most X-Forwarded-For entry,
// else the peer address; "" when none of them is an IP address.
func Of(r *http.Request) string {
	if ip, ok := parse(r.Header.Get("CF-Connecting-IP")); ok {
		return ip
	}
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		first, _, _ := strings.Cut(forwarded, ",")
		if ip, ok := parse(first); ok {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip, ok := parse(host); ok {
		return ip
	}

	return ""
}

func parse(s string) (string, bool) {
	addr, err := netip.ParseAddr(strings.Trim(strings.TrimSpace(s), "[]"))
	if err != nil {
		return "", false
	}

	return addr.Unmap().String(), true
}

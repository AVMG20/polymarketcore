// Package whatwg parses absolute URLs the way browsers and JavaScript's URL
// class do (the WHATWG URL standard), for the parts the hub relies on:
// lowercased hosts, default ports dropped, dot segments resolved and paths,
// queries and fragments percent-encoded. App URLs, return URLs and image URLs
// were normalised with `new URL()` before, and stored values must not change.
package whatwg

import (
	"errors"
	"strconv"
	"strings"

	"golang.org/x/net/idna"
)

// ErrInvalid is any input `new URL()` would throw on.
var ErrInvalid = errors.New("invalid URL")

// URL is a parsed absolute URL.
type URL struct {
	Scheme   string // without the colon, lowercase
	Username string
	Password string
	Host     string // lowercase, without the port
	Port     string // empty for the scheme's default port
	Path     string
	Query    string // without "?"; HasQuery tells "?" from nothing
	HasQuery bool
	Fragment string
	HasHash  bool
	special  bool
	opaque   string
}

var defaultPorts = map[string]string{"http": "80", "https": "443", "ws": "80", "wss": "443", "ftp": "21"}

// Parse parses raw as `new URL(raw)` does.
func Parse(raw string) (*URL, error) {
	raw = strings.TrimFunc(raw, func(r rune) bool { return r <= 0x20 })
	raw = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}

		return r
	}, raw)

	colon := strings.IndexByte(raw, ':')
	if colon <= 0 || !validScheme(raw[:colon]) {
		return nil, ErrInvalid
	}
	u := &URL{Scheme: strings.ToLower(raw[:colon])}
	rest := raw[colon+1:]
	_, u.special = defaultPorts[u.Scheme]
	if u.special && u.Scheme != "file" {
		return u, u.parseSpecial(rest)
	}
	if !strings.HasPrefix(rest, "//") {
		u.opaque = rest

		return u, nil
	}

	return u, u.parseSpecial(rest)
}

func validScheme(s string) bool {
	for i, c := range s {
		alpha := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if i == 0 && !alpha || !alpha && !(c >= '0' && c <= '9') && c != '+' && c != '-' && c != '.' {
			return false
		}
	}

	return true
}

func (u *URL) parseSpecial(rest string) error {
	rest = strings.TrimLeft(rest, `/\`)
	end := strings.IndexAny(rest, `/\?#`)
	if !u.special {
		end = strings.IndexAny(rest, `/?#`)
	}
	authority, tail := rest, ""
	if end >= 0 {
		authority, tail = rest[:end], rest[end:]
	}
	if at := strings.LastIndexByte(authority, '@'); at >= 0 {
		user, pass, _ := strings.Cut(authority[:at], ":")
		u.Username, u.Password = encode(user, userinfoSet), encode(pass, userinfoSet)
		authority = authority[at+1:]
	}
	host, port := authority, ""
	if i := strings.LastIndexByte(authority, ':'); i >= 0 && !strings.HasSuffix(authority, "]") {
		host, port = authority[:i], authority[i+1:]
	}
	if host == "" && u.special {
		return ErrInvalid
	}
	normalized, err := parseHost(host)
	if err != nil {
		return err
	}
	u.Host = normalized
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n > 65535 || strings.TrimLeft(port, "0123456789") != "" {
			return ErrInvalid
		}
		port = strconv.Itoa(n)
		if defaultPorts[u.Scheme] == port {
			port = ""
		}
	}
	u.Port = port

	if i := strings.IndexByte(tail, '#'); i >= 0 {
		u.Fragment, u.HasHash = encode(tail[i+1:], fragmentSet), true
		tail = tail[:i]
	}
	if i := strings.IndexByte(tail, '?'); i >= 0 {
		set := querySet
		if u.special {
			set = specialQuerySet
		}
		u.Query, u.HasQuery = encode(tail[i+1:], set), true
		tail = tail[:i]
	}
	u.Path = normalizePath(tail, u.special)

	return nil
}

func parseHost(host string) (string, error) {
	if strings.HasPrefix(host, "[") {
		if !strings.HasSuffix(host, "]") {
			return "", ErrInvalid
		}

		return strings.ToLower(host), nil
	}
	decoded, err := percentDecode(host)
	if err != nil {
		return "", ErrInvalid
	}
	ascii, err := idna.Lookup.ToASCII(decoded)
	if err != nil {
		ascii = strings.ToLower(decoded)
		for _, c := range ascii {
			if c > 0x7e {
				return "", ErrInvalid
			}
		}
	}
	if strings.ContainsAny(ascii, " #%/:<>?@[\\]^|\x00\t\n\r") {
		return "", ErrInvalid
	}

	return strings.ToLower(ascii), nil
}

func percentDecode(s string) (string, error) {
	if !strings.Contains(s, "%") {
		return s, nil
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]) {
			n, _ := strconv.ParseUint(s[i+1:i+3], 16, 8)
			b.WriteByte(byte(n))
			i += 2

			continue
		}
		b.WriteByte(s[i])
	}

	return b.String(), nil
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func normalizePath(path string, special bool) string {
	if special {
		path = strings.ReplaceAll(path, `\`, "/")
	}
	if path == "" {
		if special {
			return "/"
		}

		return ""
	}
	segments := strings.Split(strings.TrimPrefix(path, "/"), "/")
	out := []string{}
	for i, seg := range segments {
		last := i == len(segments)-1
		switch strings.ToLower(seg) {
		case ".", "%2e":
			if last {
				out = append(out, "")
			}
		case "..", ".%2e", "%2e.", "%2e%2e":
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
			if last {
				out = append(out, "")
			}
		default:
			out = append(out, encode(seg, pathSet))
		}
	}

	return "/" + strings.Join(out, "/")
}

type encodeSet func(c byte) bool

func c0(c byte) bool { return c < 0x20 || c > 0x7e }

var (
	fragmentSet     encodeSet = func(c byte) bool { return c0(c) || strings.IndexByte(" \"<>`", c) >= 0 }
	querySet        encodeSet = func(c byte) bool { return c0(c) || strings.IndexByte(" \"#<>", c) >= 0 }
	specialQuerySet encodeSet = func(c byte) bool { return querySet(c) || c == '\'' }
	pathSet         encodeSet = func(c byte) bool { return querySet(c) || strings.IndexByte("?^`{}", c) >= 0 }
	userinfoSet     encodeSet = func(c byte) bool { return pathSet(c) || strings.IndexByte("/:;=@[\\]|", c) >= 0 }
)

func encode(s string, set encodeSet) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if set(c) {
			b.WriteString("%" + strings.ToUpper(strconv.FormatUint(uint64(c), 16)))

			continue
		}
		b.WriteByte(c)
	}

	return b.String()
}

// Protocol is "https:" as URL.protocol gives it.
func (u *URL) Protocol() string { return u.Scheme + ":" }

// HostPort is URL.host: the host and a non-default port.
func (u *URL) HostPort() string {
	if u.Port == "" {
		return u.Host
	}

	return u.Host + ":" + u.Port
}

// Origin is URL.origin for http(s).
func (u *URL) Origin() string {
	if !u.special {
		return "null"
	}

	return u.Scheme + "://" + u.HostPort()
}

// Search is URL.search: "" or "?…" (a lone "?" gives "").
func (u *URL) Search() string {
	if !u.HasQuery || u.Query == "" {
		return ""
	}

	return "?" + u.Query
}

// Hash is URL.hash: "" or "#…".
func (u *URL) Hash() string {
	if !u.HasHash || u.Fragment == "" {
		return ""
	}

	return "#" + u.Fragment
}

// Href is URL.href.
func (u *URL) Href() string {
	if u.opaque != "" || (!u.special && u.Host == "" && u.Path == "") {
		return u.Scheme + ":" + u.opaque
	}
	var b strings.Builder
	b.WriteString(u.Scheme + "://")
	if u.Username != "" || u.Password != "" {
		b.WriteString(u.Username)
		if u.Password != "" {
			b.WriteString(":" + u.Password)
		}
		b.WriteString("@")
	}
	b.WriteString(u.HostPort())
	b.WriteString(u.Path)
	if u.HasQuery {
		b.WriteString("?" + u.Query)
	}
	if u.HasHash {
		b.WriteString("#" + u.Fragment)
	}

	return b.String()
}

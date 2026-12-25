// Package appurls validates an app's base URL, return URL prefixes, repo URL
// image and video URLs, and checks flow B return URLs against the prefixes. Errors
// say what to fix (the reader is often a coding agent), and URLs are
// normalised as the browser's URL class does.
package appurls

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"app/support/whatwg"
)

// Rules: production requires https, except for localhost.
type Rules struct {
	Production bool
}

var localHosts = []string{"localhost", "127.0.0.1", "[::1]"}

// IsLocalHost reports whether hostname is a loopback host.
func IsLocalHost(hostname string) bool {
	return slices.Contains(localHosts, hostname) || strings.HasSuffix(hostname, ".localhost")
}

var unsafeChars = regexp.MustCompile(`[\x00-\x1f\x7f\\\s]`)

func trimJS(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		switch r {
		case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
			return true
		}

		return r >= 0x2000 && r <= 0x200a
	})
}

func parse(raw any, field string, rules Rules, allowQuery bool, example string) (*whatwg.URL, string) {
	s, ok := raw.(string)
	if !ok || trimJS(s) == "" {
		return nil, field + " is required"
	}
	if len([]rune(s)) > 500 {
		return nil, field + " must be at most 500 characters"
	}
	if unsafeChars.MatchString(trimJS(s)) {
		return nil, field + " must not contain spaces, backslashes or control characters"
	}
	u, err := whatwg.Parse(trimJS(s))
	if err != nil {
		return nil, field + " must be an absolute URL like " + example
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, field + " must use http or https"
	}
	if u.Username != "" || u.Password != "" {
		return nil, field + " must not contain a username or password"
	}
	if u.Hash() != "" || (u.Search() != "" && !allowQuery) {
		return nil, field + " must not contain a query string or #fragment"
	}
	if rules.Production && u.Scheme == "http" && !IsLocalHost(u.Host) {
		return nil, field + " must use https (http is only allowed for localhost)"
	}

	return u, ""
}

const exampleGame = "https://mygame.example.com"

// BaseURL normalises a base URL: https://Game.Example.com/play/ → https://game.example.com/play.
func BaseURL(raw any, rules Rules, field string) (string, string) {
	u, problem := parse(raw, field, rules, false, exampleGame)
	if problem != "" {
		return "", problem
	}

	return u.Origin() + strings.TrimRight(u.Path, "/"), ""
}

// ReturnPrefix normalises a return URL prefix, which must share the base URL's origin.
func ReturnPrefix(raw any, baseURL string, rules Rules, field string) (string, string) {
	u, problem := parse(raw, field, rules, false, exampleGame)
	if problem != "" {
		return "", problem
	}
	base, err := whatwg.Parse(baseURL)
	if err != nil {
		return "", field + " must be an absolute URL like " + exampleGame
	}
	if u.Origin() != base.Origin() {
		return "", fmt.Sprintf("%s must share the app's baseUrl origin (%s)", field, base.Origin())
	}

	return u.Href(), ""
}

// AppURLs normalises a base URL and its prefixes together; prefixes default to <baseUrl>/.
func AppURLs(baseURL any, prefixes []string, rules Rules) (string, []string, string) {
	base, problem := BaseURL(baseURL, rules, "baseUrl")
	if problem != "" {
		return "", nil, problem
	}
	list := prefixes
	if len(list) == 0 {
		list = []string{base + "/"}
	}
	out := []string{}
	for i, p := range list {
		normalized, problem := ReturnPrefix(p, base, rules, fmt.Sprintf("returnUrlPrefixes[%d]", i))
		if problem != "" {
			return "", nil, problem
		}
		if !slices.Contains(out, normalized) {
			out = append(out, normalized)
		}
	}

	return base, out, ""
}

// RepoURL checks where an app's code lives: https only, a query is fine, a fragment is not.
func RepoURL(raw any, field string) (string, string) {
	const example = "https://github.com/me/my-game"
	u, problem := parse(raw, field, Rules{}, true, example)
	if problem != "" {
		return "", problem
	}
	if u.Scheme != "https" {
		return "", field + " must be an https URL like " + example
	}

	return u.Href(), ""
}

// ImageURL checks an icon, cover or avatar URL: https, or http on localhost only.
func ImageURL(raw any, field string) (string, string) {
	u, problem := parse(raw, field, Rules{}, true, exampleGame)
	if problem != "" {
		return "", problem
	}
	if u.Scheme == "http" && !IsLocalHost(u.Host) {
		return "", field + " must be an https URL (http is only allowed for localhost)"
	}

	return u.Href(), ""
}

var (
	youTubeID   = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	youTubePath = regexp.MustCompile(`^/(?:embed|shorts|live)/([^/]+)/?$`)
	videoFile   = regexp.MustCompile(`(?i)\.(mp4|webm)$`)
)

// VideoURL checks a trailer URL: a YouTube video, or an .mp4 or .webm file under the image rules.
// resources/js/shared/game-video.ts reads the same forms.
func VideoURL(raw any, field string) (string, string) {
	const example = "https://youtu.be/dQw4w9WgXcQ"
	u, problem := parse(raw, field, Rules{}, true, example)
	if problem != "" {
		return "", problem
	}
	if u.Scheme == "http" && !IsLocalHost(u.Host) {
		return "", field + " must be an https URL (http is only allowed for localhost)"
	}
	id, isYouTube := "", true
	switch strings.TrimPrefix(strings.TrimPrefix(u.Host, "www."), "m.") {
	case "youtu.be":
		id = strings.Trim(u.Path, "/")
	case "youtube.com", "youtube-nocookie.com":
		if m := youTubePath.FindStringSubmatch(u.Path); m != nil {
			id = m[1]
		} else if query, err := url.ParseQuery(u.Query); err == nil && u.Path == "/watch" {
			id = query.Get("v")
		}
	default:
		isYouTube = false
	}
	if isYouTube && !youTubeID.MatchString(id) {
		return "", field + " must link to one YouTube video, like " + example
	}
	if !isYouTube && !videoFile.MatchString(u.Path) {
		return "", field + " must be a YouTube link like " + example + " or an .mp4 or .webm URL"
	}

	return u.Href(), ""
}

var returnUnsafe = regexp.MustCompile(`[\x00-\x1f\x7f\\]`)

// ReturnURL checks a flow B return URL against an app's prefixes and returns
// it without its hash, or "" when it isn't allowed. Parsed URLs are compared,
// so http://localhost:3200.evil.com and http://localhost:3200@evil.com don't
// pass a prefix by sharing its first characters.
func ReturnURL(raw string, prefixes []string) string {
	if raw == "" || len([]rune(raw)) > 2000 || returnUnsafe.MatchString(raw) {
		return ""
	}
	u, err := whatwg.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Username != "" || u.Password != "" {
		return ""
	}
	for _, prefix := range prefixes {
		base, err := whatwg.Parse(prefix)
		if err != nil || base.Origin() != u.Origin() {
			continue
		}
		ok := u.Path == base.Path || strings.HasPrefix(u.Path, base.Path+"/")
		if strings.HasSuffix(base.Path, "/") {
			ok = strings.HasPrefix(u.Path, base.Path)
		}
		if !ok {
			continue
		}
		u.HasHash, u.Fragment = false, ""

		return u.Href()
	}

	return ""
}

// IsGithub reports whether a repo URL is on GitHub.
func IsGithub(raw string) bool {
	u, err := whatwg.Parse(raw)

	return err == nil && (u.Host == "github.com" || u.Host == "www.github.com")
}

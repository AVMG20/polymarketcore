package appurls

import (
	"slices"
	"strings"
	"testing"
)

// Ported from the Nuxt hub's test/app-urls.spec.ts and test/return-url.spec.ts.

var (
	dev  = Rules{Production: false}
	prod = Rules{Production: true}
)

func TestBaseURLs(t *testing.T) {
	ok := func(raw string, rules Rules, want string) {
		t.Helper()
		got, problem := BaseURL(raw, rules, "baseUrl")
		if problem != "" || (want != "" && got != want) {
			t.Errorf("BaseURL(%q) = %q, %q; want %q", raw, got, problem, want)
		}
	}
	bad := func(raw string, rules Rules, contains string) {
		t.Helper()
		got, problem := BaseURL(raw, rules, "baseUrl")
		if problem == "" || !strings.Contains(problem, contains) {
			t.Errorf("BaseURL(%q) = %q, %q; want a problem containing %q", raw, got, problem, contains)
		}
	}
	ok("https://Game.Example.com/play/", prod, "https://game.example.com/play")
	ok("http://localhost:3300/", prod, "http://localhost:3300")
	// https in production except on localhost.
	bad("http://game.example.com", prod, "https")
	ok("http://game.example.com", dev, "")
	ok("http://127.0.0.1:4000", prod, "")
	// Other schemes, credentials, queries and junk, with a field name.
	bad("ftp://x.com", dev, "baseUrl")
	bad("https://u:p@x.com", dev, "")
	bad("https://x.com/?a=1", dev, "")
	bad("not a url", dev, "")
	if _, problem := BaseURL("", dev, "baseUrl"); problem != "baseUrl is required" {
		t.Errorf("empty: %q", problem)
	}
}

func TestReturnPrefixesDefaultToTheBaseURLAndStayOnItsOrigin(t *testing.T) {
	base, prefixes, problem := AppURLs("https://x.com/game", nil, prod)
	if problem != "" || base != "https://x.com/game" || !slices.Equal(prefixes, []string{"https://x.com/game/"}) {
		t.Errorf("default: %q %v %q", base, prefixes, problem)
	}
	if _, _, problem := AppURLs("https://x.com", []string{"https://evil.com/"}, prod); problem != "returnUrlPrefixes[0] must share the app's baseUrl origin (https://x.com)" {
		t.Errorf("foreign origin: %q", problem)
	}
	if _, prefixes, problem := AppURLs("https://x.com", []string{"https://x.com", "https://x.com/"}, prod); problem != "" || !slices.Equal(prefixes, []string{"https://x.com/"}) {
		t.Errorf("dedupe: %v %q", prefixes, problem)
	}
}

func TestImageURLs(t *testing.T) {
	if _, problem := ImageURL("https://cdn.x.com/i.png?v=2", "cover"); problem != "" {
		t.Error(problem)
	}
	if _, problem := ImageURL("http://cdn.x.com/i.png", "cover"); !strings.Contains(problem, "https") {
		t.Errorf("http image: %q", problem)
	}
	if _, problem := ImageURL("http://localhost:3300/i.png", "icon"); problem != "" {
		t.Error(problem)
	}
	if _, problem := ImageURL("javascript:alert(1)", "icon"); problem == "" {
		t.Error("javascript: image accepted")
	}
}

func TestVideoURLs(t *testing.T) {
	for _, good := range []string{
		"https://youtu.be/cuH7JPnvHY0?t=7",
		"https://www.youtube.com/watch?v=cuH7JPnvHY0&t=7s",
		"https://m.youtube.com/watch?v=cuH7JPnvHY0",
		"https://www.youtube.com/shorts/cuH7JPnvHY0",
		"https://www.youtube-nocookie.com/embed/cuH7JPnvHY0",
		"https://cdn.x.com/trailer.mp4?v=2",
		"http://localhost:3300/trailer.webm",
	} {
		if got, problem := VideoURL(good, "video"); problem != "" || got != good {
			t.Errorf("%s: %q %q", good, got, problem)
		}
	}
	for bad, want := range map[string]string{
		"https://www.youtube.com/@avmg5388":    "one YouTube video",
		"https://youtu.be/short":               "one YouTube video",
		"https://youtube.com.evil.com/embed/x": "YouTube link",
		"https://vimeo.com/123":                "YouTube link",
		"http://cdn.x.com/trailer.mp4":         "https",
		"javascript:alert(1)":                  "http or https",
	} {
		if _, problem := VideoURL(bad, "video"); !strings.Contains(problem, want) {
			t.Errorf("%s: %q", bad, problem)
		}
	}
}

func TestRepoURLsAreHTTPSOnly(t *testing.T) {
	good := map[string]string{
		"https://github.com/me/my-game":                  "https://github.com/me/my-game",
		" https://GitLab.com/me/game/-/tree/main?ref=x ": "https://gitlab.com/me/game/-/tree/main?ref=x",
	}
	for in, want := range good {
		if got, problem := RepoURL(in, "repoUrl"); got != want || problem != "" {
			t.Errorf("RepoURL(%q) = %q, %q", in, got, problem)
		}
	}
	exact := map[string]string{
		"http://github.com/me/my-game": "repoUrl must be an https URL like https://github.com/me/my-game",
		"github.com/me/x":              "repoUrl must be an absolute URL like https://github.com/me/my-game",
	}
	for in, want := range exact {
		if _, problem := RepoURL(in, "repoUrl"); problem != want {
			t.Errorf("RepoURL(%q) problem %q, want %q", in, problem, want)
		}
	}
	for _, in := range []string{"http://localhost:3000/repo", "javascript:alert(1)", "git@github.com:me/my-game.git", "https://u:p@github.com/me/x", "https://github.com/me/x#readme"} {
		if _, problem := RepoURL(in, "repoUrl"); problem == "" || (in == "javascript:alert(1)" && !strings.Contains(problem, "repoUrl")) {
			t.Errorf("RepoURL(%q) problem %q", in, problem)
		}
	}
	if _, problem := RepoURL("https://github.com/"+strings.Repeat("a", 500), "repoUrl"); !strings.Contains(problem, "500") {
		t.Errorf("long repo: %q", problem)
	}
}

func TestIsGithub(t *testing.T) {
	cases := map[string]bool{
		"https://github.com/me/x":          true,
		"https://www.github.com/me/x":      true,
		"https://gitlab.com/me/x":          false,
		"https://github.com.evil.com/me/x": false,
		"not a url":                        false,
	}
	for in, want := range cases {
		if got := IsGithub(in); got != want {
			t.Errorf("IsGithub(%q) = %v", in, got)
		}
	}
}

func TestReturnURLs(t *testing.T) {
	prefixes := []string{"http://localhost:3200/"}
	allowed := func(raw string, prefixes []string, want bool) {
		t.Helper()
		if got := ReturnURL(raw, prefixes) != ""; got != want {
			t.Errorf("ReturnURL(%q, %v) allowed = %v, want %v", raw, prefixes, got, want)
		}
	}
	// Under a registered prefix.
	allowed("http://localhost:3200/", prefixes, true)
	allowed("http://localhost:3200/slots/aether?x=1", prefixes, true)
	// Look-alike hosts and userinfo tricks.
	allowed("http://localhost:3200.evil.com/", prefixes, false)
	allowed("http://localhost:3200@evil.com/", prefixes, false)
	allowed("http://user:pass@localhost:3200/", prefixes, false)
	allowed("http://evil.com/http://localhost:3200/", prefixes, false)
	// A prefix without trailing slash can't be extended into another host.
	bare := []string{"http://localhost:3200"}
	allowed("http://localhost:3200.evil.com/", bare, false)
	allowed("http://localhost:3200/x", bare, true)
	// Other ports, schemes and relative URLs.
	allowed("http://localhost:3201/", prefixes, false)
	allowed("https://localhost:3200/", prefixes, false)
	allowed("javascript:alert(1)//localhost:3200/", prefixes, false)
	allowed("//localhost:3200/", prefixes, false)
	allowed("/play", prefixes, false)
	allowed("", prefixes, false)
	// Backslashes and control characters.
	allowed(`http://localhost:3200\@evil.com/`, prefixes, false)
	allowed("http://localhost:3200/\r\nLocation: x", prefixes, false)
	// Path prefixes at a segment boundary.
	scoped := []string{"https://casino.avmg.nl/play"}
	allowed("https://casino.avmg.nl/play", scoped, true)
	allowed("https://casino.avmg.nl/play/slots", scoped, true)
	allowed("https://casino.avmg.nl/playground", scoped, false)
	allowed("https://casino.avmg.nl/play/../admin", scoped, false)
	// An existing hash is dropped so the token fragment is the only one.
	if got := ReturnURL("http://localhost:3200/a?b=1#old", prefixes); got != "http://localhost:3200/a?b=1" {
		t.Errorf("hash kept: %q", got)
	}
}

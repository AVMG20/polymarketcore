package appurls

import (
	"encoding/json"
	"os"
	"testing"
)

type check struct {
	OK    bool   `json:"ok"`
	URL   string `json:"url"`
	Error string `json:"error"`
}

// testdata/urls.json holds what the Nuxt hub's shared/app-urls.ts and
// shared/return-url.ts returned for these inputs.
func TestURLRulesMatchTheNuxtHub(t *testing.T) {
	var fixtures struct {
		AppURLs []struct {
			Base     any      `json:"base"`
			Prefixes []string `json:"prefixes"`
			Prod     struct {
				OK                bool     `json:"ok"`
				BaseURL           string   `json:"baseUrl"`
				ReturnURLPrefixes []string `json:"returnUrlPrefixes"`
				Error             string   `json:"error"`
			} `json:"prod"`
			Dev struct {
				OK                bool     `json:"ok"`
				BaseURL           string   `json:"baseUrl"`
				ReturnURLPrefixes []string `json:"returnUrlPrefixes"`
				Error             string   `json:"error"`
			} `json:"dev"`
		} `json:"appUrls"`
		Repo []struct {
			Input  string
			Result check
		} `json:"repo"`
		Image []struct {
			Input  string
			Result check
		} `json:"image"`
		ReturnURL []struct {
			Raw      string   `json:"raw"`
			Prefixes []string `json:"prefixes"`
			Result   *string  `json:"result"`
		} `json:"returnUrl"`
	}
	raw, err := os.ReadFile("testdata/urls.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, c := range fixtures.AppURLs {
		for _, mode := range []struct {
			prod bool
			ok   bool
			base string
			pre  []string
			err  string
		}{{true, c.Prod.OK, c.Prod.BaseURL, c.Prod.ReturnURLPrefixes, c.Prod.Error}, {false, c.Dev.OK, c.Dev.BaseURL, c.Dev.ReturnURLPrefixes, c.Dev.Error}} {
			base, prefixes, problem := AppURLs(c.Base, c.Prefixes, Rules{Production: mode.prod})
			if (problem == "") != mode.ok || problem != mode.err || base != mode.base || (mode.ok && !equal(prefixes, mode.pre)) {
				t.Errorf("AppURLs(%v, %v, prod=%v) = %q %v %q, want %q %v %q", c.Base, c.Prefixes, mode.prod, base, prefixes, problem, mode.base, mode.pre, mode.err)
			}
		}
	}
	for _, c := range fixtures.Repo {
		url, problem := RepoURL(c.Input, "repoUrl")
		if url != c.Result.URL || problem != c.Result.Error {
			t.Errorf("RepoURL(%q) = %q %q, want %q %q", c.Input, url, problem, c.Result.URL, c.Result.Error)
		}
	}
	for _, c := range fixtures.Image {
		url, problem := ImageURL(c.Input, "icon")
		if url != c.Result.URL || problem != c.Result.Error {
			t.Errorf("ImageURL(%q) = %q %q, want %q %q", c.Input, url, problem, c.Result.URL, c.Result.Error)
		}
	}
	for _, c := range fixtures.ReturnURL {
		want := ""
		if c.Result != nil {
			want = *c.Result
		}
		if got := ReturnURL(c.Raw, c.Prefixes); got != want {
			t.Errorf("ReturnURL(%q, %v) = %q, want %q", c.Raw, c.Prefixes, got, want)
		}
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

package feature_test

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"

	"app/appurls"
	"app/registry"
	"app/support/random"
	"app/tests"
)

var dev = appurls.Rules{Production: false}

func bootKey() string { return "pnx_" + random.Token(32) }

func bootJSON(t *testing.T, entries ...map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(entries)
	tests.NoErr(t, err)

	return string(raw)
}

func parseBoot(t *testing.T, raw string) []registry.BootstrapApp {
	t.Helper()
	list, err := registry.ParseBootstrapApps(raw, dev)
	tests.NoErr(t, err)

	return list
}

func TestBootstrapAppsParseEmptyAndNormaliseURLs(t *testing.T) {
	for _, raw := range []string{"", "  "} {
		list, err := registry.ParseBootstrapApps(raw, dev)
		tests.NoErr(t, err)
		tests.Equal(t, len(list), 0)
	}
	k := bootKey()
	list := parseBoot(t, bootJSON(t, map[string]any{"id": "casino", "name": "Casino", "baseUrl": "https://Casino.example.com/", "key": k}))
	tests.Equal(t, len(list), 1)
	app := list[0]
	tests.Equal(t, app.ID, "casino")
	tests.Equal(t, app.Name, "Casino")
	tests.Equal(t, app.BaseURL, "https://casino.example.com")
	tests.Equal(t, slices.Equal(app.ReturnURLPrefixes, []string{"https://casino.example.com/"}), true)
	tests.Equal(t, app.KeyHash, registry.HashKey(k))
}

func TestBootstrapAppsFailLoudlyNamingTheEntryAndNeverEchoTheKey(t *testing.T) {
	k := bootKey()
	cases := []struct {
		raw        string
		production bool
		want       string
	}{
		{`[{"id":`, false, `BOOTSTRAP_APPS is not valid JSON`},
		{`{}`, false, `must be a JSON array`},
		{bootJSON(t, map[string]any{"id": "casino", "name": "C", "baseUrl": "ftp://x.com", "key": k}), false, `BOOTSTRAP_APPS\[0\]: baseUrl must use http or https`},
		{bootJSON(t, map[string]any{"id": "casino", "name": "C", "baseUrl": "https://x.com", "key": "short"}), false, `BOOTSTRAP_APPS\[0\]\.key`},
		{bootJSON(t, map[string]any{"id": "casino", "name": "C", "baseUrl": "http://casino.example.com", "key": k}), true, `must use https`},
		{bootJSON(t, map[string]any{"id": "casino", "name": "C", "baseUrl": "https://x.com", "key": "pnx_dev_casino_key_change_me"}), true, `public dev key`},
	}
	for _, c := range cases {
		_, err := registry.ParseBootstrapApps(c.raw, appurls.Rules{Production: c.production})
		if err == nil || !regexp.MustCompile(c.want).MatchString(err.Error()) {
			t.Fatalf("%s: want /%s/, got %v", c.raw, c.want, err)
		}
	}
	_, err := registry.ParseBootstrapApps(bootJSON(t, map[string]any{"id": "Bad Id", "name": "C", "baseUrl": "https://x.com", "key": k}), dev)
	if err == nil || !regexp.MustCompile(`BOOTSTRAP_APPS\[0\]\.id`).MatchString(err.Error()) {
		t.Fatalf("want an id error, got %v", err)
	}
	if strings.Contains(err.Error(), k) {
		t.Fatal("the error echoes the key")
	}
}

func TestBootstrapCreatesAVerifiedOwnerlessAppOnceFromTenProcesses(t *testing.T) {
	ctx := tests.New(t).Context()
	id := slugID("boot", 8)
	list := parseBoot(t, bootJSON(t, map[string]any{"id": id, "name": "Casino", "baseUrl": "http://localhost:3200", "key": bootKey()}))
	out := tests.Burst(10, func(int) (map[string]registry.BootstrapOutcome, error) { return registry.Bootstrap(ctx, list) })
	tests.Equal(t, len(out.Failed), 0)
	created := 0
	for _, r := range out.OK {
		if r[id] == registry.BootstrapCreated {
			created++
		}
	}
	tests.Equal(t, created, 1)
	row := appRow(t, ctx, id)
	tests.Equal(t, row.Verified, true)
	tests.Equal(t, row.Status, "active")
	tests.Equal(t, row.OwnerUserID == nil, true)
	tests.Equal(t, row.APIKeyHash, list[0].KeyHash)
}

func TestBootstrapNeverOverwritesAnExistingAppOrItsKey(t *testing.T) {
	ctx := tests.New(t).Context()
	id := slugID("boot", 8)
	first := parseBoot(t, bootJSON(t, map[string]any{"id": id, "name": "Casino", "baseUrl": "http://localhost:3200", "key": bootKey()}))
	_, err := registry.Bootstrap(ctx, first)
	tests.NoErr(t, err)
	// The admin rotated the key and disabled the app; a restart with another config changes nothing.
	rotated := registry.HashKey(bootKey())
	_, err = db.Exec(ctx, `update apps set status = 'disabled', api_key_hash = ? where id = ?`, rotated, id)
	tests.NoErr(t, err)
	second := parseBoot(t, bootJSON(t, map[string]any{"id": id, "name": "Other", "baseUrl": "http://localhost:4000", "key": bootKey()}))
	res, err := registry.Bootstrap(ctx, second)
	tests.NoErr(t, err)
	tests.Equal(t, len(res), 1)
	tests.Equal(t, res[id], registry.BootstrapExists)
	row := appRow(t, ctx, id)
	tests.Equal(t, row.Name, "Casino")
	tests.Equal(t, row.BaseURL, "http://localhost:3200")
	tests.Equal(t, row.Status, "disabled")
	tests.Equal(t, row.APIKeyHash, rotated)
}

func TestBootstrapSkipsAnAppWhoseKeyBelongsToAnotherApp(t *testing.T) {
	ctx := tests.New(t).Context()
	k := bootKey()
	a := parseBoot(t, bootJSON(t, map[string]any{"id": slugID("boot", 8), "name": "A", "baseUrl": "http://localhost:3200", "key": k}))
	b := parseBoot(t, bootJSON(t, map[string]any{"id": slugID("boot", 8), "name": "B", "baseUrl": "http://localhost:3201", "key": k}))
	_, err := registry.Bootstrap(ctx, a)
	tests.NoErr(t, err)
	res, err := registry.Bootstrap(ctx, b)
	tests.NoErr(t, err)
	tests.Equal(t, len(res), 1)
	tests.Equal(t, res[b[0].ID], registry.BootstrapKeyInUse)
}

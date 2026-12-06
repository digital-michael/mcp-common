package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExplainSaysWhyEachGroupIsOnOrOff(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("DATUM_CONFIG_DIR", cfg)
	for _, name := range []string{"MCP_TOOLS_LEDGER", "MCP_TOOLS_SYSTEM", "MCP_TOOLS_RAG", DefaultVar} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	if err := os.WriteFile(filepath.Join(cfg, "features.json"), []byte(`{"schema":1,"features":{"mcp.rag":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MCP_TOOLS_LEDGER", "true")
	t.Setenv("MCP_TOOLS_SYSTEM", "false")

	raw, err := Resolve([]string{"ledger", "system", "rag", "ide"}, Options{}).ExplainJSON()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(raw), "\n") {
		t.Error("the output ends in a newline")
	}
	var e Explanation
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, raw)
	}
	if !e.Policy.Found || filepath.Base(e.Policy.Path) != "features.json" {
		t.Errorf("policy = %+v", e.Policy)
	}
	got := map[string]string{}
	for _, s := range e.States {
		state := "off"
		if s.On {
			state = "on"
		}
		got[s.ID] = state + " " + s.Decision.Rule + " " + s.Decision.Source
	}
	want := map[string]string{
		"mcp.ledger": "on exact MCP_TOOLS_LEDGER",
		"mcp.system": "off ceiling MCP_TOOLS_SYSTEM",
		"mcp.rag":    "on exact " + e.Policy.Path,
		"mcp.ide":    "off default built-in default (off)",
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("%s = %q, want %q", id, got[id], w)
		}
	}
}

func TestExplainNeverHasNullLists(t *testing.T) {
	t.Setenv("DATUM_CONFIG_DIR", t.TempDir())
	raw, err := Result{}.ExplainJSON()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "null") {
		t.Errorf("a script reads lists, not null:\n%s", raw)
	}
}

// A hosted deployment never serves the groups its binary lists, whatever else names them; a local one is unchanged.
func TestHostedPlaceDeniesTheListedGroupsWhateverElseSays(t *testing.T) {
	groups := []string{"ide", "git", "files", "ledger"}
	deny := Options{HostedDeny: []string{"ide", "git", "files"}}
	reset := func(t *testing.T) string {
		cfg := t.TempDir()
		t.Setenv("DATUM_CONFIG_DIR", cfg)
		for _, g := range groups {
			t.Setenv("MCP_TOOLS_"+strings.ToUpper(g), "")
			os.Unsetenv("MCP_TOOLS_" + strings.ToUpper(g))
		}
		for _, v := range []string{DefaultVar, PlaceVar} {
			t.Setenv(v, "")
			os.Unsetenv(v)
		}
		return cfg
	}
	everythingNamed := func(t *testing.T, cfg string) {
		// Every input that can turn a group on: the default, its own switch, and an exact name in the policy file.
		t.Setenv(DefaultVar, "on")
		t.Setenv("MCP_TOOLS_IDE", "true")
		t.Setenv("MCP_TOOLS_GIT", "true")
		if err := os.WriteFile(filepath.Join(cfg, "features.json"), []byte(`{"schema":1,"features":{"*":true,"mcp.files":true,"mcp.ide":true}}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	on := func(r Result) map[string]bool { return r.Enabled }

	t.Run("local: unchanged", func(t *testing.T) {
		cfg := reset(t)
		everythingNamed(t, cfg)
		r := Resolve(groups, deny)
		if r.Place != PlaceLocal || !on(r)["ide"] || !on(r)["git"] || !on(r)["files"] || !on(r)["ledger"] {
			t.Errorf("place %q, enabled %v", r.Place, r.Enabled)
		}
	})
	t.Run("hosted: the listed groups are off, the rest unchanged, and the reason is the place", func(t *testing.T) {
		cfg := reset(t)
		everythingNamed(t, cfg)
		t.Setenv(PlaceVar, "hosted")
		r := Resolve(groups, deny)
		if r.Place != PlaceHosted || on(r)["ide"] || on(r)["git"] || on(r)["files"] || !on(r)["ledger"] {
			t.Errorf("place %q, enabled %v", r.Place, r.Enabled)
		}
		for _, s := range r.Resolution.States {
			if s.ID == "mcp.ide" && (s.Decision.Rule != "ceiling" || !strings.Contains(s.Decision.Source, PlaceVar)) {
				t.Errorf("ide decided by %+v, want the place ceiling", s.Decision)
			}
		}
		if !strings.Contains(r.Report(), "place: hosted") {
			t.Errorf("the report names the place: %s", r.Report())
		}
	})
	t.Run("hosted with nothing to deny changes nothing", func(t *testing.T) {
		cfg := reset(t)
		everythingNamed(t, cfg)
		t.Setenv(PlaceVar, "hosted")
		if r := Resolve(groups, Options{}); !on(r)["ide"] {
			t.Errorf("a binary that lists nothing is not restricted: %v", r.Enabled)
		}
	})
	t.Run("a place that is not local or hosted is reported and closes the listed groups", func(t *testing.T) {
		cfg := reset(t)
		everythingNamed(t, cfg)
		t.Setenv(PlaceVar, "cloud")
		r := Resolve(groups, deny)
		if r.Place != PlaceHosted || on(r)["ide"] {
			t.Errorf("place %q, enabled %v", r.Place, r.Enabled)
		}
		found := false
		for _, p := range r.Problems {
			found = found || (p.Source == PlaceVar && p.Kind == "bad-value")
		}
		if !found {
			t.Errorf("the typo is reported: %+v", r.Problems)
		}
	})
	t.Run("case and spaces do not matter, and an empty value is no opinion", func(t *testing.T) {
		cfg := reset(t)
		everythingNamed(t, cfg)
		t.Setenv(PlaceVar, " Hosted ")
		if r := Resolve(groups, deny); r.Place != PlaceHosted || on(r)["ide"] {
			t.Errorf("place %q, enabled %v", r.Place, r.Enabled)
		}
		t.Setenv(PlaceVar, "  ")
		if r := Resolve(groups, deny); r.Place != PlaceLocal || !on(r)["ide"] {
			t.Errorf("place %q, enabled %v", r.Place, r.Enabled)
		}
	})
	t.Run("the explanation carries the place", func(t *testing.T) {
		reset(t)
		t.Setenv(PlaceVar, "hosted")
		raw, err := Resolve(groups, deny).ExplainJSON()
		if err != nil || !strings.Contains(string(raw), `"place": "hosted"`) {
			t.Errorf("%v\n%s", err, raw)
		}
	})
}

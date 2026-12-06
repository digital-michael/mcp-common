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

package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/digital-michael/mcp-common/registry"
)

// A registry with tools in two groups and two tiers, so the test can see each filter act.
func wiringRegistry() *registry.Registry {
	r := registry.New()
	add := func(name, domain string, tier registry.Tier) {
		r.Add(registry.ToolDef{
			Tool: mcp.NewTool(name, mcp.WithDescription("test tool "+name)),
			Handler: func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				return mcp.NewToolResultText(name), nil
			},
			Domain: domain,
			Tier:   tier,
		})
	}
	add("sys_one", "system", registry.TierLocal)
	add("sys_two", "system", registry.TierLocal)
	add("led_one", "ledger", registry.TierLocal)
	add("led_member", "ledger", registry.TierMembership)
	return r
}

// quiet gives the test an empty configuration folder and none of the switches, and captures the server's log.
func quiet(t *testing.T) *bytes.Buffer {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), "cfg")
	if err := os.MkdirAll(cfg, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATUM_CONFIG_DIR", cfg)
	for _, name := range []string{"MCP_TOOLS_SYSTEM", "MCP_TOOLS_LEDGER", "DATUM_FEATURES_DEFAULT"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	var log bytes.Buffer
	prev := logw
	logw = &log
	t.Cleanup(func() { logw = prev })
	return &log
}

func served(t *testing.T, tiers []registry.Tier, domains []string) []string {
	t.Helper()
	s := buildServer("probe", "0.0.0", "probe", "local", tiers, wiringRegistry(), domains)
	var names []string
	for n := range s.ListTools() {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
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

// Through the composition root: with nothing said, nothing is served; the environment, the policy file and the default decide which
// groups' tools a server lists, and the tiers decide which kinds.
func TestBuildServerServesWhatTheInputsAndTiersAllow(t *testing.T) {
	log := quiet(t)
	both := []registry.Tier{registry.TierLocal, registry.TierMembership}
	domains := []string{"system", "ledger"}

	if got := served(t, both, domains); len(got) != 0 {
		t.Errorf("nothing said: served %v, want nothing", got)
	}
	if !strings.Contains(log.String(), "probe features: on []") || !strings.Contains(log.String(), "no input turned it on") {
		t.Errorf("the server says why it serves nothing: %q", log.String())
	}

	t.Setenv("MCP_TOOLS_SYSTEM", "true")
	if got, want := served(t, both, domains), []string{"sys_one", "sys_two"}; !equal(got, want) {
		t.Errorf("system named: served %v, want %v", got, want)
	}

	t.Setenv("DATUM_FEATURES_DEFAULT", "on")
	if got, want := served(t, both, domains), []string{"led_member", "led_one", "sys_one", "sys_two"}; !equal(got, want) {
		t.Errorf("default on: served %v, want %v", got, want)
	}

	t.Setenv("MCP_TOOLS_LEDGER", "false")
	if got, want := served(t, both, domains), []string{"sys_one", "sys_two"}; !equal(got, want) {
		t.Errorf("ledger off: served %v, want %v", got, want)
	}

	t.Setenv("MCP_TOOLS_LEDGER", "garbage")
	if got, want := served(t, []registry.Tier{registry.TierLocal}, domains), []string{"led_one", "sys_one", "sys_two"}; !equal(got, want) {
		t.Errorf("malformed ledger switch is no opinion (default on here), membership tier not allowed: served %v, want %v", got, want)
	}
	if !strings.Contains(log.String(), "problem: bad-value MCP_TOOLS_LEDGER") {
		t.Errorf("the malformed switch is in the log: %q", log.String())
	}
}

// The policy file is read from the configuration folder, and a group the binary did not list is decided too, so it cannot slip
// through as it did when an unlisted group was on.
func TestBuildServerDecidesGroupsTheBinaryDidNotList(t *testing.T) {
	quiet(t)
	both := []registry.Tier{registry.TierLocal, registry.TierMembership}
	if got := served(t, both, []string{"system"}); len(got) != 0 {
		t.Errorf("system listed, ledger not, nothing said: served %v, want nothing", got)
	}
	t.Setenv("DATUM_FEATURES_DEFAULT", "on")
	t.Setenv("MCP_TOOLS_SYSTEM", "0")
	if got, want := served(t, both, []string{"system"}), []string{"led_member", "led_one"}; !equal(got, want) {
		t.Errorf("default on, system off, ledger unlisted: served %v, want %v", got, want)
	}
	t.Setenv("MCP_TOOLS_LEDGER", "false")
	if got := served(t, both, []string{"system"}); len(got) != 0 {
		t.Errorf("an unlisted group's own switch still applies: served %v", got)
	}
}

func TestBuildServerReadsThePolicyFile(t *testing.T) {
	quiet(t)
	cfg := os.Getenv("DATUM_CONFIG_DIR")
	if err := os.WriteFile(filepath.Join(cfg, "features.json"), []byte(`{"schema":1,"features":{"*":false,"mcp.ledger":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	both := []registry.Tier{registry.TierLocal, registry.TierMembership}
	if got, want := served(t, both, []string{"system", "ledger"}), []string{"led_member", "led_one"}; !equal(got, want) {
		t.Errorf("policy names ledger: served %v, want %v", got, want)
	}
}

// -features prints the decision the server would serve by, for the groups it lists and the groups its tools belong to.
func TestExplainFeaturesPrintsTheDecisionTheServerServesBy(t *testing.T) {
	quiet(t)
	t.Setenv("MCP_TOOLS_SYSTEM", "true")
	var out bytes.Buffer
	if err := explainFeatures(&out, wiringRegistry(), []string{"system"}); err != nil {
		t.Fatal(err)
	}
	var e struct {
		States []struct {
			ID string
			On bool
		}
	}
	if err := json.Unmarshal(out.Bytes(), &e); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out.String())
	}
	on := map[string]bool{}
	for _, s := range e.States {
		on[s.ID] = s.On
	}
	if len(on) != 2 || !on["mcp.system"] || on["mcp.ledger"] {
		t.Errorf("system named, ledger only registered: %v", on)
	}
	both := []registry.Tier{registry.TierLocal, registry.TierMembership}
	for _, name := range served(t, both, []string{"system"}) {
		if !strings.HasPrefix(name, "sys_") {
			t.Errorf("the explanation said ledger is off, yet the server serves %s", name)
		}
	}
}

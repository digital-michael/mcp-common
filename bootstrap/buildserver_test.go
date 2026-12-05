package bootstrap

import (
	"context"
	"sort"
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

// Through the composition root: the environment decides which groups' tools a server lists, and the tiers decide which kinds.
func TestBuildServerServesWhatTheEnvironmentAndTiersAllow(t *testing.T) {
	both := []registry.Tier{registry.TierLocal, registry.TierMembership}
	domains := []string{"system", "ledger"}

	if got, want := served(t, both, domains), []string{"led_member", "led_one", "sys_one", "sys_two"}; !equal(got, want) {
		t.Errorf("nothing switched off: served %v, want %v", got, want)
	}

	t.Setenv("MCP_TOOLS_LEDGER", "false")
	if got, want := served(t, both, domains), []string{"sys_one", "sys_two"}; !equal(got, want) {
		t.Errorf("ledger off: served %v, want %v", got, want)
	}

	t.Setenv("MCP_TOOLS_LEDGER", "garbage")
	if got, want := served(t, []registry.Tier{registry.TierLocal}, domains), []string{"led_one", "sys_one", "sys_two"}; !equal(got, want) {
		t.Errorf("malformed ledger switch fails open, membership tier not allowed: served %v, want %v", got, want)
	}
}

// A domain the binary does not list is on by default, as before (fail-open), and a listed one can still be switched off.
func TestBuildServerDomainsNotListedStayOn(t *testing.T) {
	both := []registry.Tier{registry.TierLocal, registry.TierMembership}
	t.Setenv("MCP_TOOLS_SYSTEM", "0")
	if got, want := served(t, both, []string{"system"}), []string{"led_member", "led_one"}; !equal(got, want) {
		t.Errorf("system off, ledger unlisted: served %v, want %v", got, want)
	}
}

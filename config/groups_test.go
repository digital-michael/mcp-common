package config

import "testing"

// The two readers every server uses for a group switch: Enabled (on unless switched off) and OptIn (off unless switched on).
// Each is tried with every kind of value, and with the name in either case.
func TestGroupSwitchValues(t *testing.T) {
	cases := []struct {
		name    string
		set     bool
		value   string
		enabled bool // Enabled: unset and malformed fail open
		optIn   bool // OptIn: unset and malformed fail closed
	}{
		{"unset", false, "", true, false},
		{"empty", true, "", true, false},
		{"true", true, "true", true, true},
		{"TRUE", true, "TRUE", true, true},
		{"1", true, "1", true, true},
		{"false", true, "false", false, false},
		{"0", true, "0", false, false},
		{"malformed", true, "not-a-bool", true, false},
		{"yes is not a boolean", true, "yes", true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.set {
				t.Setenv("MCP_TOOLS_PROBE", c.value)
			}
			if got := Enabled("probe"); got != c.enabled {
				t.Errorf("Enabled with %q set=%v = %v, want %v", c.value, c.set, got, c.enabled)
			}
			if got := OptIn("probe"); got != c.optIn {
				t.Errorf("OptIn with %q set=%v = %v, want %v", c.value, c.set, got, c.optIn)
			}
		})
	}
}

// The name is the group's name in upper case, however the caller wrote it.
func TestGroupSwitchNameCase(t *testing.T) {
	t.Setenv("MCP_TOOLS_ORCHESTRATION", "true")
	for _, n := range []string{"orchestration", "Orchestration", "ORCHESTRATION"} {
		if !OptIn(n) {
			t.Errorf("OptIn(%q) = false, want true", n)
		}
	}
	t.Setenv("MCP_TOOLS_GIT", "false")
	for _, n := range []string{"git", "Git", "GIT"} {
		if Enabled(n) {
			t.Errorf("Enabled(%q) = true, want false", n)
		}
	}
}

// LoadEnabled is the same answer as Enabled for each name, keyed by the name as given.
func TestLoadEnabledAgreesWithEnabled(t *testing.T) {
	t.Setenv("MCP_TOOLS_LEDGER", "false")
	t.Setenv("MCP_TOOLS_RAG", "garbage")
	got := LoadEnabled([]string{"Ledger", "rag", "system"})
	for name, on := range got {
		if on != Enabled(name) {
			t.Errorf("LoadEnabled[%q] = %v but Enabled = %v", name, on, Enabled(name))
		}
	}
	if got["Ledger"] || !got["rag"] || !got["system"] {
		t.Errorf("LoadEnabled = %v, want Ledger off, rag and system on", got)
	}
}

package config

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	featurecore "github.com/digital-michael/feature-core"
)

var testGroups = []string{"alpha", "beta", "orch"}

// quiet gives the test an empty configuration folder and none of the switches, so only what the test sets counts.
func quiet(t *testing.T) (cfg string) {
	t.Helper()
	cfg = filepath.Join(t.TempDir(), "cfg")
	if err := os.MkdirAll(cfg, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATUM_CONFIG_DIR", cfg)
	for _, g := range append(testGroups, "ledger", "system", "Spreadsheet") {
		name := "MCP_TOOLS_" + strings.ToUpper(g)
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	t.Setenv(DefaultVar, "")
	os.Unsetenv(DefaultVar)
	return cfg
}

func policy(t *testing.T, cfg, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(cfg, "features.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func on(res Result) []string {
	var out []string
	for g, v := range res.Enabled {
		if v {
			out = append(out, g)
		}
	}
	sort.Strings(out)
	return out
}

func hasProblem(res Result, kind string) bool {
	for _, p := range res.Problems {
		if p.Kind == kind {
			return true
		}
	}
	return false
}

func TestNothingGivenEverythingIsOff(t *testing.T) {
	quiet(t)
	res := Resolve(testGroups, Options{OptIn: []string{"orch"}})
	if got := on(res); len(got) != 0 {
		t.Errorf("on = %v, want nothing", got)
	}
	if len(res.Enabled) != 3 {
		t.Errorf("every group asked about has an entry: %v", res.Enabled)
	}
	if res.PolicyFound || len(res.Problems) != 0 {
		t.Errorf("no file is a normal state: found=%v problems=%v", res.PolicyFound, res.Problems)
	}
}

func TestTheDeploymentSwitchTrueNamesAGroup(t *testing.T) {
	quiet(t)
	t.Setenv("MCP_TOOLS_ALPHA", "true")
	t.Setenv("MCP_TOOLS_ORCH", "1")
	res := Resolve(testGroups, Options{OptIn: []string{"orch"}})
	if got := on(res); !reflect.DeepEqual(got, []string{"alpha", "orch"}) {
		t.Errorf("on = %v, want alpha and orch (an opt-in group needs its exact name, and has it)", got)
	}
}

func TestTheDeploymentSwitchFalseIsACeilingOverEverything(t *testing.T) {
	cfg := quiet(t)
	policy(t, cfg, `{"schema":1,"features":{"*":true,"mcp.alpha":true}}`)
	t.Setenv(DefaultVar, "on")
	t.Setenv("MCP_TOOLS_ALPHA", "false")
	res := Resolve(testGroups, Options{})
	if got := on(res); !reflect.DeepEqual(got, []string{"beta", "orch"}) {
		t.Errorf("on = %v, want beta and orch", got)
	}
	s, _ := res.Resolution.State("mcp.alpha")
	if s.Decision.Rule != featurecore.RuleCeiling || s.Decision.Source != "MCP_TOOLS_ALPHA" {
		t.Errorf("alpha is off because of its switch, not a default: %+v", s.Decision)
	}
}

func TestAMalformedSwitchIsNoOpinion(t *testing.T) {
	quiet(t)
	t.Setenv("MCP_TOOLS_ALPHA", "maybe")
	t.Setenv("MCP_TOOLS_BETA", "")
	res := Resolve(testGroups, Options{})
	if got := on(res); len(got) != 0 {
		t.Errorf("a typo must never turn a group on: %v", got)
	}
	if !hasProblem(res, featurecore.ProblemBadValue) {
		t.Errorf("the typo is reported: %v", res.Problems)
	}
	// With the default on, no opinion means the default decides, and the typo is still reported.
	t.Setenv(DefaultVar, "on")
	res = Resolve(testGroups, Options{})
	if !res.Enabled["alpha"] || !hasProblem(res, featurecore.ProblemBadValue) {
		t.Errorf("default on, malformed switch: %v %v", res.Enabled, res.Problems)
	}
}

func TestTheDefaultVariable(t *testing.T) {
	quiet(t)
	t.Setenv(DefaultVar, "on")
	res := Resolve(testGroups, Options{OptIn: []string{"orch"}})
	if got := on(res); !reflect.DeepEqual(got, []string{"alpha", "beta"}) {
		t.Errorf("default on: %v, want alpha and beta (not the opt-in group)", got)
	}
	s, _ := res.Resolution.State("mcp.orch")
	if s.Decision.Rule != featurecore.RuleLimited {
		t.Errorf("orch under default on: %+v", s.Decision)
	}
	t.Setenv(DefaultVar, "off")
	if got := on(Resolve(testGroups, Options{})); len(got) != 0 {
		t.Errorf("default off: %v", got)
	}
	t.Setenv(DefaultVar, "sure")
	res = Resolve(testGroups, Options{})
	if len(on(res)) != 0 || !hasProblem(res, featurecore.ProblemBadValue) {
		t.Errorf("a default that is not on or off stays off and is reported: %v %v", on(res), res.Problems)
	}
}

func TestThePolicyFile(t *testing.T) {
	cfg := quiet(t)
	policy(t, cfg, `{"schema":1,"features":{"*":true,"mcp.beta":false,"mcp.orch":true,"photon-datum:mcp.alpha":true,"elsewhere:mcp.beta":true,"mcp.other":true}}`)
	res := Resolve(testGroups, Options{OptIn: []string{"orch"}})
	if got := on(res); !reflect.DeepEqual(got, []string{"alpha", "orch"}) {
		t.Errorf("on = %v, want alpha and orch; beta is named off", got)
	}
	if !res.PolicyFound || res.PolicyPath != filepath.Join(cfg, "features.json") {
		t.Errorf("policy path %q found=%v", res.PolicyPath, res.PolicyFound)
	}
	if !hasProblem(res, featurecore.ProblemUnknownName) {
		t.Error("a name that is no group of this server is counted")
	}
	rep := res.Report()
	if strings.Contains(rep, "problem: unknown-name") || !strings.Contains(rep, "not groups of this server: mcp.other") {
		t.Errorf("an unknown name is counted once, not shouted as a problem:\n%s", rep)
	}
}

func TestARefusedPolicyTurnsEverythingOff(t *testing.T) {
	cfg := quiet(t)
	policy(t, cfg, `{"schema":2,"features":{"mcp.alpha":true}}`)
	t.Setenv(DefaultVar, "on")
	t.Setenv("MCP_TOOLS_BETA", "true") // an exact name elsewhere still stands
	res := Resolve(testGroups, Options{})
	if got := on(res); !reflect.DeepEqual(got, []string{"beta"}) {
		t.Errorf("on = %v, want only beta", got)
	}
	if !hasProblem(res, featurecore.ProblemNewerSchema) || !strings.Contains(res.Report(), "problem: newer-schema") {
		t.Errorf("the refusal is reported: %v", res.Problems)
	}
}

func TestGroupNamesKeepTheCallersSpellingAndRepeatsAreHarmless(t *testing.T) {
	quiet(t)
	t.Setenv("MCP_TOOLS_SPREADSHEET", "true")
	res := Resolve([]string{"Spreadsheet", "spreadsheet", "ledger"}, Options{})
	if !res.Enabled["Spreadsheet"] || !res.Enabled["spreadsheet"] || res.Enabled["ledger"] {
		t.Errorf("enabled = %v", res.Enabled)
	}
}

func TestAGroupNameThatIsNotAnIDTurnsEverythingOff(t *testing.T) {
	quiet(t)
	t.Setenv(DefaultVar, "on")
	res := Resolve([]string{"alpha", "bad name"}, Options{})
	if len(on(res)) != 0 || !hasProblem(res, featurecore.ProblemMalformedName) {
		t.Errorf("a declaration mistake stops everything: %v %v", on(res), res.Problems)
	}
}

func TestLoadEnabledIsResolveWithoutOptIn(t *testing.T) {
	quiet(t)
	t.Setenv("MCP_TOOLS_ALPHA", "true")
	got := LoadEnabled(testGroups)
	if !reflect.DeepEqual(got, map[string]bool{"alpha": true, "beta": false, "orch": false}) {
		t.Errorf("LoadEnabled = %v", got)
	}
}

func TestSwitchWords(t *testing.T) {
	for in, want := range map[string]bool{"true": true, "TRUE": true, "t": true, "1": true, "on": true, "ON": true, "false": false, "F": false, "0": false, "off": false} {
		if got, ok := parseSwitch(in); !ok || got != want {
			t.Errorf("parseSwitch(%q) = %v, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "yes", "no", "2", "garbage"} {
		if _, ok := parseSwitch(in); ok {
			t.Errorf("parseSwitch(%q) was accepted", in)
		}
	}
}

func TestReportSaysWhatIsOnAndWhyTheRestIsNot(t *testing.T) {
	cfg := quiet(t)
	policy(t, cfg, `{"schema":1,"features":{"mcp.alpha":true,"mcp.beta":false}}`)
	t.Setenv("MCP_TOOLS_ORCH", "false")
	rep := Resolve(testGroups, Options{OptIn: []string{"orch"}}).Report()
	for _, want := range []string{"on [alpha]", "beta (", "orch (MCP_TOOLS_ORCH is off)", "policy file: " + filepath.Join(cfg, "features.json")} {
		if !strings.Contains(rep, want) {
			t.Errorf("report lacks %q:\n%s", want, rep)
		}
	}
	quiet(t)
	if rep := Resolve(testGroups, Options{}).Report(); !strings.Contains(rep, "policy file: none") || !strings.Contains(rep, "no input turned it on") {
		t.Errorf("default report:\n%s", rep)
	}
	// An opt-in group a "*" would have turned on, and conflicting entries, each say so.
	cfg = quiet(t)
	policy(t, cfg, `{"schema":1,"features":{"*":true,"mcp.al*":false,"mcp.beta":false}}`)
	t.Setenv(DefaultVar, "on")
	rep = Resolve(testGroups, Options{OptIn: []string{"orch"}}).Report()
	if !strings.Contains(rep, "orch (needs its exact name)") || !strings.Contains(rep, "problem: malformed-name") {
		t.Errorf("report:\n%s", rep)
	}
}

func TestWhyCoversEveryRule(t *testing.T) {
	cases := map[string]featurecore.Decision{
		"features.json mcp.x":                      {Rule: featurecore.RuleExact, Source: "features.json", Name: "mcp.x"},
		"features.json mcp.*, conflicting entries": {Rule: featurecore.RulePattern, Source: "features.json", Name: "mcp.*", Tie: true},
		"A is off":              {Rule: featurecore.RuleCeiling, Source: "A"},
		"needs its exact name":  {Rule: featurecore.RuleLimited},
		"no input turned it on": {Rule: featurecore.RuleDefault},
	}
	for want, d := range cases {
		if got := why(d); got != want {
			t.Errorf("why(%+v) = %q, want %q", d, got, want)
		}
	}
}

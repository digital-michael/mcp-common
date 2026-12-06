package config

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	configcore "github.com/digital-michael/config-core"
	featurecore "github.com/digital-michael/feature-core"
)

// DefaultVar is the variable that sets the default for every group no input names: "on" or "off". Its name is the layout's prefix and
// FEATURES_DEFAULT. With no file and no variable, the default is off.
var DefaultVar = configcore.PhotonDatum.EnvPrefix + "FEATURES_DEFAULT"

// PlaceVar is the variable that says where this deployment runs: "local" (a person's own machine, the default) or "hosted" (a shared
// gateway run for members). A hosted deployment never serves the groups its binary lists in Options.HostedDeny, whatever else says.
// Unset, empty, or anything other than local or hosted is local (operator, 2026-12-06): a deployment is local unless it says it is hosted.
// A value that is neither is reported, so a misspelt "hosted" is visible in the log and in -features.
var PlaceVar = configcore.PhotonDatum.EnvPrefix + "PLACE"

// The places a deployment can be.
const (
	PlaceLocal  = "local"
	PlaceHosted = "hosted"
)

// Namespace is the provider the group features belong to: the layout root, so a policy file may qualify a name ("photon-datum:mcp.ledger").
var Namespace = configcore.PhotonDatum.Root

// Options are the few things a caller may say about its groups.
type Options struct {
	// OptIn names the groups that are turned on only by an exact name (maturity opt-in): the deployment switch for the group set to
	// true, or the group's own name in the policy file. A "*" in the policy file or the default never turns them on.
	OptIn []string
	// HostedDeny names the groups that must never be served by a hosted deployment (the workstation bundle, D-044, and version control).
	// It is a fact about the binary's tools, fixed in code. In a local deployment it has no effect.
	HostedDeny []string
}

// Result is what Resolve decided.
type Result struct {
	// Enabled has one entry for each group asked about, keyed as the caller wrote it. It is what the registry filters by.
	Enabled map[string]bool
	// Resolution is the full answer, with the deciding input for every group.
	Resolution featurecore.Resolution
	// Problems are things wrong in the inputs: a malformed switch, a refused policy file. A problem never turns a group on.
	Problems []featurecore.Problem
	// Place is where the deployment runs (PlaceLocal or PlaceHosted), as decided from PlaceVar.
	Place string
	// PolicyPath is the policy file consulted, and PolicyFound says whether it exists.
	PolicyPath  string
	PolicyFound bool
}

// featureID is the feature id of a group.
func featureID(group string) string { return "mcp." + strings.ToLower(group) }

// LoadEnabled resolves the groups with no opt-in groups and returns which are on. It is Resolve for a caller that wants only the map.
func LoadEnabled(groups []string) map[string]bool { return Resolve(groups, Options{}).Enabled }

// Resolve decides which tool groups are on, by one set of rules (feature-core):
//
//   - MCP_TOOLS_<GROUP> set to false is a ceiling: the group is off, whatever else says.
//   - MCP_TOOLS_<GROUP> set to true names the group, and so turns it on (an opt-in group needs this exact name).
//   - A group the environment does not name has no opinion from it. The person's policy file (features.json in the config folder)
//     and the default, DefaultVar, then decide; with neither, the group is off.
//   - A value that is not a boolean is reported and counts as no opinion, so a typo never turns a group on.
//
// The groups asked about are the only features it knows; a name in the policy file that is not one of them is not an error here (one
// file serves several servers) and is only counted in the report.
func Resolve(groups []string, o Options) Result {
	optIn := map[string]bool{}
	for _, g := range o.OptIn {
		optIn[featureID(g)] = true
	}
	var features []featurecore.Feature
	seen := map[string]bool{}
	for _, g := range groups {
		id := featureID(g)
		if seen[id] {
			continue
		}
		seen[id] = true
		m := featurecore.Stable
		if optIn[id] {
			m = featurecore.OptIn
		}
		features = append(features, featurecore.Feature{ID: id, Maturity: m})
	}
	res := Result{Enabled: make(map[string]bool, len(groups))}
	res.Place = PlaceLocal
	if val, set := os.LookupEnv(PlaceVar); set && strings.TrimSpace(val) != "" {
		switch strings.ToLower(strings.TrimSpace(val)) {
		case PlaceLocal:
		case PlaceHosted:
			res.Place = PlaceHosted
		default:
			res.Problems = append(res.Problems, featurecore.Problem{Kind: featurecore.ProblemBadValue, Source: PlaceVar, Detail: fmt.Sprintf("%q is not local or hosted; treated as local", val)})
		}
	}
	r, err := featurecore.New(Namespace, features)
	if err != nil { // a group name that is not a valid id: nothing is on
		res.Problems = append(res.Problems, featurecore.Problem{Kind: featurecore.ProblemMalformedName, Source: "groups", Detail: err.Error()})
		for _, g := range groups {
			res.Enabled[g] = false
		}
		return res
	}

	var in featurecore.Inputs
	for _, g := range groups {
		name := "MCP_TOOLS_" + strings.ToUpper(g)
		val, set := os.LookupEnv(name)
		if !set {
			continue
		}
		on, ok := parseSwitch(val)
		switch {
		case !ok:
			res.Problems = append(res.Problems, featurecore.Problem{Kind: featurecore.ProblemBadValue, Source: name, Detail: fmt.Sprintf("%q is not true or false; no opinion", val)})
		case on:
			in.Choices = append(in.Choices, featurecore.Choice{Source: name, Entries: map[string]bool{featureID(g): true}})
		default:
			in.Ceilings = append(in.Ceilings, featurecore.Ceiling{Source: name, Kind: featurecore.Deny, Names: []string{featureID(g)}})
		}
	}

	if path, err := configcore.Default().FeaturesFile(); err == nil {
		res.PolicyPath = path
		policy, problems := featurecore.ReadPolicy(path)
		res.PolicyFound = policy.Present
		res.Problems = append(res.Problems, problems...)
		in.Choices = append(in.Choices, policy.Choice())
	}

	if res.Place == PlaceHosted && len(o.HostedDeny) > 0 {
		var names []string
		for _, g := range o.HostedDeny {
			names = append(names, featureID(g))
		}
		in.Ceilings = append(in.Ceilings, featurecore.Ceiling{Source: PlaceVar + "=" + PlaceHosted, Kind: featurecore.Deny, Names: names})
	}

	in.Default = featurecore.Default{Source: "built-in default (off)"}
	if val, set := os.LookupEnv(DefaultVar); set {
		if on, ok := parseSwitch(val); ok {
			in.Default = featurecore.Default{On: on, Source: DefaultVar}
		} else {
			res.Problems = append(res.Problems, featurecore.Problem{Kind: featurecore.ProblemBadValue, Source: DefaultVar, Detail: fmt.Sprintf("%q is not on or off; the default stays off", val)})
		}
	}

	res.Resolution = r.Resolve(in)
	res.Problems = append(res.Problems, res.Resolution.Problems...)
	for _, g := range groups {
		res.Enabled[g] = res.Resolution.On(featureID(g))
	}
	return res
}

// parseSwitch reads on/off words and the booleans MCP_TOOLS_<GROUP> has always accepted (strconv.ParseBool).
func parseSwitch(s string) (on, ok bool) {
	if on, ok = featurecore.ParseSwitch(s); ok {
		return on, true
	}
	b, err := strconv.ParseBool(strings.TrimSpace(s))
	return b, err == nil
}

// Report is a short text for a server's log (standard error: standard output is the protocol). One line says what is on and off and
// where the policy is; each real problem has a line; names in the policy file that are not this server's groups are counted once.
func (r Result) Report() string {
	var on, off []string
	for _, s := range r.Resolution.States {
		name := strings.TrimPrefix(s.ID, "mcp.")
		if s.On {
			on = append(on, name)
		} else {
			off = append(off, fmt.Sprintf("%s (%s)", name, why(s.Decision)))
		}
	}
	sort.Strings(on)
	sort.Strings(off)
	policy := "none"
	if r.PolicyFound {
		policy = r.PolicyPath
	}
	var b strings.Builder
	fmt.Fprintf(&b, "features: on [%s]; off [%s]; policy file: %s; place: %s", strings.Join(on, " "), strings.Join(off, ", "), policy, r.Place)
	var unknown []string
	for _, p := range r.Problems {
		if p.Kind == featurecore.ProblemUnknownName {
			unknown = append(unknown, p.Name)
			continue
		}
		fmt.Fprintf(&b, "\nfeatures: problem: %s %s %s %s", p.Kind, p.Source, p.Name, p.Detail)
	}
	if len(unknown) > 0 {
		fmt.Fprintf(&b, "\nfeatures: %d name(s) in the inputs are not groups of this server: %s", len(unknown), strings.Join(unknown, " "))
	}
	return b.String()
}

// why is a short reason for an off group.
func why(d featurecore.Decision) string {
	switch d.Rule {
	case featurecore.RuleCeiling:
		return d.Source + " is off"
	case featurecore.RuleLimited:
		return "needs its exact name"
	case featurecore.RuleDefault:
		return "no input turned it on"
	}
	s := d.Source
	if d.Name != "" {
		s += " " + d.Name
	}
	if d.Tie {
		s += ", conflicting entries"
	}
	return s
}

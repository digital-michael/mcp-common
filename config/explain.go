package config

import (
	"encoding/json"

	featurecore "github.com/digital-michael/feature-core"
)

// Explanation is the answer as data: for each group whether it is on and the input that decided it, the problems found in the inputs,
// and the policy file consulted. A server prints it for `-features`, so a script (the placement document, the gateway check) asks the
// resolver itself instead of reading the inputs and guessing. It carries no secret: names, states, sources.
type Explanation struct {
	Place    string                `json:"place"`
	Policy   PolicyFile            `json:"policy"`
	States   []featurecore.State   `json:"states"`
	Problems []featurecore.Problem `json:"problems"`
}

// PolicyFile says which policy file was consulted and whether it exists.
type PolicyFile struct {
	Path  string `json:"path"`
	Found bool   `json:"found"`
}

// Explain returns the decision in the shape a script reads. States are in id order (the resolver's order); Problems is never null.
func (r Result) Explain() Explanation {
	e := Explanation{
		Place:    r.Place,
		Policy:   PolicyFile{Path: r.PolicyPath, Found: r.PolicyFound},
		States:   r.Resolution.States,
		Problems: r.Problems,
	}
	if e.States == nil {
		e.States = []featurecore.State{}
	}
	if e.Problems == nil {
		e.Problems = []featurecore.Problem{}
	}
	return e
}

// ExplainJSON is Explain as indented JSON, ending in a newline.
func (r Result) ExplainJSON() ([]byte, error) {
	b, err := json.MarshalIndent(r.Explain(), "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

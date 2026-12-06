// Package config decides which tool groups a server offers, by the one set of rules in feature-core.
//
// Each group is a feature named "mcp.<group>". Resolve reads MCP_TOOLS_<GROUP> (false is a ceiling and true names the group), the
// person's policy file (features.json in the config folder, found through config-core) and the default (the FEATURES_DEFAULT
// variable of the layout's prefix), and says which groups are on and why. Nothing turns a group on by being forgotten: with no input
// naming a group, it is off. A group in the opt-in list is turned on only by its own name, never by a "*".
//
// # Goals
//
//   - One answer for every server, from one place, with the deciding input for each group.
//   - Fail closed: an unset, malformed or refused input never turns a group on.
//   - Domain switches driven by the names a binary's registry actually has, with no code change when a domain is added.
//
// # Non-goals
//
//   - Access control. Enablement is operational (what this process offers), not a security boundary; tiers are the boundary.
//   - Reading or writing the policy file's contents beyond what feature-core does. The file is the person's; a model's file tools
//     cannot write it (see pathguard).
//
// # Boundaries
//
// Owns: the MCP_TOOLS_<GROUP> convention, its mapping to features, and the report a server logs.
// Depends on: feature-core and config-core.
// Used by: bootstrap, and every server that keeps its own list of groups (mcp-local).
package config

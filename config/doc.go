// Package config reads which tool domains are switched on.
//
// Enabled says whether one group is on, and LoadEnabled does so for a list of domains, read from
// the environment variable MCP_TOOLS_<DOMAIN> in upper case. An unset or malformed value means
// enabled, so a forgotten variable never silently removes a domain. OptIn is the same switch for
// a group that is off unless asked for: unset or malformed means off.
//
// # Goals
//
//   - Domain switches driven by the names a binary's registry actually has, with no code change
//     when a domain is added.
//
// # Non-goals
//
//   - Access control. Enablement is operational (what this process offers), not a security
//     boundary; tiers are the boundary.
//   - Configuration beyond domain switches.
//
// # Boundaries
//
// Owns: the MCP_TOOLS_<DOMAIN> convention and its default.
// Depends on: the standard library only.
// Used by: bootstrap, and every server that keeps its own list of groups (mcp-local).
package config

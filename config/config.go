package config

import (
	"os"
	"strconv"
	"strings"
)

// LoadEnabled returns an enabled/disabled flag for each of the given domain
// names, read by Enabled from MCP_TOOLS_<UPPERCASED_DOMAIN>. An unset or
// malformed value defaults to enabled (fail-open), which preserves today's
// operational behavior. Changing that default is a separate, planned
// change, not part of this package.
func LoadEnabled(domains []string) map[string]bool {
	enabled := make(map[string]bool, len(domains))
	for _, domain := range domains {
		enabled[domain] = Enabled(domain)
	}
	return enabled
}

// Enabled says whether a tool group is on, read from MCP_TOOLS_<UPPERCASED_NAME>. An unset or malformed value means on (fail-open).
// This is the one reader of the group switch: every server, whatever its own Config type, asks here.
func Enabled(name string) bool {
	val, ok := os.LookupEnv("MCP_TOOLS_" + strings.ToUpper(name))
	if !ok {
		return true
	}
	b, err := strconv.ParseBool(val)
	if err != nil {
		return true // malformed -> fail open, matches the existing behavior
	}
	return b
}

// OptIn says whether a tool group that is off unless asked for is on: only MCP_TOOLS_<UPPERCASED_NAME> set to a true value turns it on;
// unset or malformed means off (fail closed). It is for a group that changes something the user did not expect to be changed, such as
// a tool that writes into the editor.
func OptIn(name string) bool {
	val, ok := os.LookupEnv("MCP_TOOLS_" + strings.ToUpper(name))
	if !ok {
		return false
	}
	b, err := strconv.ParseBool(val)
	return err == nil && b
}

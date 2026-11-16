package config

import (
	"fmt"
	"regexp"
	"strings"
)

var localMachineAliasPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,127}$`)

// ValidateLocalMachineAlias rejects names that cannot be one unambiguous ID prefix.
func ValidateLocalMachineAlias(alias string) error {
	if !localMachineAliasPattern.MatchString(alias) || alias == "local" || alias == "." || alias == ".." || strings.HasSuffix(alias, "-") {
		return fmt.Errorf("local_machine_alias must be 1-128 lowercase ASCII letters, digits or hyphens, start and end with a letter or digit, and not be 'local'")
	}
	return nil
}

// LocalSessionIDPrefix is configured independently of the installation owner and display label.
func (c Config) LocalSessionIDPrefix() string {
	if c.LocalMachineAlias == "" {
		return ""
	}
	return c.LocalMachineAlias + "~"
}

// IsLocalSessionID checks the ID namespace only. Callers must also verify archive ownership.
func (c Config) IsLocalSessionID(id string) bool {
	host, _, qualified := strings.Cut(id, "~")
	return !qualified && c.LocalMachineAlias == "" || qualified && host == c.LocalMachineAlias
}

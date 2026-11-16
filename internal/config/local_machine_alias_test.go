package config

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestLocalMachineAliasConfig(t *testing.T) {
	cfg, err := Default()
	require.NoError(t, err)
	require.NoError(t, cfg.applyConfigTOML(`local_machine_alias = "laptop-a"`))
	assert.Equal(t, "laptop-a~", cfg.LocalSessionIDPrefix())
	assert.True(t, cfg.IsLocalSessionID("laptop-a~codex:x"))
	assert.False(t, cfg.IsLocalSessionID("server-a~codex:x"))
	assert.False(t, cfg.IsLocalSessionID("codex:x"))
	for _, alias := range []string{"", "local", "host~x", "../host", "host name", "Host", "host-", "host_key"} {
		assert.Error(t, ValidateLocalMachineAlias(alias), alias)
	}
}

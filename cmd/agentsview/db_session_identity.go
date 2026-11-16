package main

import (
	"encoding/json/v2"

	"github.com/spf13/cobra"
	"go.kenn.io/agentsview/internal/config"
)

func newDBSessionIdentityCommand() *cobra.Command {
	return &cobra.Command{
		Use: "session-identity", Short: "Describe configured session IDs without opening the archive", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.LoadReadOnlyFor(config.ScopeLocal)
			if err != nil {
				return err
			}
			return json.MarshalWrite(cmd.OutOrStdout(), struct {
				SchemaVersion     int    `json:"schema_version"`
				IDScheme          string `json:"id_scheme"`
				LocalMachineAlias string `json:"local_machine_alias"`
				ImportProfile     string `json:"import_profile"`
				Version           string `json:"version"`
				Commit            string `json:"commit"`
			}{1, "source-alias-v1", cfg.LocalMachineAlias, "chatgpt-flat-to-agentsview-v1", version, commit})
		},
	}
}

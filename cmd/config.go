package cmd

import (
	"fmt"

	"github.com/hsanson/go-khard/internal/config"
	"github.com/spf13/cobra"
)

func newConfigCommand() *cobra.Command {
	command := &cobra.Command{Use: "config", Short: "Manage go-khard configuration"}
	command.AddCommand(&cobra.Command{
		Use:  "list-addressbooks",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig(cmd)
			if err != nil {
				return err
			}
			for _, source := range cfg.Addressbooks() {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\n", source.Name(), source.Path); err != nil {
					return err
				}
			}
			return nil
		},
	})
	command.AddCommand(&cobra.Command{
		Use: "from-vdirsyncer [path]", Short: "Import vdirsyncer collections and update khal compatibility",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := config.DefaultVdirsyncerPath()
			if len(args) > 0 {
				path = args[0]
			}
			return config.ImportVdirsyncer(path, appConfigPath(), sharedCalendarsPath(), compatibilityPath())
		},
	})
	return command
}

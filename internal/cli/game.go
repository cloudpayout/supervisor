package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newGameCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "game",
		Short: "Game-specific operator actions",
		Long: `Groups game-specific operator actions.

v1 supports Aviator only. Run "supervisor game scores --help" for the cumulative session history command.
Headed and headless instances use the same rules. Stand-in and live origins use the same rules.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("usage: supervisor game <subcommand>")
		},
	}
	cmd.AddCommand(newGameScoresCmd())
	return cmd
}

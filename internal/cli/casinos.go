package cli

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cloudpayout/supervisor/internal/casino"
)

func newCasinosCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "casinos",
		Short: "List supported casinos and available games",
		Long: `List all supported casinos and their available games as a plain-text tree.

Each supported casino appears on its own line, with each available game indented
beneath it as " - <game>", sorted alphabetically. Casinos with no available games
yet appear as a casino line with no child lines.

This command is offline and read-only and accepts no positional arguments.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := fmt.Fprint(os.Stdout, FormatCasinos(casino.List()))
			return err
		},
	}
}

// FormatCasinos renders supported casinos and their available games as a plain-text tree.
func FormatCasinos(casinos []casino.Casino) string {
	if len(casinos) == 0 {
		return "No casinos are supported.\n"
	}
	sorted := slices.Clone(casinos)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].ID < sorted[j].ID
	})
	var b strings.Builder
	for _, c := range sorted {
		b.WriteString(c.ID)
		b.WriteByte('\n')
		for _, g := range c.AvailableGames() {
			b.WriteString(" - ")
			b.WriteString(g)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

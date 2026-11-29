package cli

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cloudpayout/supervisor/internal/registry"
)

func newWatchLsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "ls",
		Short: "List active watch HTTP servers",
		Long: `List every running instance that currently serves a loopback watch URL.

Prints one line per active watch: instance ID, a tab, then the URL.

When nothing is watching, prints a message on standard error and exits successfully.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runWatchLs()
		},
	}
}

func runWatchLs() error {
	store := mustStore()
	var ids []string
	err := store.View(func(doc *registry.Document) error {
		for _, inst := range doc.Instances {
			if inst.State == registry.StateRunning {
				ids = append(ids, inst.ID)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(ids)

	layout, err := registry.Resolve()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), watchAdminDialBudget)
	defer cancel()

	var lines int
	for _, id := range ids {
		reply, err := dialWatchAdmin(ctx, layout.CaptureSocket(id), "WATCH_STATUS")
		if err != nil {
			continue
		}
		if reply.URL != "" && strings.HasPrefix(reply.URL, "http://127.0.0.1:") {
			fmt.Printf("%s\t%s\n", id, reply.URL)
			lines++
		}
	}
	if lines == 0 {
		fmt.Fprintln(os.Stderr, "No active watch streams.")
	}
	return nil
}
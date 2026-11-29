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

const watchStopAllToken = "all"

type watchStopKind int

const (
	watchStopStopped watchStopKind = iota
	watchStopNotActive
	watchStopFailed
)

func newWatchStopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stop <instance-id|all>",
		Short: "Stop watch HTTP servers without stopping instances",
		Long: `Stop the loopback watch stream for one instance, or every running instance.

  supervisor watch stop <instance-id>
  supervisor watch stop all

The token all stops every active watch and is not an instance ID.
Supervised browser instances keep running unless stopped separately.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runWatchStop(strings.TrimSpace(args[0]))
		},
	}
}

func runWatchStop(raw string) error {
	if raw == "" {
		return fmt.Errorf("instance ID required")
	}
	if raw == watchStopAllToken {
		return runWatchStopAll()
	}
	kind, err := stopWatchOne(raw)
	if err != nil {
		return err
	}
	switch kind {
	case watchStopStopped:
		fmt.Fprintf(os.Stderr, "stopped watch: %s\n", raw)
	case watchStopNotActive:
		fmt.Fprintf(os.Stderr, "watch not active: %s\n", raw)
	}
	return nil
}

func stopWatchOne(id string) (watchStopKind, error) {
	store := mustStore()
	var found bool
	err := store.View(func(doc *registry.Document) error {
		found = doc.Find(id) >= 0
		return nil
	})
	if err != nil {
		return watchStopFailed, err
	}
	if !found {
		return watchStopFailed, fmt.Errorf("instance not found: %s", id)
	}

	layout, err := registry.Resolve()
	if err != nil {
		return watchStopFailed, fmt.Errorf("watch stop failed: %s: %w", id, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), watchDialBudget)
	defer cancel()

	reply, err := dialWatchAdmin(ctx, layout.CaptureSocket(id), "WATCH_STOP")
	if err != nil {
		return watchStopFailed, fmt.Errorf("watch stop failed: %s: %w", id, err)
	}
	if reply.Stopped {
		return watchStopStopped, nil
	}
	if reply.None {
		return watchStopNotActive, nil
	}
	return watchStopFailed, fmt.Errorf("watch stop failed: %s: unexpected response", id)
}

func runWatchStopAll() error {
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
	if len(ids) == 0 {
		fmt.Fprintln(os.Stderr, "No instances are running.")
		return nil
	}

	var stopped, skipped int
	var fail error
	for _, id := range ids {
		kind, err := stopWatchOne(id)
		if err != nil {
			if fail == nil {
				fail = err
			}
			skipped++
			continue
		}
		switch kind {
		case watchStopStopped:
			stopped++
			fmt.Fprintf(os.Stderr, "stopped watch: %s\n", id)
		case watchStopNotActive:
			skipped++
			fmt.Fprintf(os.Stderr, "watch not active: %s\n", id)
		}
	}
	fmt.Fprintf(os.Stderr, "watch stop all: stopped %d, skipped %d (no active watch or unreachable)\n", stopped, skipped)
	return fail
}
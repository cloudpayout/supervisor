package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/cloudpayout/supervisor/internal/casino"
	"github.com/cloudpayout/supervisor/internal/registry"
	"github.com/cloudpayout/supervisor/internal/worker"
)

const gameScoresBudget = 15 * time.Second

func newGameScoresCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "scores <instance-id>",
		Short: "Print accumulated Aviator round history for a running instance",
		Long: `Prints one Aviator round multiplier per line from the live session history recorded after the game loads for the current instance run.

Pre-existing historical multipliers displayed on initial game load are excluded. Output is cumulative for the current instance run, oldest to newest, including multipliers no longer shown in the on-screen history strip. The instance ID is required. The command does not read standard input.

Only game aviator is supported. The instance must be running with Aviator ready (for onewin, registry entry ready, not entering). Headed and headless instances are both supported with no extra display-mode flag. Stand-in and live origins use the same rules.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGameScores(args[0])
		},
	}
	return cmd
}

func runGameScores(rawID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), gameScoresBudget)
	defer cancel()

	id := strings.TrimSpace(rawID)
	if id == "" {
		return fmt.Errorf("instance ID required")
	}
	if !singlePathSegment(id) {
		return fmt.Errorf("instance not found: %s", id)
	}

	store := mustStore()
	var inst *registry.Instance
	err := store.View(func(doc *registry.Document) error {
		i := doc.Find(id)
		if i < 0 {
			return nil
		}
		cp := doc.Instances[i]
		inst = &cp
		return nil
	})
	if err != nil {
		return err
	}
	if inst == nil {
		return fmt.Errorf("instance not found: %s", id)
	}
	if inst.State != registry.StateRunning {
		return fmt.Errorf("instance not running: %s", id)
	}
	game := ""
	if inst.Casino != "" {
		found, lookupErr := casino.Lookup(inst.Casino)
		if lookupErr == nil {
			game = found.Game
		}
	}
	if game != "aviator" {
		return fmt.Errorf("game scores failed: %s: not aviator", id)
	}
	if inst.Entry != "ready" {
		return fmt.Errorf("game scores failed: %s: aviator not ready", id)
	}

	layout, err := registry.Resolve()
	if err != nil {
		return fmt.Errorf("game scores failed: %s: %w", id, err)
	}
	scores, err := fetchScores(ctx, layout.CaptureSocket(id))
	if err != nil {
		if strings.Contains(err.Error(), "aviator not ready") {
			return fmt.Errorf("game scores failed: %s: aviator not ready", id)
		}
		return fmt.Errorf("game scores failed: %s: %w", id, err)
	}
	for _, line := range scores {
		if _, err := fmt.Fprintln(os.Stdout, strings.TrimSpace(line)); err != nil {
			return fmt.Errorf("game scores failed: %s: %w", id, err)
		}
	}
	return nil
}

func fetchScores(ctx context.Context, socketPath string) ([]string, error) {
	var last error
	for {
		if err := ctx.Err(); err != nil {
			if last != nil {
				return nil, last
			}
			return nil, err
		}
		scores, err := fetchScoresOnce(ctx, socketPath)
		if err == nil || !socketNotReady(err) {
			return scores, err
		}
		last = err
		timer := time.NewTimer(20 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, last
		case <-timer.C:
		}
	}
}

func fetchScoresOnce(ctx context.Context, socketPath string) ([]string, error) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", socketPath)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if _, err := io.WriteString(conn, "SCORES\n"); err != nil {
		return nil, err
	}
	return worker.ReadScoresResponse(bufio.NewReader(conn))
}

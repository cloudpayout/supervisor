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

// sessionDateLayout is UTC YYYY-MM-DD HH:MM (FR-009).
const sessionDateLayout = "2006-01-02 15:04"

const (
	sessionBalanceBudget     = 12 * time.Second
	sessionBalanceRetryLimit = time.Second
)

func newSessionInfoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "info [instance-id]",
		Short: "Print casino, game, strategy, start time, activity state, and balance for an instance",
		Long: `Print six lines for one instance after reconciling the registry.

  casino: onewin
  game: aviator
  strategy: threelow
  date: 2026-11-26 09:15
  state: waiting
  balance: 150.25 USD

strategy is the bundled name for a strategy-backed run, or null.
date is UTC as YYYY-MM-DD HH:MM.
state is the current strategy activity (waiting, careful, betting), or null when no strategy is active.
balance shows the current account balance for a running, Aviator-ready onewin instance, or null when unavailable.
A missing instance ID is a usage error. An unknown ID is not found.
Success writes only those lines to standard output. Failures leave standard output empty.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := strings.TrimSpace(args[0])
			if id == "" {
				return fmt.Errorf("instance ID required")
			}
			return runSessionInfo(id)
		},
	}
}

// FormatSessionInfo renders the six operator lines (specs/019-session-data, amended by specs/029-states and specs/028-balance).
func FormatSessionInfo(inst registry.Instance, balance string) string {
	casinoID := "null"
	game := "null"
	if inst.Casino != "" {
		casinoID = inst.Casino
		if found, err := casino.Lookup(inst.Casino); err == nil && found.Game != "" {
			game = found.Game
		}
	}
	strategyName := "null"
	if inst.Strategy != "" {
		strategyName = inst.Strategy
	}
	state := "null"
	if inst.ActivityState != "" {
		state = inst.ActivityState
	}
	date := inst.CreatedAt.UTC().Format(sessionDateLayout)
	bal := worker.NormalizeBalance(balance)
	if bal == "" {
		bal = "null"
	}
	return fmt.Sprintf("casino: %s\ngame: %s\nstrategy: %s\ndate: %s\nstate: %s\nbalance: %s\n", casinoID, game, strategyName, date, state, bal)
}

func sessionBalanceEligible(inst registry.Instance) bool {
	if inst.State != registry.StateRunning || inst.Casino != "onewin" || inst.Entry != "ready" {
		return false
	}
	found, err := casino.Lookup(inst.Casino)
	return err == nil && found.Game == "aviator"
}

func runSessionInfo(id string) error {
	if !singlePathSegment(id) {
		return fmt.Errorf("instance not found: %s", id)
	}
	store := mustStore()
	var inst *registry.Instance
	err := store.Update(func(doc *registry.Document) error {
		registry.Apply(doc, time.Now().UTC())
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
	balance := ""
	if sessionBalanceEligible(*inst) {
		if layout, lerr := registry.Resolve(); lerr == nil {
			ctx, cancel := context.WithTimeout(context.Background(), sessionBalanceBudget)
			balance = fetchBalanceBestEffort(ctx, layout.CaptureSocket(id))
			cancel()
		}
	}
	_, err = fmt.Fprint(os.Stdout, FormatSessionInfo(*inst, balance))
	return err
}

func fetchBalanceBestEffort(ctx context.Context, socketPath string) string {
	retryDeadline := time.Now().Add(sessionBalanceRetryLimit)
	for {
		if ctx.Err() != nil {
			return ""
		}
		bal, err := fetchBalanceOnce(ctx, socketPath)
		if err == nil {
			return bal
		}
		if !socketNotReady(err) || time.Now().After(retryDeadline) {
			return ""
		}
		timer := time.NewTimer(20 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ""
		case <-timer.C:
		}
	}
}

func fetchBalanceOnce(ctx context.Context, socketPath string) (string, error) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", socketPath)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if _, err := io.WriteString(conn, "BALANCE\n"); err != nil {
		return "", err
	}
	return worker.ReadBalanceResponse(bufio.NewReader(conn))
}

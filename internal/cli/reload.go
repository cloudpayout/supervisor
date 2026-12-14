package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/cloudpayout/supervisor/internal/browser"
	"github.com/cloudpayout/supervisor/internal/logfmt"
	"github.com/cloudpayout/supervisor/internal/proc"
	"github.com/cloudpayout/supervisor/internal/registry"
	"github.com/cloudpayout/supervisor/internal/session"
	"github.com/cloudpayout/supervisor/internal/worker"
)

const reloadSessionDialBudget = 5 * time.Second

var (
	errAutoReloadNoop      = errors.New("auto-reload no-op")
	errReloadAbortedByStop = errors.New("reload aborted: instance stopped concurrently")
)

type reloadOptions struct {
	ID               string
	Force            bool
	Auto             bool
	ExpectedOwnerPID int
	Cooldown         time.Duration
}

func newReloadCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "reload <instance-id>",
		Short: "Completely restart a running instance to reset memory usage",
		Long: `Completely restart a running supervised browser instance under the same instance ID.

Terminates the existing worker and Chrome browser process tree, removes the old
temporary browser profile, and launches a fresh isolated browser session so memory
(RAM) usage starts again from a fresh baseline.

All original startup options (--headless, --no-lightweight, --memory-limit,
--threshold) and any active casino/game/strategy session configuration are
preserved automatically, even if the original session file is no longer on disk.

By default, reload refuses strategy-backed instances currently in the careful or
betting activity state to avoid disrupting imminent or active bets. Pass --force
to override this guard and reload immediately.

The instance ID is required. The command does not prompt on standard input.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runReload(args[0], force)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "Reload even if activity state is careful or betting")
	return cmd
}

func runReload(rawID string, force bool) error {
	return executeReload(reloadOptions{
		ID:    rawID,
		Force: force,
	})
}

func runAutoReload(rawID string, ownerPID int, cooldown time.Duration) error {
	return executeReload(reloadOptions{
		ID:               rawID,
		Auto:             true,
		ExpectedOwnerPID: ownerPID,
		Cooldown:         cooldown,
	})
}

func executeReload(opts reloadOptions) error {
	id := strings.TrimSpace(opts.ID)
	if id == "" {
		return fmt.Errorf("instance ID required")
	}
	if !singlePathSegment(id) {
		if opts.Auto {
			return nil
		}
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
		if opts.Auto {
			return nil
		}
		return fmt.Errorf("instance not found: %s", id)
	}
	if inst.State != registry.StateRunning {
		if opts.Auto {
			return nil
		}
		return fmt.Errorf("instance not running: %s", id)
	}
	if opts.Auto {
		if opts.ExpectedOwnerPID > 0 && inst.OwnerPID != opts.ExpectedOwnerPID {
			return nil
		}
		if inst.MemoryLimitBytes == 0 || inst.InAutoReloadCooldown(time.Now().UTC(), opts.Cooldown) {
			return nil
		}
		if inst.ActivityState == "careful" || inst.ActivityState == "betting" {
			return nil
		}
	} else if err := checkReloadActivityGuard(id, inst.ActivityState, opts.Force); err != nil {
		return err
	}

	layout, err := registry.Resolve()
	if err != nil {
		if opts.Auto {
			logAutoReloadError(inst.LogPath, nil, "auto-reload failed before teardown: "+err.Error())
		}
		return fmt.Errorf("reload failed: %s: %w", id, err)
	}
	logPath := inst.LogPath
	if logPath == "" {
		logPath = layout.LogPath(id)
	}

	headless := inst.Headless != nil && *inst.Headless
	if headless {
		if !opts.Auto && os.Getenv("CHROME_PATH") != "" {
			fmt.Fprintln(os.Stderr, "headless ignores CHROME_PATH; using bundled chrome-headless-shell")
		}
		if err := browser.PreflightHeadless(); err != nil {
			if opts.Auto {
				logAutoReloadError(logPath, nil, "auto-reload failed before teardown: "+err.Error())
			}
			return err
		}
	} else if err := browser.Preflight(); err != nil {
		if opts.Auto {
			logAutoReloadError(logPath, nil, "auto-reload failed before teardown: "+err.Error())
		}
		return err
	}

	var sessionRaw []byte
	var secrets []string
	if inst.Casino != "" {
		ctx, cancel := context.WithTimeout(context.Background(), reloadSessionDialBudget)
		raw, ferr := fetchSessionConfig(ctx, layout.CaptureSocket(id))
		cancel()
		if ferr != nil {
			if opts.Auto {
				logAutoReloadError(logPath, nil, "auto-reload failed before teardown: "+ferr.Error())
			}
			return fmt.Errorf("reload failed: %s: %w", id, ferr)
		}
		snap, serr := session.DecodeSnapshot(raw)
		if serr != nil {
			if opts.Auto {
				logAutoReloadError(logPath, nil, "auto-reload failed before teardown: "+serr.Error())
			}
			return fmt.Errorf("reload failed: %s: %w", id, serr)
		}
		secrets = snap.CookieSecrets()
		if !snap.HasSession || snap.Casino != inst.Casino || (inst.ResolvedGame() != "" && snap.Game != "" && snap.Game != inst.ResolvedGame()) {
			if opts.Auto {
				logAutoReloadError(logPath, secrets, "auto-reload failed before teardown: active session mismatch")
			}
			return fmt.Errorf("reload failed: %s: active session mismatch", id)
		}
		sessionRaw = raw
	}

	// Atomic CAS transition to StateStopping serializes concurrent reloads, claims
	// ownership for this reloader PID, and closes any TOCTOU window before teardown.
	reloaderPID := os.Getpid()
	err = store.Update(func(doc *registry.Document) error {
		i := doc.Find(id)
		if i < 0 {
			if opts.Auto {
				return errAutoReloadNoop
			}
			return fmt.Errorf("instance not found: %s", id)
		}
		cur := &doc.Instances[i]
		if cur.State != registry.StateRunning || cur.OwnerPID != inst.OwnerPID {
			if opts.Auto {
				return errAutoReloadNoop
			}
			if cur.State != registry.StateRunning {
				return fmt.Errorf("instance not running: %s", id)
			}
			return fmt.Errorf("reload failed: %s: instance changed while reloading", id)
		}
		if opts.Auto {
			if cur.MemoryLimitBytes == 0 || cur.InAutoReloadCooldown(time.Now().UTC(), opts.Cooldown) {
				return errAutoReloadNoop
			}
			if cur.ActivityState == "careful" || cur.ActivityState == "betting" {
				return errAutoReloadNoop
			}
		} else if err := checkReloadActivityGuard(id, cur.ActivityState, opts.Force); err != nil {
			return err
		}
		cur.State = registry.StateStopping
		cur.OwnerPID = reloaderPID
		cur.BrowserPID = 0
		return nil
	})
	if err != nil {
		if errors.Is(err, errAutoReloadNoop) {
			return nil
		}
		return err
	}

	// Defer SIGTERM/SIGINT across teardown so a concurrent `supervisor stop`
	// still lets us finish killing the old processes/profile before aborting.
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(sigCh)

	proc.Terminate(inst.OwnerPID)
	proc.Terminate(inst.BrowserPID)
	proc.KillByProfile(inst.ProfileDir)
	browser.RemoveProfile(inst.ProfileDir)
	_ = os.Remove(layout.CaptureSocket(id))

	select {
	case <-sigCh:
		if opts.Auto {
			logAutoReloadNotice(logPath, secrets, "auto-reload aborted: instance stopped concurrently")
			return nil
		}
		return fmt.Errorf("reload failed: %s: instance stopped concurrently", id)
	default:
	}

	profile := inst.ProfileDir
	if profile == "" {
		profile = layout.ProfileDir(id)
	}

	now := time.Now().UTC()
	err = store.Update(func(doc *registry.Document) error {
		i := doc.Find(id)
		if i < 0 || doc.Instances[i].State != registry.StateStopping || doc.Instances[i].OwnerPID != reloaderPID {
			return errReloadAbortedByStop
		}
		if err := browser.EnsureDirs(profile); err != nil {
			return err
		}
		lastAuto := inst.LastAutoReloadAt
		if opts.Auto {
			lastAuto = &now
		}
		next := registry.Instance{
			ID:                     id,
			State:                  registry.StateStarting,
			CreatedAt:              inst.CreatedAt,
			ReloadedAt:             &now,
			LastAutoReloadAt:       lastAuto,
			ProfileDir:             profile,
			LogPath:                logPath,
			Headless:               inst.Headless,
			Casino:                 inst.Casino,
			Game:                   inst.Game,
			MemoryLimitBytes:       inst.MemoryLimitBytes,
			MemoryThresholdPercent: inst.MemoryThresholdPercent,
			Lightweight:            inst.Lightweight,
		}
		if doc.SchemaVersion < registry.SchemaVersionV2 {
			doc.SchemaVersion = registry.SchemaVersionV2
		}
		doc.Instances[i] = next
		return nil
	})
	if err != nil {
		if errors.Is(err, errReloadAbortedByStop) {
			if opts.Auto {
				logAutoReloadNotice(logPath, secrets, "auto-reload aborted: instance stopped concurrently")
				return nil
			}
			return fmt.Errorf("reload failed: %s: instance stopped concurrently", id)
		}
		rollbackStart(store, id, profile)
		if opts.Auto {
			logAutoReloadError(logPath, secrets, "auto-reload failed after teardown: "+err.Error())
		}
		return fmt.Errorf("reload failed: %s: %w", id, err)
	}

	logf, err := browser.LogFile(logPath)
	if err != nil {
		rollbackStart(store, id, profile)
		if opts.Auto {
			logAutoReloadError(logPath, secrets, "auto-reload failed after teardown: "+err.Error())
		}
		return fmt.Errorf("reload failed: %s: %w", id, err)
	}
	_ = logf.Close()

	args := []string{"worker", "run", "--id", id, "--log-path", logPath, "--reloaded"}
	if opts.Auto {
		args = append(args, "--auto-reloaded")
	}
	if headless {
		args = append(args, "--headless")
	}
	if len(sessionRaw) > 0 {
		args = append(args, "--session-stdin")
	}

	devnull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		rollbackStart(store, id, profile)
		if opts.Auto {
			logAutoReloadError(logPath, secrets, "auto-reload failed after teardown: "+err.Error())
		}
		return fmt.Errorf("reload failed: %s: %w", id, err)
	}
	defer devnull.Close()

	var pr, pw *os.File
	if len(sessionRaw) > 0 {
		pr, pw, err = os.Pipe()
		if err != nil {
			rollbackStart(store, id, profile)
			if opts.Auto {
				logAutoReloadError(logPath, secrets, "auto-reload failed after teardown: "+err.Error())
			}
			return fmt.Errorf("reload failed: %s: %w", id, err)
		}
	}

	w := exec.Command(os.Args[0], args...)
	w.Stdout = devnull
	w.Stderr = devnull
	if pr != nil {
		w.Stdin = pr
	}
	w.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := w.Start(); err != nil {
		if pr != nil {
			_ = pr.Close()
			_ = pw.Close()
		}
		rollbackStart(store, id, profile)
		if opts.Auto {
			logAutoReloadError(logPath, secrets, "auto-reload failed after teardown: start worker: "+err.Error())
		}
		return fmt.Errorf("reload failed: %s: start worker: %w", id, err)
	}
	if pr != nil {
		_ = pr.Close()
		_, werr := pw.Write(sessionRaw)
		cerr := pw.Close()
		if werr != nil || cerr != nil {
			if werr == nil {
				werr = cerr
			}
			proc.Terminate(w.Process.Pid)
			_ = w.Process.Release()
			rollbackStart(store, id, profile)
			if opts.Auto {
				logAutoReloadError(logPath, secrets, "auto-reload failed after teardown: transfer session: "+werr.Error())
			}
			return fmt.Errorf("reload failed: %s: transfer session: %w", id, werr)
		}
	}
	_ = w.Process.Release()
	if !opts.Auto {
		fmt.Println(id)
	}
	return nil
}

func logAutoReloadError(logPath string, secrets []string, msg string) {
	if logPath == "" {
		return
	}
	if sink, err := logfmt.Open(logPath, secrets); err == nil {
		sink.Error(msg)
		_ = sink.Close()
	}
}

func logAutoReloadNotice(logPath string, secrets []string, msg string) {
	if logPath == "" {
		return
	}
	if sink, err := logfmt.Open(logPath, secrets); err == nil {
		sink.Notice(msg)
		_ = sink.Close()
	}
}

func checkReloadActivityGuard(id, activityState string, force bool) error {
	if force {
		return nil
	}
	if activityState == "careful" || activityState == "betting" {
		return fmt.Errorf("cannot reload instance %s: activity state is %s (use --force to reload anyway)", id, activityState)
	}
	return nil
}

func fetchSessionConfig(ctx context.Context, socketPath string) ([]byte, error) {
	var last error
	for {
		if err := ctx.Err(); err != nil {
			if last != nil {
				return nil, last
			}
			return nil, err
		}
		raw, err := fetchSessionConfigOnce(ctx, socketPath)
		if err == nil || !socketNotReady(err) {
			return raw, err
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

func fetchSessionConfigOnce(ctx context.Context, socketPath string) ([]byte, error) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", socketPath)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if _, err := io.WriteString(conn, "SESSION_CONFIG\n"); err != nil {
		return nil, err
	}
	return worker.ReadSessionConfigResponse(bufio.NewReader(conn))
}

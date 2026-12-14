package cli

import (
	"github.com/spf13/cobra"

	"github.com/cloudpayout/supervisor/internal/worker"
)

func newWorkerCmd() *cobra.Command {
	workerCmd := &cobra.Command{
		Use:    "worker",
		Short:  "Internal instance owner",
		Hidden: true,
	}
	var id string
	var headless bool
	var sessionFile string
	var sessionStdin bool
	var logPath string
	var reloaded bool
	var autoReloaded bool
	run := &cobra.Command{
		Use:    "run",
		Hidden: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := openStore()
			if err != nil {
				return err
			}
			return worker.RunWithOptions(store, id, worker.RunOptions{
				SessionFile:  sessionFile,
				SessionStdin: sessionStdin,
				LogPath:      logPath,
				Reloaded:     reloaded,
				AutoReloaded: autoReloaded,
			})
		},
	}
	run.Flags().StringVar(&id, "id", "", "instance id")
	run.Flags().BoolVar(&headless, "headless", false, "headless mode")
	// FR-001: the worker receives the session file path, not the document.
	run.Flags().StringVar(&sessionFile, "session-file", "", "path to the session file")
	run.Flags().BoolVar(&sessionStdin, "session-stdin", false, "read session snapshot from stdin")
	run.Flags().StringVar(&logPath, "log-path", "", "instance log file")
	run.Flags().BoolVar(&reloaded, "reloaded", false, "instance was reloaded")
	run.Flags().BoolVar(&autoReloaded, "auto-reloaded", false, "instance was automatically reloaded")
	_ = run.MarkFlagRequired("id")
	_ = run.MarkFlagRequired("log-path")
	workerCmd.AddCommand(run)

	var autoID string
	var autoOwnerPID int
	autoReload := &cobra.Command{
		Use:    "auto-reload",
		Hidden: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAutoReload(autoID, autoOwnerPID, worker.EffectiveAutoReloadCooldown())
		},
	}
	autoReload.Flags().StringVar(&autoID, "id", "", "instance id")
	autoReload.Flags().IntVar(&autoOwnerPID, "owner-pid", 0, "expected owner PID")
	_ = autoReload.MarkFlagRequired("id")
	_ = autoReload.MarkFlagRequired("owner-pid")
	workerCmd.AddCommand(autoReload)

	return workerCmd
}

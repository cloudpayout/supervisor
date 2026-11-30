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

	"github.com/cloudpayout/supervisor/internal/registry"
)

const htmlBudget = 15 * time.Second
const maxHTMLBundle = 64 << 20

// newHTMLCmd saves a page bundle for a running instance (022 FR-001, FR-013).
func newHTMLCmd() *cobra.Command {
	var output string
	cmd := &cobra.Command{
		Use:   "html <instance-id>",
		Short: "Save the HTML of a running instance's current page",
		Long: `Saves a page bundle for the document a running instance is showing.

The instance ID is required. The command does not prompt.

The bundle is a host-named directory containing index.html, frames/, and assets/.
The file name is the page host. about:blank and other pages without a host use
document. If that directory already exists, a timestamp suffix is added instead
of replacing it.

Linked styles, scripts, and images are saved when the page can download them.
Downloads that fail are omitted and do not fail the command. Cross-origin frames
that cannot be read are omitted.

With no --output, the bundle is created in the current directory. --output and
-o set the parent directory and may be relative or absolute.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runHTML(cmd.Flags().Changed("output"), output, args[0])
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "", "Parent directory for the bundle (optional)")
	return cmd
}

// runHTML saves one running instance within 15 seconds (022 FR-004, FR-010, FR-012).
func runHTML(outputSet bool, output, rawID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), htmlBudget)
	defer cancel()

	id := strings.TrimSpace(rawID)
	if id == "" {
		return fmt.Errorf("instance ID required")
	}
	if outputSet && strings.TrimSpace(output) == "" {
		return fmt.Errorf("output path required")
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

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("html failed: %s: %w", id, err)
	}
	parent, prefix, err := ResolveHTMLParent(cwd, outputSet, output)
	if err != nil {
		if outputSet && strings.TrimSpace(output) == "" {
			return err
		}
		return fmt.Errorf("html failed: %s: %w", id, err)
	}

	layout, err := registry.Resolve()
	if err != nil {
		return fmt.Errorf("html failed: %s: %w", id, err)
	}
	payload, err := fetchBundle(ctx, layout.CaptureSocket(id))
	if err != nil {
		return fmt.Errorf("html failed: %s: %w", id, err)
	}
	printed, err := PublishHTMLBundle(parent, prefix, payload, time.Now())
	if err != nil {
		return fmt.Errorf("html failed: %s: %w", id, err)
	}
	fmt.Println(printed)
	return nil
}

func fetchBundle(ctx context.Context, socketPath string) ([]byte, error) {
	var last error
	for {
		if err := ctx.Err(); err != nil {
			if last != nil {
				return nil, last
			}
			return nil, err
		}
		payload, err := fetchBundleOnce(ctx, socketPath)
		if err == nil || !socketNotReady(err) {
			return payload, err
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

func fetchBundleOnce(ctx context.Context, socketPath string) ([]byte, error) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", socketPath)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if _, err := io.WriteString(conn, "HTML_SAVE\n"); err != nil {
		return nil, err
	}
	return readBundle(bufio.NewReader(conn))
}

func readBundle(br *bufio.Reader) ([]byte, error) {
	line, err := br.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if strings.HasPrefix(line, "ERR ") || line == "ERR" {
		return nil, fmt.Errorf("%s", strings.TrimSpace(strings.TrimPrefix(line, "ERR")))
	}
	var n int
	if _, err := fmt.Sscanf(line, "OK %d", &n); err != nil || n <= 0 || n > maxHTMLBundle {
		return nil, fmt.Errorf("bad html response")
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(br, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

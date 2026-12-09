package app

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
)

// TestCopyEmitsOSC52OverAPTY builds kvx, runs it on a real pseudo-terminal and
// presses c, then checks the bytes the terminal actually received.
//
// The model tests only prove the command is returned; Bubble Tea skips
// rendering entirely when its output is not a terminal, so nothing below the
// model is covered without a pty. --debug once wrote to stderr for the same
// reason: no test had a terminal to notice.
func TestCopyEmitsOSC52OverAPTY(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a binary")
	}

	bin := filepath.Join(t.TempDir(), "kvx")
	build := exec.Command("go", "build", "-o", bin, "../../cmd/kvx")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}

	cmd := exec.Command(bin, "--demo", "--subscription", "contoso-dev", "--vault", "kv-app-dev")
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 30, Cols: 120})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ptmx.Close() }()

	var (
		mu  sync.Mutex
		out bytes.Buffer
	)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				mu.Lock()
				out.Write(buf[:n])
				mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()

	press := func(s string, wait time.Duration) {
		_, _ = io.WriteString(ptmx, s)
		time.Sleep(wait)
	}

	time.Sleep(1500 * time.Millisecond) // let the fake data load
	press("\t", 400*time.Millisecond)   // focus the secret list
	press("j", 400*time.Millisecond)    // move the cursor so a secret is selected
	press("v", 900*time.Millisecond)    // load the value
	press("c", 700*time.Millisecond)    // copy (may only fetch)
	press("c", 700*time.Millisecond)    // copy for certain
	press("q", 500*time.Millisecond)

	_ = cmd.Process.Kill()
	_, _ = cmd.Process.Wait()

	mu.Lock()
	got := out.String()
	mu.Unlock()

	if len(got) < 1000 {
		t.Fatalf("the TUI does not seem to have rendered (%d bytes)", len(got))
	}
	t.Logf("saw value view: %v", strings.Contains(got, "Select the value"))
	t.Logf("saw copy notice: %v", strings.Contains(got, "Sent"))
	t.Logf("saw fetch notice: %v", strings.Contains(got, "Fetching"))
	t.Logf("saw osc52 prefix ]52: %v", strings.Contains(got, "]52"))
	if !strings.Contains(got, "\x1b]52;c;") {
		t.Fatalf("c did not put an OSC 52 sequence on the terminal (%d bytes captured)", len(got))
	}
}

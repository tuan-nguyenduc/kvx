// Command kvx is a terminal UI for browsing Azure Key Vault secrets.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"

	"github.com/tuan-nguyenduc/kvx/internal/app"
	"github.com/tuan-nguyenduc/kvx/internal/azure"
	"github.com/tuan-nguyenduc/kvx/internal/config"
	"github.com/tuan-nguyenduc/kvx/internal/version"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "kvx:", err)
		os.Exit(1)
	}
}

type flags struct {
	vault        string
	subscription string
	allowWrite   bool
	demo         bool
	debug        bool
	logFile      string
	timeout      time.Duration
	timeoutSet   bool
}

func newRootCmd() *cobra.Command {
	var f flags

	root := &cobra.Command{
		Use:   "kvx",
		Short: "Browse Azure Key Vault secrets from a terminal",
		Long: "kvx is a keyboard-driven terminal UI for Azure Key Vault secrets,\n" +
			"built for vaults behind private endpoints where the portal can't\n" +
			"reach the data plane.",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f.timeoutSet = cmd.Flags().Changed("timeout")
			return run(f)
		},
	}

	pf := root.PersistentFlags()
	pf.StringVar(&f.vault, "vault", "", "vault name to preselect")
	pf.StringVar(&f.subscription, "subscription", "", "subscription ID or name")
	pf.BoolVar(&f.allowWrite, "allow-write", false, "enable write actions (off by default)")
	pf.BoolVar(&f.demo, "demo", false, "run against in-memory fake data")
	pf.BoolVar(&f.debug, "debug", false, "write a redacted debug log to a file (values are never logged)")
	pf.StringVar(&f.logFile, "log-file", "", "path for the debug log (default: $TMPDIR/kvx-debug.log)")
	pf.DurationVar(&f.timeout, "timeout", 15*time.Second, "timeout for each Azure call")

	root.AddCommand(newDoctorCmd(&f))
	root.AddCommand(newExpiringCmd(&f))
	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print the kvx version",
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), version.String())
			return err
		},
	})
	return root
}

// newClient returns the fake in demo mode and the real SDK otherwise.
func newClient(f flags) (azure.Client, error) {
	if f.demo {
		return azure.NewFake(), nil
	}
	return azure.NewSDK()
}

// debugWriter opens the debug log. The TUI owns the terminal, so this must
// never be stderr: a log line would be painted over the panes. It returns a
// nil writer when --debug is off.
func debugWriter(f flags) (io.Writer, func(), error) {
	if !f.debug {
		return nil, func() {}, nil
	}
	path := f.logFile
	if path == "" {
		path = filepath.Join(os.TempDir(), "kvx-debug.log")
	}
	fh, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // the user chose this path
	if err != nil {
		return nil, func() {}, err
	}
	fmt.Fprintln(os.Stderr, "kvx: debug log:", path)
	return fh, func() { _ = fh.Close() }, nil
}

func run(f flags) error {
	cfg, err := config.Load()
	if err != nil {
		// A broken config should not block the TUI; say so and use defaults.
		fmt.Fprintln(os.Stderr, "kvx: ignoring config:", err)
		cfg = config.Default()
	}
	// Flags win over the config file.
	if f.subscription == "" {
		f.subscription = cfg.DefaultSubscription
	}
	if !f.timeoutSet {
		f.timeout = cfg.Timeout
	}

	client, err := newClient(f)
	if err != nil {
		return err
	}
	logw, closeLog, err := debugWriter(f)
	if err != nil {
		return err
	}
	defer closeLog()

	m := app.New(app.Options{
		Client:              client,
		Log:                 logw,
		Timeout:             f.timeout,
		AllowWrite:          f.allowWrite,
		Subscription:        f.subscription,
		Vault:               f.vault,
		Demo:                f.demo,
		TermProgram:         os.Getenv("TERM_PROGRAM"),
		FavoriteVaults:      cfg.FavoriteVaults,
		ClipboardClearAfter: cfg.ClipboardClearAfter,
	})
	_, err = tea.NewProgram(m).Run()
	return err
}

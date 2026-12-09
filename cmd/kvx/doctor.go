package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
)

func newDoctorCmd(f *flags) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor <vault-name>",
		Short: "Diagnose access to a vault from this machine",
		Long: "doctor checks sign-in, finds the vault, resolves its hostname,\n" +
			"compares that against the vault's network settings and tries a\n" +
			"list call — the usual reasons a private-endpoint vault is\n" +
			"unreachable from a jump host.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newClient(*f)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), f.timeout*5)
			defer cancel()

			d := azure.Doctor{Client: client, Classifier: azure.NewClassifier()}
			checks := d.Run(ctx, args[0])
			printChecks(cmd.OutOrStdout(), checks)

			for _, c := range checks {
				if c.Status == azure.CheckFail {
					// A failed check is the answer the user came for, not a
					// crash: report it and exit non-zero for scripts.
					os.Exit(1)
				}
			}
			return nil
		},
	}
}

// printChecks renders the report as an aligned checklist.
func printChecks(w io.Writer, checks []azure.Check) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, c := range checks {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\n", mark(c.Status), c.Name, c.Detail)
		if c.Hint != "" {
			_, _ = fmt.Fprintf(tw, "\t\t→ %s\n", c.Hint)
		}
	}
	_ = tw.Flush()
}

func mark(s azure.CheckStatus) string {
	switch s {
	case azure.CheckPass:
		return "✓"
	case azure.CheckWarn:
		return "!"
	case azure.CheckFail:
		return "✗"
	default:
		return "–"
	}
}

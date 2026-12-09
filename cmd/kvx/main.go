// Command kvx is a terminal UI for browsing Azure Key Vault secrets.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/tuan-nguyenduc/kvx/internal/version"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "kvx:", err)
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:          "kvx",
		Short:        "Browse Azure Key Vault secrets from a terminal",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print the kvx version",
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Fprintln(cmd.OutOrStdout(), version.String())
		},
	})
	return root
}

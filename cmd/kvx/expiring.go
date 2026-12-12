package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
	"github.com/tuan-nguyenduc/kvx/internal/ui"
)

func newExpiringCmd(f *flags) *cobra.Command {
	var days int

	cmd := &cobra.Command{
		Use:   "expiring",
		Short: "List secrets expiring soon across every vault you can read",
		Long: "expiring sweeps every vault in every visible subscription (or the\n" +
			"one given with --subscription) and lists the secrets that expire\n" +
			"within the window, soonest first. Already-expired secrets are\n" +
			"always included.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newClient(*f)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), f.timeout*10)
			defer cancel()

			subs, err := client.ListSubscriptions(ctx)
			if err != nil {
				return err
			}
			if f.subscription != "" {
				subs = filterSubscriptions(subs, f.subscription)
				if len(subs) == 0 {
					return fmt.Errorf("no subscription matches %q", f.subscription)
				}
			}

			rep, err := azure.FindExpiring(ctx, client, subs, time.Duration(days)*24*time.Hour, nil)
			if err != nil {
				return err
			}
			printExpiring(cmd.OutOrStdout(), rep, days)

			if len(rep.Items) > 0 {
				os.Exit(1) // non-zero so it can gate a pipeline
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&days, "days", 30, "how far ahead to look")
	return cmd
}

func filterSubscriptions(subs []azure.Subscription, want string) []azure.Subscription {
	var out []azure.Subscription
	for _, s := range subs {
		if s.ID == want || strings.EqualFold(s.Name, want) {
			out = append(out, s)
		}
	}
	return out
}

// printExpiring renders the report. It never prints a secret value: the sweep
// reads metadata only.
func printExpiring(w io.Writer, rep azure.ExpiringReport, days int) {
	if len(rep.Items) == 0 {
		_, _ = fmt.Fprintf(w, "Nothing expires in the next %d days (%d vaults scanned).\n", days, rep.Scanned)
	} else {
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "WHEN\tSECRET\tVAULT\tSUBSCRIPTION")
		for _, it := range rep.Items {
			when := "in " + ui.Until(*it.Secret.Expires)
			if it.Expired() {
				when = "EXPIRED"
			}
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", when, it.Secret.Name, it.Vault, it.Subscription)
		}
		_ = tw.Flush()
		_, _ = fmt.Fprintf(w, "\n%d secret(s) expiring within %d days, %d vaults scanned.\n",
			len(rep.Items), days, rep.Scanned)
	}

	if len(rep.Unreadable) > 0 {
		_, _ = fmt.Fprintf(w, "\n%d vault(s) could not be listed:\n", len(rep.Unreadable))
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		for _, u := range rep.Unreadable {
			_, _ = fmt.Fprintf(tw, "  %s\t%s\n", u.Vault, u.Reason)
			if u.Hint != "" {
				_, _ = fmt.Fprintf(tw, "  \t→ %s\n", u.Hint)
			}
		}
		_ = tw.Flush()
	}
}

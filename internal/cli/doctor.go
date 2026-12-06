package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/doctor"
)

func (a *App) newDoctorCommand() *cobra.Command {
	var online bool
	var asJSON bool
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check configuration and enabled integrations",
		Long: `Check the hop configuration and the integrations enabled in it.

The default doctor is offline: it validates config paths, kubeconfigs, SSH
inventory, git roots, container binaries, file sources, S3 profiles, issue
providers and app probes. Add --online to test cluster connectivity, SSH,
Docker/Podman, S3 buckets, provider APIs and live app health.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, path, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			report := doctor.Run(cmd.Context(), cfg, path, doctor.Options{Online: online, Timeout: timeout})
			if asJSON {
				if err := json.NewEncoder(cmd.OutOrStdout()).Encode(report); err != nil {
					return err
				}
			} else {
				writeDoctor(cmd, report)
			}
			if report.Errors > 0 {
				return fmt.Errorf("%d check(s) failed", report.Errors)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&online, "online", false, "test live connectivity and permissions")
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output")
	cmd.Flags().DurationVar(&timeout, "timeout", 8*time.Second, "timeout per online check")
	return cmd
}

func writeDoctor(cmd *cobra.Command, report doctor.Report) {
	out := cmd.OutOrStdout()
	writer := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	for _, check := range report.Checks {
		fmt.Fprintf(writer, "%s\t%s\t%s\n", doctorStatus(check.Status), check.Title, check.Detail)
		if strings.TrimSpace(check.Hint) != "" {
			fmt.Fprintf(writer, "\t\thint: %s\n", check.Hint)
		}
	}
	_ = writer.Flush()
	mode := "offline"
	if report.Online {
		mode = "online"
	}
	fmt.Fprintf(out, "\n%s · %d ok · %d warning · %d error · %d skipped · %s\n",
		mode, report.OK, report.Warnings, report.Errors, report.Skipped, time.Since(report.GeneratedAt).Round(time.Millisecond))
}

func doctorStatus(status doctor.Status) string {
	switch status {
	case doctor.OK:
		return "OK"
	case doctor.Warning:
		return "WARN"
	case doctor.Error:
		return "ERR"
	default:
		return "SKIP"
	}
}

package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/lazy-ants/remote-manager/internal/config"
	"github.com/lazy-ants/remote-manager/internal/output"
	"github.com/lazy-ants/remote-manager/internal/ssh"
	"github.com/spf13/cobra"
)

// validateInstance returns the name, "login possible" and "sudo possible" columns.
// Both checks together may take at most limit.
func validateInstance(client ssh.Executor, inst config.ServerInstance, limit time.Duration) []string {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()

	if result, err := client.Run(ctx, inst, "whoami"); err != nil || result == "" {
		return []string{inst.Name, "no", "n/a"}
	}
	if inst.SudoPassword == "" {
		return []string{inst.Name, "yes", "n/a"}
	}
	if result, err := client.RunWithSudo(ctx, inst, "whoami"); err != nil || result == "" {
		return []string{inst.Name, "yes", "no"}
	}
	return []string{inst.Name, "yes", "yes"}
}

func newValidateConfigCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "validate-config",
		Short: "Validate server instances config",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := setup(cmd)
			if err != nil {
				return err
			}
			defer client.Close()

			var rows [][]string
			total := len(cfg.Instances)

			for i, inst := range cfg.Instances {
				fmt.Fprintf(os.Stdout, "Checking %d of %d: %s\n", i+1, total, inst.Name)
				rows = append(rows, validateInstance(client, inst, timeout))
			}

			fmt.Fprintln(os.Stdout)
			output.RenderTableMultiCol(os.Stdout, rows, []string{"Name", "Login possible?", "Sudo possible?"})
			return nil
		},
	}
}

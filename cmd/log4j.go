package cmd

import (
	"github.com/lazy-ants/remote-manager/internal/runner"
	"github.com/spf13/cobra"
)

// log4jCommand lists Log4j core jars. It must not contain single quotes: sudo
// commands are wrapped in sh -c '...'. A directory that cannot be read, such as
// another user's FUSE mount, must not turn the whole search into an error.
const log4jCommand = `find / -path /proc -prune -o -name log4j-core\*.jar -print 2>/dev/null; true`

func newLog4jCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "log4j",
		Short: "Find Log4j core jars on the server [need sudo]",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, log4jCommand, true, nil, false, explainNoLog4j)
		},
	}
}

func explainNoLog4j(results []runner.Result) []runner.Result {
	for i := range results {
		if results[i].Value == "" {
			results[i].Value = "no log4j-core jar found"
		}
	}
	return results
}

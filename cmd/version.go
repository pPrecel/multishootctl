package cmd

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"
)

// Build information. Overridden at release time by GoReleaser via ldflags:
//
//	-X github.com/pPrecel/multishootctl/cmd.Version=...
//	-X github.com/pPrecel/multishootctl/cmd.Commit=...
//	-X github.com/pPrecel/multishootctl/cmd.Date=...
var (
	Version = "dev"
	Commit  = ""
	Date    = ""
)

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the msctl version and build information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "msctl %s\n", Version)
			fmt.Fprintf(out, "commit: %s\n", Commit)
			fmt.Fprintf(out, "built:  %s\n", Date)
			fmt.Fprintf(out, "go:     %s %s/%s\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)
			return nil
		},
	}
}

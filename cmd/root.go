package cmd

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/pPrecel/multishootctl/internal/config"
	"github.com/pPrecel/multishootctl/internal/garden"
	"github.com/pPrecel/multishootctl/internal/runner"
	"github.com/spf13/cobra"
)

func NewRootCommand() *cobra.Command {
	var kubeconfig string
	var parallelism int
	var raw bool
	var selector string
	var fieldSelector string

	cmd := &cobra.Command{
		Use:   "msctl [flags] -- <kubectl args...>",
		Short: "Run a kubectl command across every Gardener shoot in a project",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if kubeconfig == "" {
				kubeconfig = os.Getenv("MSCTL_GARDEN_KUBECONFIG")
			}
			if kubeconfig == "" {
				return fmt.Errorf("no garden kubeconfig: set --kubeconfig or MSCTL_GARDEN_KUBECONFIG")
			}
			return run(cmd.Context(), kubeconfig, parallelism, raw, selector, fieldSelector, args, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}

	cmd.Flags().StringVar(&kubeconfig, "kubeconfig", "", "path to the garden project kubeconfig (or set MSCTL_GARDEN_KUBECONFIG)")
	cmd.Flags().IntVar(&parallelism, "parallelism", 10, "maximum number of shoots to query concurrently")
	cmd.Flags().BoolVar(&raw, "raw", false, "disable the 'shoot> ' line prefix; stream kubectl output verbatim")
	cmd.Flags().StringVarP(&selector, "selector", "l", "", "selector (label query) to filter shoots on, supports '=', '==', and '!=' (e.g. -l key1=value1,key2=value2)")
	cmd.Flags().StringVar(&fieldSelector, "field-selector", "", "selector (field query) to filter shoots on, supports '=' and '!=' (e.g. --field-selector key1=value1,key2=value2)")
	cmd.Flags().SetInterspersed(false) // stop parsing at the first non-flag so kubectl flags pass through
	return cmd
}

func run(ctx context.Context, kubeconfig string, parallelism int, raw bool, selector, fieldSelector string, args []string, stdout, stderr io.Writer) error {
	client, err := garden.Load(kubeconfig)
	if err != nil {
		return err
	}

	project := config.ProjectNameFromNamespace(client.Namespace)
	if _, err := config.EnsureProjectDir(project); err != nil {
		return err
	}

	shoots, err := client.ListShoots(ctx, selector, fieldSelector)
	if err != nil {
		return err
	}

	if len(shoots) == 0 && (selector != "" || fieldSelector != "") {
		fmt.Fprintln(stderr, "no shoots matched the given selector")
		return nil
	}

	var targets []runner.Target
	var skipped int
	for i := range shoots {
		shoot := &shoots[i]
		ca, err := client.ClusterCA(ctx, shoot.Name)
		if err != nil {
			fmt.Fprintf(stderr, "skipping %s: %v\n", shoot.Name, err)
			skipped++
			continue
		}
		raw, err := garden.BuildKubeconfig(shoot, ca, client.GardenClusterIdentity)
		if err != nil {
			fmt.Fprintf(stderr, "skipping %s: %v\n", shoot.Name, err)
			skipped++
			continue
		}
		path, err := config.ShootKubeconfigPath(project, shoot.Name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			return err
		}
		targets = append(targets, runner.Target{Shoot: shoot.Name, Kubeconfig: path})
	}

	r := &runner.Runner{
		Parallelism: parallelism,
		Exec:        runner.DefaultExec,
		Out:         stdout,
		Err:         stderr,
		Raw:         raw,
	}
	summary := r.Run(ctx, targets, args)

	// Replay the stderr of every failed shoot together at the end, so failures
	// are not interleaved with the successful output above.
	if n := len(summary.Failures); n > 0 {
		noun := "shoots"
		if n == 1 {
			noun = "shoot"
		}
		fmt.Fprintf(stderr, "\n=== errors from %d failed %s ===\n", n, noun)
		for _, f := range summary.Failures {
			fmt.Fprintf(stderr, "\n--- %s ---\n", f.Shoot)
			stderr.Write(f.Stderr)
		}
	}

	fmt.Fprintf(stderr, "\nshoots: %d succeeded, %d failed, %d skipped\n",
		summary.Succeeded, summary.Failed, skipped)

	if summary.Failed > 0 || skipped > 0 {
		return fmt.Errorf("%d shoots failed, %d skipped", summary.Failed, skipped)
	}
	return nil
}

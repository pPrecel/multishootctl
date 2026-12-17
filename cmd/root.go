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
	var configPath string
	var parallelism int
	var raw bool
	var selector string
	var fieldSelectorFlag string
	var profile string
	var noErr bool

	cmd := &cobra.Command{
		Use:   "msctl [flags] -- <kubectl args...>",
		Short: "Run a kubectl command across every Gardener shoot in a project",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resolvedConfig, err := resolveConfigPath(configPath, os.Getenv("MSCTL_CONFIG"))
			if err != nil {
				return err
			}
			cfg, err := config.LoadFrom(resolvedConfig)
			if err != nil {
				return err
			}
			activeProfile, err := cfg.Resolve(profile)
			if err != nil {
				return err
			}

			kc := resolveKubeconfig(kubeconfig, os.Getenv("MSCTL_GARDEN_KUBECONFIG"), activeProfile)
			if kc == "" {
				if activeProfile != nil {
					return fmt.Errorf("no garden kubeconfig: profile %q sets no gardenKubeconfig, and neither --kubeconfig nor MSCTL_GARDEN_KUBECONFIG is set", activeProfile.Name)
				}
				return fmt.Errorf("no garden kubeconfig: set --kubeconfig, MSCTL_GARDEN_KUBECONFIG, or a profile with gardenKubeconfig")
			}

			var profileLabels, profileFields []string
			if activeProfile != nil {
				profileLabels = activeProfile.LabelSelectors
				profileFields = activeProfile.FieldSelectors
			}
			labelSelector := mergeSelectors(profileLabels, selector)
			fieldSelector := mergeSelectors(profileFields, fieldSelectorFlag)

			return run(cmd.Context(), kc, parallelism, raw, labelSelector, fieldSelector, args, noErr, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}

	cmd.Flags().StringVar(&kubeconfig, "kubeconfig", "", "path to the garden project kubeconfig (or set MSCTL_GARDEN_KUBECONFIG)")
	cmd.Flags().StringVar(&configPath, "config", "", "path to the config file (defaults to $HOME/.msctl/config.yaml; or set MSCTL_CONFIG)")
	cmd.Flags().IntVar(&parallelism, "parallelism", 10, "maximum number of shoots to query concurrently")
	cmd.Flags().BoolVar(&raw, "raw", false, "disable the '[shoot] ' line prefix; stream kubectl output verbatim")
	cmd.Flags().StringVarP(&selector, "selector", "l", "", "selector (label query) to filter shoots on, supports '=', '==', and '!=' (e.g. -l key1=value1,key2=value2)")
	cmd.Flags().StringVar(&fieldSelectorFlag, "field-selector", "", "selector (field query) to filter shoots on, supports '=' and '!=' (e.g. --field-selector key1=value1,key2=value2)")
	cmd.Flags().StringVarP(&profile, "profile", "p", "", "name of the profile in $HOME/.msctl/config.yaml to use (defaults to the config's defaultProfile)")
	cmd.Flags().BoolVar(&noErr, "no-err", false, "suppress shoots' stderr and exit 0 on kubectl failures; internal msctl errors still fail")
	cmd.Flags().SetInterspersed(false) // stop parsing at the first non-flag so kubectl flags pass through
	cmd.AddCommand(newVersionCommand())
	return cmd
}

func run(ctx context.Context, kubeconfig string, parallelism int, raw bool, selector, fieldSelector string, args []string, noErr bool, stdout, stderr io.Writer) error {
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
		Err:         shootErrWriter(stderr, noErr),
		Raw:         raw,
	}
	summary := r.Run(ctx, targets, args)

	if runFailed(noErr, summary.Failed, skipped) {
		return fmt.Errorf("%d shoots failed, %d skipped", summary.Failed, skipped)
	}
	return nil
}

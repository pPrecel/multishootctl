# multishootctl

[![CI](https://github.com/pPrecel/multishootctl/actions/workflows/ci.yaml/badge.svg)](https://github.com/pPrecel/multishootctl/actions/workflows/ci.yaml)

`multishootctl` (binary `msctl`) runs a `kubectl` command against every Gardener Shoot in a project at once. Given one garden project kubeconfig, it discovers all Shoots in the project, assembles a per-shoot kubeconfig, and runs the command against each Shoot in parallel. Every output line is prefixed with the Shoot name, so you can tell the clusters apart.

The tool suits a hub-and-spoke topology where many clusters live in a single Gardener project and you want one answer across all of them, for example "list all Pods in every cluster".

## Prerequisites

- `kubectl` on your `PATH`.
- `kubectl-gardenlogin` on your `PATH`. The generated per-shoot kubeconfigs use a gardenlogin exec credential, so `kubectl` calls `kubectl-gardenlogin` to mint a short-lived client certificate. For installation, see the [gardenlogin repository](https://github.com/gardener/gardenlogin).
- A garden project kubeconfig, for example the file downloaded from the Gardener dashboard.

## Installation

Install with Homebrew:

```bash
brew install pPrecel/tap/msctl
```

Or install the binary with Go:

```bash
go install github.com/pPrecel/multishootctl@latest
```

## Usage

Pass the `kubectl` command after the tool's own flags. `msctl` forwards it to every Shoot:

```bash
msctl --kubeconfig <garden-project-kubeconfig> get pods -A
```

To avoid repeating the flag, export the kubeconfig path:

```bash
export MSCTL_GARDEN_KUBECONFIG=<garden-project-kubeconfig>
msctl get pods -A
msctl get sourceoperationrequests -A -o wide
```

Limit how many Shoots are queried at the same time with `--parallelism` (the default is 10):

```bash
msctl --parallelism 4 get nodes
```

Disable the per-line Shoot prefix with `--raw` to stream `kubectl` output verbatim. Use it when the output must be machine-readable, for example to pipe JSON into another tool:

```bash
msctl --raw get pods -o json | jq .
```

With `--raw`, lines from different Shoots are still emitted whole, so they never interleave mid-line, but they carry no Shoot name. `--raw` drops the prefix from both standard output and standard error; use `--no-err` to suppress standard error instead.

Suppress every Shoot's `kubectl` standard error with `--no-err`. Only standard output streams, and `msctl` exits with `0` even when some Shoots' `kubectl` exits non-zero or some Shoots are skipped:

```bash
msctl --no-err get pods -A
```

`--no-err` silences the Shoots' `kubectl` standard error, not `msctl` itself. The tool's own diagnostics, such as `skipping <shoot>` or the no-match note, still go to standard error, and an internal `msctl` error, such as a bad garden kubeconfig or a failed Shoot listing, still exits with a non-zero status. Combine `--no-err` with `--raw` to pipe only the successful output into another tool:

```bash
msctl --no-err --raw get pods -o json | jq .
```

Filter which Shoots the command runs against with `--selector`/`-l` (label query) or `--field-selector` (field query). These flags work like the `kubectl` flags of the same name, but they select Shoots in the project rather than resources in the clusters:

```bash
msctl -l env=prod get pods -A
msctl --field-selector metadata.name=dev-tower get nodes
```

When a selector matches no Shoots, `msctl` prints a note and exits without running `kubectl`.

## Configuration

`msctl` optionally reads a configuration file from `$HOME/.msctl/config.yaml`. The file is not required. Without it, `msctl` behaves exactly as described above and takes all its settings from flags and the environment.

To read the config file from a different location, pass `--config` or set `MSCTL_CONFIG`. The flag takes precedence over the environment variable, which takes precedence over the `$HOME/.msctl/config.yaml` default:

```bash
msctl --config ./msctl.yaml -p dev get pods -A
```

A missing file at the given path is treated the same as a missing default file: `msctl` applies no config. A malformed file is an error naming the path.

The file defines named profiles. Each profile bundles a garden kubeconfig and the Shoot selectors to apply, so you can switch between gardens or Shoot sets without retyping flags. The file has two top-level fields:

- `defaultProfile`: the name of the profile to use when you do not pass `--profile`. It is optional, and if set, it must name a profile in the list.
- `profiles`: the list of profiles. Each profile has a `name`, a `gardenKubeconfig` path, a `labelSelectors` list, and a `fieldSelectors` list.

The following example defines two profiles and makes `dev` the default:

```yaml
defaultProfile: dev
profiles:
  - name: dev
    gardenKubeconfig: /path/to/dev-garden.kubeconfig
    labelSelectors:
      - env=dev
      - region in (eu,us)
    fieldSelectors:
      - metadata.name!=broken-shoot
  - name: prod
    gardenKubeconfig: /path/to/prod-garden.kubeconfig
    labelSelectors:
      - env=prod
```

Select a profile by name with `--profile`/`-p`. Without the flag, `msctl` uses `defaultProfile`. With neither set, `msctl` applies no profile:

```bash
msctl -p prod get pods -A
```

Flags and the environment take precedence over a profile for the garden kubeconfig: `--kubeconfig` and `MSCTL_GARDEN_KUBECONFIG` override the profile's `gardenKubeconfig`. Selectors are different: the `--selector`/`-l` and `--field-selector` flags are combined with the profile's `labelSelectors` and `fieldSelectors`, and every requirement must match. Multiple entries in `labelSelectors` or `fieldSelectors` are joined with commas, which the Gardener API server combines with a logical AND.

## How it works

1. `msctl` reads the garden project kubeconfig and lists the Shoots in the kubeconfig current context namespace, filtered by `--selector` and `--field-selector` when set.
2. For each Shoot, `msctl` reads the cluster CA certificate and assembles a kubeconfig with a gardenlogin exec credential. The kubeconfig uses the Shoot external API server address.
3. `msctl` writes each kubeconfig to `$HOME/.msctl/<project>/<shoot>.kubeconfig` and regenerates it on every run.
4. `msctl` runs `kubectl` against every Shoot in parallel and prefixes each output line with the Shoot name.

A Shoot that cannot be resolved, because its CA Secret is missing or it advertises no external address, is skipped with a warning. By default, `msctl` exits with a non-zero status if any Shoot failed or was skipped. With `--no-err`, those cases are tolerated and `msctl` exits with `0`; only an internal `msctl` error exits with a non-zero status.

The standard output and standard error of every Shoot stream live as the Shoot produces them, whether the `kubectl` command succeeds or fails. The standard error carries legitimate messages even on success, such as `No resources found`, and errors from a failed Shoot appear inline next to the Shoot that produced them.

## Output

Each line is prefixed with the originating Shoot name in brackets, so you can tell the clusters apart as output interleaves:

```text
[dev-tower] pod-abc    1/1   Running   0   3d
[dev-cp-1] pod-xyz    1/1   Running   0   1d
```

To drop the prefix and stream `kubectl` output verbatim, use `--raw`.

A failed Shoot's error appears inline, next to the Shoot that produced it:

```text
[dev-cp-2] error: the server doesn't have a resource type "nosuchresource"
```

To hide these errors and keep only the successful standard output, use `--no-err`.

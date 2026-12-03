# Design: `--selector/-l` and `--field-selector` flags

## Goal

Add two flags to `msctl` that filter which Gardener Shoots the command fans out over. They mirror the `kubectl` flags of the same name, but they select Shoots in the garden project namespace rather than resources inside each cluster.

- `--selector` / `-l` — a label selector, for example `env=prod,tier!=frontend`.
- `--field-selector` — a field selector, for example `metadata.name=dev-tower`.

## Behavior

- Both flags default to empty. With neither set, `msctl` behaves exactly as today and targets every Shoot in the project.
- The selectors apply only to Shoot discovery. The `kubectl` command that runs against each matched Shoot is unaffected and keeps receiving its own pass-through flags.
- Selector syntax is validated server-side by the Gardener API. A malformed selector surfaces as the Shoot list error; there is no client-side parsing.
- When a selector is set and matches zero Shoots, `msctl` prints `no shoots matched the selector` to stderr and exits 0. This mirrors `kubectl`, where an empty match is not an error. With no selector set and no Shoots present, current behavior is unchanged.

## Changes

### `internal/garden/client.go`

`ListShoots` gains the two selector strings and forwards them in the list options:

```go
func (c *Client) ListShoots(ctx context.Context, labelSelector, fieldSelector string) ([]gardencorev1beta1.Shoot, error) {
    list, err := c.Garden.CoreV1beta1().Shoots(c.Namespace).List(ctx, metav1.ListOptions{
        LabelSelector: labelSelector,
        FieldSelector: fieldSelector,
    })
    ...
}
```

Empty strings are no-ops in `ListOptions`, so the existing all-Shoots path is preserved.

### `cmd/root.go`

- Register `--selector`/`-l` and `--field-selector` as string flags with kubectl-style help text.
- Thread both values into `run()`, which passes them to `ListShoots`.
- After listing, if a selector was set and the result is empty, print the stderr note and return `nil`.

## Testing (TDD)

In `internal/garden/client_test.go`:

- Update the existing all-Shoots test for the new `ListShoots` signature (empty selectors return every Shoot).
- Add a test that a label selector is forwarded and filters results — the fake clientset honors label selectors.
- Add a test using a prepended reactor to assert the `ListOptions.FieldSelector` is populated, since the fake clientset does not filter on field selectors.

## Docs

Update `README.md` usage with the two flags and a short example filtering Shoots by label.

## Out of scope

- Client-side selector validation.
- Any selector semantics beyond what the Gardener API server already supports.
- Changes to the per-Shoot `kubectl` invocation.

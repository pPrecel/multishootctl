package garden

import (
	"testing"
)

func TestNamespaceFromKubeconfig_ReadsCurrentContextNamespace(t *testing.T) {
	raw := []byte(`
apiVersion: v1
kind: Config
current-context: garden-ch-dev-external
contexts:
  - name: garden-ch-dev-external
    context:
      cluster: c
      user: u
      namespace: garden-ch-dev
clusters:
  - name: c
    cluster:
      server: https://garden.example.com
users:
  - name: u
    user: {}
`)

	ns, err := namespaceFromKubeconfig(raw)
	if err != nil {
		t.Fatalf("namespaceFromKubeconfig returned error: %v", err)
	}
	if ns != "garden-ch-dev" {
		t.Fatalf("ns = %q, want garden-ch-dev", ns)
	}
}

func TestGardenClusterIdentityFromKubeconfig(t *testing.T) {
	raw := []byte(`
apiVersion: v1
kind: Config
current-context: ctx
contexts:
  - name: ctx
    context: {cluster: c, user: u, namespace: garden-ch-dev}
clusters:
  - name: c
    cluster:
      server: https://garden.example.com
      extensions:
        - name: client.authentication.k8s.io/exec
          extension:
            gardenClusterIdentity: sap-landscape-live
users:
  - name: u
    user: {}
`)

	id := gardenClusterIdentityFromKubeconfig(raw)
	if id != "sap-landscape-live" {
		t.Fatalf("identity = %q, want sap-landscape-live", id)
	}
}

func TestGardenClusterIdentityFromKubeconfig_AbsentReturnsEmpty(t *testing.T) {
	raw := []byte(`
apiVersion: v1
kind: Config
current-context: ctx
contexts:
  - name: ctx
    context: {cluster: c, user: u, namespace: garden-ch-dev}
clusters:
  - name: c
    cluster:
      server: https://garden.example.com
users:
  - name: u
    user: {}
`)
	if id := gardenClusterIdentityFromKubeconfig(raw); id != "" {
		t.Fatalf("identity = %q, want empty", id)
	}
}

// Real gardenlogin kubeconfigs set the current context namespace to "default"
// and carry the project namespace in the exec extension's shootRef.namespace.
func TestProjectNamespaceFromKubeconfig_PrefersShootRefNamespace(t *testing.T) {
	raw := []byte(`
apiVersion: v1
kind: Config
current-context: ctx
contexts:
  - name: ctx
    context: {cluster: c, user: u, namespace: default}
clusters:
  - name: c
    cluster:
      server: https://garden.example.com
      extensions:
        - name: client.authentication.k8s.io/exec
          extension:
            shootRef:
              namespace: garden-ch-dev
              name: dev-tower
            gardenClusterIdentity: sap-landscape-live
users:
  - name: u
    user: {}
`)

	ns, err := projectNamespaceFromKubeconfig(raw)
	if err != nil {
		t.Fatalf("projectNamespaceFromKubeconfig returned error: %v", err)
	}
	if ns != "garden-ch-dev" {
		t.Fatalf("ns = %q, want garden-ch-dev (from shootRef.namespace, not context namespace)", ns)
	}
}

// With no exec extension, fall back to the current context namespace.
func TestProjectNamespaceFromKubeconfig_FallsBackToContextNamespace(t *testing.T) {
	raw := []byte(`
apiVersion: v1
kind: Config
current-context: ctx
contexts:
  - name: ctx
    context: {cluster: c, user: u, namespace: garden-ch-dev}
clusters:
  - name: c
    cluster:
      server: https://garden.example.com
users:
  - name: u
    user: {}
`)

	ns, err := projectNamespaceFromKubeconfig(raw)
	if err != nil {
		t.Fatalf("projectNamespaceFromKubeconfig returned error: %v", err)
	}
	if ns != "garden-ch-dev" {
		t.Fatalf("ns = %q, want garden-ch-dev (context-namespace fallback)", ns)
	}
}

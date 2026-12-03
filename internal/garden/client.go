package garden

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	gardencorev1beta1 "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	gardenclientset "github.com/gardener/gardener/pkg/client/core/clientset/versioned"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

// Client talks to a Gardener garden cluster scoped to a single project namespace.
type Client struct {
	Garden                gardenclientset.Interface
	Kube                  kubernetes.Interface
	Namespace             string
	GardenClusterIdentity string
}

// ListShoots returns the shoots in the project namespace that match the given
// label and field selectors. Empty selectors match everything. The selectors
// use kubectl syntax and are validated server-side by the Gardener API.
func (c *Client) ListShoots(ctx context.Context, labelSelector, fieldSelector string) ([]gardencorev1beta1.Shoot, error) {
	list, err := c.Garden.CoreV1beta1().Shoots(c.Namespace).List(ctx, metav1.ListOptions{
		LabelSelector: labelSelector,
		FieldSelector: fieldSelector,
	})
	if err != nil {
		return nil, fmt.Errorf("listing shoots in %q: %w", c.Namespace, err)
	}
	return list.Items, nil
}

// ClusterCA returns the cluster CA certificate of a shoot, read from the
// "<shoot>.ca-cluster" secret's ca.crt field in the project namespace.
func (c *Client) ClusterCA(ctx context.Context, shoot string) ([]byte, error) {
	name := shoot + ".ca-cluster"
	secret, err := c.Kube.CoreV1().Secrets(c.Namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("getting CA secret %q: %w", name, err)
	}
	ca, ok := secret.Data["ca.crt"]
	if !ok || len(ca) == 0 {
		return nil, fmt.Errorf("secret %q has no ca.crt", name)
	}
	return ca, nil
}

// execExtension is the parsed gardenlogin exec extension attached to the
// current context cluster in a garden kubeconfig.
type execExtension struct {
	ShootRef struct {
		Namespace string `json:"namespace"`
		Name      string `json:"name"`
	} `json:"shootRef"`
	GardenClusterIdentity string `json:"gardenClusterIdentity"`
}

// currentClusterExecExtension parses the gardenlogin exec extension from the
// current context cluster. It returns (nil, false) if the kubeconfig has no
// such extension or it cannot be parsed.
func currentClusterExecExtension(raw []byte) (*execExtension, bool) {
	cfg, err := clientcmd.Load(raw)
	if err != nil {
		return nil, false
	}
	ctx := cfg.Contexts[cfg.CurrentContext]
	if ctx == nil {
		return nil, false
	}
	cluster := cfg.Clusters[ctx.Cluster]
	if cluster == nil {
		return nil, false
	}
	ext, ok := cluster.Extensions[execExtensionName]
	if !ok {
		return nil, false
	}
	unknown, ok := ext.(*runtime.Unknown)
	if !ok {
		return nil, false
	}
	var parsed execExtension
	if err := json.Unmarshal(unknown.Raw, &parsed); err != nil {
		return nil, false
	}
	return &parsed, true
}

// ClusterIdentity returns the garden cluster identity, read from the
// "cluster-identity" ConfigMap in the kube-system namespace. gardenlogin needs
// this value to mint a client certificate for a shoot.
func (c *Client) ClusterIdentity(ctx context.Context) (string, error) {
	cm, err := c.Kube.CoreV1().ConfigMaps("kube-system").Get(ctx, "cluster-identity", metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("getting cluster-identity ConfigMap: %w", err)
	}
	id, ok := cm.Data["cluster-identity"]
	if !ok || id == "" {
		return "", fmt.Errorf("cluster-identity ConfigMap has no cluster-identity key")
	}
	return id, nil
}

// namespaceFromKubeconfig returns the namespace of the kubeconfig's current context.
func namespaceFromKubeconfig(raw []byte) (string, error) {
	cfg, err := clientcmd.Load(raw)
	if err != nil {
		return "", err
	}
	ctx := cfg.Contexts[cfg.CurrentContext]
	if ctx == nil {
		return "", fmt.Errorf("kubeconfig has no current context")
	}
	if ctx.Namespace == "" {
		return "", fmt.Errorf("current context sets no namespace")
	}
	return ctx.Namespace, nil
}

// projectNamespaceFromKubeconfig returns the Gardener project namespace to list
// shoots in. A gardenlogin kubeconfig sets the current context namespace to
// "default", so the authoritative source is the exec extension's
// shootRef.namespace. When that is absent, it falls back to the current context
// namespace.
func projectNamespaceFromKubeconfig(raw []byte) (string, error) {
	if ext, ok := currentClusterExecExtension(raw); ok && ext.ShootRef.Namespace != "" {
		return ext.ShootRef.Namespace, nil
	}
	return namespaceFromKubeconfig(raw)
}

// gardenClusterIdentityFromKubeconfig extracts the gardenClusterIdentity from
// the current context cluster's exec extension, or "" if absent.
func gardenClusterIdentityFromKubeconfig(raw []byte) string {
	if ext, ok := currentClusterExecExtension(raw); ok {
		return ext.GardenClusterIdentity
	}
	return ""
}

// Load builds a garden Client from a kubeconfig file path. It honors exec
// credential plugins (gardenlogin) in the kubeconfig.
func Load(kubeconfigPath string) (*Client, error) {
	raw, err := os.ReadFile(kubeconfigPath)
	if err != nil {
		return nil, fmt.Errorf("reading kubeconfig %q: %w", kubeconfigPath, err)
	}
	ns, err := projectNamespaceFromKubeconfig(raw)
	if err != nil {
		return nil, err
	}

	restCfg, err := clientcmd.RESTConfigFromKubeConfig(raw)
	if err != nil {
		return nil, fmt.Errorf("building REST config: %w", err)
	}

	gardenClient, err := gardenclientset.NewForConfig(restCfg)
	if err != nil {
		return nil, fmt.Errorf("building garden client: %w", err)
	}
	kubeClient, err := kubernetes.NewForConfig(restCfg)
	if err != nil {
		return nil, fmt.Errorf("building kube client: %w", err)
	}

	c := &Client{
		Garden:    gardenClient,
		Kube:      kubeClient,
		Namespace: ns,
	}

	// The garden cluster identity is authoritatively the cluster-identity
	// ConfigMap. Fall back to the kubeconfig exec extension value if the
	// ConfigMap cannot be read (e.g. restricted RBAC).
	if id, err := c.ClusterIdentity(context.Background()); err == nil {
		c.GardenClusterIdentity = id
	} else {
		c.GardenClusterIdentity = gardenClusterIdentityFromKubeconfig(raw)
	}

	return c, nil
}

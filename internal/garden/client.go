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

// ListShoots returns every shoot in the project namespace.
func (c *Client) ListShoots(ctx context.Context) ([]gardencorev1beta1.Shoot, error) {
	list, err := c.Garden.CoreV1beta1().Shoots(c.Namespace).List(ctx, metav1.ListOptions{})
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

// gardenClusterIdentityFromKubeconfig extracts the gardenClusterIdentity from
// the current context cluster's exec extension, or "" if absent.
func gardenClusterIdentityFromKubeconfig(raw []byte) string {
	cfg, err := clientcmd.Load(raw)
	if err != nil {
		return ""
	}
	ctx := cfg.Contexts[cfg.CurrentContext]
	if ctx == nil {
		return ""
	}
	cluster := cfg.Clusters[ctx.Cluster]
	if cluster == nil {
		return ""
	}
	ext, ok := cluster.Extensions[execExtensionName]
	if !ok {
		return ""
	}
	unknown, ok := ext.(*runtime.Unknown)
	if !ok {
		return ""
	}
	var parsed struct {
		GardenClusterIdentity string `json:"gardenClusterIdentity"`
	}
	if err := json.Unmarshal(unknown.Raw, &parsed); err != nil {
		return ""
	}
	return parsed.GardenClusterIdentity
}

// Load builds a garden Client from a kubeconfig file path. It honors exec
// credential plugins (gardenlogin) in the kubeconfig.
func Load(kubeconfigPath string) (*Client, error) {
	raw, err := os.ReadFile(kubeconfigPath)
	if err != nil {
		return nil, fmt.Errorf("reading kubeconfig %q: %w", kubeconfigPath, err)
	}
	ns, err := namespaceFromKubeconfig(raw)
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

	return &Client{
		Garden:                gardenClient,
		Kube:                  kubeClient,
		Namespace:             ns,
		GardenClusterIdentity: gardenClusterIdentityFromKubeconfig(raw),
	}, nil
}

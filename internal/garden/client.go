package garden

import (
	"context"
	"fmt"

	gardencorev1beta1 "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	gardenclientset "github.com/gardener/gardener/pkg/client/core/clientset/versioned"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// Client talks to a Gardener garden cluster scoped to a single project namespace.
type Client struct {
	Garden    gardenclientset.Interface
	Kube      kubernetes.Interface
	Namespace string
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

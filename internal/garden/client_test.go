package garden

import (
	"context"
	"testing"

	gardencorev1beta1 "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	gardenfake "github.com/gardener/gardener/pkg/client/core/clientset/versioned/fake"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8sfake "k8s.io/client-go/kubernetes/fake"
)

func TestListShoots_ReturnsAllInNamespace(t *testing.T) {
	gc := gardenfake.NewSimpleClientset(
		&gardencorev1beta1.Shoot{ObjectMeta: metav1.ObjectMeta{Name: "a", Namespace: "garden-ch-dev"}},
		&gardencorev1beta1.Shoot{ObjectMeta: metav1.ObjectMeta{Name: "b", Namespace: "garden-ch-dev"}},
	)
	c := &Client{Garden: gc, Namespace: "garden-ch-dev"}

	shoots, err := c.ListShoots(context.Background())
	if err != nil {
		t.Fatalf("ListShoots returned error: %v", err)
	}
	if len(shoots) != 2 {
		t.Fatalf("got %d shoots, want 2", len(shoots))
	}
}

func TestClusterCA_ReadsCACrtFromSecret(t *testing.T) {
	kc := k8sfake.NewSimpleClientset(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "dev-tower.ca-cluster", Namespace: "garden-ch-dev"},
		Data:       map[string][]byte{"ca.crt": []byte("CA-BYTES")},
	})
	c := &Client{Kube: kc, Namespace: "garden-ch-dev"}

	ca, err := c.ClusterCA(context.Background(), "dev-tower")
	if err != nil {
		t.Fatalf("ClusterCA returned error: %v", err)
	}
	if string(ca) != "CA-BYTES" {
		t.Fatalf("ca = %q, want CA-BYTES", ca)
	}
}

func TestClusterCA_ErrorsWhenSecretMissing(t *testing.T) {
	kc := k8sfake.NewSimpleClientset()
	c := &Client{Kube: kc, Namespace: "garden-ch-dev"}

	if _, err := c.ClusterCA(context.Background(), "dev-tower"); err == nil {
		t.Fatalf("expected error when CA secret is missing")
	}
}

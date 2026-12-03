package garden

import (
	"context"
	"testing"

	gardencorev1beta1 "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	gardenfake "github.com/gardener/gardener/pkg/client/core/clientset/versioned/fake"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func TestListShoots_ReturnsAllInNamespace(t *testing.T) {
	gc := gardenfake.NewSimpleClientset(
		&gardencorev1beta1.Shoot{ObjectMeta: metav1.ObjectMeta{Name: "a", Namespace: "garden-ch-dev"}},
		&gardencorev1beta1.Shoot{ObjectMeta: metav1.ObjectMeta{Name: "b", Namespace: "garden-ch-dev"}},
	)
	c := &Client{Garden: gc, Namespace: "garden-ch-dev"}

	shoots, err := c.ListShoots(context.Background(), "", "")
	if err != nil {
		t.Fatalf("ListShoots returned error: %v", err)
	}
	if len(shoots) != 2 {
		t.Fatalf("got %d shoots, want 2", len(shoots))
	}
}

func TestListShoots_FiltersByLabelSelector(t *testing.T) {
	gc := gardenfake.NewSimpleClientset(
		&gardencorev1beta1.Shoot{ObjectMeta: metav1.ObjectMeta{
			Name: "a", Namespace: "garden-ch-dev", Labels: map[string]string{"env": "prod"},
		}},
		&gardencorev1beta1.Shoot{ObjectMeta: metav1.ObjectMeta{
			Name: "b", Namespace: "garden-ch-dev", Labels: map[string]string{"env": "dev"},
		}},
	)
	c := &Client{Garden: gc, Namespace: "garden-ch-dev"}

	shoots, err := c.ListShoots(context.Background(), "env=prod", "")
	if err != nil {
		t.Fatalf("ListShoots returned error: %v", err)
	}
	if len(shoots) != 1 || shoots[0].Name != "a" {
		t.Fatalf("got %v, want single shoot \"a\"", shoots)
	}
}

func TestListShoots_ForwardsFieldSelector(t *testing.T) {
	gc := gardenfake.NewSimpleClientset()
	var gotField string
	gc.PrependReactor("list", "shoots", func(action k8stesting.Action) (bool, runtime.Object, error) {
		gotField = action.(k8stesting.ListAction).GetListRestrictions().Fields.String()
		return true, &gardencorev1beta1.ShootList{}, nil
	})
	c := &Client{Garden: gc, Namespace: "garden-ch-dev"}

	if _, err := c.ListShoots(context.Background(), "", "metadata.name=dev-tower"); err != nil {
		t.Fatalf("ListShoots returned error: %v", err)
	}
	if gotField != "metadata.name=dev-tower" {
		t.Fatalf("field selector = %q, want metadata.name=dev-tower", gotField)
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

func TestClusterIdentity_ReadsKubeSystemConfigMap(t *testing.T) {
	kc := k8sfake.NewSimpleClientset(&corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "cluster-identity", Namespace: "kube-system"},
		Data:       map[string]string{"cluster-identity": "sap-landscape-live"},
	})
	c := &Client{Kube: kc, Namespace: "garden-ch-dev"}

	id, err := c.ClusterIdentity(context.Background())
	if err != nil {
		t.Fatalf("ClusterIdentity returned error: %v", err)
	}
	if id != "sap-landscape-live" {
		t.Fatalf("identity = %q, want sap-landscape-live", id)
	}
}

func TestClusterIdentity_ErrorsWhenConfigMapMissing(t *testing.T) {
	kc := k8sfake.NewSimpleClientset()
	c := &Client{Kube: kc, Namespace: "garden-ch-dev"}

	if _, err := c.ClusterIdentity(context.Background()); err == nil {
		t.Fatalf("expected error when cluster-identity ConfigMap is missing")
	}
}

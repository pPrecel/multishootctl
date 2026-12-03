package garden

import (
	"encoding/json"
	"testing"

	gardencorev1beta1 "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientcmd "k8s.io/client-go/tools/clientcmd"
)

func testShoot() *gardencorev1beta1.Shoot {
	return &gardencorev1beta1.Shoot{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "dev-tower",
			Namespace: "garden-ch-dev",
		},
		Status: gardencorev1beta1.ShootStatus{
			AdvertisedAddresses: []gardencorev1beta1.ShootAdvertisedAddress{
				{Name: "external", URL: "https://api.dev-tower.example.com"},
				{Name: "internal", URL: "https://api.internal.example.com"},
			},
		},
	}
}

func TestBuildKubeconfig_UsesExternalAddressAndCA(t *testing.T) {
	caData := []byte("CA-CERT-BYTES")

	raw, err := BuildKubeconfig(testShoot(), caData, "sap-landscape-live")
	if err != nil {
		t.Fatalf("BuildKubeconfig returned error: %v", err)
	}

	cfg, err := clientcmd.Load(raw)
	if err != nil {
		t.Fatalf("generated kubeconfig does not parse: %v", err)
	}

	cluster := cfg.Clusters["dev-tower"]
	if cluster == nil {
		t.Fatalf("cluster %q not found in %v", "dev-tower", cfg.Clusters)
	}
	if cluster.Server != "https://api.dev-tower.example.com" {
		t.Fatalf("server = %q, want external address", cluster.Server)
	}
	if string(cluster.CertificateAuthorityData) != "CA-CERT-BYTES" {
		t.Fatalf("CA data = %q, want %q", cluster.CertificateAuthorityData, caData)
	}
}

func TestBuildKubeconfig_SetsGardenloginExec(t *testing.T) {
	raw, err := BuildKubeconfig(testShoot(), []byte("ca"), "sap-landscape-live")
	if err != nil {
		t.Fatalf("BuildKubeconfig returned error: %v", err)
	}
	cfg, err := clientcmd.Load(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	user := cfg.AuthInfos["dev-tower"]
	if user == nil || user.Exec == nil {
		t.Fatalf("expected an exec auth block, got %+v", user)
	}
	if user.Exec.Command != "kubectl-gardenlogin" {
		t.Fatalf("exec command = %q, want kubectl-gardenlogin", user.Exec.Command)
	}
	if len(user.Exec.Args) == 0 || user.Exec.Args[0] != "get-client-certificate" {
		t.Fatalf("exec args = %v, want [get-client-certificate]", user.Exec.Args)
	}
}

// gardenlogin reads the shoot it must mint a certificate for from the cluster's
// exec extension (passed to the plugin via ProvideClusterInfo). Without it,
// gardenlogin fails with "name must be specified".
func TestBuildKubeconfig_SetsClusterExecExtensionWithShootRef(t *testing.T) {
	raw, err := BuildKubeconfig(testShoot(), []byte("ca"), "sap-landscape-live")
	if err != nil {
		t.Fatalf("BuildKubeconfig returned error: %v", err)
	}
	cfg, err := clientcmd.Load(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	cluster := cfg.Clusters["dev-tower"]
	if cluster == nil {
		t.Fatalf("cluster not found")
	}
	ext, ok := cluster.Extensions["client.authentication.k8s.io/exec"]
	if !ok {
		t.Fatalf("cluster has no exec extension; extensions = %v", cluster.Extensions)
	}
	unknown, ok := ext.(*runtime.Unknown)
	if !ok {
		t.Fatalf("extension is %T, want *runtime.Unknown", ext)
	}

	var parsed struct {
		ShootRef struct {
			Namespace string `json:"namespace"`
			Name      string `json:"name"`
		} `json:"shootRef"`
		GardenClusterIdentity string `json:"gardenClusterIdentity"`
	}
	if err := json.Unmarshal(unknown.Raw, &parsed); err != nil {
		t.Fatalf("exec extension is not valid JSON: %v", err)
	}
	if parsed.ShootRef.Namespace != "garden-ch-dev" {
		t.Fatalf("shootRef.namespace = %q, want garden-ch-dev", parsed.ShootRef.Namespace)
	}
	if parsed.ShootRef.Name != "dev-tower" {
		t.Fatalf("shootRef.name = %q, want dev-tower", parsed.ShootRef.Name)
	}
	if parsed.GardenClusterIdentity != "sap-landscape-live" {
		t.Fatalf("gardenClusterIdentity = %q, want sap-landscape-live", parsed.GardenClusterIdentity)
	}
}

func TestBuildKubeconfig_ErrorsWhenNoExternalAddress(t *testing.T) {
	shoot := testShoot()
	shoot.Status.AdvertisedAddresses = []gardencorev1beta1.ShootAdvertisedAddress{
		{Name: "internal", URL: "https://api.internal.example.com"},
	}
	if _, err := BuildKubeconfig(shoot, []byte("ca"), "id"); err == nil {
		t.Fatalf("expected error when no external address is advertised")
	}
}

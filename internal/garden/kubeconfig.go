package garden

import (
	"encoding/json"
	"fmt"

	gardencorev1beta1 "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	"k8s.io/apimachinery/pkg/runtime"
	clientcmd "k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

const (
	execAPIVersion    = "client.authentication.k8s.io/v1beta1"
	gardenloginBinary = "kubectl-gardenlogin"
	execExtensionName = "client.authentication.k8s.io/exec"
)

// externalAddress returns the "external" advertised API server URL of a shoot.
func externalAddress(shoot *gardencorev1beta1.Shoot) (string, error) {
	for _, addr := range shoot.Status.AdvertisedAddresses {
		if addr.Name == "external" {
			return addr.URL, nil
		}
	}
	return "", fmt.Errorf("shoot %q advertises no external address", shoot.Name)
}

// BuildKubeconfig assembles a kubeconfig for a single shoot: the external API
// server address, the cluster CA, and a gardenlogin exec credential that mints
// a short-lived client certificate per kubectl call. The context, cluster, and
// user are all keyed by the shoot name.
func BuildKubeconfig(shoot *gardencorev1beta1.Shoot, caData []byte, gardenClusterIdentity string) ([]byte, error) {
	server, err := externalAddress(shoot)
	if err != nil {
		return nil, err
	}

	name := shoot.Name

	// gardenlogin reads the shoot it must mint a client certificate for from the
	// cluster's exec extension, which is passed to the plugin because the exec
	// credential sets ProvideClusterInfo. Without this extension gardenlogin
	// fails with "name must be specified".
	execExtRaw, err := json.Marshal(map[string]any{
		"shootRef": map[string]string{
			"namespace": shoot.Namespace,
			"name":      shoot.Name,
		},
		"gardenClusterIdentity": gardenClusterIdentity,
	})
	if err != nil {
		return nil, fmt.Errorf("marshaling exec extension for shoot %q: %w", name, err)
	}

	cfg := clientcmdapi.NewConfig()
	cfg.Clusters[name] = &clientcmdapi.Cluster{
		Server:                   server,
		CertificateAuthorityData: caData,
		Extensions: map[string]runtime.Object{
			execExtensionName: &runtime.Unknown{Raw: execExtRaw},
		},
	}
	cfg.AuthInfos[name] = &clientcmdapi.AuthInfo{
		Exec: &clientcmdapi.ExecConfig{
			APIVersion:         execAPIVersion,
			Command:            gardenloginBinary,
			Args:               []string{"get-client-certificate"},
			ProvideClusterInfo: true,
			InteractiveMode:    clientcmdapi.IfAvailableExecInteractiveMode,
		},
	}
	cfg.Contexts[name] = &clientcmdapi.Context{
		Cluster:  name,
		AuthInfo: name,
	}
	cfg.CurrentContext = name

	return clientcmd.Write(*cfg)
}

// Package lab manages the two kind clusters, the isolated kubeconfig and the etcd access the lab
// needs. Everything lives under ~/.kuberito (or $KUBERITO_HOME) with owner-only permissions; the
// user's ~/.kube/config is never touched.
package lab

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
	"sigs.k8s.io/kind/pkg/apis/config/v1alpha4"
	"sigs.k8s.io/kind/pkg/cluster"
	"sigs.k8s.io/kind/pkg/cluster/nodes"
	"sigs.k8s.io/kind/pkg/cmd"

	"github.com/kuberito/kuberito/internal/scenario"
)

// NodeImage pins the kind node image (Kubernetes v1.37.0, multi-arch).
const NodeImage = "kindest/node:v1.37.0@sha256:a1ed56cfb0e7b93589bdf97c8cd566405a265939e3620fc4f5de89adff580ae5"

const (
	stateVersion = 1
	dirMode      = 0o700
	fileMode     = 0o600
)

// Sides in creation order.
var Sides = []string{scenario.Source, scenario.Target}

// Lab is the on-disk lab home.
type Lab struct {
	Home     string
	provider *cluster.Provider
}

// State is what `up` records for the other commands.
type State struct {
	SchemaVersion int                     `json:"schema_version"`
	Scenario      string                  `json:"scenario"`
	Profile       string                  `json:"profile"`
	SeededAt      time.Time               `json:"seeded_at,omitzero"`
	Clusters      map[string]ClusterState `json:"clusters"`
}

// ClusterState describes one side.
type ClusterState struct {
	Name     string `json:"name"`
	Context  string `json:"context"`
	Flavor   string `json:"flavor"`
	EtcdPort int    `json:"etcd_port"`
}

// Open prepares the lab home.
func Open() (*Lab, error) {
	home := os.Getenv("KUBERITO_HOME")
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		home = filepath.Join(h, ".kuberito")
	}
	if err := os.MkdirAll(home, dirMode); err != nil {
		return nil, err
	}
	return &Lab{Home: home, provider: cluster.NewProvider(cluster.ProviderWithLogger(cmd.NewLogger()))}, nil
}

// ClusterName and ContextName of a side.
func ClusterName(side string) string { return "kuberito-" + side }

// ContextName is the kubeconfig context of a side.
func ContextName(side string) string { return "kuberito-" + side }

// Kubeconfig is the lab's own kubeconfig file.
func (l *Lab) Kubeconfig() string { return filepath.Join(l.Home, "kubeconfig") }

// TruthPath is where the expected inventory of a side is written.
func (l *Lab) TruthPath(side string) string { return filepath.Join(l.Home, "truth", side+".json") }

func (l *Lab) statePath() string { return filepath.Join(l.Home, "state.json") }

func (l *Lab) etcdDir(side string) string { return filepath.Join(l.Home, "etcd", side) }

// LoadState reads state.json; a missing file is an empty state.
func (l *Lab) LoadState() (*State, error) {
	st := &State{SchemaVersion: stateVersion, Clusters: map[string]ClusterState{}}
	b, err := os.ReadFile(l.statePath())
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, st); err != nil {
		return nil, fmt.Errorf("state: %w", err)
	}
	if st.SchemaVersion > stateVersion {
		return nil, fmt.Errorf("state: schema_version %d not supported", st.SchemaVersion)
	}
	if st.Clusters == nil {
		st.Clusters = map[string]ClusterState{}
	}
	return st, nil
}

// SaveState writes state.json.
func (l *Lab) SaveState(st *State) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return WriteFile(l.statePath(), append(b, '\n'))
}

// WriteFile writes with owner-only permissions, creating parent dirs.
func WriteFile(p string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), dirMode); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, fileMode); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Exists reports whether the kind cluster of a side exists.
func (l *Lab) Exists(side string) (bool, error) {
	names, err := l.provider.List()
	if err != nil {
		return false, err
	}
	for _, n := range names {
		if n == ClusterName(side) {
			return true, nil
		}
	}
	return false, nil
}

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// nodeLabels make each side look like the flavor it simulates (allowed self-labels only).
func nodeLabels(flavor string) map[string]string {
	switch flavor {
	case "openshift":
		return map[string]string{"topology.kubernetes.io/zone": "dc1-rack1", "node.openshift.io/os_id": "rhcos"}
	case "eks":
		return map[string]string{"topology.kubernetes.io/zone": "us-east-1a",
			"node.kubernetes.io/instance-type": "m7g.large", "eks.amazonaws.com/nodegroup": "kuberito-general"}
	}
	return nil
}

// Create creates the kind cluster of a side with etcd published on a free loopback port.
func (l *Lab) Create(side, flavor string) (ClusterState, error) {
	port, err := freePort()
	if err != nil {
		return ClusterState{}, err
	}
	cfg := &v1alpha4.Cluster{
		TypeMeta: v1alpha4.TypeMeta{Kind: "Cluster", APIVersion: "kind.x-k8s.io/v1alpha4"},
		Name:     ClusterName(side),
		Nodes: []v1alpha4.Node{{
			Role:   v1alpha4.ControlPlaneRole,
			Labels: nodeLabels(flavor),
			ExtraPortMappings: []v1alpha4.PortMapping{{ContainerPort: 2379, HostPort: int32(port),
				ListenAddress: "127.0.0.1", Protocol: v1alpha4.PortMappingProtocolTCP}},
		}},
		KubeadmConfigPatches: []string{"kind: KubeletConfiguration\nmaxPods: 250\n"},
	}
	// kind writes its context into a throwaway file, never into ~/.kube/config.
	tmpKube := filepath.Join(l.Home, "kind-"+side+".kubeconfig")
	defer os.Remove(tmpKube)
	err = l.provider.Create(ClusterName(side),
		cluster.CreateWithV1Alpha4Config(cfg),
		cluster.CreateWithNodeImage(NodeImage),
		cluster.CreateWithKubeconfigPath(tmpKube),
		cluster.CreateWithWaitForReady(4*time.Minute),
		cluster.CreateWithDisplayUsage(false),
		cluster.CreateWithDisplaySalutation(false))
	if err != nil {
		return ClusterState{}, fmt.Errorf("create %s: %w", ClusterName(side), err)
	}
	cs := ClusterState{Name: ClusterName(side), Context: ContextName(side), Flavor: flavor, EtcdPort: port}
	return cs, l.fetchEtcdCerts(side)
}

// Delete removes the kind cluster of a side.
func (l *Lab) Delete(side string) error {
	tmpKube := filepath.Join(l.Home, "kind-"+side+".kubeconfig")
	defer os.Remove(tmpKube)
	return l.provider.Delete(ClusterName(side), tmpKube)
}

func (l *Lab) controlPlane(side string) (nodes.Node, error) {
	ns, err := l.provider.ListNodes(ClusterName(side))
	if err != nil {
		return nil, err
	}
	for _, n := range ns {
		if strings.HasSuffix(n.String(), "-control-plane") {
			return n, nil
		}
	}
	return nil, fmt.Errorf("%s: control-plane node not found", ClusterName(side))
}

// NodeContainer is the Docker container name of the control-plane node.
func NodeContainer(side string) string { return ClusterName(side) + "-control-plane" }

// fetchEtcdCerts copies the CA and the API server's etcd client certificate out of the node.
func (l *Lab) fetchEtcdCerts(side string) error {
	node, err := l.controlPlane(side)
	if err != nil {
		return err
	}
	files := map[string]string{
		"ca.crt":     "/etc/kubernetes/pki/etcd/ca.crt",
		"client.crt": "/etc/kubernetes/pki/apiserver-etcd-client.crt",
		"client.key": "/etc/kubernetes/pki/apiserver-etcd-client.key",
	}
	for local, remote := range files {
		var buf bytes.Buffer
		if err := node.Command("cat", remote).SetStdout(&buf).Run(); err != nil {
			return fmt.Errorf("read %s from %s: %w", remote, node.String(), err)
		}
		if err := WriteFile(filepath.Join(l.etcdDir(side), local), buf.Bytes()); err != nil {
			return err
		}
	}
	return nil
}

// EtcdCertPaths returns ca, cert and key paths of a side.
func (l *Lab) EtcdCertPaths(side string) (string, string, string) {
	d := l.etcdDir(side)
	return filepath.Join(d, "ca.crt"), filepath.Join(d, "client.crt"), filepath.Join(d, "client.key")
}

// WriteKubeconfig rebuilds the lab kubeconfig from kind with contexts kuberito-source and
// kuberito-target. Current context: source.
func (l *Lab) WriteKubeconfig(sides []string) error {
	merged := clientcmdapi.NewConfig()
	for _, side := range sides {
		raw, err := l.provider.KubeConfig(ClusterName(side), false)
		if err != nil {
			return err
		}
		cfg, err := clientcmd.Load([]byte(raw))
		if err != nil {
			return err
		}
		name := ContextName(side)
		for _, c := range cfg.Clusters {
			merged.Clusters[name] = c
		}
		for _, u := range cfg.AuthInfos {
			merged.AuthInfos[name] = u
		}
		merged.Contexts[name] = &clientcmdapi.Context{Cluster: name, AuthInfo: name}
		if merged.CurrentContext == "" {
			merged.CurrentContext = name
		}
	}
	out, err := clientcmd.Write(*merged)
	if err != nil {
		return err
	}
	return WriteFile(l.Kubeconfig(), out)
}

// NodeMemory returns "used / limit" for the node containers, from docker stats.
func NodeMemory(sides []string) map[string]string {
	out := map[string]string{}
	args := []string{"stats", "--no-stream", "--format", "{{.Name}}\t{{.MemUsage}}"}
	for _, s := range sides {
		args = append(args, NodeContainer(s))
	}
	b, err := exec.Command("docker", args...).Output()
	if err != nil {
		return out
	}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) == 2 {
			out[parts[0]] = parts[1]
		}
	}
	return out
}

// Docker runs a docker subcommand against the node containers (start/stop).
func Docker(verb string, sides []string) error {
	args := []string{verb}
	for _, s := range sides {
		args = append(args, NodeContainer(s))
	}
	c := exec.Command("docker", args...)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	return c.Run()
}

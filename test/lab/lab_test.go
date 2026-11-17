//go:build lab

// Package lab_test checks a running kuberito lab against the truth files written by `up`.
// Run with `make lab-test` after `kuberito up`; tests skip when no lab is up.
package lab_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/discovery/cached/memory"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/restmapper"

	"github.com/leosavio/kuberito/internal/lab"
	"github.com/leosavio/kuberito/internal/scenario"
	"github.com/leosavio/kuberito/internal/seed"
)

type truthDoc struct {
	SchemaVersion int    `json:"schema_version"`
	Context       string `json:"context"`
	Flavor        string `json:"flavor"`
	Objects       []struct {
		ID      string    `json:"id"`
		Created time.Time `json:"created"`
	} `json:"objects"`
}

func openLab(t *testing.T) *lab.Lab {
	t.Helper()
	l, err := lab.Open()
	if err != nil {
		t.Fatal(err)
	}
	for _, side := range lab.Sides {
		if _, err := os.Stat(l.TruthPath(side)); err != nil {
			t.Skipf("no running lab (missing %s): run `kuberito up` first", l.TruthPath(side))
		}
	}
	return l
}

func readTruth(t *testing.T, l *lab.Lab, side string) truthDoc {
	t.Helper()
	b, err := os.ReadFile(l.TruthPath(side))
	if err != nil {
		t.Fatal(err)
	}
	var d truthDoc
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	if d.SchemaVersion != 1 {
		t.Fatalf("truth schema_version %d not supported", d.SchemaVersion)
	}
	return d
}

type client struct {
	dyn    dynamic.Interface
	mapper *restmapper.DeferredDiscoveryRESTMapper
}

func connect(t *testing.T, l *lab.Lab, side string) client {
	t.Helper()
	cfg, err := seed.RESTConfig(l.Kubeconfig(), lab.ContextName(side))
	if err != nil {
		t.Fatal(err)
	}
	dyn, err := dynamic.NewForConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	disc, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return client{dyn: dyn, mapper: restmapper.NewDeferredDiscoveryRESTMapper(memory.NewMemCacheClient(disc))}
}

// created reads creationTimestamp of an object given by its truth ID (group/Kind/ns/name).
func (c client) created(ctx context.Context, id string) (time.Time, error) {
	p := strings.SplitN(id, "/", 4)
	group := p[0]
	if group == "core" {
		group = ""
	}
	m, err := c.mapper.RESTMapping(schema.GroupKind{Group: group, Kind: p[1]})
	if err != nil {
		return time.Time{}, err
	}
	r := c.dyn.Resource(m.Resource)
	var ri dynamic.ResourceInterface = r
	if p[2] != "_" {
		ri = r.Namespace(p[2])
	}
	u, err := ri.Get(ctx, p[3], metav1.GetOptions{})
	if err != nil {
		return time.Time{}, err
	}
	return u.GetCreationTimestamp().Time, nil
}

func checkDates(t *testing.T, l *lab.Lab) map[string]int {
	t.Helper()
	ctx := context.Background()
	counts := map[string]int{}
	for _, side := range lab.Sides {
		d := readTruth(t, l, side)
		c := connect(t, l, side)
		for _, o := range d.Objects {
			got, err := c.created(ctx, o.ID)
			if err != nil {
				t.Errorf("%s %s: %v", side, o.ID, err)
				continue
			}
			if !got.Equal(o.Created) {
				t.Errorf("%s %s: created %s, truth %s", side, o.ID, got.UTC().Format(time.RFC3339), o.Created.Format(time.RFC3339))
			}
			counts[side]++
		}
		if counts[side] == 0 {
			t.Errorf("%s: truth file has no objects", side)
		}
	}
	return counts
}

func TestTruthMatchesCluster(t *testing.T) {
	l := openLab(t)
	counts := checkDates(t, l)
	t.Logf("objects checked: %v", counts)
}

func TestDistroShape(t *testing.T) {
	l := openLab(t)
	ctx := context.Background()
	src, dst := connect(t, l, scenario.Source), connect(t, l, scenario.Target)
	if _, err := src.created(ctx, "apps.openshift.io/DeploymentConfig/legacy-portal/portal"); err != nil {
		t.Errorf("source DeploymentConfig: %v", err)
	}
	if _, err := dst.mapper.RESTMapping(schema.GroupKind{Group: "apps.openshift.io", Kind: "DeploymentConfig"}); err == nil {
		t.Error("target serves OpenShift DeploymentConfig")
	}
	if _, err := dst.created(ctx, "gateway.networking.k8s.io/HTTPRoute/auth/sso"); err != nil {
		t.Errorf("target HTTPRoute: %v", err)
	}
}

func TestUserKubeconfigUntouched(t *testing.T) {
	home, _ := os.UserHomeDir()
	b, err := os.ReadFile(filepath.Join(home, ".kube", "config"))
	if err != nil {
		t.Skip("no ~/.kube/config")
	}
	if strings.Contains(string(b), "kuberito-") {
		t.Error("~/.kube/config mentions a kuberito cluster")
	}
}

// TestStopStartKeepsDates restarts both nodes. It takes about a minute, so it runs only with
// KUBERITO_TEST_RESTART=1.
func TestStopStartKeepsDates(t *testing.T) {
	if os.Getenv("KUBERITO_TEST_RESTART") != "1" {
		t.Skip("set KUBERITO_TEST_RESTART=1 to restart the lab")
	}
	l := openLab(t)
	if err := lab.Docker("stop", lab.Sides); err != nil {
		t.Fatal(err)
	}
	if err := lab.Docker("start", lab.Sides); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Minute)
	for _, side := range lab.Sides {
		for {
			out, err := exec.Command("kubectl", "--kubeconfig", l.Kubeconfig(), "--context", lab.ContextName(side),
				"get", "--raw", "/readyz").Output()
			if err == nil && strings.TrimSpace(string(out)) == "ok" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s API not ready after restart", side)
			}
			time.Sleep(2 * time.Second)
		}
	}
	checkDates(t, l)
}

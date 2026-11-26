//go:build lab

package lab_test

import (
	"context"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/kuberito/kuberito/internal/age"
	"github.com/kuberito/kuberito/internal/cli"
	"github.com/kuberito/kuberito/internal/scenario"
)

// ageNS is created and deleted by TestAgeDeployment; nothing else uses it.
const ageNS = "kuberito-age-test"

var (
	gvrNamespaces  = schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}
	gvrDeployments = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	gvrReplicaSets = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "replicasets"}
	gvrPods        = schema.GroupVersionResource{Version: "v1", Resource: "pods"}
)

// TestAgeDeployment creates a deployment in its own namespace, ages it through the code path of
// `kuberito age` and reads the deployment, ReplicaSet and pod dates back through the API.
func TestAgeDeployment(t *testing.T) {
	l := openLab(t)
	ctx := context.Background()
	c := connect(t, l, scenario.Source)
	nsRes := c.dyn.Resource(gvrNamespaces)
	// A run killed before its cleanup (a go test timeout skips cleanups) leaves the namespace behind.
	if err := nsRes.Delete(ctx, ageNS, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		t.Fatalf("delete leftover namespace %s: %v", ageNS, err)
	}
	waitGone(t, nsRes, ageNS)
	ns := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Namespace",
		"metadata": map[string]any{"name": ageNS}}}
	if _, err := nsRes.Create(ctx, ns, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := nsRes.Delete(context.Background(), ageNS, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
			t.Errorf("delete namespace %s: %v", ageNS, err)
		}
		waitGone(t, nsRes, ageNS)
	})

	deploys := c.dyn.Resource(gvrDeployments).Namespace(ageNS)
	if _, err := deploys.Create(ctx, demoDeployment(), metav1.CreateOptions{FieldManager: "kubectl-create"}); err != nil {
		t.Fatal(err)
	}
	rs, pod := waitRollout(t, c.dyn, "demo")

	now := time.Now().UTC().Truncate(time.Second)
	rep, err := cli.RunAge(ctx, cli.AgeOptions{Ref: "deployment/demo", NS: ageNS, Side: scenario.Source,
		Created: "400d", Changed: "30d", Children: true, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Problems() != 0 {
		t.Fatalf("not found %v, failed %v, not visible %v", rep.NotFound, rep.Failed, rep.NotVisible)
	}
	created, changed := now.Add(-400*24*time.Hour), now.Add(-30*24*time.Hour)
	want := map[string]time.Time{
		"apps/Deployment/" + ageNS + "/demo":  created,
		"apps/ReplicaSet/" + ageNS + "/" + rs: changed,
		"core/Pod/" + ageNS + "/" + pod:       changed.Add(age.PodDelay),
	}
	if len(rep.Objects) != len(want) {
		t.Errorf("report has %d objects, want %d: %+v", len(rep.Objects), len(want), rep.Objects)
	}
	for id, w := range want {
		got, err := c.created(ctx, id)
		if err != nil {
			t.Errorf("%s: %v", id, err)
			continue
		}
		if !got.Equal(w) {
			t.Errorf("%s: created %s, want %s", id, got.UTC().Format(time.RFC3339), w.Format(time.RFC3339))
		}
	}
	d, err := deploys.Get(ctx, "demo", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var newest time.Time
	for _, e := range d.GetManagedFields() {
		if e.Subresource == "" && e.Time != nil && e.Time.Time.After(newest) {
			newest = e.Time.Time
		}
	}
	if !newest.Equal(changed) {
		t.Errorf("deployment changed %s, want %s", newest.UTC().Format(time.RFC3339), changed.Format(time.RFC3339))
	}
	t.Logf("aged %d objects: deployment %s, replicaset %s, pod %s", rep.Aged, created.Format(time.RFC3339),
		changed.Format(time.RFC3339), changed.Add(age.PodDelay).Format(time.RFC3339))
}

func demoDeployment() *unstructured.Unstructured {
	labels := map[string]any{"app": "demo"}
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": map[string]any{"name": "demo", "namespace": ageNS, "labels": labels},
		"spec": map[string]any{
			"replicas": int64(1),
			"selector": map[string]any{"matchLabels": labels},
			"template": map[string]any{
				"metadata": map[string]any{"labels": labels},
				"spec": map[string]any{"containers": []any{map[string]any{
					"name": "agnhost", "image": scenario.ImageAgnhost,
					"command": []any{"/agnhost", "netexec", "--http-port=8080"},
				}}},
			},
		},
	}}
}

// waitRollout waits until the deployment controller has written its revision and the ReplicaSet
// and pod exist, so no controller write lands after the aging. It returns their names.
func waitRollout(t *testing.T, dyn dynamic.Interface, name string) (string, string) {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(2 * time.Minute)
	for {
		d, err := dyn.Resource(gvrDeployments).Namespace(ageNS).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			t.Fatal(err)
		}
		rss, err := dyn.Resource(gvrReplicaSets).Namespace(ageNS).List(ctx, metav1.ListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		pods, err := dyn.Resource(gvrPods).Namespace(ageNS).List(ctx, metav1.ListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if d.GetAnnotations()["deployment.kubernetes.io/revision"] != "" && len(rss.Items) == 1 && len(pods.Items) == 1 {
			return rss.Items[0].GetName(), pods.Items[0].GetName()
		}
		if time.Now().After(deadline) {
			t.Fatalf("rollout of %s not started: %d replicasets, %d pods", name, len(rss.Items), len(pods.Items))
		}
		time.Sleep(time.Second)
	}
}

func waitGone(t *testing.T, nsRes dynamic.NamespaceableResourceInterface, name string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for {
		_, err := nsRes.Get(context.Background(), name, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("namespace %s still present: %v", name, err)
		}
		time.Sleep(time.Second)
	}
}

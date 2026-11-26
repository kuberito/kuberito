package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynfake "k8s.io/client-go/dynamic/fake"

	"github.com/kuberito/kuberito/internal/age"
)

func TestLoopbackOnly(t *testing.T) {
	for _, h := range []string{"https://127.0.0.1:51719", "https://localhost:6443", "https://[::1]:6443"} {
		if err := loopbackOnly(h); err != nil {
			t.Errorf("%s: %v", h, err)
		}
	}
	for _, h := range []string{"https://10.0.0.1:6443", "https://api.example.com", "https://ABC.gr7.us-east-1.eks.amazonaws.com"} {
		if err := loopbackOnly(h); err == nil {
			t.Errorf("%s: want refusal", h)
		}
	}
}

// liveObj is an object as the API returns it: a creation time and one non-status managedFields
// entry at changed.
func liveObj(apiVersion, kind, name string, created, changed time.Time) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{}}
	u.SetAPIVersion(apiVersion)
	u.SetKind(kind)
	u.SetNamespace("tut")
	u.SetName(name)
	u.SetCreationTimestamp(metav1.NewTime(created))
	c := metav1.NewTime(changed)
	u.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: "kubectl-create", Operation: metav1.ManagedFieldsOperationUpdate, Time: &c}})
	return u
}

// TestReadBackReportsDatesNotVisible drives the read-back of RunAge with a fake API that shows a
// creation time and a root "changed" different from the plan: both must be reported, the objects
// marked not ok and the command must fail.
func TestReadBackReportsDatesNotVisible(t *testing.T) {
	today := time.Date(2026, 11, 18, 15, 0, 0, 0, time.UTC)
	created, changed := today.AddDate(0, 0, -400), today.AddDate(0, 0, -30)
	gvrDeploy := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	gvrRS := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "replicasets"}
	gvrPod := schema.GroupVersionResource{Version: "v1", Resource: "pods"}
	dyn := dynfake.NewSimpleDynamicClient(runtime.NewScheme(),
		liveObj("apps/v1", "Deployment", "demo", created, today),             // changed did not land
		liveObj("apps/v1", "ReplicaSet", "demo-abc", today, today),           // created did not land
		liveObj("v1", "Pod", "demo-abc-x", changed.Add(age.PodDelay), today), // ok: a child's changed is not checked
	)
	items := []age.Item{
		{Target: age.Target{Group: "apps", Kind: "Deployment", NS: "tut", Name: "demo", Created: created, Changed: changed},
			Resource: gvrDeploy, Root: true, Before: today, WantChanged: changed},
		{Target: age.Target{Group: "apps", Kind: "ReplicaSet", NS: "tut", Name: "demo-abc", Created: changed},
			Resource: gvrRS, Before: today},
		{Target: age.Target{Kind: "Pod", NS: "tut", Name: "demo-abc-x", Created: changed.Add(age.PodDelay)},
			Resource: gvrPod, Before: today},
	}
	rep := readBack(context.Background(), dyn, &AgeReport{SchemaVersion: AgeSchemaVersion, Side: "source", Now: today},
		items, age.Result{Aged: 3}, 0)

	if len(rep.NotVisible) != 2 ||
		!strings.HasPrefix(rep.NotVisible[0], "apps/Deployment/tut/demo: changed "+today.Format(time.RFC3339)) ||
		!strings.HasPrefix(rep.NotVisible[1], "apps/ReplicaSet/tut/demo-abc: created "+today.Format(time.RFC3339)) {
		t.Fatalf("not visible = %q", rep.NotVisible)
	}
	if rep.Problems() != 2 || rep.Err() == nil {
		t.Errorf("problems = %d, err = %v; want 2 and an error", rep.Problems(), rep.Err())
	}
	want := []struct {
		role string
		ok   bool
	}{{RoleRoot, false}, {RoleChild, false}, {RoleChild, true}}
	for i, o := range rep.Objects {
		if o.Role != want[i].role || o.OK != want[i].ok {
			t.Errorf("%s: role %q ok %v, want %q %v", o.ID, o.Role, o.OK, want[i].role, want[i].ok)
		}
	}
	if d := rep.Objects[0]; !d.After.Equal(created) || !d.Changed.Equal(today) {
		t.Errorf("root seen created %v changed %v", d.After, d.Changed)
	}

	// The same read-back passes once the API shows the planned dates.
	good := readBack(context.Background(), dyn, &AgeReport{}, items[2:], age.Result{Aged: 1}, 0)
	if good.Problems() != 0 || good.Err() != nil || !good.Objects[0].OK {
		t.Errorf("matching dates: problems %d, err %v, objects %+v", good.Problems(), good.Err(), good.Objects)
	}
}

func TestAgeReportJSON(t *testing.T) {
	rep := &AgeReport{SchemaVersion: AgeSchemaVersion, Side: "target", Objects: []AgeObject{
		{ID: "apps/Deployment/tut/demo", Role: RoleRoot}, {ID: "apps/ReplicaSet/tut/demo-abc", Role: RoleChild}}}
	b, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		SchemaVersion int    `json:"schema_version"`
		Side          string `json:"side"`
		Objects       []struct {
			Role string `json:"role"`
		} `json:"objects"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.SchemaVersion != AgeSchemaVersion || doc.Side != "target" || doc.Objects[0].Role != "root" || doc.Objects[1].Role != "child" {
		t.Errorf("json = %s", b)
	}
}

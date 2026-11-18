package age

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/runtime/serializer/protobuf"
	"k8s.io/apimachinery/pkg/types"
	dynfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/scheme"
)

var (
	gvrDeploy = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	gvrSTS    = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "statefulsets"}
	gvrCron   = schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "cronjobs"}
)

func fakeObj(apiVersion, kind, ns, name, uid, ownerUID string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{}}
	u.SetAPIVersion(apiVersion)
	u.SetKind(kind)
	u.SetNamespace(ns)
	u.SetName(name)
	u.SetUID(types.UID(uid))
	u.SetCreationTimestamp(now)
	if ownerUID != "" {
		u.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: "v1", Kind: "Owner", Name: "owner", UID: types.UID(ownerUID)}})
	}
	return u
}

func fakeCluster(t *testing.T) *dynfake.FakeDynamicClient {
	t.Helper()
	deploy := fakeObj("apps/v1", "Deployment", "tut", "demo", "d1", "")
	// Same second: the API server sorts kube-controller-manager first, the creator is kubectl-create.
	deploy.SetManagedFields([]metav1.ManagedFieldsEntry{
		{Manager: "kube-controller-manager", Operation: metav1.ManagedFieldsOperationUpdate, Time: &now},
		{Manager: "kubectl-create", Operation: metav1.ManagedFieldsOperationUpdate, Time: &now},
		{Manager: "kube-controller-manager", Operation: metav1.ManagedFieldsOperationUpdate, Subresource: "status", Time: &now},
	})
	sts := fakeObj("apps/v1", "StatefulSet", "tut", "db", "s1", "")
	sts.Object["spec"] = map[string]any{"volumeClaimTemplates": []any{map[string]any{"metadata": map[string]any{"name": "data"}}}}
	pv := func(name, ns, claim string) *unstructured.Unstructured {
		u := fakeObj("v1", "PersistentVolume", "", name, "pv-"+name, "")
		u.Object["spec"] = map[string]any{"claimRef": map[string]any{"namespace": ns, "name": claim}}
		return u
	}
	objs := []runtime.Object{
		deploy,
		fakeObj("apps/v1", "ReplicaSet", "tut", "demo-abc", "r1", "d1"),
		fakeObj("apps/v1", "ReplicaSet", "tut", "demo-old", "r0", "d1"),
		fakeObj("v1", "Pod", "tut", "demo-abc-x", "p1", "r1"),
		fakeObj("v1", "Pod", "tut", "lonely", "p9", ""),
		fakeObj("v1", "Pod", "else", "demo-abc-y", "p8", "r1"), // other namespace: never a child
		fakeObj("v1", "ReplicationController", "tut", "unrelated-1", "rc1", "x9"),
		sts,
		fakeObj("v1", "Pod", "tut", "db-0", "p2", "s1"),
		fakeObj("v1", "PersistentVolumeClaim", "tut", "data-db-0", "c1", ""),
		fakeObj("v1", "PersistentVolumeClaim", "tut", "data-db-x", "c2", ""),
		fakeObj("v1", "PersistentVolumeClaim", "tut", "data-dbx-0", "c3", ""),
		fakeObj("v1", "PersistentVolumeClaim", "tut", "logs-db-0", "c4", ""),
		pv("pv-1", "tut", "data-db-0"),
		pv("pv-2", "tut", "logs-db-0"),
		fakeObj("batch/v1", "CronJob", "tut", "nightly", "cj1", ""),
		fakeObj("batch/v1", "Job", "tut", "nightly-1", "j1", "cj1"),
		fakeObj("v1", "Pod", "tut", "nightly-1-z", "p3", "j1"),
	}
	lists := map[schema.GroupVersionResource]string{
		gvrDeploy: "DeploymentList", gvrSTS: "StatefulSetList", gvrCron: "CronJobList",
		{Group: "apps", Version: "v1", Resource: "replicasets"}: "ReplicaSetList",
		{Version: "v1", Resource: "replicationcontrollers"}:     "ReplicationControllerList",
		{Group: "batch", Version: "v1", Resource: "jobs"}:       "JobList",
		{Version: "v1", Resource: "pods"}:                       "PodList",
		gvrPVC:                                                  "PersistentVolumeClaimList",
		gvrPV:                                                   "PersistentVolumeList",
	}
	return dynfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists, objs...)
}

type planned struct {
	id      string
	created time.Time
}

func plannedOf(items []Item) []planned {
	out := make([]planned, len(items))
	for i, it := range items {
		out[i] = planned{it.ID(), it.Created}
	}
	return out
}

func TestObjectTargetsDeploymentChain(t *testing.T) {
	items, err := ObjectTargets(context.Background(), fakeCluster(t), Request{Resource: gvrDeploy, Namespaced: true,
		NS: "tut", Name: "demo", Created: created, Changed: changed, Children: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []planned{
		{"apps/Deployment/tut/demo", created},
		{"apps/ReplicaSet/tut/demo-abc", changed},
		{"apps/ReplicaSet/tut/demo-old", changed},
		{"core/Pod/tut/demo-abc-x", changed.Add(PodDelay)},
	}
	if got := plannedOf(items); !reflect.DeepEqual(got, want) {
		t.Fatalf("planned\n got %v\nwant %v", got, want)
	}
	root := items[0]
	if !root.Root || root.Creator != "kubectl-create" || !root.Before.Equal(now.Time) {
		t.Errorf("root = %+v", root)
	}
	if !root.WantChanged.Equal(changed) {
		t.Errorf("root changed = %v, want %v", root.WantChanged, changed)
	}
	if items[1].Root || items[1].Resource.Resource != "replicasets" || items[3].Resource.Resource != "pods" {
		t.Errorf("children = %+v / %+v", items[1], items[3])
	}
}

func TestObjectTargetsStatefulSetClaims(t *testing.T) {
	items, err := ObjectTargets(context.Background(), fakeCluster(t), Request{Resource: gvrSTS, Namespaced: true,
		NS: "tut", Name: "db", Created: created, Children: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []planned{
		{"apps/StatefulSet/tut/db", created},
		{"core/PersistentVolume/_/pv-1", created.Add(VolumeDelay)},
		{"core/PersistentVolumeClaim/tut/data-db-0", created},
		{"core/Pod/tut/db-0", created.Add(PodDelay)},
	}
	if got := plannedOf(items); !reflect.DeepEqual(got, want) {
		t.Fatalf("planned\n got %v\nwant %v", got, want)
	}
}

func TestObjectTargetsJobChain(t *testing.T) {
	items, err := ObjectTargets(context.Background(), fakeCluster(t), Request{Resource: gvrCron, Namespaced: true,
		NS: "tut", Name: "nightly", Created: created, Changed: changed, Children: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []planned{
		{"batch/CronJob/tut/nightly", created},
		{"batch/Job/tut/nightly-1", changed},
		{"core/Pod/tut/nightly-1-z", changed.Add(PodDelay)},
	}
	if got := plannedOf(items); !reflect.DeepEqual(got, want) {
		t.Fatalf("planned\n got %v\nwant %v", got, want)
	}
}

func TestObjectTargetsNoChildren(t *testing.T) {
	items, err := ObjectTargets(context.Background(), fakeCluster(t), Request{Resource: gvrDeploy, Namespaced: true,
		NS: "tut", Name: "demo", Created: created, Changed: changed})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID() != "apps/Deployment/tut/demo" {
		t.Fatalf("items = %v", plannedOf(items))
	}
}

func TestObjectTargetsMissing(t *testing.T) {
	if _, err := ObjectTargets(context.Background(), fakeCluster(t), Request{Resource: gvrDeploy, Namespaced: true,
		NS: "tut", Name: "nope", Created: created}); err == nil {
		t.Fatal("want not found")
	}
}

func TestRetimeLoneEntry(t *testing.T) {
	mf := func() []metav1.ManagedFieldsEntry {
		return []metav1.ManagedFieldsEntry{
			{Manager: "kubectl-create", Operation: metav1.ManagedFieldsOperationUpdate, Time: &now},
			{Manager: "kube-controller-manager", Subresource: "status", Time: &now},
		}
	}
	tgt := Target{Kind: "Deployment", Creator: "kubectl-create", Created: created}
	if got := changedAt(retime(mf(), tgt)); !got.Equal(created) {
		t.Errorf("no change: changed = %v, want %v", got, created)
	}
	tgt.Changed = changed
	got := retime(mf(), tgt)
	if !changedAt(got).Equal(changed) || creatorManager(got) != "kubectl-create" || !got[1].Time.Equal(&now) {
		t.Errorf("with change: %v / %v / %v", changedAt(got), creatorManager(got), got[1].Time)
	}
}

func TestCreatorManager(t *testing.T) {
	early := metav1.NewTime(created)
	cases := []struct {
		mf   []metav1.ManagedFieldsEntry
		want string
	}{
		{[]metav1.ManagedFieldsEntry{{Manager: "kube-controller-manager", Time: &now}, {Manager: "kubectl-create", Time: &now}}, "kubectl-create"},
		{[]metav1.ManagedFieldsEntry{{Manager: "kube-controller-manager", Time: &now}}, "kube-controller-manager"},
		{[]metav1.ManagedFieldsEntry{{Manager: "helm", Time: &now}, {Manager: "argocd-controller", Time: &early}}, "argocd-controller"},
		{[]metav1.ManagedFieldsEntry{{Manager: "kubelet", Subresource: "status", Time: &early}, {Manager: "kube-controller-manager", Time: &now}}, "kube-controller-manager"},
	}
	for i, c := range cases {
		if got := creatorManager(c.mf); got != c.want {
			t.Errorf("case %d: %q, want %q", i, got, c.want)
		}
	}
}

// TestSameUID refuses an etcd whose kube-system namespace (stored as Kubernetes protobuf) has
// another UID than the one the API serves.
func TestSameUID(t *testing.T) {
	ns := &corev1.Namespace{TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Namespace"},
		ObjectMeta: metav1.ObjectMeta{Name: "kube-system", UID: "uid-in-etcd"}}
	var buf bytes.Buffer
	if err := protobuf.NewSerializer(scheme.Scheme, scheme.Scheme).Encode(ns, &buf); err != nil {
		t.Fatal(err)
	}
	stored := buf.Bytes()
	if !bytes.HasPrefix(stored, pbMagic) {
		t.Fatal("encoded namespace has no protobuf envelope")
	}
	if uid, err := storedUID(stored); err != nil || uid != "uid-in-etcd" {
		t.Fatalf("storedUID = %q, %v", uid, err)
	}
	if err := sameUID(stored, "uid-in-etcd"); err != nil {
		t.Errorf("same cluster refused: %v", err)
	}
	if err := sameUID(stored, "uid-in-api"); err == nil || !strings.Contains(err.Error(), "different clusters") {
		t.Errorf("other cluster: err = %v, want a refusal", err)
	}
	if err := sameUID([]byte(`{"kind":"Namespace","metadata":{"uid":"uid-in-etcd"}}`), "uid-in-etcd"); err == nil {
		t.Error("JSON value: want a refusal")
	}
}

func TestResolve(t *testing.T) {
	m := meta.NewDefaultRESTMapper(nil)
	m.Add(schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"}, meta.RESTScopeNamespace)
	m.Add(schema.GroupVersionKind{Version: "v1", Kind: "PersistentVolume"}, meta.RESTScopeRoot)
	for _, in := range []string{"deployment", "Deployment", "deployments", "deployments.apps", "deployment.apps"} {
		gvr, gvk, namespaced, err := Resolve(m, in)
		if err != nil || gvr != gvrDeploy || gvk.Kind != "Deployment" || !namespaced {
			t.Errorf("%q: %v %v %v %v", in, gvr, gvk, namespaced, err)
		}
	}
	if gvr, _, namespaced, err := Resolve(m, "pv"); err == nil {
		t.Errorf("pv without a shortcut expander: %v %v", gvr, namespaced)
	}
	if _, _, namespaced, err := Resolve(m, "persistentvolume"); err != nil || namespaced {
		t.Errorf("persistentvolume: namespaced=%v err=%v", namespaced, err)
	}
	if _, _, _, err := Resolve(m, "widget"); err == nil {
		t.Error("widget: want an error")
	}
}

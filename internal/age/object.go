package age

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/runtime/serializer/protobuf"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes/scheme"
)

var (
	gvrPVC = schema.GroupVersionResource{Version: "v1", Resource: "persistentvolumeclaims"}
	gvrPV  = schema.GroupVersionResource{Version: "v1", Resource: "persistentvolumes"}
	gvrNS  = schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}

	// ownedKinds are the controller-made objects whose owner chain is followed down from a target.
	ownedKinds = []schema.GroupVersionResource{
		{Group: "apps", Version: "v1", Resource: "replicasets"},
		{Version: "v1", Resource: "replicationcontrollers"},
		{Group: "batch", Version: "v1", Resource: "jobs"},
		{Version: "v1", Resource: "pods"},
	}
)

// systemManagers write fields of objects they did not create; they count as creator only when no
// other manager touched the object (same rule as kubestrata).
var systemManagers = map[string]bool{
	"kube-controller-manager": true, "kube-scheduler": true, "kubelet": true, "kube-apiserver": true,
	"cloud-controller-manager": true,
}

// Resolve maps a kubectl-style resource name (deployment, deploy, deployments.apps, dc) to its
// resource, kind and scope through discovery.
func Resolve(mapper meta.RESTMapper, name string) (schema.GroupVersionResource, schema.GroupVersionKind, bool, error) {
	gr := schema.ParseGroupResource(name)
	gvr, err := mapper.ResourceFor(gr.WithVersion(""))
	if err != nil {
		return gvr, schema.GroupVersionKind{}, false, fmt.Errorf("kind %q: %w", name, err)
	}
	gvk, err := mapper.KindFor(gvr)
	if err != nil {
		return gvr, gvk, false, fmt.Errorf("kind %q: %w", name, err)
	}
	m, err := mapper.RESTMapping(gvk.GroupKind(), gvk.Version)
	if err != nil {
		return gvr, gvk, false, fmt.Errorf("kind %q: %w", name, err)
	}
	return m.Resource, gvk, m.Scope.Name() == meta.RESTScopeNameNamespace, nil
}

// Request asks to age one existing object and, with Children, what its controllers made.
type Request struct {
	Resource   schema.GroupVersionResource
	Namespaced bool
	NS, Name   string
	Created    time.Time
	Changed    time.Time // zero: no change after creation
	Children   bool
}

// Item is one object of a request: what to write in etcd, how to read it back and how it looked
// before.
type Item struct {
	Target
	Resource schema.GroupVersionResource
	Root     bool
	Before   time.Time
	// WantChanged is the newest spec/metadata change (managedFields, status excluded) after aging.
	WantChanged time.Time
}

// child is an existing object a controller made, with the creation time it must show.
type child struct {
	gvr     schema.GroupVersionResource
	obj     *unstructured.Unstructured
	created time.Time
}

func resource(dyn dynamic.Interface, gvr schema.GroupVersionResource, ns string) dynamic.ResourceInterface {
	if ns == "" {
		return dyn.Resource(gvr)
	}
	return dyn.Resource(gvr).Namespace(ns)
}

// ObjectTargets reads the object of a request and, with Children, the ReplicaSets,
// ReplicationControllers, Jobs and Pods whose owner chain leads to it, the claims of a
// StatefulSet's volumeClaimTemplates and the volumes bound to them. Children get the rollout time
// (Changed, else Created) with the same offsets the scenario uses. The requested object comes first.
func ObjectTargets(ctx context.Context, dyn dynamic.Interface, r Request) ([]Item, error) {
	ns := ""
	if r.Namespaced {
		ns = r.NS
	}
	root, err := resource(dyn, r.Resource, ns).Get(ctx, r.Name, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	items := []Item{newItem(Target{Group: r.Resource.Group, Kind: root.GetKind(), NS: root.GetNamespace(),
		Name: root.GetName(), Creator: creatorManager(root.GetManagedFields()), Created: r.Created, Changed: r.Changed},
		r.Resource, root, true)}
	if !r.Children {
		return items, nil
	}
	rollout := r.Created
	if !r.Changed.IsZero() {
		rollout = r.Changed
	}
	kids, err := ownedChildren(ctx, dyn, root, ns, rollout)
	if err != nil {
		return nil, err
	}
	if r.Resource.Group == "apps" && root.GetKind() == "StatefulSet" {
		claims, err := claimChildren(ctx, dyn, root, r.Created)
		if err != nil {
			return nil, err
		}
		byClaim := map[string]time.Time{}
		for _, c := range claims {
			byClaim[c.obj.GetNamespace()+"/"+c.obj.GetName()] = c.created
		}
		vols, err := volumeChildren(ctx, dyn, byClaim)
		if err != nil {
			return nil, err
		}
		kids = append(append(kids, claims...), vols...)
	}
	for _, c := range kids {
		items = append(items, newItem(Target{Group: c.gvr.Group, Kind: c.obj.GetKind(), NS: c.obj.GetNamespace(),
			Name: c.obj.GetName(), Created: c.created}, c.gvr, c.obj, false))
	}
	sort.SliceStable(items[1:], func(i, j int) bool { return items[1+i].ID() < items[1+j].ID() })
	return items, nil
}

func newItem(t Target, gvr schema.GroupVersionResource, u *unstructured.Unstructured, root bool) Item {
	return Item{Target: t, Resource: gvr, Root: root, Before: u.GetCreationTimestamp().UTC(),
		WantChanged: changedAt(retime(u.GetManagedFields(), t))}
}

// ownedChildren follows ownerReferences down from root through ownedKinds, in the root's namespace
// (every namespace for a cluster-scoped root).
func ownedChildren(ctx context.Context, dyn dynamic.Interface, root *unstructured.Unstructured, ns string, rollout time.Time) ([]child, error) {
	var all []child
	for _, k := range ownedKinds {
		l, err := resource(dyn, k, ns).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, fmt.Errorf("list %s: %w", k.Resource, err)
		}
		for i := range l.Items {
			u := &l.Items[i]
			all = append(all, child{gvr: k, obj: u, created: childCreated(u.GetKind(), rollout)})
		}
	}
	owners := map[types.UID]bool{root.GetUID(): true}
	var out []child
	for grew := true; grew; {
		grew = false
		for _, c := range all {
			if owners[c.obj.GetUID()] {
				continue
			}
			for _, ref := range c.obj.GetOwnerReferences() {
				if owners[ref.UID] {
					owners[c.obj.GetUID()], grew = true, true
					out = append(out, c)
					break
				}
			}
		}
	}
	return out, nil
}

// childCreated is the creation time of a controller-made object: the rollout, and PodDelay later
// for pods.
func childCreated(kind string, rollout time.Time) time.Time {
	if kind == "Pod" {
		return rollout.Add(PodDelay)
	}
	return rollout
}

// claimChildren finds the claims a StatefulSet made from its volumeClaimTemplates:
// <template>-<statefulset>-<ordinal>.
func claimChildren(ctx context.Context, dyn dynamic.Interface, sts *unstructured.Unstructured, created time.Time) ([]child, error) {
	tmpls, _, _ := unstructured.NestedSlice(sts.Object, "spec", "volumeClaimTemplates")
	var prefixes []string
	for _, t := range tmpls {
		m, _ := t.(map[string]any)
		if name, _, _ := unstructured.NestedString(m, "metadata", "name"); name != "" {
			prefixes = append(prefixes, name+"-"+sts.GetName()+"-")
		}
	}
	if len(prefixes) == 0 {
		return nil, nil
	}
	l, err := resource(dyn, gvrPVC, sts.GetNamespace()).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list persistentvolumeclaims: %w", err)
	}
	var out []child
	for i := range l.Items {
		u := &l.Items[i]
		for _, p := range prefixes {
			if ord, ok := strings.CutPrefix(u.GetName(), p); ok && isOrdinal(ord) {
				out = append(out, child{gvr: gvrPVC, obj: u, created: created})
				break
			}
		}
	}
	return out, nil
}

func isOrdinal(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// volumeChildren finds the persistent volumes bound to the given claims (key namespace/name) and
// dates them VolumeDelay after their claim.
func volumeChildren(ctx context.Context, dyn dynamic.Interface, claims map[string]time.Time) ([]child, error) {
	if len(claims) == 0 {
		return nil, nil
	}
	l, err := dyn.Resource(gvrPV).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list persistentvolumes: %w", err)
	}
	var out []child
	for i := range l.Items {
		u := &l.Items[i]
		ns, _, _ := unstructured.NestedString(u.Object, "spec", "claimRef", "namespace")
		name, _, _ := unstructured.NestedString(u.Object, "spec", "claimRef", "name")
		if t, ok := claims[ns+"/"+name]; ok {
			out = append(out, child{gvr: gvrPV, obj: u, created: t.Add(VolumeDelay)})
		}
	}
	return out, nil
}

// creatorManager is the manager of the oldest non-status entry; system managers count only when
// no other manager touched the object.
func creatorManager(mf []metav1.ManagedFieldsEntry) string {
	pick := func(skipSystem bool) string {
		var best string
		var bestT time.Time
		for _, e := range mf {
			if e.Subresource != "" || e.Time == nil || (skipSystem && systemManagers[e.Manager]) {
				continue
			}
			if best == "" || e.Time.Time.Before(bestT) {
				best, bestT = e.Manager, e.Time.Time
			}
		}
		return best
	}
	if m := pick(true); m != "" {
		return m
	}
	return pick(false)
}

// changedAt is the newest spec/metadata change; status writes are ignored.
func changedAt(mf []metav1.ManagedFieldsEntry) time.Time {
	var t time.Time
	for _, e := range mf {
		if e.Subresource == "" && e.Time != nil && e.Time.Time.After(t) {
			t = e.Time.Time
		}
	}
	return t.UTC()
}

// Expect is an object whose dates must read back through the API.
type Expect struct {
	ID       string
	Resource schema.GroupVersionResource
	NS, Name string
	Created  time.Time
	Changed  time.Time // zero: not checked
}

// Expects lists what the API must show after aging items: every creation time, and the change
// time of the requested object.
func Expects(items []Item) []Expect {
	out := make([]Expect, 0, len(items))
	for _, it := range items {
		e := Expect{ID: it.ID(), Resource: it.Resource, NS: it.NS, Name: it.Name, Created: it.Created}
		if it.Root {
			e.Changed = it.WantChanged
		}
		out = append(out, e)
	}
	return out
}

// Seen is what the API returned for one object.
type Seen struct {
	Created, Changed time.Time
}

// Check reads every expected object back through the API and returns what it saw and the
// mismatches. The API server watch cache can lag a moment behind etcd, so mismatches are retried
// until wait has passed.
func Check(ctx context.Context, dyn dynamic.Interface, want []Expect, wait time.Duration) (map[string]Seen, []string) {
	deadline := time.Now().Add(wait)
	for {
		seen := map[string]Seen{}
		var bad []string
		for _, w := range want {
			u, err := resource(dyn, w.Resource, w.NS).Get(ctx, w.Name, metav1.GetOptions{})
			if err != nil {
				bad = append(bad, w.ID+": "+err.Error())
				continue
			}
			s := Seen{Created: u.GetCreationTimestamp().UTC(), Changed: changedAt(u.GetManagedFields())}
			seen[w.ID] = s
			if !s.Created.Equal(w.Created) {
				bad = append(bad, fmt.Sprintf("%s: created %s, want %s", w.ID, s.Created.Format(time.RFC3339), w.Created.Format(time.RFC3339)))
			}
			if !w.Changed.IsZero() && !s.Changed.Equal(w.Changed) {
				bad = append(bad, fmt.Sprintf("%s: changed %s, want %s", w.ID, s.Changed.Format(time.RFC3339), w.Changed.Format(time.RFC3339)))
			}
		}
		if len(bad) == 0 || time.Now().After(deadline) || ctx.Err() != nil {
			return seen, bad
		}
		time.Sleep(time.Second)
	}
}

// SameCluster checks that the etcd endpoint stores the cluster the API client talks to: the
// kube-system namespace must have the same UID in both. It refuses a stale port or certificate
// that reaches another cluster.
func SameCluster(ctx context.Context, cli *clientv3.Client, dyn dynamic.Interface) error {
	ns, err := dyn.Resource(gvrNS).Get(ctx, "kube-system", metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("API: %w", err)
	}
	got, err := cli.Get(ctx, "/registry/namespaces/kube-system")
	if err != nil {
		return fmt.Errorf("etcd: %w", err)
	}
	if len(got.Kvs) == 0 {
		return errors.New("etcd has no kube-system namespace: not a Kubernetes etcd")
	}
	return sameUID(got.Kvs[0].Value, ns.GetUID())
}

// sameUID compares the kube-system namespace stored in etcd with the UID the API serves.
func sameUID(stored []byte, api types.UID) error {
	uid, err := storedUID(stored)
	if err != nil {
		return fmt.Errorf("etcd: %w", err)
	}
	if uid != api {
		return fmt.Errorf("etcd and API belong to different clusters (kube-system uid %s in etcd, %s in the API)", uid, api)
	}
	return nil
}

func storedUID(val []byte) (types.UID, error) {
	if !strings.HasPrefix(string(val), string(pbMagic)) {
		return "", errors.New("kube-system namespace is not stored as protobuf")
	}
	obj, _, err := protobuf.NewSerializer(scheme.Scheme, scheme.Scheme).Decode(val, nil, nil)
	if err != nil {
		return "", err
	}
	acc, err := meta.Accessor(obj)
	if err != nil {
		return "", err
	}
	return acc.GetUID(), nil
}

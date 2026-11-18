// Package age rewrites metadata.creationTimestamp and managedFields times directly in etcd.
//
// The API server sets creationTimestamp on create and keeps it on update, so the only way to give
// a lab object a past creation date is to edit the stored value. Built-in types are stored as
// Kubernetes protobuf ("k8s\x00" + runtime.Unknown), custom resources as JSON. The API server
// watches etcd, so `kubectl get` shows the new dates without a restart.
package age

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/runtime/serializer/protobuf"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes/scheme"

	"github.com/leosavio/kuberito/internal/scenario"
)

var pbMagic = []byte("k8s\x00")

// Connect opens an etcd client on the loopback port published by the kind node.
func Connect(port int, caFile, certFile, keyFile string) (*clientv3.Client, error) {
	ca, err := os.ReadFile(caFile)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, errors.New("etcd: invalid CA")
	}
	pair, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, err
	}
	return clientv3.New(clientv3.Config{
		Endpoints:   []string{fmt.Sprintf("https://127.0.0.1:%d", port)},
		DialTimeout: 10 * time.Second,
		TLS:         &tls.Config{RootCAs: pool, Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12},
	})
}

// Target is one object to age. Creator is the field manager that created it; its managedFields
// entry gets the creation time even when a controller wrote in the same second.
type Target struct {
	Group, Kind, NS, Name string
	Creator               string
	Created, Changed      time.Time
}

// ID is group/Kind/ns/name, the identity of the truth files and kubestrata.
func (t Target) ID() string { return scenario.ObjectID(t.Group, t.Kind, t.NS, t.Name) }

// Result counts what happened.
type Result struct {
	Aged     int
	NotFound []string
	Failed   []string
}

// Targets lists the planned objects plus what the controllers created for them (ReplicaSets,
// Pods, PVCs from volume claim templates, PVs), with the times they must show.
func Targets(ctx context.Context, dyn dynamic.Interface, p *scenario.Plan) ([]Target, error) {
	var out []Target
	seen := map[string]bool{}
	add := func(t Target) {
		if !seen[t.ID()] {
			seen[t.ID()] = true
			out = append(out, t)
		}
	}
	for _, o := range p.Objects {
		// CRDs keep their real date: their type is not in the client-go scheme and their age is
		// not part of any inventory question.
		if o.Resource == "customresourcedefinitions" {
			continue
		}
		add(Target{Group: o.Group, Kind: o.Obj.GetKind(), NS: o.Obj.GetNamespace(), Name: o.Obj.GetName(),
			Creator: o.FieldManager, Created: o.Created, Changed: o.Changed})
	}
	for ns, t := range p.Namespaces {
		add(Target{Kind: "Namespace", Name: ns, Created: t})
	}
	sel := metav1.ListOptions{LabelSelector: scenario.LabelScenario + "=" + p.Scenario}
	pvcCreated := map[string]time.Time{}
	for _, k := range []schema.GroupVersionResource{
		{Group: "apps", Version: "v1", Resource: "replicasets"},
		{Version: "v1", Resource: "pods"},
		gvrPVC,
	} {
		l, err := dyn.Resource(k).List(ctx, sel)
		if err != nil {
			return nil, err
		}
		for _, u := range l.Items {
			at, ok := p.Apps[u.GetNamespace()+"/"+u.GetLabels()[scenario.LabelApp]]
			if !ok {
				continue
			}
			t := Target{Group: k.Group, Kind: u.GetKind(), NS: u.GetNamespace(), Name: u.GetName(),
				Created: childCreated(u.GetKind(), at.Rollout)}
			if u.GetKind() == "PersistentVolumeClaim" {
				t.Created = at.Created
				if pc, ok := seenCreated(out, t.ID()); ok {
					t.Created = pc
				}
				pvcCreated[u.GetNamespace()+"/"+u.GetName()] = t.Created
			}
			add(t)
		}
	}
	vols, err := volumeChildren(ctx, dyn, pvcCreated)
	if err != nil {
		return nil, err
	}
	for _, v := range vols {
		add(Target{Kind: "PersistentVolume", Name: v.obj.GetName(), Created: v.created})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID() < out[j].ID() })
	return out, nil
}

func seenCreated(ts []Target, id string) (time.Time, bool) {
	for _, t := range ts {
		if t.ID() == id {
			return t.Created, true
		}
	}
	return time.Time{}, false
}

// Apply writes the target times into etcd.
func Apply(ctx context.Context, cli *clientv3.Client, targets []Target) (Result, error) {
	var res Result
	keys, err := cli.Get(ctx, "/registry/", clientv3.WithPrefix(), clientv3.WithKeysOnly())
	if err != nil {
		return res, fmt.Errorf("etcd list: %w", err)
	}
	bySuffix := map[string][]string{}
	for _, kv := range keys.Kvs {
		k := string(kv.Key)
		parts := strings.Split(k, "/")
		if len(parts) >= 2 {
			bySuffix[parts[len(parts)-1]] = append(bySuffix[parts[len(parts)-1]], k)
		}
	}
	codec := protobuf.NewSerializer(scheme.Scheme, scheme.Scheme)
	for _, t := range targets {
		done := false
		for _, key := range bySuffix[t.Name] {
			if t.NS != "" && !strings.HasSuffix(key, "/"+t.NS+"/"+t.Name) {
				continue
			}
			ok, err := ageKey(ctx, cli, codec, key, t)
			if err != nil {
				res.Failed = append(res.Failed, t.ID()+": "+err.Error())
				done = true
				break
			}
			if ok {
				res.Aged++
				done = true
				break
			}
		}
		if !done {
			res.NotFound = append(res.NotFound, t.ID())
		}
	}
	return res, nil
}

// ageKey rewrites one key if it holds the target object. It retries when a controller writes the
// same key concurrently.
func ageKey(ctx context.Context, cli *clientv3.Client, codec *protobuf.Serializer, key string, t Target) (bool, error) {
	for attempt := 0; attempt < 6; attempt++ {
		got, err := cli.Get(ctx, key)
		if err != nil || len(got.Kvs) == 0 {
			return false, err
		}
		kv := got.Kvs[0]
		val, match, err := rewrite(codec, kv.Value, t)
		if err != nil || !match {
			return false, err
		}
		txn, err := cli.Txn(ctx).If(clientv3.Compare(clientv3.ModRevision(key), "=", kv.ModRevision)).
			Then(clientv3.OpPut(key, string(val))).Commit()
		if err != nil {
			return false, err
		}
		if txn.Succeeded {
			return true, nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return false, fmt.Errorf("key %s kept changing", key)
}

// rewrite decodes a stored value, checks it is the target and sets the times.
func rewrite(codec *protobuf.Serializer, val []byte, t Target) ([]byte, bool, error) {
	if bytes.HasPrefix(val, []byte("k8s:enc:")) {
		return nil, false, errors.New("etcd value is encrypted at rest; aging needs a lab cluster without encryption")
	}
	if bytes.HasPrefix(val, pbMagic) {
		var unk runtime.Unknown
		if err := unk.Unmarshal(val[len(pbMagic):]); err != nil {
			return nil, false, err
		}
		gv, _ := schema.ParseGroupVersion(unk.APIVersion)
		if gv.Group != t.Group || unk.Kind != t.Kind {
			return nil, false, nil
		}
		obj, gvk, err := codec.Decode(val, nil, nil)
		if err != nil {
			return nil, false, err
		}
		acc, err := meta.Accessor(obj)
		if err != nil {
			return nil, false, err
		}
		if acc.GetNamespace() != t.NS || acc.GetName() != t.Name {
			return nil, false, nil
		}
		acc.SetCreationTimestamp(metav1.NewTime(t.Created))
		acc.SetManagedFields(retime(acc.GetManagedFields(), t))
		obj.GetObjectKind().SetGroupVersionKind(*gvk)
		var buf bytes.Buffer
		if err := codec.Encode(obj, &buf); err != nil {
			return nil, false, err
		}
		return buf.Bytes(), true, nil
	}
	dec := json.NewDecoder(bytes.NewReader(val))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, false, fmt.Errorf("unknown storage format: %w", err)
	}
	av, _ := m["apiVersion"].(string)
	gv, _ := schema.ParseGroupVersion(av)
	md, _ := m["metadata"].(map[string]any)
	if gv.Group != t.Group || m["kind"] != t.Kind || md == nil || md["name"] != t.Name || str(md["namespace"]) != t.NS {
		return nil, false, nil
	}
	md["creationTimestamp"] = t.Created.UTC().Format(time.RFC3339)
	if raw, ok := md["managedFields"].([]any); ok {
		b, _ := json.Marshal(raw)
		var mf []metav1.ManagedFieldsEntry
		if err := json.Unmarshal(b, &mf); err == nil {
			mf = retime(mf, t)
			b, _ = json.Marshal(mf)
			var back []any
			_ = json.Unmarshal(b, &back)
			md["managedFields"] = back
		}
	}
	out, err := json.Marshal(m)
	return out, err == nil, err
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// retime gives the oldest non-status entry the creation time and later entries the change time
// (one minute after creation when there is no planned change), so the creator stays unambiguous.
// A lone entry records both the creation and its manager's last write, so it takes the change
// time when there is one (`kubectl create` followed by nothing but status updates).
func retime(mf []metav1.ManagedFieldsEntry, t Target) []metav1.ManagedFieldsEntry {
	idx := []int{}
	for i, e := range mf {
		if e.Subresource == "" && e.Time != nil {
			idx = append(idx, i)
		}
	}
	sort.SliceStable(idx, func(a, b int) bool {
		ea, eb := mf[idx[a]], mf[idx[b]]
		if ca, cb := ea.Manager == t.Creator, eb.Manager == t.Creator; ca != cb {
			return ca
		}
		return ea.Time.Before(eb.Time)
	})
	later := t.Changed
	if later.IsZero() {
		later = t.Created.Add(time.Minute)
	}
	for n, i := range idx {
		tm := later
		if n == 0 && (len(idx) > 1 || t.Changed.IsZero()) {
			tm = t.Created
		}
		mt := metav1.NewTime(tm)
		mf[i].Time = &mt
	}
	return mf
}

// Verify reads every planned object back through the API and returns the ones whose
// creationTimestamp is not the planned one. The API server watch cache can lag a moment behind
// etcd, so mismatches are retried for a few seconds.
func Verify(ctx context.Context, dyn dynamic.Interface, p *scenario.Plan) ([]string, error) {
	var want []Expect
	for _, o := range p.Objects {
		if o.Resource == "customresourcedefinitions" {
			continue
		}
		ns := ""
		if o.Namespaced {
			ns = o.Obj.GetNamespace()
		}
		want = append(want, Expect{ID: o.ID(), Resource: schema.GroupVersionResource{Group: o.Group, Version: o.Version,
			Resource: o.Resource}, NS: ns, Name: o.Obj.GetName(), Created: o.Created})
	}
	_, bad := Check(ctx, dyn, want, 15*time.Second)
	return bad, nil
}

// Package seed creates the planned objects in a cluster with the field managers of the tools they
// simulate (Helm, Argo CD, Flux, kubectl, an operator) and waits for the workloads.
package seed

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/kuberito/kuberito/internal/scenario"
)

// RESTConfig builds a client config for one context of the lab kubeconfig.
func RESTConfig(kubeconfig, context string) (*rest.Config, error) {
	cc := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		&clientcmd.ClientConfigLoadingRules{ExplicitPath: kubeconfig},
		&clientcmd.ConfigOverrides{CurrentContext: context})
	cfg, err := cc.ClientConfig()
	if err != nil {
		return nil, err
	}
	cfg.QPS, cfg.Burst = 50, 100
	cfg.WarningHandler = rest.NoWarnings{}
	return cfg, nil
}

func gvr(o *scenario.Object) schema.GroupVersionResource {
	return schema.GroupVersionResource{Group: o.Group, Version: o.Version, Resource: o.Resource}
}

func client(dyn dynamic.Interface, o *scenario.Object) dynamic.ResourceInterface {
	r := dyn.Resource(gvr(o))
	if o.Namespaced {
		return r.Namespace(o.Obj.GetNamespace())
	}
	return r
}

// Apply creates every object of the plan in phase order. Re-running is safe.
func Apply(ctx context.Context, dyn dynamic.Interface, p *scenario.Plan, log func(string, ...any)) error {
	uids := map[string]*unstructured.Unstructured{}
	phase := -1
	for i := range p.Objects {
		o := &p.Objects[i]
		if o.Phase != phase {
			if phase == 0 {
				if err := waitCRDs(ctx, dyn, p); err != nil {
					return err
				}
			}
			phase = o.Phase
		}
		if o.OwnerOf != "" {
			owner, ok := uids[o.OwnerOf]
			if !ok {
				return fmt.Errorf("%s: owner %s not created", o.ID(), o.OwnerOf)
			}
			yes := true
			o.Obj.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: owner.GetAPIVersion(), Kind: owner.GetKind(),
				Name: owner.GetName(), UID: owner.GetUID(), Controller: &yes, BlockOwnerDeletion: &yes}})
		}
		got, err := applyOne(ctx, dyn, o)
		if err != nil {
			return fmt.Errorf("%s: %w", o.ID(), err)
		}
		uids[o.ID()] = got
		if o.ChangeManager != "" {
			patch := []byte(`{"metadata":{"annotations":{"` + scenario.AnnRevision + `":"2"}}}`)
			if _, err := client(dyn, o).Patch(ctx, o.Obj.GetName(), types.MergePatchType, patch,
				metav1.PatchOptions{FieldManager: o.ChangeManager}); err != nil {
				return fmt.Errorf("%s change: %w", o.ID(), err)
			}
		}
	}
	log("seeded %d objects", len(p.Objects))
	return nil
}

func applyOne(ctx context.Context, dyn dynamic.Interface, o *scenario.Object) (*unstructured.Unstructured, error) {
	c := client(dyn, o)
	if o.Create {
		got, err := c.Create(ctx, o.Obj, metav1.CreateOptions{FieldManager: o.FieldManager})
		if !apierrors.IsAlreadyExists(err) {
			return got, err
		}
		// Re-run: patch like `kubectl apply` would, same manager, so scenario changes land.
		// A bare Pod's spec is immutable: it is left as it is.
		if o.Obj.GetKind() == "Pod" {
			return c.Get(ctx, o.Obj.GetName(), metav1.GetOptions{})
		}
		body, err := json.Marshal(o.Obj.Object)
		if err != nil {
			return nil, err
		}
		return c.Patch(ctx, o.Obj.GetName(), types.MergePatchType, body,
			metav1.PatchOptions{FieldManager: o.FieldManager})
	}
	return c.Apply(ctx, o.Obj.GetName(), o.Obj, metav1.ApplyOptions{FieldManager: o.FieldManager, Force: true})
}

// waitCRDs blocks until every planned CRD is Established.
func waitCRDs(ctx context.Context, dyn dynamic.Interface, p *scenario.Plan) error {
	crd := schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}
	deadline := time.Now().Add(time.Minute)
	for _, o := range p.Objects {
		if o.Resource != "customresourcedefinitions" {
			continue
		}
		for {
			u, err := dyn.Resource(crd).Get(ctx, o.Obj.GetName(), metav1.GetOptions{})
			if err == nil && established(u) {
				break
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("CRD %s not established", o.Obj.GetName())
			}
			time.Sleep(500 * time.Millisecond)
		}
	}
	return nil
}

func established(u *unstructured.Unstructured) bool {
	conds, _, _ := unstructured.NestedSlice(u.Object, "status", "conditions")
	for _, c := range conds {
		m, _ := c.(map[string]any)
		if m["type"] == "Established" && m["status"] == "True" {
			return true
		}
	}
	return false
}

// WaitReady waits until the scenario workloads report their replicas ready. It returns the
// workloads still not ready at the deadline (not an error: aging works on pending pods too).
func WaitReady(ctx context.Context, dyn dynamic.Interface, scenarioName string, timeout time.Duration) ([]string, error) {
	kinds := []schema.GroupVersionResource{
		{Group: "apps", Version: "v1", Resource: "deployments"},
		{Group: "apps", Version: "v1", Resource: "statefulsets"},
		{Version: "v1", Resource: "replicationcontrollers"},
	}
	sel := metav1.ListOptions{LabelSelector: scenario.LabelScenario + "=" + scenarioName}
	deadline := time.Now().Add(timeout)
	for {
		var pending []string
		for _, k := range kinds {
			l, err := dyn.Resource(k).List(ctx, sel)
			if err != nil {
				return nil, err
			}
			for _, u := range l.Items {
				want, _, _ := unstructured.NestedInt64(u.Object, "spec", "replicas")
				ready, _, _ := unstructured.NestedInt64(u.Object, "status", "readyReplicas")
				if ready < want {
					pending = append(pending, u.GetKind()+"/"+u.GetNamespace()+"/"+u.GetName())
				}
			}
		}
		if len(pending) == 0 || time.Now().After(deadline) {
			return pending, nil
		}
		time.Sleep(3 * time.Second)
	}
}

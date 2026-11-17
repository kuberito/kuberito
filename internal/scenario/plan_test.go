package scenario

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var seedTime = time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)

func build(t *testing.T, side, profile string) *Plan {
	t.Helper()
	s, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Build(side, profile, seedTime)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDefaultScenarioPlansBothSides(t *testing.T) {
	for _, side := range []string{Source, Target} {
		for profile := range Profiles {
			p := build(t, side, profile)
			ids := map[string]bool{}
			for _, o := range p.Objects {
				if ids[o.ID()] {
					t.Errorf("%s/%s: duplicate object %s", side, profile, o.ID())
				}
				ids[o.ID()] = true
				if !o.Created.Before(seedTime) && o.Resource != "customresourcedefinitions" {
					t.Errorf("%s: created %v is not in the past", o.ID(), o.Created)
				}
				if !o.Changed.IsZero() && !o.Changed.After(o.Created) {
					t.Errorf("%s: changed %v not after created %v", o.ID(), o.Changed, o.Created)
				}
			}
			for _, o := range p.Objects {
				if o.OwnerOf != "" && !ids[o.OwnerOf] {
					t.Errorf("%s: owner %s not planned", o.ID(), o.OwnerOf)
				}
			}
		}
	}
}

func TestPhasesOrderOwnersFirst(t *testing.T) {
	p := build(t, Source, "mini")
	pos := map[string]int{}
	for i, o := range p.Objects {
		pos[o.ID()] = i
	}
	for i, o := range p.Objects {
		if o.OwnerOf != "" && pos[o.OwnerOf] > i {
			t.Errorf("%s planned before its owner %s", o.ID(), o.OwnerOf)
		}
	}
}

func TestFlavors(t *testing.T) {
	src, dst := build(t, Source, "mini"), build(t, Target, "mini")
	has := func(p *Plan, id string) bool {
		for _, o := range p.Objects {
			if o.ID() == id {
				return true
			}
		}
		return false
	}
	for _, id := range []string{
		"apps.openshift.io/DeploymentConfig/legacy-portal/portal",
		"core/ReplicationController/legacy-portal/portal-8",
		"route.openshift.io/Route/auth/sso",
		"networking.k8s.io/Ingress/payments/api",
	} {
		if !has(src, id) {
			t.Errorf("source misses %s", id)
		}
	}
	for _, id := range []string{
		"gateway.networking.k8s.io/HTTPRoute/payments/api",
		"gateway.networking.k8s.io/HTTPRoute/auth/sso",
		"gateway.networking.k8s.io/Gateway/gateway/public",
		"apps/Deployment/payments/fraud",
	} {
		if !has(dst, id) {
			t.Errorf("target misses %s", id)
		}
	}
	for _, o := range dst.Objects {
		if o.Group == "apps.openshift.io" || o.Group == "route.openshift.io" {
			t.Errorf("target has OpenShift object %s", o.ID())
		}
	}
}

func TestKubectlObjectsCarryLastApplied(t *testing.T) {
	p := build(t, Source, "mini")
	found := false
	for _, o := range p.Objects {
		if o.Manager == "kubectl" && o.Obj.GetKind() == "Secret" && o.Obj.Object["type"] == "Opaque" {
			la := o.Obj.GetAnnotations()["kubectl.kubernetes.io/last-applied-configuration"]
			if !strings.Contains(la, `"data"`) {
				t.Errorf("%s: last-applied without data, kubestrata's sanitization would not be exercised", o.ID())
			}
			found = true
		}
	}
	if !found {
		t.Fatal("no kubectl-managed Secret in the source scenario")
	}
}

func TestDeterministicPlan(t *testing.T) {
	a, _ := json.Marshal(build(t, Source, "full").Objects)
	b, _ := json.Marshal(build(t, Source, "full").Objects)
	if string(a) != string(b) {
		t.Fatal("same seed time produced different plans")
	}
}

func TestProfilesAddFillers(t *testing.T) {
	mini, full := build(t, Source, "mini"), build(t, Source, "full")
	if len(full.Objects) <= len(mini.Objects) {
		t.Fatalf("full (%d) not larger than mini (%d)", len(full.Objects), len(mini.Objects))
	}
}

func TestValidation(t *testing.T) {
	s, _ := Load("")
	s.Apps = append(s.Apps, s.Apps[0])
	if err := s.validate(); err == nil {
		t.Fatal("duplicate app accepted")
	}
}

func TestOperatorOwnsItsObjects(t *testing.T) {
	p := build(t, Source, "mini")
	cr := "db.kuberito.io/DatabaseCluster/data/postgres"
	n := 0
	for _, o := range p.Objects {
		if o.App != "postgres" || o.Obj.GetNamespace() != "data" {
			continue
		}
		if o.ID() == cr {
			if o.Manager != "argocd" || o.OwnerOf != "" {
				t.Errorf("custom resource: manager %s owner %q", o.Manager, o.OwnerOf)
			}
			continue
		}
		if o.OwnerOf != cr {
			t.Errorf("%s not owned by the custom resource", o.ID())
		}
		n++
	}
	if n == 0 {
		t.Fatal("no operator-created objects")
	}
}

package scenario

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// Images used by the lab: multi-arch, small, from registry.k8s.io.
const (
	ImageAgnhost      = "registry.k8s.io/e2e-test-images/agnhost:2.57"
	ImageAgnhostDrift = "registry.k8s.io/e2e-test-images/agnhost:2.56"
	ImagePause        = "registry.k8s.io/pause:3.10.1"
)

// Labels and annotations the lab owns.
const (
	LabelScenario = "kuberito.io/scenario"
	LabelApp      = "kuberito.io/app"
	AnnRevision   = "kuberito.io/revision"
	demoSecret    = "kuberito-demo-not-a-secret"
)

// Profiles add deterministic filler apps per team namespace on top of the declared ones.
var Profiles = map[string]int{"mini": 2, "full": 10}

// Object is one planned API object.
type Object struct {
	Obj        *unstructured.Unstructured
	Group      string
	Version    string
	Resource   string
	Namespaced bool
	// FieldManager creates the object; Create=true uses POST (operation Update, like kubectl
	// client-side apply), otherwise server-side apply.
	FieldManager string
	Create       bool
	// ChangeManager, when set, patches the object once more so it has a later change.
	ChangeManager string
	// OwnerOf names a planned object (group/Kind/ns/name) whose UID becomes the controller owner.
	OwnerOf string
	App     string
	// Manager is the simulated delivery tool: helm, argocd, flux, kubectl, operator or platform.
	Manager string
	Created time.Time
	Changed time.Time
	Wave    string
	Phase   int
}

// ID is the identity used by kubestrata: group/Kind/ns/name (core group "core", "_" for cluster-scoped).
func (o *Object) ID() string {
	return ObjectID(o.Group, o.Obj.GetKind(), o.Obj.GetNamespace(), o.Obj.GetName())
}

// ObjectID builds group/Kind/ns/name.
func ObjectID(group, kind, ns, name string) string {
	if group == "" {
		group = "core"
	}
	if ns == "" {
		ns = "_"
	}
	return group + "/" + kind + "/" + ns + "/" + name
}

// AppTimes drive the ages of objects the controllers create (ReplicaSets, Pods, PVCs).
type AppTimes struct {
	Created time.Time
	Rollout time.Time
}

// Plan is everything seeded into one side.
type Plan struct {
	Side       string
	Flavor     string
	Scenario   string
	SeedTime   time.Time
	Objects    []Object
	Apps       map[string]AppTimes // key: namespace/app
	Namespaces map[string]time.Time
}

// Build plans one side of the scenario at seed time `now` with the given profile.
func (s *Scenario) Build(side, profile string, now time.Time) (*Plan, error) {
	extra, ok := Profiles[profile]
	if !ok {
		return nil, fmt.Errorf("unknown profile %q (mini, full)", profile)
	}
	flavor := s.Clusters[side].Flavor
	if flavor == "" {
		flavor = "kubernetes"
	}
	p := &Plan{Side: side, Flavor: flavor, Scenario: s.Name, SeedTime: now.UTC().Truncate(time.Second),
		Apps: map[string]AppTimes{}, Namespaces: map[string]time.Time{}}
	b := &builder{s: s, p: p}
	b.platform()
	apps := append(append([]App{}, s.Apps...), s.fillers(extra)...)
	for _, a := range apps {
		sd := a.Source
		if side == Target {
			sd = a.Target
		}
		if sd == nil {
			continue
		}
		b.app(a, *sd)
	}
	b.namespaces()
	sort.SliceStable(p.Objects, func(i, j int) bool { return p.Objects[i].Phase < p.Objects[j].Phase })
	return p, nil
}

// fillers are deterministic extra apps that make the radial view look like a real cluster.
func (s *Scenario) fillers(perNS int) []App {
	if perNS == 0 {
		return nil
	}
	type nsInfo struct{ migrated, total, minT, maxT int }
	info := map[string]*nsInfo{}
	for _, a := range s.Apps {
		in := info[a.Namespace]
		if in == nil {
			in = &nsInfo{minT: 1 << 30}
			info[a.Namespace] = in
		}
		if a.Source == nil {
			continue
		}
		in.total++
		if a.Target != nil {
			in.migrated++
			in.minT, in.maxT = min(in.minT, a.Target.Created), max(in.maxT, a.Target.Created)
		}
	}
	managers := []string{"argocd", "helm", "kubectl", "flux"}
	var out []App
	for _, t := range s.Teams {
		for _, ns := range t.Namespaces {
			in := info[ns]
			for i := 1; i <= perNS; i++ {
				name := fmt.Sprintf("svc-%02d", i)
				key := s.Name + "/" + ns + "/" + name
				one := 1
				a := App{Name: name, Namespace: ns, Kind: "Deployment", Manager: managers[(i-1)%len(managers)],
					Replicas: &one, Image: "pause", ConfigMaps: 1}
				if i%2 == 0 {
					a.Expose = "service"
				}
				created := 30 + int(h(key+"c")%1000)
				a.Source = &Side{Created: created}
				if h(key+"x")%3 == 0 {
					a.Source.Changed = created / 3
				}
				if in != nil && in.total > 0 && in.migrated > 0 && float64(h(key+"m")%100)/100 < float64(in.migrated)/float64(in.total) {
					span := max(1, in.maxT-in.minT)
					a.Target = &Side{Created: in.minT + int(h(key+"t")%uint32(span)), Manager: "argocd"}
				}
				out = append(out, a)
			}
		}
	}
	return out
}

func h(s string) uint32 {
	f := fnv.New32a()
	f.Write([]byte(s))
	return f.Sum32()
}

type builder struct {
	s *Scenario
	p *Plan
}

func (b *builder) at(days int, key string) time.Time {
	return b.p.SeedTime.Add(-time.Duration(days)*24*time.Hour - time.Duration(h(key)%20)*time.Hour).Truncate(time.Second)
}

func (b *builder) add(o Object) {
	if o.Manager == "" {
		o.Manager = "platform"
	}
	b.p.Objects = append(b.p.Objects, o)
}

func obj(apiVersion, kind, ns, name string, labels map[string]string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{}}
	u.SetAPIVersion(apiVersion)
	u.SetKind(kind)
	u.SetName(name)
	if ns != "" {
		u.SetNamespace(ns)
	}
	if len(labels) > 0 {
		u.SetLabels(labels)
	}
	return u
}

// platform adds CRDs, storage classes and gateway objects of the flavor.
func (b *builder) platform() {
	days := 1200
	if b.p.Side == Target {
		days = 160
	}
	t := b.at(days, "platform")
	lab := map[string]string{LabelScenario: b.s.Name}
	crdFiles := []string{"kuberito.yaml"}
	switch b.p.Flavor {
	case "openshift":
		crdFiles = append(crdFiles, "openshift.yaml")
	case "eks":
		crdFiles = append(crdFiles, "gateway.yaml")
	}
	for _, f := range crdFiles {
		for _, u := range mustCRDs(f) {
			b.add(Object{Obj: u, Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions",
				FieldManager: "kuberito", Created: t, Phase: 0})
		}
	}
	sc := func(name, provisioner string) {
		u := obj("storage.k8s.io/v1", "StorageClass", "", name, lab)
		u.Object["provisioner"] = provisioner
		u.Object["reclaimPolicy"] = "Delete"
		u.Object["volumeBindingMode"] = "WaitForFirstConsumer"
		b.add(Object{Obj: u, Group: "storage.k8s.io", Version: "v1", Resource: "storageclasses",
			FieldManager: "kuberito", Created: t, Phase: 0})
	}
	switch b.p.Flavor {
	case "openshift":
		sc("thin-csi", "rancher.io/local-path")
		sc("legacy-ebs", "kubernetes.io/aws-ebs")
	case "eks":
		sc("gp3", "rancher.io/local-path")
		gc := obj("gateway.networking.k8s.io/v1", "GatewayClass", "", "aws-alb", lab)
		gc.Object["spec"] = map[string]any{"controllerName": "gateway.k8s.aws/alb"}
		b.add(Object{Obj: gc, Group: "gateway.networking.k8s.io", Version: "v1", Resource: "gatewayclasses",
			FieldManager: "argocd-controller", Created: t, Phase: 2})
		ns := obj("v1", "Namespace", "", "gateway", map[string]string{LabelScenario: b.s.Name, "team": "team-platform"})
		b.add(Object{Obj: ns, Version: "v1", Resource: "namespaces", FieldManager: "argocd-controller", Created: t, Phase: 1})
		gw := obj("gateway.networking.k8s.io/v1", "Gateway", "gateway", "public", lab)
		gw.Object["spec"] = map[string]any{"gatewayClassName": "aws-alb", "listeners": []any{
			map[string]any{"name": "https", "protocol": "HTTPS", "port": int64(443), "hostname": "*.target.kuberito.test"}}}
		b.add(Object{Obj: gw, Group: "gateway.networking.k8s.io", Version: "v1", Resource: "gateways", Namespaced: true,
			FieldManager: "argocd-controller", Created: t, Phase: 3})
	}
}

func (b *builder) storageClass() string {
	switch b.p.Flavor {
	case "openshift":
		return "thin-csi"
	case "eks":
		return "gp3"
	}
	return "standard"
}

// namespaces adds one Namespace per team namespace used on this side, older than its apps.
func (b *builder) namespaces() {
	names := make([]string, 0, len(b.p.Namespaces))
	for ns := range b.p.Namespaces {
		names = append(names, ns)
	}
	sort.Strings(names)
	for _, ns := range names {
		oldest := b.p.Namespaces[ns]
		team := b.s.TeamOf(ns)
		u := obj("v1", "Namespace", "", ns, map[string]string{LabelScenario: b.s.Name, "team": team})
		if b.p.Flavor == "openshift" {
			u.SetAnnotations(map[string]string{"openshift.io/requester": team + "-lead",
				"openshift.io/display-name": strings.ToUpper(ns[:1]) + ns[1:]})
		}
		created := oldest.Add(-10 * 24 * time.Hour)
		b.p.Namespaces[ns] = created
		b.add(Object{Obj: u, Version: "v1", Resource: "namespaces", FieldManager: "kuberito", Created: created, Phase: 1})
	}
}

type mgrSpec struct{ field, change string }

var managerSpecs = map[string]mgrSpec{
	"helm":     {"helm", "helm"},
	"argocd":   {"argocd-controller", "argocd-controller"},
	"flux":     {"kustomize-controller", "kustomize-controller"},
	"kubectl":  {"kubectl-client-side-apply", "kubectl-edit"},
	"operator": {"kuberito-operator", "kuberito-operator"},
}

// app plans every object of one app on this side.
func (b *builder) app(a App, sd Side) {
	ns, team := a.Namespace, b.s.TeamOf(a.Namespace)
	mgr := a.Manager
	if sd.Manager != "" {
		mgr = sd.Manager
	}
	expose := a.Expose
	if sd.Expose != "" {
		expose = sd.Expose
	}
	if b.p.Flavor != "openshift" && expose == "route" {
		expose = "httproute"
	}
	key := b.p.Side + "/" + ns + "/" + a.Name
	created := b.at(sd.Created, key)
	var changed time.Time
	if sd.Changed > 0 && sd.Changed < sd.Created {
		changed = b.at(sd.Changed, key+"/changed")
	}
	rollout := created
	if !changed.IsZero() {
		rollout = changed
	}
	b.p.Apps[ns+"/"+a.Name] = AppTimes{Created: created, Rollout: rollout}
	if cur, ok := b.p.Namespaces[ns]; !ok || created.Before(cur) {
		b.p.Namespaces[ns] = created
	}
	ms := managerSpecs[mgr]
	wave := string(sd.Wave)
	replicas := 1
	if a.Replicas != nil {
		replicas = *a.Replicas
	}
	if sd.Drift == "replicas" {
		replicas++
	}
	image := ImagePause
	if a.Image == "agnhost" {
		image = ImageAgnhost
		if b.p.Side == Source && sd.Drift == "" && a.Target != nil && a.Target.Drift == "image" {
			image = ImageAgnhostDrift
		}
	}

	labels := func() map[string]string {
		l := map[string]string{LabelScenario: b.s.Name, LabelApp: a.Name, "app.kubernetes.io/name": a.Name,
			"app.kubernetes.io/part-of": team}
		switch mgr {
		case "helm":
			l["app.kubernetes.io/managed-by"] = "Helm"
			l["app.kubernetes.io/instance"] = a.Name
			l["helm.sh/chart"] = a.Name + "-1.0.0"
		case "argocd":
			l["app.kubernetes.io/instance"] = a.Name
		case "flux":
			l["kustomize.toolkit.fluxcd.io/name"] = ns + "-apps"
			l["kustomize.toolkit.fluxcd.io/namespace"] = "flux-system"
		}
		return l
	}
	finish := func(u *unstructured.Unstructured, group string) {
		ann := u.GetAnnotations()
		if ann == nil {
			ann = map[string]string{}
		}
		switch mgr {
		case "helm":
			ann["meta.helm.sh/release-name"] = a.Name
			ann["meta.helm.sh/release-namespace"] = ns
		case "argocd":
			ann["argocd.argoproj.io/tracking-id"] = a.Name + ":" + group + "/" + u.GetKind() + ":" + ns + "/" + u.GetName()
		case "kubectl":
			// What kubectl apply records: the whole manifest, data included. kubestrata must drop it.
			raw, _ := json.Marshal(u.Object)
			ann["kubectl.kubernetes.io/last-applied-configuration"] = string(raw)
		}
		if len(ann) > 0 {
			u.SetAnnotations(ann)
		}
	}
	// An operator owns everything it creates; GitOps applies only the custom resource.
	owner := ""
	if mgr == "operator" {
		owner = ObjectID("db.kuberito.io", "DatabaseCluster", ns, a.Name)
		cr := obj("db.kuberito.io/v1", "DatabaseCluster", ns, a.Name, map[string]string{LabelScenario: b.s.Name,
			LabelApp: a.Name, "app.kubernetes.io/instance": a.Name, "app.kubernetes.io/part-of": team})
		cr.SetAnnotations(map[string]string{"argocd.argoproj.io/tracking-id": a.Name + ":db.kuberito.io/DatabaseCluster:" + ns + "/" + a.Name})
		cr.Object["spec"] = map[string]any{"engine": "postgres", "instances": int64(replicas)}
		b.add(Object{Obj: cr, Group: "db.kuberito.io", Version: "v1", Resource: "databaseclusters", Namespaced: true,
			FieldManager: "argocd-controller", App: a.Name, Manager: "argocd", Created: created, Wave: wave, Phase: 2})
	}
	put := func(u *unstructured.Unstructured, group, version, resource string, phase int, extra func(*Object)) {
		finish(u, group)
		o := Object{Obj: u, Group: group, Version: version, Resource: resource, Namespaced: true,
			FieldManager: ms.field, Create: mgr == "kubectl", App: a.Name, Manager: mgr, Created: created,
			Wave: wave, Phase: phase, OwnerOf: owner}
		if extra != nil {
			extra(&o)
		}
		b.add(o)
	}

	sa := obj("v1", "ServiceAccount", ns, a.Name, labels())
	if b.p.Flavor == "eks" {
		sa.SetAnnotations(map[string]string{"eks.amazonaws.com/role-arn": "arn:aws:iam::000000000000:role/kuberito-" + a.Name})
	}
	put(sa, "", "v1", "serviceaccounts", 3, nil)

	var cms, secs []string
	for i := 1; i <= a.ConfigMaps; i++ {
		name := a.Name + "-config"
		if i > 1 {
			name = fmt.Sprintf("%s-config-%d", a.Name, i)
		}
		cm := obj("v1", "ConfigMap", ns, name, labels())
		cm.Object["data"] = map[string]any{"app": a.Name, "mode": "demo", "revision": wave}
		put(cm, "", "v1", "configmaps", 3, nil)
		cms = append(cms, name)
	}
	secret := func(name, typ string, data map[string]string, ann map[string]string, lab map[string]string) {
		if lab == nil {
			lab = labels()
		}
		s := obj("v1", "Secret", ns, name, lab)
		s.Object["type"] = typ
		enc := map[string]any{}
		for k, v := range data {
			enc[k] = base64.StdEncoding.EncodeToString([]byte(v))
		}
		if len(enc) > 0 {
			s.Object["data"] = enc
		}
		if ann != nil {
			s.SetAnnotations(ann)
		}
		put(s, "", "v1", "secrets", 3, nil)
	}
	for i := 1; i <= a.Secrets; i++ {
		name := a.Name + "-secret"
		if i > 1 {
			name = fmt.Sprintf("%s-secret-%d", a.Name, i)
		}
		secret(name, "Opaque", map[string]string{"password": demoSecret, "username": a.Name}, nil, nil)
		secs = append(secs, name)
	}
	if a.LegacyToken {
		secret(a.Name+"-token", "kubernetes.io/service-account-token", nil,
			map[string]string{"kubernetes.io/service-account.name": a.Name}, nil)
	}
	if expose == "ingress" {
		secret(a.Name+"-tls", "kubernetes.io/tls", map[string]string{"tls.crt": "kuberito-demo-cert", "tls.key": demoSecret}, nil, nil)
	}
	if mgr == "helm" {
		rev := 1 + (sd.Created-sd.Changed)/60
		if sd.Changed == 0 {
			rev = 1
		}
		rev = min(rev, 9)
		for r := max(1, rev-1); r <= rev; r++ {
			status := "superseded"
			if r == rev {
				status = "deployed"
			}
			secret(fmt.Sprintf("sh.helm.release.v1.%s.v%d", a.Name, r), "helm.sh/release.v1",
				map[string]string{"release": "kuberito-demo-release"}, nil,
				map[string]string{"owner": "helm", "name": a.Name, "status": status, "version": fmt.Sprint(r),
					LabelScenario: b.s.Name, LabelApp: a.Name})
		}
	}

	podLabels := map[string]string{LabelScenario: b.s.Name, LabelApp: a.Name, "app": a.Name}
	container := map[string]any{"name": a.Name, "image": image,
		"resources": map[string]any{"requests": map[string]any{"cpu": "5m", "memory": "8Mi"},
			"limits": map[string]any{"memory": "64Mi"}}}
	if image != ImagePause {
		container["args"] = []any{"netexec", "--http-port=8080"}
		container["ports"] = []any{map[string]any{"containerPort": int64(8080)}}
		container["resources"] = map[string]any{"requests": map[string]any{"cpu": "10m", "memory": "16Mi"},
			"limits": map[string]any{"memory": "64Mi"}}
	}
	var envFrom []any
	for _, c := range cms {
		envFrom = append(envFrom, map[string]any{"configMapRef": map[string]any{"name": c}})
	}
	for _, s := range secs {
		envFrom = append(envFrom, map[string]any{"secretRef": map[string]any{"name": s}})
	}
	if len(envFrom) > 0 {
		container["envFrom"] = envFrom
	}
	podSpec := map[string]any{"serviceAccountName": a.Name, "terminationGracePeriodSeconds": int64(1),
		"containers": []any{container}}
	if a.Storage != "" && a.Kind == "Deployment" {
		pvc := obj("v1", "PersistentVolumeClaim", ns, a.Name+"-data", labels())
		pvc.Object["spec"] = map[string]any{"storageClassName": b.storageClass(), "accessModes": []any{"ReadWriteOnce"},
			"resources": map[string]any{"requests": map[string]any{"storage": a.Storage}}}
		put(pvc, "", "v1", "persistentvolumeclaims", 3, nil)
		container["volumeMounts"] = []any{map[string]any{"name": "data", "mountPath": "/data"}}
		podSpec["volumes"] = []any{map[string]any{"name": "data", "persistentVolumeClaim": map[string]any{"claimName": a.Name + "-data"}}}
	}
	template := map[string]any{"metadata": map[string]any{"labels": toAny(podLabels)}, "spec": podSpec}
	withChange := func(o *Object) {
		o.OwnerOf = owner
		if !changed.IsZero() {
			o.ChangeManager = ms.change
			o.Changed = changed
		}
	}

	switch a.Kind {
	case "Deployment":
		d := obj("apps/v1", "Deployment", ns, a.Name, labels())
		d.Object["spec"] = map[string]any{"replicas": int64(replicas),
			"selector": map[string]any{"matchLabels": map[string]any{"app": a.Name}}, "template": template}
		put(d, "apps", "v1", "deployments", 4, withChange)
	case "StatefulSet":
		if a.Storage != "" {
			container["volumeMounts"] = []any{map[string]any{"name": "data", "mountPath": "/data"}}
		}
		st := obj("apps/v1", "StatefulSet", ns, a.Name, labels())
		spec := map[string]any{"replicas": int64(replicas), "serviceName": a.Name,
			"selector": map[string]any{"matchLabels": map[string]any{"app": a.Name}}, "template": template}
		if a.Storage != "" {
			spec["volumeClaimTemplates"] = []any{map[string]any{
				"metadata": map[string]any{"name": "data", "labels": toAny(podLabels)},
				"spec": map[string]any{"storageClassName": b.storageClass(), "accessModes": []any{"ReadWriteOnce"},
					"resources": map[string]any{"requests": map[string]any{"storage": a.Storage}}}}}
		}
		st.Object["spec"] = spec
		put(st, "apps", "v1", "statefulsets", 4, withChange)
		if expose == "" {
			expose = "headless"
		}
	case "CronJob":
		// Aging moves creationTimestamp into the past, so the CronJob controller runs the missed
		// schedule right away. The job must finish: agnhost prints its help and exits 0.
		container["image"] = ImageAgnhost
		container["args"] = []any{"--help"}
		delete(container, "ports")
		podSpec["restartPolicy"] = "Never"
		cj := obj("batch/v1", "CronJob", ns, a.Name, labels())
		cj.Object["spec"] = map[string]any{"schedule": "0 3 * * *", "successfulJobsHistoryLimit": int64(1),
			"failedJobsHistoryLimit": int64(1), "jobTemplate": map[string]any{
				"spec": map[string]any{"backoffLimit": int64(0), "template": template}}}
		put(cj, "batch", "v1", "cronjobs", 4, withChange)
	case "Pod":
		p := obj("v1", "Pod", ns, a.Name, merge(labels(), podLabels))
		p.Object["spec"] = podSpec
		put(p, "", "v1", "pods", 4, nil)
	case "DeploymentConfig":
		is := obj("image.openshift.io/v1", "ImageStream", ns, a.Name, labels())
		is.Object["spec"] = map[string]any{"lookupPolicy": map[string]any{"local": false}}
		put(is, "image.openshift.io", "v1", "imagestreams", 3, nil)
		dcLabels := merge(podLabels, map[string]string{"deploymentconfig": a.Name})
		dcTemplate := map[string]any{"metadata": map[string]any{"labels": toAny(dcLabels)}, "spec": podSpec}
		dc := obj("apps.openshift.io/v1", "DeploymentConfig", ns, a.Name, labels())
		dc.Object["spec"] = map[string]any{"replicas": int64(replicas), "selector": map[string]any{"deploymentconfig": a.Name},
			"strategy": map[string]any{"type": "Rolling"},
			"triggers": []any{map[string]any{"type": "ConfigChange"}, map[string]any{"type": "ImageChange"}},
			"template": dcTemplate}
		put(dc, "apps.openshift.io", "v1", "deploymentconfigs", 4, withChange)
		// What the OpenShift deployer would create: one ReplicationController per rollout.
		rev := 1 + (sd.Created-sd.Changed)/100
		if sd.Changed == 0 {
			rev = 1
		}
		rc := obj("v1", "ReplicationController", ns, fmt.Sprintf("%s-%d", a.Name, rev),
			merge(podLabels, map[string]string{"openshift.io/deployment-config.name": a.Name}))
		rc.SetAnnotations(map[string]string{"openshift.io/deployment-config.name": a.Name,
			"openshift.io/deployment-config.latest-version": fmt.Sprint(rev)})
		rc.Object["spec"] = map[string]any{"replicas": int64(replicas),
			"selector": toAny(merge(dcLabels, nil)), "template": dcTemplate}
		b.add(Object{Obj: rc, Version: "v1", Resource: "replicationcontrollers", Namespaced: true,
			FieldManager: "openshift-deploymentconfig-controller", Create: true, App: a.Name, Manager: "openshift",
			Created: rollout,
			OwnerOf: ObjectID("apps.openshift.io", "DeploymentConfig", ns, a.Name), Wave: wave, Phase: 5})
	}

	selector := map[string]any{"app": a.Name}
	svc := func(headless bool) {
		s := obj("v1", "Service", ns, a.Name, labels())
		spec := map[string]any{"selector": selector,
			"ports": []any{map[string]any{"name": "http", "port": int64(80), "targetPort": int64(8080), "protocol": "TCP"}}}
		if headless {
			spec["clusterIP"] = "None"
		}
		s.Object["spec"] = spec
		put(s, "", "v1", "services", 6, nil)
	}
	host := func(prefix string) string {
		if b.p.Flavor == "openshift" {
			return fmt.Sprintf("%s-%s.apps.%s.kuberito.test", prefix, ns, b.p.Side)
		}
		return fmt.Sprintf("%s.%s.%s.kuberito.test", prefix, ns, b.p.Side)
	}
	switch expose {
	case "service":
		svc(false)
	case "headless":
		svc(true)
	case "ingress":
		svc(false)
		ing := obj("networking.k8s.io/v1", "Ingress", ns, a.Name, labels())
		ing.Object["spec"] = map[string]any{"ingressClassName": "nginx",
			"tls": []any{map[string]any{"hosts": []any{host(a.Name)}, "secretName": a.Name + "-tls"}},
			"rules": []any{map[string]any{"host": host(a.Name), "http": map[string]any{"paths": []any{
				map[string]any{"path": "/", "pathType": "Prefix", "backend": map[string]any{
					"service": map[string]any{"name": a.Name, "port": map[string]any{"number": int64(80)}}}}}}}}}
		put(ing, "networking.k8s.io", "v1", "ingresses", 6, nil)
	case "route":
		svc(false)
		rt := obj("route.openshift.io/v1", "Route", ns, a.Name, labels())
		rt.Object["spec"] = map[string]any{"host": host(a.Name),
			"to":  map[string]any{"kind": "Service", "name": a.Name, "weight": int64(100)},
			"tls": map[string]any{"termination": "edge", "insecureEdgeTerminationPolicy": "Redirect"}}
		put(rt, "route.openshift.io", "v1", "routes", 6, nil)
	case "httproute":
		svc(false)
		hr := obj("gateway.networking.k8s.io/v1", "HTTPRoute", ns, a.Name, labels())
		hr.Object["spec"] = map[string]any{
			"parentRefs": []any{map[string]any{"name": "public", "namespace": "gateway"}},
			"hostnames":  []any{host(a.Name)},
			"rules": []any{map[string]any{"backendRefs": []any{
				map[string]any{"name": a.Name, "port": int64(80)}}}}}
		put(hr, "gateway.networking.k8s.io", "v1", "httproutes", 6, nil)
	}
	if a.PDB {
		pdb := obj("policy/v1", "PodDisruptionBudget", ns, a.Name, labels())
		pdb.Object["spec"] = map[string]any{"minAvailable": int64(1), "selector": map[string]any{"matchLabels": selector}}
		put(pdb, "policy", "v1", "poddisruptionbudgets", 6, nil)
	}
	if a.HPA {
		hpa := obj("autoscaling/v2", "HorizontalPodAutoscaler", ns, a.Name, labels())
		hpa.Object["spec"] = map[string]any{"minReplicas": int64(replicas), "maxReplicas": int64(replicas + 3),
			"scaleTargetRef": map[string]any{"apiVersion": "apps/v1", "kind": a.Kind, "name": a.Name},
			"metrics": []any{map[string]any{"type": "Resource", "resource": map[string]any{"name": "cpu",
				"target": map[string]any{"type": "Utilization", "averageUtilization": int64(80)}}}}}
		put(hpa, "autoscaling", "v2", "horizontalpodautoscalers", 6, nil)
	}
}

func merge(a, b map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

func toAny(m map[string]string) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func mustCRDs(file string) []*unstructured.Unstructured {
	raw, err := CRD(file)
	if err != nil {
		panic(err)
	}
	var out []*unstructured.Unstructured
	for _, doc := range strings.Split(string(raw), "\n---\n") {
		js, err := yamlToJSON(doc)
		if err != nil {
			panic(fmt.Sprintf("crd %s: %v", file, err))
		}
		u := &unstructured.Unstructured{}
		if err := json.Unmarshal(js, &u.Object); err != nil {
			panic(fmt.Sprintf("crd %s: %v", file, err))
		}
		if u.GetKind() != "" {
			out = append(out, u)
		}
	}
	return out
}

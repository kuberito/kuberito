package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/spf13/cobra"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/discovery/cached/memory"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/restmapper"

	"github.com/leosavio/kuberito/internal/age"
	"github.com/leosavio/kuberito/internal/lab"
	"github.com/leosavio/kuberito/internal/scenario"
	"github.com/leosavio/kuberito/internal/seed"
)

// AgeOptions are the inputs of `kuberito age`.
type AgeOptions struct {
	Ref      string // <kind>/<name>
	NS       string
	Side     string
	Created  string
	Changed  string
	Children bool
	Now      time.Time // zero: time.Now()
}

// AgeSchemaVersion of the `kuberito age --format json` document, versioned apart from the truth
// files.
const AgeSchemaVersion = 1

// Roles of the objects of an age report: the requested object and what its controllers made.
const (
	RoleRoot  = "root"
	RoleChild = "child"
)

// AgeReport is what `kuberito age` did; it is also the --format json document.
type AgeReport struct {
	SchemaVersion int         `json:"schema_version"`
	Side          string      `json:"side"`
	Context       string      `json:"context"`
	Now           time.Time   `json:"now"`
	Created       time.Time   `json:"created"`
	Changed       time.Time   `json:"changed,omitzero"`
	Objects       []AgeObject `json:"objects"`
	Aged          int         `json:"aged"`
	NotFound      []string    `json:"not_found,omitempty"`
	Failed        []string    `json:"failed,omitempty"`
	NotVisible    []string    `json:"not_visible,omitempty"`
}

// AgeObject is one aged object: its creation time before, the planned one and what the API shows.
type AgeObject struct {
	ID      string    `json:"id"`
	Role    string    `json:"role"` // RoleRoot or RoleChild
	Before  time.Time `json:"before"`
	Planned time.Time `json:"planned"`
	After   time.Time `json:"after,omitzero"`
	Changed time.Time `json:"changed,omitzero"`
	OK      bool      `json:"ok"`
}

// Problems counts planned dates that did not land.
func (r *AgeReport) Problems() int { return len(r.NotFound) + len(r.Failed) + len(r.NotVisible) }

// Err is the error `kuberito age` exits with when planned dates did not land.
func (r *AgeReport) Err() error {
	if n := r.Problems(); n > 0 {
		return fmt.Errorf("%d planned dates not visible", n)
	}
	return nil
}

func newAgeCmd() *cobra.Command {
	o := AgeOptions{}
	var noChildren bool
	var format string
	cmd := &cobra.Command{
		Use:   "age <kind>/<name>",
		Short: "Backdate one object of the lab (and what its controllers made) in etcd",
		Long: "age rewrites the creation time of an existing object in one lab cluster, and its change time " +
			"when --changed is given. Unless --no-children, ReplicaSets, ReplicationControllers, Jobs and Pods " +
			"owned by it get the rollout time (--changed, else --created; pods two minutes later), and the " +
			"claims of a StatefulSet get --created (their volumes one minute later). Times: <N>d or <N>h ago, " +
			"YYYY-MM-DD or RFC3339, from 1970-01-01 on. It works only on the lab's own clusters, through the lab kubeconfig and the " +
			"etcd certificates recorded by `up`, and reads every date back through the API.",
		Example: "  kuberito age deployment/demo -n kuberito-tutorial --side source --created 400d --changed 30d",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if format != "text" && format != "json" {
				return fmt.Errorf("invalid --format %q: use text or json", format)
			}
			o.Ref, o.Children = args[0], !noChildren
			rep, err := RunAge(cmd.Context(), o)
			if err != nil {
				return err
			}
			if format == "json" {
				b, err := json.MarshalIndent(rep, "", "  ")
				if err != nil {
					return err
				}
				fmt.Fprintln(cmd.OutOrStdout(), string(b))
			} else if _, err := lipgloss.Fprintln(cmd.OutOrStdout(), ageTable(rep)); err != nil {
				return err
			}
			return rep.Err()
		},
	}
	cmd.Flags().StringVarP(&o.NS, "namespace", "n", "", "namespace of the object (default: default)")
	cmd.Flags().StringVar(&o.Side, "side", "", "lab cluster: source or target")
	cmd.Flags().StringVar(&o.Created, "created", "", "creation time: <N>d, <N>h, YYYY-MM-DD or RFC3339")
	cmd.Flags().StringVar(&o.Changed, "changed", "", "last change time, after --created (same formats)")
	cmd.Flags().BoolVar(&noChildren, "no-children", false, "age only the object, not what its controllers made")
	cmd.Flags().StringVar(&format, "format", "text", "output format: text or json")
	_ = cmd.MarkFlagRequired("side")
	_ = cmd.MarkFlagRequired("created")
	return cmd
}

// RunAge backdates one object of a lab cluster: it resolves the kind through discovery, plans the
// object and its children, rewrites them in etcd and reads every date back through the API.
func RunAge(ctx context.Context, o AgeOptions) (*AgeReport, error) {
	if !slices.Contains(lab.Sides, o.Side) {
		return nil, fmt.Errorf("invalid --side %q: use %s or %s", o.Side, scenario.Source, scenario.Target)
	}
	kind, name, found := strings.Cut(o.Ref, "/")
	if !found || kind == "" || name == "" || strings.Contains(name, "/") {
		return nil, fmt.Errorf("object %q: use <kind>/<name>, e.g. deployment/demo", o.Ref)
	}
	now := o.Now
	if now.IsZero() {
		now = time.Now()
	}
	now = now.UTC().Truncate(time.Second)
	created, err := age.ParseWhen(o.Created, now)
	if err != nil {
		return nil, fmt.Errorf("flag --created: %w", err)
	}
	var changed time.Time
	if o.Changed != "" {
		if changed, err = age.ParseWhen(o.Changed, now); err != nil {
			return nil, fmt.Errorf("flag --changed: %w", err)
		}
	}
	if err := age.ValidateTimes(created, changed, now, o.Children); err != nil {
		return nil, err
	}

	l, cs, err := labCluster(o.Side)
	if err != nil {
		return nil, err
	}
	cfg, err := seed.RESTConfig(l.Kubeconfig(), lab.ContextName(o.Side))
	if err != nil {
		return nil, err
	}
	if err := loopbackOnly(cfg.Host); err != nil {
		return nil, fmt.Errorf("%s: %w", lab.ContextName(o.Side), err)
	}
	dyn, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	disc, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		return nil, err
	}
	mapper := restmapper.NewShortcutExpander(restmapper.NewDeferredDiscoveryRESTMapper(memory.NewMemCacheClient(disc)),
		disc, func(string) {})
	gvr, _, namespaced, err := age.Resolve(mapper, kind)
	if err != nil {
		return nil, err
	}
	ns := ""
	if namespaced {
		ns = o.NS
		if ns == "" {
			ns = "default"
		}
	}

	ca, crt, key := l.EtcdCertPaths(o.Side)
	etcd, err := age.Connect(cs.EtcdPort, ca, crt, key)
	if err != nil {
		return nil, fmt.Errorf("%s etcd: %w", o.Side, err)
	}
	defer etcd.Close()
	if err := age.SameCluster(ctx, etcd, dyn); err != nil {
		return nil, fmt.Errorf("refusing to age: %w", err)
	}

	items, err := age.ObjectTargets(ctx, dyn, age.Request{Resource: gvr, Namespaced: namespaced, NS: ns, Name: name,
		Created: created, Changed: changed, Children: o.Children})
	if err != nil {
		return nil, err
	}
	step("aging %s on %s: %d objects", items[0].ID(), lab.ContextName(o.Side), len(items))
	targets := make([]age.Target, len(items))
	for i, it := range items {
		targets[i] = it.Target
	}
	res, err := age.Apply(ctx, etcd, targets)
	if err != nil {
		return nil, err
	}
	rep := readBack(ctx, dyn, &AgeReport{SchemaVersion: AgeSchemaVersion, Side: o.Side, Context: lab.ContextName(o.Side),
		Now: now, Created: created, Changed: changed}, items, res, 15*time.Second)
	ok("aged %s: %d objects in etcd, %d not found, %d failed, %d planned dates not visible",
		lab.ContextName(o.Side), res.Aged, len(res.NotFound), len(res.Failed), len(rep.NotVisible))
	for _, s := range append(append(slices.Clone(res.NotFound), res.Failed...), rep.NotVisible...) {
		warn("  %s", s)
	}
	return rep, nil
}

// readBack reads the planned dates of items back through the API and completes rep with the etcd
// result, what the API shows and which objects did not get their dates.
func readBack(ctx context.Context, dyn dynamic.Interface, rep *AgeReport, items []age.Item, res age.Result, wait time.Duration) *AgeReport {
	seen, bad := age.Check(ctx, dyn, age.Expects(items), wait)
	rep.Aged, rep.NotFound, rep.Failed, rep.NotVisible = res.Aged, res.NotFound, res.Failed, bad
	badIDs := map[string]bool{}
	for _, s := range append(append(slices.Clone(bad), res.NotFound...), res.Failed...) {
		id, _, _ := strings.Cut(s, ": ")
		badIDs[id] = true
	}
	for _, it := range items {
		role := RoleChild
		if it.Root {
			role = RoleRoot
		}
		s := seen[it.ID()]
		rep.Objects = append(rep.Objects, AgeObject{ID: it.ID(), Role: role, Before: it.Before, Planned: it.Created,
			After: s.Created, Changed: s.Changed, OK: !badIDs[it.ID()]})
	}
	return rep
}

// labCluster returns the lab and the recorded state of one side, refusing a side kuberito did not
// create or whose etcd certificates are missing.
func labCluster(side string) (*lab.Lab, lab.ClusterState, error) {
	l, err := lab.Open()
	if err != nil {
		return nil, lab.ClusterState{}, err
	}
	st, err := l.LoadState()
	if err != nil {
		return nil, lab.ClusterState{}, err
	}
	cs, found := st.Clusters[side]
	if !found || cs.EtcdPort == 0 || cs.Name != lab.ClusterName(side) {
		return nil, cs, fmt.Errorf("no kuberito state for %s: run `kuberito up` first", lab.ClusterName(side))
	}
	exists, err := l.Exists(side)
	if err != nil {
		return nil, cs, fmt.Errorf("docker/kind not reachable: %w", err)
	}
	if !exists {
		return nil, cs, fmt.Errorf("%s is not running as a kind cluster: run `kuberito up` first", lab.ClusterName(side))
	}
	ca, crt, key := l.EtcdCertPaths(side)
	for _, p := range []string{ca, crt, key} {
		if _, err := os.Stat(p); err != nil {
			return nil, cs, fmt.Errorf("etcd certificate missing (%s): run `kuberito up` again", p)
		}
	}
	return l, cs, nil
}

// loopbackOnly refuses an API server that is not on this machine: kind publishes it on 127.0.0.1.
func loopbackOnly(host string) error {
	u, err := url.Parse(host)
	if err != nil {
		return err
	}
	h := u.Hostname()
	if h == "localhost" {
		return nil
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return nil
	}
	return errors.New("API server " + host + " is not a local kind cluster")
}

func ageTable(r *AgeReport) string {
	head := lipgloss.NewStyle().Bold(true).Padding(0, 1)
	cell := lipgloss.NewStyle().Padding(0, 1)
	t := table.New().Border(lipgloss.NormalBorder()).
		Headers("OBJECT", "BEFORE", "CREATED", "CHANGED", "CHECK").
		StyleFunc(func(row, _ int) lipgloss.Style {
			if row == table.HeaderRow {
				return head
			}
			return cell
		})
	for _, o := range r.Objects {
		p := strings.SplitN(o.ID, "/", 4)
		obj := p[1] + "/" + p[3]
		check := okStyle.Render("ok")
		if !o.OK {
			check = warnStyle.Render("want " + o.Planned.Format(time.DateOnly))
		}
		t.Row(obj, ago(o.Before, r.Now), when(o.After, r.Now), when(o.Changed, r.Now), check)
	}
	ns := strings.SplitN(r.Objects[0].ID, "/", 4)[2]
	out := fmt.Sprintf("%s · namespace %s · created %s", r.Context, ns, when(r.Created, r.Now))
	if ns == "_" {
		out = fmt.Sprintf("%s · created %s", r.Context, when(r.Created, r.Now))
	}
	if !r.Changed.IsZero() {
		out += " · changed " + when(r.Changed, r.Now)
	}
	return out + "\n" + t.String()
}

func when(t, now time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.UTC().Format(time.DateOnly) + " (" + ago(t, now) + ")"
}

// ago is a kubectl-like age, in days from one day up.
func ago(t, now time.Time) string {
	if t.IsZero() {
		return "-"
	}
	d := now.Sub(t)
	switch {
	case d < 0:
		return "future"
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

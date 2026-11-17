package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/spf13/cobra"
	"k8s.io/client-go/dynamic"

	"github.com/leosavio/kuberito/internal/age"
	"github.com/leosavio/kuberito/internal/lab"
	"github.com/leosavio/kuberito/internal/scenario"
	"github.com/leosavio/kuberito/internal/seed"
)

type truthObject struct {
	ID      string    `json:"id"`
	App     string    `json:"app,omitempty"`
	Manager string    `json:"manager"`
	Wave    string    `json:"wave,omitempty"`
	Created time.Time `json:"created"`
	Changed time.Time `json:"changed,omitzero"`
}

type truthDoc struct {
	SchemaVersion int           `json:"schema_version"`
	Scenario      string        `json:"scenario"`
	Profile       string        `json:"profile"`
	Side          string        `json:"side"`
	Context       string        `json:"context"`
	Flavor        string        `json:"flavor"`
	SeededAt      time.Time     `json:"seeded_at"`
	Objects       []truthObject `json:"objects"`
}

func newUpCmd() *cobra.Command {
	var profile, scenarioPath string
	var readyTimeout time.Duration
	cmd := &cobra.Command{
		Use:   "up",
		Short: "Create both clusters (if needed), seed the scenario and backdate it",
		Long: "up is idempotent: existing clusters are reused, objects are re-applied and the ages are " +
			"recomputed relative to now.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			l, err := lab.Open()
			if err != nil {
				return err
			}
			sc, err := scenario.Load(scenarioPath)
			if err != nil {
				return err
			}
			st, err := l.LoadState()
			if err != nil {
				return err
			}
			for _, side := range lab.Sides {
				flavor := sc.Clusters[side].Flavor
				exists, err := l.Exists(side)
				if err != nil {
					return fmt.Errorf("docker/kind not reachable: %w", err)
				}
				if exists {
					if _, ok := st.Clusters[side]; !ok {
						return fmt.Errorf("%s exists but has no kuberito state; run `kuberito down --yes` first", lab.ClusterName(side))
					}
					step("%s already exists, reusing it", lab.ClusterName(side))
					continue
				}
				step("creating %s (%s flavor)", lab.ClusterName(side), flavor)
				cs, err := l.Create(side, flavor)
				if err != nil {
					return err
				}
				st.Clusters[side] = cs
				if err := l.SaveState(st); err != nil {
					return err
				}
			}
			if err := l.WriteKubeconfig(lab.Sides); err != nil {
				return err
			}
			now := time.Now().UTC().Truncate(time.Second)
			plans := map[string]*scenario.Plan{}
			dyns := map[string]dynamic.Interface{}
			for _, side := range lab.Sides {
				p, err := sc.Build(side, profile, now)
				if err != nil {
					return err
				}
				cfg, err := seed.RESTConfig(l.Kubeconfig(), lab.ContextName(side))
				if err != nil {
					return err
				}
				dyn, err := dynamic.NewForConfig(cfg)
				if err != nil {
					return err
				}
				step("seeding %s: %d objects", lab.ContextName(side), len(p.Objects))
				if err := seed.Apply(ctx, dyn, p, func(string, ...any) {}); err != nil {
					return err
				}
				plans[side], dyns[side] = p, dyn
			}
			for _, side := range lab.Sides {
				step("waiting for %s workloads", lab.ContextName(side))
				pending, err := seed.WaitReady(ctx, dyns[side], sc.Name, readyTimeout)
				if err != nil {
					return err
				}
				if len(pending) > 0 {
					warn("%s: %d workloads not ready yet (aging continues): %v", lab.ContextName(side), len(pending), pending)
				}
			}
			for _, side := range lab.Sides {
				cs := st.Clusters[side]
				ca, crt, key := l.EtcdCertPaths(side)
				cli, err := age.Connect(cs.EtcdPort, ca, crt, key)
				if err != nil {
					return fmt.Errorf("%s etcd: %w", side, err)
				}
				targets, err := age.Targets(ctx, dyns[side], plans[side])
				if err != nil {
					cli.Close()
					return err
				}
				res, err := age.Apply(ctx, cli, targets)
				cli.Close()
				if err != nil {
					return err
				}
				bad, err := age.Verify(ctx, dyns[side], plans[side])
				if err != nil {
					return err
				}
				ok("aged %s: %d objects in etcd, %d not found, %d failed, %d planned dates not visible",
					lab.ContextName(side), res.Aged, len(res.NotFound), len(res.Failed), len(bad))
				for _, list := range [][]string{res.NotFound, res.Failed, bad} {
					for i, s := range list {
						if i == 5 {
							warn("  … %d more", len(list)-5)
							break
						}
						warn("  %s", s)
					}
				}
				if err := writeTruth(l, plans[side], side, profile); err != nil {
					return err
				}
			}
			st.Scenario, st.Profile, st.SeededAt = sc.Name, profile, now
			if err := l.SaveState(st); err != nil {
				return err
			}
			ok("lab ready: contexts %s and %s in %s", lab.ContextName(scenario.Source), lab.ContextName(scenario.Target), l.Kubeconfig())
			fmt.Fprintln(cmd.OutOrStdout(), `eval "$(kuberito env)"   # or: kuberito shell`)
			return nil
		},
	}
	cmd.Flags().StringVar(&profile, "profile", "mini", "scenario size: mini or full")
	cmd.Flags().StringVar(&scenarioPath, "scenario", "", "scenario file (default: embedded migration scenario)")
	cmd.Flags().DurationVar(&readyTimeout, "ready-timeout", 4*time.Minute, "how long to wait for workloads before aging")
	return cmd
}

func writeTruth(l *lab.Lab, p *scenario.Plan, side, profile string) error {
	doc := truthDoc{SchemaVersion: SchemaVersion, Scenario: p.Scenario, Profile: profile, Side: side,
		Context: lab.ContextName(side), Flavor: p.Flavor, SeededAt: p.SeedTime}
	for _, o := range p.Objects {
		if o.Resource == "customresourcedefinitions" {
			continue
		}
		doc.Objects = append(doc.Objects, truthObject{ID: o.ID(), App: o.App, Manager: o.Manager, Wave: o.Wave,
			Created: o.Created, Changed: o.Changed})
	}
	sort.Slice(doc.Objects, func(i, j int) bool { return doc.Objects[i].ID < doc.Objects[j].ID })
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return lab.WriteFile(l.TruthPath(side), append(b, '\n'))
}

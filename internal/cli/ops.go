package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/spf13/cobra"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/leosavio/kuberito/internal/lab"
	"github.com/leosavio/kuberito/internal/scenario"
	"github.com/leosavio/kuberito/internal/seed"
)

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show clusters, contexts, pods and node memory",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			l, err := lab.Open()
			if err != nil {
				return err
			}
			st, err := l.LoadState()
			if err != nil {
				return err
			}
			mem := lab.NodeMemory(lab.Sides)
			head := lipgloss.NewStyle().Bold(true).Padding(0, 1)
			cell := lipgloss.NewStyle().Padding(0, 1)
			t := table.New().Border(lipgloss.NormalBorder()).
				Headers("CONTEXT", "FLAVOR", "CLUSTER", "PODS", "NODE MEMORY").
				StyleFunc(func(row, _ int) lipgloss.Style {
					if row == table.HeaderRow {
						return head
					}
					return cell
				})
			for _, side := range lab.Sides {
				exists, err := l.Exists(side)
				if err != nil {
					return err
				}
				cs := st.Clusters[side]
				state, pods := "absent", "-"
				if exists {
					state = "present"
					pods = podSummary(l, side, st.Scenario)
				}
				t.Row(lab.ContextName(side), cs.Flavor, state, pods, mem[lab.NodeContainer(side)])
			}
			out := t.String()
			if !st.SeededAt.IsZero() {
				out += fmt.Sprintf("\nscenario %s (%s), seeded %s\nkubeconfig %s", st.Scenario, st.Profile,
					st.SeededAt.Format("2006-01-02 15:04 MST"), l.Kubeconfig())
			}
			_, err = lipgloss.Fprintln(cmd.OutOrStdout(), out)
			return err
		},
	}
}

func podSummary(l *lab.Lab, side, scenarioName string) string {
	cfg, err := seed.RESTConfig(l.Kubeconfig(), lab.ContextName(side))
	if err != nil {
		return "kubeconfig: " + err.Error()
	}
	dyn, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return err.Error()
	}
	pods, err := dyn.Resource(schema.GroupVersionResource{Version: "v1", Resource: "pods"}).
		List(contextTODO(), metav1.ListOptions{LabelSelector: scenario.LabelScenario + "=" + scenarioName})
	if err != nil {
		return "unreachable"
	}
	phases := map[string]int{}
	for _, p := range pods.Items {
		ph, _, _ := unstructuredString(p.Object, "status", "phase")
		phases[ph]++
	}
	var parts []string
	for _, ph := range []string{"Running", "Pending", "Succeeded", "Failed", "Unknown"} {
		if phases[ph] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", phases[ph], strings.ToLower(ph)))
		}
	}
	if len(parts) == 0 {
		return "0"
	}
	return strings.Join(parts, ", ")
}

func newEnvCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "env",
		Short: `Print the shell exports for the lab (use: eval "$(kuberito env)")`,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			l, err := lab.Open()
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "export KUBECONFIG=%q\n# contexts: %s, %s\n", l.Kubeconfig(),
				lab.ContextName(scenario.Source), lab.ContextName(scenario.Target))
			return nil
		},
	}
}

func newShellCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "shell",
		Short: "Open a subshell that only sees the lab kubeconfig; exit to return",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			l, err := lab.Open()
			if err != nil {
				return err
			}
			sh := os.Getenv("SHELL")
			if sh == "" {
				sh = "/bin/zsh"
			}
			step("kuberito shell: KUBECONFIG=%s (exit to leave)", l.Kubeconfig())
			c := exec.Command(sh, "-i")
			c.Env = append(os.Environ(), "KUBECONFIG="+l.Kubeconfig(), "KUBERITO_SHELL=1")
			c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
			return c.Run()
		},
	}
}

func newDownCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "down",
		Short: "Delete both clusters and the lab files (requires --yes)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !yes {
				return fmt.Errorf("this deletes %s and %s and everything in them; run again with --yes",
					lab.ClusterName(scenario.Source), lab.ClusterName(scenario.Target))
			}
			l, err := lab.Open()
			if err != nil {
				return err
			}
			for _, side := range lab.Sides {
				exists, err := l.Exists(side)
				if err != nil {
					return err
				}
				if exists {
					step("deleting %s", lab.ClusterName(side))
					if err := l.Delete(side); err != nil {
						return err
					}
				}
			}
			for _, p := range []string{l.Kubeconfig(), filepath.Join(l.Home, "state.json"),
				filepath.Join(l.Home, "etcd"), filepath.Join(l.Home, "truth")} {
				if err := os.RemoveAll(p); err != nil {
					return err
				}
			}
			ok("lab removed")
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm deletion")
	return cmd
}

func newDockerCmd(verb, short string) *cobra.Command {
	return &cobra.Command{
		Use:   verb,
		Short: short,
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return lab.Docker(verb, lab.Sides)
		},
	}
}

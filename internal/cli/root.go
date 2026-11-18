// Package cli wires the kuberito commands (Cobra, styled by Fang).
package cli

import (
	"context"
	"fmt"
	"os"

	"charm.land/fang/v2"
	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"
)

// SchemaVersion of the truth files (~/.kuberito/truth/<side>.json). The age report has its own,
// AgeSchemaVersion.
const SchemaVersion = 1

// NewRoot builds the command tree.
func NewRoot(version string) *cobra.Command {
	root := &cobra.Command{
		Use:   "kuberito",
		Short: "Minimal two-cluster Kubernetes lab with a realistic, aged migration scenario",
		Long: "kuberito creates two kind clusters (kuberito-source, an OpenShift-like legacy cluster, and " +
			"kuberito-target, an EKS-like destination), seeds a declarative migration scenario and backdates " +
			"creation times in etcd so inventories look like real clusters. Its kubeconfig is isolated from " +
			"~/.kube/config.",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newUpCmd(), newStatusCmd(), newAgeCmd(), newEnvCmd(), newShellCmd(), newDownCmd(),
		newDockerCmd("stop", "Stop both clusters, keeping their state"),
		newDockerCmd("start", "Start both clusters again"))
	return root
}

// Execute runs the CLI and returns the exit code.
func Execute(ctx context.Context, version string) int {
	if err := fang.Execute(ctx, NewRoot(version), fang.WithVersion(version)); err != nil {
		return 1
	}
	return 0
}

var (
	stepStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#4fc3f7"))
	okStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#66bb6a"))
	warnStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffb300"))
)

func step(format string, args ...any) {
	lipgloss.Fprintln(os.Stderr, stepStyle.Render("•")+" "+fmt.Sprintf(format, args...))
}

func ok(format string, args ...any) {
	lipgloss.Fprintln(os.Stderr, okStyle.Render("✓")+" "+fmt.Sprintf(format, args...))
}

func warn(format string, args ...any) {
	lipgloss.Fprintln(os.Stderr, warnStyle.Render("!")+" "+fmt.Sprintf(format, args...))
}

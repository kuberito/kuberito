// Command kuberito runs a minimal two-cluster Kubernetes lab with an aged migration scenario.
package main

import (
	"context"
	"os"
	"runtime/debug"
	"strings"

	"github.com/kuberito/kuberito/internal/cli"
)

// version is set by the release build (-ldflags "-X main.version=X.Y.Z", without the v).
var version = ""

func main() {
	os.Exit(cli.Execute(context.Background(), resolveVersion()))
}

func resolveVersion() string {
	bi, _ := debug.ReadBuildInfo()
	return versionOf(version, bi)
}

// versionOf prefers the ldflags value, then the module version from `go install`, printed
// without the leading v so that every install path reports the same string (0.2.0, not v0.2.0).
func versionOf(ldflags string, bi *debug.BuildInfo) string {
	if ldflags != "" {
		return ldflags
	}
	if bi != nil && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return strings.TrimPrefix(bi.Main.Version, "v")
	}
	return "dev"
}

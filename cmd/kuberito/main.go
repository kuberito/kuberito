// Command kuberito runs a minimal two-cluster Kubernetes lab with an aged migration scenario.
package main

import (
	"context"
	"os"
	"runtime/debug"

	"github.com/kuberito/kuberito/internal/cli"
)

// version is set by the release build (-ldflags "-X main.version=vX.Y.Z").
var version = ""

func main() {
	os.Exit(cli.Execute(context.Background(), resolveVersion()))
}

func resolveVersion() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}

package main

import (
	"runtime/debug"
	"testing"
)

func TestVersionOf(t *testing.T) {
	info := func(v string) *debug.BuildInfo { return &debug.BuildInfo{Main: debug.Module{Version: v}} }
	for _, c := range []struct {
		ldflags string
		bi      *debug.BuildInfo
		want    string
	}{
		{"0.2.0", info("v0.2.0"), "0.2.0"}, // release archive
		{"", info("v0.2.0"), "0.2.0"},      // go install ...@v0.2.0
		{"", info("v0.2.1-0.20261127223000-0123456789ab"), "0.2.1-0.20261127223000-0123456789ab"}, // a commit
		{"", info("(devel)"), "dev"},
		{"", info(""), "dev"},
		{"", nil, "dev"},
	} {
		if got := versionOf(c.ldflags, c.bi); got != c.want {
			t.Errorf("versionOf(%q, %v) = %q, want %q", c.ldflags, c.bi, got, c.want)
		}
	}
}

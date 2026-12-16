package util_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/leftmike/gait/util"
)

func TestExpandHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"~":               home,
		"~/.gait.hcl":     filepath.Join(home, ".gait.hcl"),
		"./gait.hcl":      filepath.Join(cwd, "gait.hcl"),
		"~other/gait.hcl": filepath.Join(cwd, "~other/gait.hcl"),
		"/etc/gait.hcl":   "/etc/gait.hcl",
	}
	for in, want := range cases {
		if got := util.ExpandHome(in); got != want {
			t.Errorf("ExpandHome(%q) = %q, want %q", in, got, want)
		}
	}
}

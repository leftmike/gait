package util

import (
	"os"
	"path/filepath"
	"strings"
)

func ExpandHome(name string) string {
	if name == "~" || strings.HasPrefix(name, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			name = filepath.Join(home, name[1:])
		}
	}

	abs, err := filepath.Abs(name)
	if err != nil {
		return name
	}

	return abs
}

package tool

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func expandPath(path string) (string, error) {
	switch {
	case path == "":
		return "", errors.New("empty path")
	case path == "~" || strings.HasPrefix(path, "~/"):
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, path[1:]), nil
	case strings.HasPrefix(path, "~"):
		return "", fmt.Errorf("unsupported path: %s", path)
	}
	return path, nil
}

// walkDir passes paths in the same form as root.
func walkDir(ctx context.Context, root string, fn fs.WalkDirFunc) error {
	expanded, err := expandPath(root)
	if err != nil {
		return err
	}

	return filepath.WalkDir(expanded, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		rel, rerr := filepath.Rel(expanded, path)
		if rerr != nil {
			return rerr
		}
		return fn(filepath.Join(root, rel), d, err)
	})
}

func readPath(path string) ([]byte, error) {
	path, err := expandPath(path)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

func writePath(path string, data []byte, perm fs.FileMode) error {
	path, err := expandPath(path)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, perm)
}

func removePath(path string) error {
	path, err := expandPath(path)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

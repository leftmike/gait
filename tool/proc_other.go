//go:build !unix

package tool

import "os/exec"

func killGroupOnCancel(c *exec.Cmd) {}

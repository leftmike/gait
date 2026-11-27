package tool

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"
)

// runResult.exitCode is -1 if the command was killed.
type runResult struct {
	output   []byte
	exitCode int
}

// runCommand returns an error only if the command could not be run; a non-zero exit is
// reported in the result.
func runCommand(ctx context.Context, args []string, dir string) (runResult, error) {
	if len(args) == 0 {
		return runResult{}, errors.New("empty command")
	}

	c := exec.CommandContext(ctx, args[0], args[1:]...)
	if dir != "" {
		var err error
		c.Dir, err = expandPath(dir)
		if err != nil {
			return runResult{}, err
		}
	}

	var out bytes.Buffer
	c.Stdout = &out
	c.Stderr = &out
	killGroupOnCancel(c)
	c.WaitDelay = time.Second

	err := c.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return runResult{output: out.Bytes(), exitCode: exitErr.ExitCode()}, nil
	} else if errors.Is(err, exec.ErrWaitDelay) {
		return runResult{output: out.Bytes(), exitCode: c.ProcessState.ExitCode()}, nil
	} else if err != nil {
		return runResult{output: out.Bytes()}, err
	}
	return runResult{output: out.Bytes()}, nil
}

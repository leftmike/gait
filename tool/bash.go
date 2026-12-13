package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const (
	// bashDefaultTimeout is used when no timeout is given, matching Claude
	// Code's bash tool default of 2 minutes.
	bashDefaultTimeout = 120 * time.Second

	// bashMaxTimeout caps the requested timeout, matching Claude Code's limit
	// of 10 minutes.
	bashMaxTimeout = 600 * time.Second

	// bashMaxOutput is the maximum number of bytes of combined output
	// returned; longer output is truncated.
	bashMaxOutput = 1024 * 30
)

type bashArgs struct {
	Command string `json:"command" gait:"the bash command to execute"`
	Timeout int    `json:"timeout,omitempty" gait:"timeout in milliseconds; defaults to 120000 and is capped at 600000"`
}

func bash(ctx context.Context, buf []byte) (string, error) {
	var args bashArgs
	err := json.Unmarshal(buf, &args)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(args.Command) == "" {
		return "", fmt.Errorf("command is required")
	}

	timeout := bashDefaultTimeout
	if args.Timeout > 0 {
		timeout = time.Duration(args.Timeout) * time.Millisecond
	}
	if timeout > bashMaxTimeout {
		timeout = bashMaxTimeout
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	c := exec.CommandContext(ctx, "bash", "-lc", args.Command)
	var out bytes.Buffer
	c.Stdout = &out
	c.Stderr = &out
	killGroupOnCancel(c)
	c.WaitDelay = time.Second

	err = c.Run()

	// Report a timeout explicitly rather than as an opaque signal error.
	if ctx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("command timed out after %s", timeout)
	}

	exitCode := 0
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		exitCode = exitErr.ExitCode()
	} else if errors.Is(err, exec.ErrWaitDelay) {
		exitCode = c.ProcessState.ExitCode()
	} else if err != nil {
		return "", err
	}

	result := out.String()
	if len(result) > bashMaxOutput {
		result = result[:bashMaxOutput] + "\n... (output truncated)"
	}

	// A non-zero exit status is reported alongside any output the command
	// produced so the model can see both.
	if exitCode != 0 {
		if result != "" {
			return "", fmt.Errorf("%s\nexit status %d", result, exitCode)
		}
		return "", fmt.Errorf("exit status %d", exitCode)
	}

	return result, nil
}

var Bash = Tool{
	Name: "bash",
	Description: "Executes a bash command and returns its combined stdout and stderr. " +
		"Commands run with a default timeout of 120000 milliseconds (2 minutes), " +
		"which can be raised up to 600000 milliseconds (10 minutes). Output " +
		"longer than 30KB is truncated.",
	Func:   bash,
	Schema: MustToolSchema[bashArgs](),
}

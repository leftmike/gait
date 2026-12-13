package tool

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBash(t *testing.T) {
	out, err := bashRun(t, bashArgs{Command: "echo out; echo err 1>&2"})
	if err != nil || out != "out\nerr\n" {
		t.Fatalf("bash = %q, %v, want %q", out, err, "out\nerr\n")
	}

	_, err = bashRun(t, bashArgs{Command: "echo partial; exit 3"})
	if err == nil || !strings.Contains(err.Error(), "partial") || !strings.Contains(err.Error(), "exit status 3") {
		t.Fatalf("expected exit status error with output, got %v", err)
	}

	if _, err := bashRun(t, bashArgs{Command: "   "}); err == nil {
		t.Fatal("expected error for empty command")
	}
}

func TestBashTimeout(t *testing.T) {
	_, err := bashRun(t, bashArgs{Command: "sleep 5", Timeout: 100})
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

func bashRun(t *testing.T, args bashArgs) (string, error) {
	t.Helper()
	buf, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return bash(t.Context(), buf)
}

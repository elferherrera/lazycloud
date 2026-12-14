package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/elferherrera/lazycloud/pkg/cli"
)

// The root main.go is a three-line adapter: version plus one
// cli.RunEntry call. These tests smoke the wiring the adapter uses,
// so a signature drift in RunEntry breaks here, not in a release.
// The behavioural suite lives next to RunEntry in pkg/cli.

func TestRootWiringVersionFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	started := false
	startTUI := func(string) error { started = true; return nil }

	code := cli.RunEntry([]string{"lazycloud", "--version"}, &stdout, &stderr, version, startTUI)

	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if got := stdout.String(); got != version+"\n" {
		t.Errorf("stdout = %q, want %q", got, version+"\n")
	}
	if started {
		t.Error("TUI must not start for --version")
	}
}

func TestRootWiringDefaultStartsTUI(t *testing.T) {
	var stdout, stderr bytes.Buffer
	got := "unset"
	startTUI := func(flag string) error { got = flag; return nil }

	code := cli.RunEntry([]string{"lazycloud"}, &stdout, &stderr, version, startTUI)

	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if got != "" {
		t.Errorf("startTUI flag = %q, want empty", got)
	}
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Errorf("stdout = %q stderr = %q, want both empty", stdout.String(), stderr.String())
	}
}

func TestRootWiringSubcommandPassthrough(t *testing.T) {
	var stdout, stderr bytes.Buffer
	started := false
	startTUI := func(string) error { started = true; return nil }

	code := cli.RunEntry([]string{"lazycloud", "resources"}, &stdout, &stderr, version, startTUI)

	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "projects") {
		t.Errorf("resources output = %q", stdout.String())
	}
	if started {
		t.Error("resources is a CLI command, the TUI must not start")
	}
}

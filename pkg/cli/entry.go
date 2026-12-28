package cli

import (
	"fmt"
	"io"
)

// RunEntry is the process entry core: it answers the version and
// help flags, dispatches CLI subcommands, and falls back to the TUI,
// passing the --cloud flag through so the TUI resolves the same
// cloud the CLI would. main stays a one-line adapter over it and
// pkg code never reaches back into the root package, so the thin
// main can move under cmd/ later without touching anything here.
func RunEntry(args []string, stdout, stderr io.Writer, version string, startTUI func(string) error) int {
	result := Run(args, version)
	Print(result, stdout)
	if result.Handled {
		return 0
	}
	if code := Execute(args, stdout, stderr, version); code != NotHandled {
		return code
	}
	if err := startTUI(CloudFlag(args)); err != nil {
		fmt.Fprintln(stderr, "error running application:", err)
		return 1
	}
	return 0
}

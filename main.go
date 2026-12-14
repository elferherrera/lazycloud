package main

import (
	"fmt"
	"io"
	"os"

	"github.com/elferherrera/lazycloud/pkg/app"
	"github.com/elferherrera/lazycloud/pkg/cli"
)

// version is overridden at release time with -ldflags "-X main.version=vX.Y.Z";
// source builds keep the dev default.
var version = "dev"

func main() {
	os.Exit(run(os.Args, os.Stdout, os.Stderr, version, app.RunWithCloud))
}

// run is the testable core of main: it dispatches non-TUI invocations
// and starts the TUI through startTUI, passing the --cloud flag so the
// TUI resolves the same cloud the CLI would. main stays a three-line
// adapter over it.
func run(args []string, stdout, stderr io.Writer, version string, startTUI func(string) error) int {
	result := cli.Run(args, version)
	cli.Print(result, stdout)
	if result.Handled {
		return 0
	}
	if code := cli.Execute(args, stdout, stderr); code != cli.NotHandled {
		return code
	}
	if err := startTUI(cli.CloudFlag(args)); err != nil {
		fmt.Fprintln(stderr, "error running application:", err)
		return 1
	}
	return 0
}

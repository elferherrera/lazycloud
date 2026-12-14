package main

import (
	"os"

	"github.com/elferherrera/lazycloud/pkg/app"
	"github.com/elferherrera/lazycloud/pkg/cli"
)

// version is overridden at release time with -ldflags "-X main.version=vX.Y.Z";
// source builds keep the dev default.
var version = "dev"

func main() {
	os.Exit(cli.RunEntry(os.Args, os.Stdout, os.Stderr, version, app.RunWithCloud))
}

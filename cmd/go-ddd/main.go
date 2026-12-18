// Command go-ddd generates Go services in Ben's ring layout: modules of
// aggregates with their commands, queries, transport and storage, on a
// platform that verifies callers, applies each operation once and publishes
// events after commit.
package main

import (
	"os"

	"github.com/eshe-huli/go-ddd-cli/internal/cli"
)

func main() { os.Exit(cli.Execute()) }

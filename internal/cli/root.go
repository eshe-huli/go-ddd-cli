// Package cli is go-ddd's command line.
package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/eshe-huli/go-ddd-cli/internal/project"
	"github.com/eshe-huli/go-ddd-cli/internal/render"
)

// Execute runs go-ddd and returns the process's exit code.
func Execute() int {
	root := &cobra.Command{
		Use:   "go-ddd",
		Short: "Generate Go services in the ring layout: modules, aggregates, commands and their platform",
		Long: `go-ddd generates Go services where every kind of file has one home:
internal/<module>/{domain,application,transport,infrastructure}, a shared
kernel and a platform that verifies callers, applies each operation once and
publishes events after commit. It never overwrites a file.

Start with:  go-ddd init <name> --module-path github.com/you/<name>`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newInit(), newGenerate(), newUpgrade(), newDoctor(), newVersion())
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "go-ddd:", err)
		return 1
	}
	return 0
}

// openProject finds the service from the working directory.
func openProject() (*project.Project, error) {
	return project.Find(".")
}

// requireCurrent refuses to generate into a go-ddd-cli 0.x layout.
func requireCurrent(p *project.Project) error {
	if p.Legacy() || halfMoved(p) {
		return fmt.Errorf("%s has the go-ddd-cli 0.x layout: run go-ddd upgrade first: it starts moving the service onto the ring layout", p.Root)
	}
	return nil
}

// report prints what the developer must still do and the files kept.
func report(w *render.Writer) {
	if len(w.Skipped) > 0 {
		fmt.Fprintf(w.Out, "\nKept %d existing file(s) unchanged; delete one and run again to regenerate it.\n", len(w.Skipped))
	}
	if len(w.Manual) > 0 {
		fmt.Fprintln(w.Out, "\nDo by hand:")
		for i, step := range w.Manual {
			fmt.Fprintf(w.Out, "  %d. %s\n", i+1, strings.ReplaceAll(step, "\n", "\n     "))
		}
	}
	if w.DryRun {
		fmt.Fprintln(w.Out, "\nDry run: nothing was written.")
	}
}

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/eshe-huli/go-ddd-cli/internal/project"
	"github.com/eshe-huli/go-ddd-cli/internal/render"
	"github.com/eshe-huli/go-ddd-cli/internal/spec"
)

func newUpgrade() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Bring a service to the current layout; move a go-ddd-cli 0.x service onto it",
		Long: `Adds what the current layout needs and the service lacks: internal/shared
(the kernel), internal/platform (config, database, auth, httpx, events,
receipts), the server's module list and migrations/. It never changes an
existing file.

On a go-ddd-cli 0.x service it starts the move onto the ring layout. New
modules go to internal/<module>, beside the 0.x modules folder, and it prints
for each 0.x module the aggregates to generate from its entities, then what
replaces each shared/ package. Port the modules, then delete the 0.x modules
folder and shared/: the move lands as one change, so the service never ships
two platforms. Run it again to see what is left; it closes the move when
nothing is.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := openProject()
			if err != nil {
				return err
			}
			legacy := p.Legacy()
			name, err := spec.NewNames(p.Config.ProjectName)
			if err != nil {
				name, _ = spec.NewNames(filepath.Base(p.Root))
			}
			data := projectData{Name: name.Kebab, ModulePath: p.Config.ModulePath, GoVersion: goVersion(),
				DBName: name.Snake, Namespace: newUUIDv4()}
			w := &render.Writer{Root: p.Root, DryRun: dryRun, Out: cmd.OutOrStdout()}
			fmt.Fprintf(w.Out, "Upgrading %s to layout %d\n", p.Root, project.Version)
			migrationsOK := gooseMigrations(filepath.Join(p.Root, "migrations"))
			if halfMoved(p) {
				// go-ddd 1.0 added the platform beside the 0.x code: finish the move.
				l := remaining(p)
				p.Config.Migration = &project.Migration{ModulesDir: l.dir}
				p.Config.ModulesDir = "internal"
				p.Config.Modules = l.ring
			}
			moving := legacy || p.Migrating()
			keep := func(rel string) bool {
				if strings.HasPrefix(rel, "migrations/") {
					return migrationsOK
				}
				if moving {
					// The service keeps its own build, docs and settings files; it gains the
					// platform, the kernel and the server that serves ring-layout modules.
					return strings.HasPrefix(rel, "internal/shared/") || strings.HasPrefix(rel, "internal/platform/") ||
						strings.HasPrefix(rel, "cmd/server/")
				}
				return true
			}
			if err := writeTree(w, "project", data, keep); err != nil {
				return err
			}
			if !migrationsOK {
				w.Note("migrations/ holds SQL files without goose annotations, so go-ddd left it alone.\n" +
					"Move them, or point internal/platform/migrate at another folder, then copy\n" +
					"the platform tables (operation_receipts, outbox_messages) from a new go-ddd init.")
			}
			if legacy {
				p.Config.Version = project.Version
				if p.Config.JSONCase == "" {
					p.Config.JSONCase = "snake"
				}
				p.Config.Migration = &project.Migration{ModulesDir: p.Config.ModulesDir}
				p.Config.ModulesDir = "internal"
				p.Config.Modules = []string{}
			}
			if p.Migrating() {
				left := remaining(p)
				if left.empty() {
					p.Config.Migration = nil
					fmt.Fprintln(w.Out, "The go-ddd-cli 0.x code is gone: the move onto the ring layout is complete.")
				} else {
					for _, step := range moveSteps(p, left, legacy) {
						w.Note(step)
					}
				}
			}
			if !dryRun {
				if err := p.Save(); err != nil {
					return err
				}
			}
			report(w)
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print what would be written")
	return cmd
}

// gooseMigrations reports whether dir is missing or holds only goose migrations.
func gooseMigrations(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return true
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil || !strings.Contains(string(data), "-- +goose Up") {
			return false
		}
	}
	return true
}

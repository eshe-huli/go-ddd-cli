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
		Short: "Bring a service to the current layout: add the missing platform and kernel files",
		Long: `Adds what the current layout needs and the service lacks: internal/shared
(the kernel), internal/platform (config, database, auth, httpx, events,
receipts) and migrations/. It never changes an existing file: modules made by
go-ddd-cli 0.x stay where and as they are, and new modules use the ring layout.
It prints the steps that connect your server to the platform.`,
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
			keep := func(rel string) bool {
				if strings.HasPrefix(rel, "migrations/") {
					return migrationsOK
				}
				if legacy {
					return strings.HasPrefix(rel, "internal/shared/") || strings.HasPrefix(rel, "internal/platform/")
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
				for _, step := range bridgingSteps(p) {
					w.Note(step)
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

func bridgingSteps(p *project.Project) []string {
	mp := p.Config.ModulePath
	return []string{
		"Add the platform's dependencies:\n" +
			"go get github.com/gofiber/fiber/v2 gorm.io/gorm gorm.io/driver/postgres github.com/google/uuid \\\n" +
			"  github.com/pressly/goose/v3 github.com/coreos/go-oidc/v3 && go mod tidy",
		"In your server, after opening the database:\n" +
			"if err := migrate.Up(ctx, db, log); err != nil { return err }\n" +
			"k := platform.NewKernel(db, auth.DenyAll{}, log) // or auth.NewRoleTable(auth.Grants), or your checker\n" +
			"(imports: " + mp + "/internal/platform, .../platform/migrate, .../platform/auth)",
		"Use the platform's error writer so domain errors answer 404, 409 and 422:\n" +
			"fiber.Config{ErrorHandler: httpx.ErrorWriter(log)}",
		"Bridge your authentication: after your auth middleware, hand the caller to the platform,\n" +
			"httpx.SetExecution(c, application.ExecutionContext{\n" +
			"  Principal: application.Principal{ID: <subject>, Roles: <roles>, Mode: domain.ModeLive},\n" +
			"  CorrelationID: <request ID as uuid.UUID>,\n" +
			"})\n" +
			"then mount guarded routes: api := httpx.NewRoutes(router, k.Permissions)",
		"New modules: go-ddd generate module <name> creates " + p.Config.ModulesDir + "/<name> in the ring layout;\n" +
			"call <name>.New(k).Routes(api) in your server. Existing modules stay as they are.",
	}
}

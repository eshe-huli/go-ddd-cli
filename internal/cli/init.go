package cli

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/eshe-huli/go-ddd-cli/internal/project"
	"github.com/eshe-huli/go-ddd-cli/internal/render"
	"github.com/eshe-huli/go-ddd-cli/internal/spec"
	"github.com/eshe-huli/go-ddd-cli/internal/templates"
)

// projectData is what the project templates place.
type projectData struct {
	Name       string
	ModulePath string
	GoVersion  string
	DBName     string
	Namespace  string
}

var modulePathPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.\-]*(/[A-Za-z0-9._~\-]+)+$`)

func newInit() *cobra.Command {
	var modulePath, dir, jsonCase string
	var skipTidy, dryRun bool
	cmd := &cobra.Command{
		Use:   "init <name>",
		Short: "Create a service: platform, shared kernel, server, migrations and agent guide",
		Example: `  go-ddd init billing --module-path github.com/joonapay/billing
  go-ddd init billing --module-path github.com/joonapay/billing --json-case snake`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, err := spec.NewNames(args[0])
			if err != nil {
				return fmt.Errorf("service name: %w", err)
			}
			if !modulePathPattern.MatchString(modulePath) {
				return errors.New("--module-path must be a Go module path such as github.com/joonapay/billing")
			}
			if jsonCase != "camel" && jsonCase != "snake" {
				return errors.New("--json-case must be camel or snake")
			}
			if dir == "" {
				dir = name.Kebab
			}
			if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
				return fmt.Errorf("%s already has files; init creates a new service in an empty folder", dir)
			}
			data := projectData{
				Name:       name.Kebab,
				ModulePath: modulePath,
				GoVersion:  goVersion(),
				DBName:     name.Snake,
				Namespace:  newUUIDv4(),
			}
			w := &render.Writer{Root: dir, DryRun: dryRun, Out: cmd.OutOrStdout()}
			fmt.Fprintf(w.Out, "Creating %s in %s\n", name.Kebab, dir)
			if err := writeTree(w, "project", data, nil); err != nil {
				return err
			}
			cfg := project.Config{Version: project.Version, ProjectName: name.Kebab, ModulePath: modulePath,
				ModulesDir: "internal", JSONCase: jsonCase, Modules: []string{}}
			if err := w.File(project.File, cfg.Encode()); err != nil {
				return err
			}
			if dryRun {
				report(w)
				return nil
			}
			if !skipTidy {
				fmt.Fprintln(w.Out, "\nResolving dependencies (go mod tidy)...")
				tidy := exec.Command("go", "mod", "tidy")
				tidy.Dir, tidy.Stdout, tidy.Stderr = dir, cmd.OutOrStdout(), cmd.ErrOrStderr()
				if err := tidy.Run(); err != nil {
					w.Note("Run go mod tidy in " + dir + " once the network is reachable: " + err.Error())
				}
			} else {
				w.Note("Run go mod tidy in " + dir + " to resolve dependencies.")
			}
			report(w)
			fmt.Fprintf(w.Out, `
Next:
  cd %s
  go-ddd generate module payments
  go-ddd generate aggregate Payment -m payments -f "reference:string:unique amount:money"
  docker compose up -d postgres && cp .env.example .env && make run
`, dir)
			return nil
		},
	}
	cmd.Flags().StringVar(&modulePath, "module-path", "", "Go module path, such as github.com/joonapay/billing (required)")
	cmd.Flags().StringVar(&dir, "dir", "", "folder to create (default: the service name)")
	cmd.Flags().StringVar(&jsonCase, "json-case", "camel", "JSON keys at the edge: camel or snake")
	cmd.Flags().BoolVar(&skipTidy, "skip-tidy", false, "do not run go mod tidy")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print what would be written")
	_ = cmd.MarkFlagRequired("module-path")
	return cmd
}

// writeTree renders every template under dir; keep, when set, picks which.
// "_name" files become ".name" and ".tmpl" is dropped.
func writeTree(w *render.Writer, dir string, data any, keep func(rel string) bool) error {
	names, err := templates.List(dir)
	if err != nil {
		return err
	}
	for _, name := range names {
		rel := strings.TrimSuffix(strings.TrimPrefix(name, dir+"/"), ".tmpl")
		base := filepath.Base(rel)
		if strings.HasPrefix(base, "_") {
			rel = filepath.ToSlash(filepath.Join(filepath.Dir(rel), "."+base[1:]))
		}
		if keep != nil && !keep(rel) {
			continue
		}
		content, err := templates.Render(name, data)
		if err != nil {
			return err
		}
		if err := w.File(rel, content); err != nil {
			return err
		}
	}
	return nil
}

var toolchainVersion = regexp.MustCompile(`^go(\d+)\.(\d+)`)

// goVersion is the running toolchain's major.minor, for go.mod and the Dockerfile.
func goVersion() string {
	m := toolchainVersion.FindStringSubmatch(runtime.Version())
	if m == nil {
		return "1.25"
	}
	return m[1] + "." + m[2]
}

// newUUIDv4 is a random UUID, the service's operation-key namespace.
func newUUIDv4() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

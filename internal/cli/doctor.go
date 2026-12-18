package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/eshe-huli/go-ddd-cli/internal/project"
)

func newDoctor() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Describe the service's layout: what go-ddd finds and what it would generate where",
		Long: `Reports what go-ddd finds: the layout version, the platform, each module and
aggregate, the server's registration markers and the migrations. It is
information for the developer, never a gate: it always exits 0.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			p, err := openProject()
			if err != nil {
				fmt.Fprintln(out, "·", err)
				return nil
			}
			doctor(out, p)
			return nil
		},
	}
}

var goModule = regexp.MustCompile(`(?m)^module\s+(\S+)`)

func doctor(out io.Writer, p *project.Project) {
	ok := func(good bool, msg string, args ...any) {
		mark := "✓"
		if !good {
			mark = "·"
		}
		fmt.Fprintf(out, "%s %s\n", mark, fmt.Sprintf(msg, args...))
	}
	exists := func(rel string) bool {
		_, err := os.Stat(filepath.Join(p.Root, filepath.FromSlash(rel)))
		return err == nil
	}
	contains := func(rel, s string) bool {
		data, err := os.ReadFile(filepath.Join(p.Root, filepath.FromSlash(rel)))
		return err == nil && strings.Contains(string(data), s)
	}

	fmt.Fprintf(out, "%s (%s)\n", p.Config.ProjectName, p.Root)
	ok(!p.Legacy(), "layout version %d (current %d)%s", p.Config.Version, project.Version,
		map[bool]string{true: ": go-ddd upgrade starts the move onto the ring layout", false: ""}[p.Legacy()])
	if p.Legacy() || p.Migrating() || halfMoved(p) {
		left := remaining(p)
		ok(left.empty(), "moving off go-ddd-cli 0.x: %s", left)
	}
	if data, err := os.ReadFile(filepath.Join(p.Root, "go.mod")); err == nil {
		m := goModule.FindSubmatch(data)
		ok(m != nil && string(m[1]) == p.Config.ModulePath, "go.mod module matches .ddd.json (%s)", p.Config.ModulePath)
	} else {
		ok(false, "no go.mod")
	}
	for _, pkg := range []string{"shared/domain", "shared/application", "platform/httpx", "platform/auth",
		"platform/database", "platform/eventbackbone", "platform/operations", "platform/migrate"} {
		ok(exists("internal/"+pkg), "internal/%s", pkg)
	}
	ok(contains("cmd/server/modules.go", "// go-ddd:modules"), "cmd/server/modules.go registers modules (go-ddd:modules marker)")

	entries, _ := os.ReadDir(filepath.Join(p.Root, p.Config.ModulesDir))
	for _, e := range entries {
		if !e.IsDir() || reservedModules[e.Name()] {
			continue
		}
		dir := p.Config.ModulesDir + "/" + e.Name()
		if !exists(dir + "/module.go") {
			continue
		}
		ring := contains(dir+"/module.go", "// go-ddd:routes")
		ok(ring, "module %s: %s", e.Name(),
			map[bool]string{true: "ring layout", false: "0.x layout or hand-written (no go-ddd:routes marker)"}[ring])
		if !ring {
			continue
		}
		wires, _ := filepath.Glob(filepath.Join(p.Root, dir, "wire_*.go"))
		aggs, _ := os.ReadDir(filepath.Join(p.Root, dir, "domain"))
		for _, a := range aggs {
			if !a.IsDir() {
				continue
			}
			wired := false
			for _, f := range wires {
				// wire_payment_attempt.go composes the paymentattempt package.
				wired = wired || strings.ReplaceAll(filepath.Base(f), "_", "") == "wire"+a.Name()+".go"
			}
			ok(wired, "  aggregate %s: %s", a.Name(), map[bool]string{true: "wired", false: "no wire file"}[wired])
		}
	}

	migs, _ := filepath.Glob(filepath.Join(p.Root, "migrations", "*.sql"))
	ok(len(migs) > 0 && gooseMigrations(filepath.Join(p.Root, "migrations")), "migrations: %d goose file(s)", len(migs))
}

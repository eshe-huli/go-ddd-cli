package cli

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/eshe-huli/go-ddd-cli/internal/project"
	"github.com/eshe-huli/go-ddd-cli/internal/render"
	"github.com/eshe-huli/go-ddd-cli/internal/spec"
	"github.com/eshe-huli/go-ddd-cli/internal/templates"
)

func newGenerate() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "generate",
		Aliases: []string{"g"},
		Short:   "Generate a module, an aggregate, a command or a vocabulary",
	}
	cmd.AddCommand(newGenerateModule(), newGenerateAggregate(), newGenerateCommand(), newGenerateVocabulary())
	return cmd
}

// reservedModules are folders and packages the platform owns.
var reservedModules = map[string]bool{
	"shared": true, "platform": true, "connectors": true, "httpx": true, "main": true, "internal": true,
	"cmd": true, "migrations": true, "modules": true, "test": true, "testdata": true, "vendor": true,
}

func moduleNames(s string) (spec.Names, error) {
	n, err := spec.NewNames(s)
	if err != nil {
		return n, fmt.Errorf("module name: %w", err)
	}
	if reservedModules[n.Lower] {
		return n, fmt.Errorf("module %q: %s is taken by the platform; choose another name", s, n.Lower)
	}
	if err := goPackageName(n.Lower); err != nil {
		return n, fmt.Errorf("module %q: %w", s, err)
	}
	return n, nil
}

// generatedNames are identifiers the generated code declares in files that
// import an aggregate's package; a package of the same name would be hidden.
var generatedNames = map[string]bool{
	"arg": true, "c": true, "cmd": true, "ctx": true, "e": true, "ec": true, "err": true, "h": true, "id": true,
	"op": true, "out": true, "r": true, "rec": true, "req": true, "res": true, "s": true, "v": true, "where": true,
}

// goPackageName refuses a package name Go cannot compile or that hides a
// built-in name (error, string, len...) in every file that imports it.
func goPackageName(pkg string) error {
	if token.IsKeyword(pkg) || types.Universe.Lookup(pkg) != nil {
		return fmt.Errorf("%s is a Go keyword or built-in name and cannot name a package; choose a more specific name", pkg)
	}
	return nil
}

func newGenerateModule() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:     "module <name>",
		Short:   "Create a module: composition root, door (contracts.go) and its registration in the server",
		Example: "  go-ddd generate module payments",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := openProject()
			if err != nil {
				return err
			}
			if err := requireCurrent(p); err != nil {
				return err
			}
			m, err := moduleNames(args[0])
			if err != nil {
				return err
			}
			if p.HasModule(m.Lower) {
				return fmt.Errorf("module %s already exists in %s", m.Lower, p.ModuleDir(m.Lower))
			}
			w := &render.Writer{Root: p.Root, DryRun: dryRun, Out: cmd.OutOrStdout()}
			data := struct {
				spec.Names
				ModulePath string
			}{m, p.Config.ModulePath}
			dir := p.ModuleDir(m.Lower)
			for _, f := range []string{"module.go", "contracts.go"} {
				content, err := templates.Render("module/"+f+".tmpl", data)
				if err != nil {
					return err
				}
				if err := w.File(dir+"/"+f, content); err != nil {
					return err
				}
			}
			imp := fmt.Sprintf("%q", p.Config.ModulePath+"/"+dir)
			ok1, err := w.Insert("cmd/server/modules.go", "// go-ddd:imports", imp)
			if err != nil {
				return err
			}
			ok2, err := w.Insert("cmd/server/modules.go", "// go-ddd:modules", m.Lower+".New(k),")
			if err != nil {
				return err
			}
			if !ok1 || !ok2 {
				w.Note(fmt.Sprintf("Register the module in your server: import %s and call %s.New(kernel).Routes(routes).", imp, m.Lower))
			}
			p.AddModule(m.Lower)
			if !dryRun {
				if err := p.Save(); err != nil {
					return err
				}
			}
			report(w)
			fmt.Fprintf(w.Out, "\nNext: go-ddd generate aggregate <Name> -m %s -f \"name:string amount:money\"\n", m.Lower)
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print what would be written")
	return cmd
}

const fieldsHelp = `fields as "name:type[:optional][:unique][:index] ...", types: string (255), text,
int, float (never money), bool, time, date, uuid, money, enum(a,b)`

func newGenerateAggregate() *cobra.Command {
	var module, fields string
	var publicID, dryRun bool
	cmd := &cobra.Command{
		Use:     "aggregate <Name>",
		Aliases: []string{"entity"},
		Short:   "Create an aggregate with its create, read, list, update and archive slice",
		Long: `Creates the aggregate (domain), its commands and queries (application), its
HTTP routes (transport), its storage (infrastructure) and its migration, and
wires it into the module. Every route names a permission; every write runs
once per Idempotency-Key and publishes its events after commit.`,
		Example: `  go-ddd generate aggregate Payment -m payments \
    -f "reference:string:unique amount:money status:enum(pending,captured) customerId:uuid:index note:text:optional" \
    --public-id --dry-run`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := openProject()
			if err != nil {
				return err
			}
			if err := requireCurrent(p); err != nil {
				return err
			}
			agg, err := loadAggregate(p, module, args[0])
			if err != nil {
				return err
			}
			if agg.Fields, err = spec.ParseFields(fields, p.JSONSnake()); err != nil {
				return err
			}
			agg.PublicID = publicID
			agg.Version = time.Now().UTC().Format("20060102150405")
			if err := agg.Check(); err != nil {
				return err
			}
			domainDir := agg.ModuleDir + "/domain/" + agg.Pkg()
			if _, err := os.Stat(filepath.Join(p.Root, domainDir)); err == nil {
				return fmt.Errorf("aggregate %s already exists in %s", agg.Name.Pascal, domainDir)
			}
			w := &render.Writer{Root: p.Root, DryRun: dryRun, Out: cmd.OutOrStdout()}
			if err := writeAggregate(w, agg); err != nil {
				return err
			}
			call := fmt.Sprintf("%s(r, m.k)", agg.Wire())
			ok, err := w.Insert(agg.ModuleDir+"/module.go", "// go-ddd:routes", call)
			if err != nil {
				return err
			}
			if !ok {
				w.Note(fmt.Sprintf("Call %s.%s(routes, kernel) where the module registers its routes;\n"+
					"routes is an httpx.Routes and kernel the *platform.Kernel (see go-ddd upgrade).", agg.Module.Lower, agg.Wire()))
			}
			report(w)
			fmt.Fprintf(w.Out, "\nRoutes: /api/v1/%s (POST, GET, GET /:id, PATCH /:id, DELETE /:id)\nPermissions: %s, %s, %s, %s\n",
				agg.Route(), agg.Perm("create"), agg.Perm("read"), agg.Perm("update"), agg.Perm("archive"))
			return nil
		},
	}
	cmd.Flags().StringVarP(&module, "module", "m", "", "module to add the aggregate to (required)")
	cmd.Flags().StringVarP(&fields, "fields", "f", "", fieldsHelp)
	cmd.Flags().BoolVar(&publicID, "public-id", false, "give callers a random UUIDv4 instead of the internal UUIDv7")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print what would be written")
	_ = cmd.MarkFlagRequired("module")
	return cmd
}

// loadAggregate names an aggregate of an existing module.
func loadAggregate(p *project.Project, module, name string) (spec.Aggregate, error) {
	m, err := moduleNames(module)
	if err != nil {
		return spec.Aggregate{}, err
	}
	if !p.HasModule(m.Lower) {
		return spec.Aggregate{}, fmt.Errorf("no module %s in %s: run go-ddd generate module %s first", m.Lower, p.Config.ModulesDir, m.Lower)
	}
	n, err := spec.NewNames(name)
	if err != nil {
		return spec.Aggregate{}, fmt.Errorf("aggregate name: %w", err)
	}
	if err := goPackageName(n.Lower); err != nil {
		return spec.Aggregate{}, fmt.Errorf("aggregate %q: %w", name, err)
	}
	if generatedNames[n.Lower] {
		return spec.Aggregate{}, fmt.Errorf("aggregate %q: %s is a name the generated code declares beside the aggregate's package; choose a more specific name", name, n.Lower)
	}
	dir := p.ModuleDir(m.Lower)
	pkg, err := packageName(filepath.Join(p.Root, dir))
	if err != nil {
		return spec.Aggregate{}, err
	}
	if pkg != "" {
		m.Lower = pkg
	}
	moduleGo, _ := os.ReadFile(filepath.Join(p.Root, dir, "module.go"))
	return spec.Aggregate{
		ModulePath: p.Config.ModulePath,
		Module:     m,
		ModuleDir:  dir,
		Name:       n,
		Plural:     n.Plural(),
		Exported:   !strings.Contains(string(moduleGo), "// go-ddd:routes"),
		JSONSnake:  p.JSONSnake(),
	}, nil
}

// packageName is the package of the Go files in dir, or "" when it has none.
func packageName(dir string) (string, error) {
	pkgs, err := parser.ParseDir(token.NewFileSet(), dir, func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, parser.PackageClauseOnly)
	if err != nil {
		return "", err
	}
	for name := range pkgs {
		return name, nil
	}
	return "", nil
}

func writeAggregate(w *render.Writer, a spec.Aggregate) error {
	s := a.Name.Snake
	files := []struct{ tmpl, out string }{
		{"aggregate/domain_aggregate.go", "domain/" + a.Pkg() + "/" + s + ".go"},
		{"aggregate/domain_events.go", "domain/" + a.Pkg() + "/events.go"},
		{"aggregate/domain_errors.go", "domain/" + a.Pkg() + "/errors.go"},
		{"aggregate/domain_repository.go", "domain/" + a.Pkg() + "/repository.go"},
		{"aggregate/command_create.go", "application/command/create_" + s + ".go"},
		{"aggregate/command_create_handler.go", "application/command/create_" + s + "_handler.go"},
		{"aggregate/command_update.go", "application/command/update_" + s + ".go"},
		{"aggregate/command_update_handler.go", "application/command/update_" + s + "_handler.go"},
		{"aggregate/command_archive.go", "application/command/archive_" + s + ".go"},
		{"aggregate/command_archive_handler.go", "application/command/archive_" + s + "_handler.go"},
		{"aggregate/query_view.go", "application/query/" + s + "_view.go"},
		{"aggregate/query_get.go", "application/query/get_" + s + ".go"},
		{"aggregate/query_list.go", "application/query/list_" + a.Plural.Snake + ".go"},
		{"aggregate/http_handlers.go", "transport/http/" + s + "_handlers.go"},
		{"aggregate/http_requests.go", "transport/http/" + s + "_requests.go"},
		{"aggregate/http_responses.go", "transport/http/" + s + "_responses.go"},
		{"aggregate/persistence_record.go", "infrastructure/persistence/" + s + "_record.go"},
		{"aggregate/persistence_repository.go", "infrastructure/persistence/" + s + "_repository.go"},
		{"aggregate/persistence_reader.go", "infrastructure/persistence/" + s + "_reader.go"},
		{"aggregate/wire.go", "wire_" + s + ".go"},
	}
	shared := []struct{ tmpl, out string }{
		{"aggregate/shared/command_doc.go", "application/command/doc.go"},
		{"aggregate/shared/query_doc.go", "application/query/doc.go"},
		{"aggregate/shared/http_doc.go", "transport/http/doc.go"},
		{"aggregate/shared/persistence_mapping.go", "infrastructure/persistence/mapping.go"},
	}
	for _, f := range shared {
		content, err := templates.Render(f.tmpl+".tmpl", a)
		if err != nil {
			return err
		}
		if err := w.Ensure(a.ModuleDir+"/"+f.out, content); err != nil {
			return err
		}
	}
	for _, f := range files {
		content, err := templates.Render(f.tmpl+".tmpl", a)
		if err != nil {
			return err
		}
		if err := w.File(a.ModuleDir+"/"+f.out, content); err != nil {
			return err
		}
	}
	for _, f := range a.Enums() {
		if err := writeVocabulary(w, spec.Vocabulary{Aggregate: a, F: f}); err != nil {
			return err
		}
	}
	sql, err := templates.Render("aggregate/migration.sql.tmpl", a)
	if err != nil {
		return err
	}
	return w.File("migrations/"+a.Version+"_create_"+a.Table()+".sql", sql)
}

func writeVocabulary(w *render.Writer, v spec.Vocabulary) error {
	content, err := templates.Render("aggregate/domain_vocabulary.go.tmpl", v)
	if err != nil {
		return err
	}
	return w.File(v.ModuleDir+"/domain/"+v.Pkg()+"/"+v.F.Snake+".go", content)
}

// existingAggregate reads an aggregate's domain package: whether it exists,
// uses public IDs, and which names it already declares.
func existingAggregate(p *project.Project, module, name string) (spec.Aggregate, map[string]bool, error) {
	agg, err := loadAggregate(p, module, name)
	if err != nil {
		return agg, nil, err
	}
	dir := filepath.Join(p.Root, agg.ModuleDir, "domain", agg.Pkg())
	pkgs, err := parser.ParseDir(token.NewFileSet(), dir, nil, 0)
	if err != nil || len(pkgs) == 0 {
		return agg, nil, fmt.Errorf("no aggregate %s in %s: run go-ddd generate aggregate %s -m %s first",
			agg.Name.Pascal, filepath.ToSlash(filepath.Join(agg.ModuleDir, "domain", agg.Pkg())), agg.Name.Pascal, module)
	}
	declared := map[string]bool{}
	found := false
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					declared[d.Name.Name] = true
					if d.Recv != nil && d.Name.Name == "PublicID" {
						agg.PublicID = true
					}
				case *ast.GenDecl:
					for _, s := range d.Specs {
						switch s := s.(type) {
						case *ast.TypeSpec:
							declared[s.Name.Name] = true
							found = found || s.Name.Name == agg.Name.Pascal
						case *ast.ValueSpec:
							for _, n := range s.Names {
								declared[n.Name] = true
							}
						}
					}
				}
			}
		}
	}
	if !found {
		return agg, nil, fmt.Errorf("%s declares no type %s", filepath.ToSlash(filepath.Join(agg.ModuleDir, "domain", agg.Pkg())), agg.Name.Pascal)
	}
	return agg, declared, nil
}

func newGenerateCommand() *cobra.Command {
	var module, aggregate, fields, event string
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "command <Name>",
		Short: "Add a command to an aggregate: domain method and event, handler, route",
		Long: `Adds a named behavior (METHOD): the aggregate's method and its event, the
command and its handler (once per Idempotency-Key, events after commit) and
POST /<aggregates>/:id/<action>. The method refuses until you write its rule.`,
		Example: `  go-ddd generate command CapturePayment -m payments --aggregate Payment -f "capturedAmount:money"
  go-ddd generate command Refund -m payments --aggregate Payment --event Refunded`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := openProject()
			if err != nil {
				return err
			}
			if err := requireCurrent(p); err != nil {
				return err
			}
			agg, declared, err := existingAggregate(p, module, aggregate)
			if err != nil {
				return err
			}
			fs, err := spec.ParseFields(fields, p.JSONSnake())
			if err != nil {
				return err
			}
			c, err := spec.NewCommand(agg, args[0], event, fs)
			if err != nil {
				return err
			}
			for _, taken := range []string{c.Method.Pascal, c.Fact.Pascal, c.NotWritten()} {
				if declared[taken] {
					return fmt.Errorf("the %s package already declares %s; choose another name or pass --event", agg.Pkg(), taken)
				}
			}
			w := &render.Writer{Root: p.Root, DryRun: dryRun, Out: cmd.OutOrStdout()}
			cs := c.Command.Snake
			for _, f := range []struct{ tmpl, out string }{
				{"command/domain_method.go", "domain/" + agg.Pkg() + "/" + c.Method.Snake + ".go"},
				{"command/command.go", "application/command/" + cs + ".go"},
				{"command/command_handler.go", "application/command/" + cs + "_handler.go"},
				{"command/http_endpoint.go", "transport/http/" + cs + ".go"},
			} {
				content, err := templates.Render(f.tmpl+".tmpl", c)
				if err != nil {
					return err
				}
				if err := w.File(agg.ModuleDir+"/"+f.out, content); err != nil {
					return err
				}
			}
			wire := fmt.Sprintf("transporthttp.New%sEndpoint(command.New%sHandler(k.UnitOfWork, k.Receipts, k.Keys, k.Bus, k.Clock, repo), query.NewGet%sHandler(reader)).Routes(r)",
				c.Command.Pascal, c.Command.Pascal, agg.Name.Pascal)
			ok, err := w.Insert(agg.ModuleDir+"/wire_"+agg.Name.Snake+".go", "// go-ddd:commands", wire)
			if err != nil {
				return err
			}
			if !ok {
				w.Note("Wire the command where the aggregate's routes are composed:\n" + wire)
			}
			report(w)
			fmt.Fprintf(w.Out, "\nRoute: POST /api/v1/%s/:id/%s  permission %s  event %s\nWrite the rule in %s/domain/%s/%s.go; until then it answers 422.\n",
				agg.Route(), c.Method.Kebab, c.Operation(), c.EventName(), agg.ModuleDir, agg.Pkg(), c.Method.Snake)
			return nil
		},
	}
	cmd.Flags().StringVarP(&module, "module", "m", "", "module of the aggregate (required)")
	cmd.Flags().StringVar(&aggregate, "aggregate", "", "aggregate the command acts on (required)")
	cmd.Flags().StringVarP(&fields, "fields", "f", "", "the command's "+fieldsHelp)
	cmd.Flags().StringVar(&event, "event", "", "the event's fact, such as Captured (default: the action in the past tense)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print what would be written")
	_ = cmd.MarkFlagRequired("module")
	_ = cmd.MarkFlagRequired("aggregate")
	return cmd
}

func newGenerateVocabulary() *cobra.Command {
	var module, aggregate, values string
	var dryRun bool
	cmd := &cobra.Command{
		Use:     "vocabulary <Name>",
		Aliases: []string{"vocab"},
		Short:   "Add a vocabulary (a named string type with its values) to an aggregate's domain",
		Example: "  go-ddd generate vocabulary Channel -m payments --aggregate Payment --values card,mobile_money",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := openProject()
			if err != nil {
				return err
			}
			if err := requireCurrent(p); err != nil {
				return err
			}
			agg, declared, err := existingAggregate(p, module, aggregate)
			if err != nil {
				return err
			}
			fs, err := spec.ParseFields(args[0]+":enum("+values+")", p.JSONSnake())
			if err != nil {
				return err
			}
			if len(fs) != 1 {
				return errors.New("name one vocabulary")
			}
			if declared[fs[0].Type] {
				return fmt.Errorf("the %s package already declares %s", agg.Pkg(), fs[0].Type)
			}
			w := &render.Writer{Root: p.Root, DryRun: dryRun, Out: cmd.OutOrStdout()}
			if err := writeVocabulary(w, spec.Vocabulary{Aggregate: agg, F: fs[0]}); err != nil {
				return err
			}
			report(w)
			return nil
		},
	}
	cmd.Flags().StringVarP(&module, "module", "m", "", "module of the aggregate (required)")
	cmd.Flags().StringVar(&aggregate, "aggregate", "", "aggregate whose domain package gets the vocabulary (required)")
	cmd.Flags().StringVar(&values, "values", "", "lower_snake values, such as card,mobile_money (required)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print what would be written")
	for _, f := range []string{"module", "aggregate", "values"} {
		_ = cmd.MarkFlagRequired(f)
	}
	return cmd
}

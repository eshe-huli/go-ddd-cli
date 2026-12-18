package cli

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/eshe-huli/go-ddd-cli/internal/project"
	"github.com/eshe-huli/go-ddd-cli/internal/spec"
)

// leftover is the go-ddd-cli 0.x code a service still carries.
type leftover struct {
	dir     string   // the 0.x modules folder
	modules []string // its 0.x modules
	ring    []string // ring-layout modules still in it, to move to internal/
	shared  []string // what shared/ still holds
}

func (l leftover) empty() bool { return len(l.modules) == 0 && len(l.ring) == 0 && len(l.shared) == 0 }

func (l leftover) String() string {
	if l.empty() {
		return "nothing left: go-ddd upgrade closes the move"
	}
	var parts []string
	if len(l.ring) > 0 {
		parts = append(parts, fmt.Sprintf("move %s from %s/ to internal/", strings.Join(l.ring, ", "), l.dir))
	}
	if len(l.modules) > 0 {
		parts = append(parts, fmt.Sprintf("%d module(s) to port in %s/ (%s)", len(l.modules), l.dir, strings.Join(l.modules, ", ")))
	}
	if len(l.shared) > 0 {
		parts = append(parts, "shared/ still holds "+strings.Join(l.shared, ", "))
	}
	return strings.Join(parts, "; ")
}

// remaining finds the go-ddd-cli 0.x code still in the service.
func remaining(p *project.Project) leftover {
	dir := p.Config.ModulesDir
	if m := p.Config.Migration; m != nil {
		dir = m.ModulesDir
	}
	l := leftover{dir: dir, shared: entries(filepath.Join(p.Root, "shared"))}
	if dir == "internal" {
		return l // a ring-layout service: only a stray shared/ is left
	}
	for _, m := range entries(filepath.Join(p.Root, dir)) {
		switch {
		case strings.HasSuffix(m, ".go") || reservedModules[m]:
		case ringModule(p.Root, dir+"/"+m):
			l.ring = append(l.ring, m)
		default:
			l.modules = append(l.modules, m)
		}
	}
	return l
}

// ringModule reports whether a module folder has the ring layout's module.go.
func ringModule(root, dir string) bool {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(dir), "module.go"))
	return err == nil && strings.Contains(string(data), "// go-ddd:routes")
}

// halfMoved reports whether go-ddd 1.0 upgraded the service beside its 0.x
// code: the platform is there, but so are 0.x modules or shared/.
func halfMoved(p *project.Project) bool {
	if p.Legacy() || p.Migrating() || p.Config.ModulesDir == "internal" {
		return false
	}
	l := remaining(p)
	return len(l.modules) > 0 || len(l.shared) > 0
}

// entries lists a folder's subfolders and Go files.
func entries(dir string) []string {
	list, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range list {
		if e.IsDir() || strings.HasSuffix(e.Name(), ".go") {
			names = append(names, e.Name())
		}
	}
	return names
}

// moveSteps tells the developer how to port what is left onto the ring layout.
func moveSteps(p *project.Project, left leftover, first bool) []string {
	var steps []string
	if first {
		steps = append(steps, "Add the platform's dependencies:\n"+
			"go get github.com/gofiber/fiber/v2 gorm.io/gorm gorm.io/driver/postgres github.com/google/uuid \\\n"+
			"  github.com/pressly/goose/v3 github.com/coreos/go-oidc/v3 && go mod tidy")
	}
	if len(left.ring) > 0 {
		var b strings.Builder
		b.WriteString("Move the ring-layout modules out of " + left.dir + "/, so the 0.x modules can be ported under their own names:")
		for _, m := range left.ring {
			fmt.Fprintf(&b, "\ngit mv %s/%s internal/%s", left.dir, m, m)
		}
		fmt.Fprintf(&b, "\nthen replace %s/%s/ with %s/internal/ in their import paths,\nand list each in cmd/server/modules.go (its import and its New), as go-ddd generate module does",
			p.Config.ModulePath, left.dir, p.Config.ModulePath)
		steps = append(steps, b.String())
	}
	for _, m := range left.modules {
		steps = append(steps, portModule(p, left.dir, m))
	}
	if len(left.shared) > 0 {
		var b strings.Builder
		b.WriteString("Replace shared/ with the platform, then delete it:")
		for _, s := range left.shared {
			fmt.Fprintf(&b, "\nshared/%s → %s", s, sharedTarget(strings.TrimSuffix(s, ".go")))
		}
		steps = append(steps, b.String())
	}
	steps = append(steps, serverSteps(p)...)
	steps = append(steps, "The move lands as one change: it merges once "+left.dir+"/ and shared/ are gone, so the service never\n"+
		"ships two platforms. go-ddd doctor shows what is left; go-ddd upgrade closes the move when nothing is.")
	return steps
}

// portModule is one 0.x module's way onto the ring layout.
func portModule(p *project.Project, dir, module string) string {
	var b strings.Builder
	from := dir + "/" + module
	fmt.Fprintf(&b, "Port %s onto internal/%s:\ngo-ddd generate module %s", from, module, module)
	aggs, values, reads := legacyEntities(filepath.Join(p.Root, dir, module))
	for _, a := range aggs {
		fmt.Fprintf(&b, "\ngo-ddd generate aggregate %s -m %s -f %q --dry-run", a.name, module, strings.Join(a.fields, " "))
		for _, r := range a.review {
			fmt.Fprintf(&b, "\n  decide: %s", r)
		}
	}
	if len(reads) > 0 {
		fmt.Fprintf(&b, "\n%s: read models, so queries in application/query, not aggregates", strings.Join(reads, ", "))
	}
	if len(values) > 0 {
		fmt.Fprintf(&b, "\n%s: no ID, so value objects, vocabularies, or the inputs of commands and queries", strings.Join(values, ", "))
	}
	if len(aggs) == 0 && len(reads) == 0 {
		b.WriteString("\nno 0.x entities here: move this code into a ring module, or into the infrastructure of the module it serves")
	}
	fmt.Fprintf(&b, "\nthen move what %s does beyond create, read, update and archive (use cases, services, handlers)\n"+
		"into commands (go-ddd generate command), queries and routes, and delete %s", from, from)
	return b.String()
}

// sharedTarget is what replaces a 0.x shared package.
func sharedTarget(pkg string) string {
	switch pkg {
	case "config":
		return "internal/platform/config: settings validated at boot"
	case "response", "httpx", "apperr", "errors":
		return "internal/platform/httpx: one error writer for domain errors (internal/shared/domain) and the request helpers"
	case "middleware":
		return "internal/platform/httpx routes and execution context, internal/platform/auth"
	case "auth", "authority", "caller", "ory", "hydra", "oidc":
		return "internal/platform/auth: OIDC callers and the permission checker; the service's own rules become the checker"
	case "dbx", "db", "database", "persistence":
		return "internal/platform/database: the unit of work"
	case "migrate", "migrations":
		return "internal/platform/migrate and goose files in migrations/"
	case "messaging", "events", "eventbus", "outbox":
		return "internal/platform/eventbackbone: events after commit, the outbox for other services"
	case "logger", "logging", "log":
		return "internal/platform/observability"
	case "health":
		return "internal/platform/health"
	case "crypto":
		return "internal/platform/crypto"
	}
	return "an adapter: the infrastructure of the module that uses it, or internal/platform if every module needs it"
}

// serverSteps moves the service's entry points onto the platform.
func serverSteps(p *project.Project) []string {
	var steps []string
	server := filepath.Join(p.Root, "cmd", "server")
	if data, err := os.ReadFile(filepath.Join(server, "main.go")); err == nil && !strings.Contains(string(data), "modules(k)") {
		var old []string
		for _, e := range entries(server) {
			if e != "modules.go" {
				old = append(old, "cmd/server/"+e)
			}
		}
		steps = append(steps, "cmd/server is the 0.x server. Once the modules are ported, delete "+strings.Join(old, ", ")+"\n"+
			"and run go-ddd upgrade: it writes the ring-layout server, which serves every module in cmd/server/modules.go.")
	}
	var others []string
	for _, e := range entries(filepath.Join(p.Root, "cmd")) {
		if e != "server" && !strings.HasSuffix(e, ".go") {
			others = append(others, "cmd/"+e)
		}
	}
	if len(others) > 0 {
		steps = append(steps, "Build the other entry points ("+strings.Join(others, ", ")+") on internal/platform\n"+
			"(settings, database, logging) and the modules' contracts instead of shared/ and the 0.x packages.")
	}
	return steps
}

// aggregatePlan is a suggested go-ddd generate aggregate for one 0.x entity.
type aggregatePlan struct {
	name   string
	fields []string
	review []string
}

// legacyEntities reads a 0.x module's domain/entities and its gorm models, and
// suggests each aggregate's fields with what needs a person's decision. Structs
// without an ID are value types; those named as views are read models.
func legacyEntities(moduleDir string) ([]aggregatePlan, []string, []string) {
	pkg := parsePackage(filepath.Join(moduleDir, "domain", "entities"))
	if pkg == nil {
		return nil, nil, nil
	}
	models := gormColumns(filepath.Join(moduleDir, "infrastructure", "persistence"))
	var aggs []aggregatePlan
	var values, reads []string
	pkg.owners = map[string]int{}
	for _, name := range pkg.order {
		if st := pkg.structs[name]; hasField(st, "ID") && !readModel(name) {
			for _, f := range st.Fields.List {
				for _, n := range f.Names {
					pkg.owners[n.Name]++
				}
			}
		}
	}
	for _, name := range pkg.order {
		st := pkg.structs[name]
		switch {
		case !hasField(st, "ID"):
			values = append(values, name)
		case readModel(name):
			reads = append(reads, name)
		default:
			a := planAggregate(name, st, pkg, models[name])
			checkPlan(filepath.Base(moduleDir), &a)
			aggs = append(aggs, a)
		}
	}
	return aggs, values, reads
}

// checkPlan runs go-ddd's own checks on a suggestion, so the printed command
// works as it stands or says why not. An aggregate whose package Go or the
// generated code already uses takes the module's name in front.
func checkPlan(module string, a *aggregatePlan) {
	mod, err := spec.NewNames(module)
	if err != nil {
		return
	}
	check := func(name string) error {
		n, err := spec.NewNames(name)
		if err != nil {
			return err
		}
		fields, err := spec.ParseFields(strings.Join(a.fields, " "), true)
		if err != nil {
			return err
		}
		return spec.Aggregate{Module: mod, Name: n, Plural: n.Plural(), Fields: fields}.Check()
	}
	if n, err := spec.NewNames(a.name); err == nil && spec.Clash(n.Lower) {
		renamed := mod.Pascal + n.Pascal
		a.review = append(a.review, fmt.Sprintf("%s would be package %s, which Go or go-ddd already uses: it is %s here", a.name, n.Lower, renamed))
		a.name = renamed
	}
	if err := check(a.name); err != nil {
		a.review = append(a.review, "go-ddd refuses this as it stands: "+err.Error())
	}
}

// readModel reports whether a struct is named as what a query returns.
func readModel(name string) bool {
	for _, suffix := range []string{"View", "Projection", "Summary", "Report", "Page", "Snapshot", "Listing"} {
		if strings.HasSuffix(name, suffix) && name != suffix {
			return true
		}
	}
	return false
}

// goPackage is what migration planning needs from a Go package.
type goPackage struct {
	structs map[string]*ast.StructType
	order   []string
	named   map[string]bool         // other declared types
	consts  map[string][]constValue // string constants by declared type ("" for untyped)
	owners  map[string]int          // how many aggregates have each field
}

type constValue struct{ name, value string }

func parsePackage(dir string) *goPackage {
	files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	sort.Strings(files)
	pkg := &goPackage{structs: map[string]*ast.StructType{}, named: map[string]bool{}, consts: map[string][]constValue{}}
	fset := token.NewFileSet()
	parsed := false
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		parsed = true
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			switch gd.Tok {
			case token.TYPE:
				for _, s := range gd.Specs {
					ts := s.(*ast.TypeSpec)
					if !ts.Name.IsExported() {
						continue
					}
					if st, ok := ts.Type.(*ast.StructType); ok {
						pkg.structs[ts.Name.Name] = st
						pkg.order = append(pkg.order, ts.Name.Name)
					} else {
						pkg.named[ts.Name.Name] = true
					}
				}
			case token.CONST:
				typ := ""
				for _, s := range gd.Specs {
					vs := s.(*ast.ValueSpec)
					if id, ok := vs.Type.(*ast.Ident); ok {
						typ = id.Name
					} else if len(vs.Values) > 0 {
						typ = ""
					}
					for i, n := range vs.Names {
						if i >= len(vs.Values) {
							continue
						}
						lit, ok := vs.Values[i].(*ast.BasicLit)
						if !ok || lit.Kind != token.STRING {
							continue
						}
						if v, err := strconv.Unquote(lit.Value); err == nil {
							pkg.consts[typ] = append(pkg.consts[typ], constValue{n.Name, v})
						}
					}
				}
			}
		}
	}
	if !parsed {
		return nil
	}
	return pkg
}

func hasField(st *ast.StructType, name string) bool {
	for _, f := range st.Fields.List {
		for _, n := range f.Names {
			if n.Name == name {
				return true
			}
		}
	}
	return false
}

// column is what a 0.x gorm model says about one field.
type column struct{ unique, index, text bool }

// gormColumns reads the 0.x persistence models' gorm tags, keyed by entity
// (ParticipantGormModel and ParticipantModel belong to Participant).
func gormColumns(dir string) map[string]map[string]column {
	out := map[string]map[string]column{}
	pkg := parsePackage(dir)
	if pkg == nil {
		return out
	}
	for _, name := range pkg.order {
		entity := name
		for _, suffix := range []string{"GormModel", "Model", "Record", "Row", "Entity", "Schema"} {
			if e, ok := strings.CutSuffix(name, suffix); ok && e != "" {
				entity = e
				break
			}
		}
		cols := map[string]column{}
		for _, f := range pkg.structs[name].Fields.List {
			if f.Tag == nil {
				continue
			}
			tag, _ := strconv.Unquote(f.Tag.Value)
			var c column
			for _, part := range strings.Split(reflect.StructTag(tag).Get("gorm"), ";") {
				k, v, _ := strings.Cut(strings.TrimSpace(part), ":")
				switch strings.ToLower(k) {
				case "uniqueindex", "unique":
					c.unique = true
				case "index":
					c.index = true
				case "type":
					c.text = strings.EqualFold(v, "text")
				}
			}
			for _, n := range f.Names {
				cols[n.Name] = c
			}
		}
		out[entity] = cols
	}
	return out
}

func planAggregate(name string, st *ast.StructType, pkg *goPackage, cols map[string]column) aggregatePlan {
	a := aggregatePlan{name: name}
	entity, err := spec.NewNames(name)
	if err != nil {
		return a
	}
	money, currency := false, false
	for _, f := range st.Fields.List {
		if len(f.Names) == 0 {
			a.review = append(a.review, fmt.Sprintf("it embeds %s: list the fields that brings", types.ExprString(f.Type)))
			continue
		}
		for _, n := range f.Names {
			if !n.IsExported() {
				continue
			}
			if field, notes, ok := planField(entity, n.Name, f.Type, pkg, cols[n.Name]); ok {
				a.fields = append(a.fields, field)
				a.review = append(a.review, notes...)
				money = money || strings.Contains(field, ":money")
				currency = currency || strings.HasPrefix(field, "currency:")
			}
		}
	}
	if money && currency {
		a.review = append(a.review, "money carries its currency: drop currency unless one amount differs from another")
	}
	return a
}

var enumValue = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// planField suggests one field. It drops what every aggregate already has.
func planField(entity spec.Names, goName string, typ ast.Expr, pkg *goPackage, col column) (string, []string, bool) {
	names, err := spec.NewNames(goName)
	if err != nil || spec.Reserved(names.Snake) || names.Snake == "deleted_at" {
		return "", nil, false
	}
	name := names.Camel
	var notes []string
	if spec.Keyword(name) {
		renamed, _ := spec.NewNames(entity.Pascal + names.Pascal)
		notes = append(notes, fmt.Sprintf("%s is a Go keyword, so it is %s here", name, renamed.Camel))
		name = renamed.Camel
	}
	optional := false
	if star, ok := typ.(*ast.StarExpr); ok {
		optional, typ = true, star.X
	}
	kind := ""
	var candidates []string // vocabulary values that more than one aggregate may share
	vocabulary := func(values []string, changed bool) {
		kind = "enum(" + strings.Join(values, ",") + ")"
		if changed {
			notes = append(notes, fmt.Sprintf("%s's values become lower_snake_case (%s): callers see the new spelling", name, strings.Join(values, ", ")))
		}
	}
	switch t := typ.(type) {
	case *ast.Ident:
		switch t.Name {
		case "string":
			kind = "string"
			if col.text {
				kind = "text"
			}
			// Constants named after the field: ParticipantStatusActive, or
			// StatusActive when no other aggregate here has a Status.
			values, changed, ok := enumValues(pkg.consts[""], entity.Pascal+names.Pascal)
			if !ok {
				shared, sharedChanged, found := enumValues(pkg.consts[""], names.Pascal)
				switch {
				case found && pkg.owners[goName] == 1:
					values, changed, ok = shared, sharedChanged, true
				case found:
					candidates = shared
				}
			}
			if ok {
				vocabulary(values, changed)
			}
		case "bool":
			kind = "bool"
		case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "byte", "rune":
			kind = "int"
		case "float32", "float64":
			kind = "float"
			notes = append(notes, fmt.Sprintf("%s is a float: an amount is money, a rate is an int in basis points", name))
		default:
			if values, changed, ok := enumValues(pkg.consts[t.Name], ""); ok {
				vocabulary(values, changed)
			} else if pkg.structs[t.Name] != nil {
				kind = "text"
				notes = append(notes, fmt.Sprintf("%s holds a %s: a value object or its own aggregate", name, t.Name))
			} else {
				kind = "string"
				notes = append(notes, fmt.Sprintf("%s is a %s: a vocabulary (go-ddd generate vocabulary) or a value object", name, t.Name))
			}
		}
	case *ast.SelectorExpr:
		switch types.ExprString(t) {
		case "time.Time":
			kind = "time"
		case "uuid.UUID":
			kind = "uuid"
			col.index = col.index || (strings.HasSuffix(names.Snake, "_id") && !col.unique)
		case "decimal.Decimal":
			kind = "money"
			notes = append(notes, fmt.Sprintf("%s is a decimal: an amount is money with its currency, a rate is an int in basis points", name))
		case "sql.NullString":
			kind, optional = "string", true
		case "sql.NullTime":
			kind, optional = "time", true
		case "sql.NullInt64", "sql.NullInt32", "sql.NullInt16":
			kind, optional = "int", true
		case "sql.NullBool":
			kind, optional = "bool", true
		case "gorm.DeletedAt":
			return "", nil, false
		default:
			kind = "text"
			notes = append(notes, fmt.Sprintf("%s is a %s: structured data is a value object or its own aggregate", name, types.ExprString(t)))
		}
	default:
		kind = "text"
		notes = append(notes, fmt.Sprintf("%s is a %s: structured data is a value object or its own aggregate", name, types.ExprString(typ)))
	}
	if kind == "string" {
		for _, w := range []string{"status", "state", "type", "kind", "direction", "category"} {
			if names.Snake == w || strings.HasSuffix(names.Snake, "_"+w) {
				if len(candidates) > 0 {
					notes = append(notes, fmt.Sprintf("%s is a plain string: a vocabulary, perhaps enum(%s) from the module's %s constants", name, strings.Join(candidates, ","), names.Pascal))
				} else {
					notes = append(notes, fmt.Sprintf("%s is a plain string: a vocabulary, enum(...) with its values", name))
				}
				break
			}
		}
	}
	if secret(names.Snake) && (kind == "string" || kind == "text") {
		notes = append(notes, fmt.Sprintf("%s looks like a secret: keep a hash or a vault reference, never the value", name))
	}
	field := name + ":" + kind
	if optional {
		field += ":optional"
	}
	switch {
	case col.unique && (kind == "string" || kind == "uuid" || kind == "int" || kind == "time" || kind == "date"):
		field += ":unique"
	case col.unique:
		notes = append(notes, fmt.Sprintf("%s was unique in 0.x; a %s field cannot be", name, strings.SplitN(kind, "(", 2)[0]))
	case col.index:
		field += ":index"
	}
	return field, notes, true
}

// secret reports whether a field seems to hold a secret's value, not a hash of
// it or a reference to where it is kept.
func secret(snake string) bool {
	words := strings.Split(snake, "_")
	for _, w := range words {
		switch w {
		case "hash", "hashed", "digest", "fingerprint", "ref", "reference", "env", "id", "url", "path", "version", "prefix", "hint", "last4":
			return false
		}
	}
	flat := strings.Join(words, "")
	for _, w := range []string{"secret", "password", "apikey", "privatekey", "token"} {
		if strings.Contains(flat, w) {
			return true
		}
	}
	return false
}

// enumValues finds a vocabulary's values: all the given constants, or those
// named after the field (ParticipantStatusActive for Participant.Status).
func enumValues(consts []constValue, prefix string) (values []string, changed, ok bool) {
	seen := map[string]bool{}
	for _, c := range consts {
		if prefix != "" && (!strings.HasPrefix(c.name, prefix) || c.name == prefix) {
			continue
		}
		v := c.value
		if n, err := spec.NewNames(v); err == nil {
			v = n.Snake
		}
		if !enumValue.MatchString(v) {
			return nil, false, false
		}
		changed = changed || v != c.value
		if !seen[v] {
			seen[v] = true
			values = append(values, v)
		}
	}
	return values, changed, len(values) >= 2
}

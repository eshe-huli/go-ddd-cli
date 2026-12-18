// Package render writes generated files: Go source is formatted and its
// unused imports dropped, existing files are never overwritten, and a dry
// run only reports what would happen.
package render

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Writer writes into a service's root.
type Writer struct {
	Root   string
	DryRun bool
	Out    io.Writer

	// Skipped lists files that existed and were kept as they are.
	Skipped []string
	// Manual lists steps go-ddd could not do, for the developer.
	Manual []string
}

// File writes content to rel unless the file exists. Go files are formatted first.
func (w *Writer) File(rel string, content []byte) error {
	full := filepath.Join(w.Root, filepath.FromSlash(rel))
	if _, err := os.Stat(full); err == nil {
		w.Skipped = append(w.Skipped, rel)
		fmt.Fprintf(w.Out, "  keep    %s (exists)\n", rel)
		return nil
	}
	if strings.HasSuffix(rel, ".go") {
		formatted, err := Go(content)
		if err != nil {
			return fmt.Errorf("generate %s: %w", rel, err)
		}
		content = formatted
	}
	if w.DryRun {
		fmt.Fprintf(w.Out, "  create  %s\n", rel)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(full, content, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(w.Out, "  create  %s\n", rel)
	return nil
}

// Ensure writes content to rel only if the file is missing, and says nothing
// when it exists: for files several generators share, such as a package's doc.go.
func (w *Writer) Ensure(rel string, content []byte) error {
	if _, err := os.Stat(filepath.Join(w.Root, filepath.FromSlash(rel))); err == nil {
		return nil
	}
	return w.File(rel, content)
}

// Insert puts text on the lines before the line holding marker in rel, with
// the marker's indentation. It does nothing when the text is already there,
// and reports false when the file or the marker is missing.
func (w *Writer) Insert(rel, marker, text string) (bool, error) {
	full := filepath.Join(w.Root, filepath.FromSlash(rel))
	data, err := os.ReadFile(full)
	if err != nil {
		return false, nil
	}
	src := string(data)
	idx := strings.Index(src, marker)
	if idx < 0 {
		return false, nil
	}
	if strings.Contains(src, strings.TrimSpace(text)) {
		return true, nil
	}
	lineStart := strings.LastIndex(src[:idx], "\n") + 1
	indent := src[lineStart:idx]
	if strings.TrimSpace(indent) != "" {
		indent = ""
	}
	var b strings.Builder
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		b.WriteString(indent + line + "\n")
	}
	out := []byte(src[:lineStart] + b.String() + src[lineStart:])
	if strings.HasSuffix(rel, ".go") {
		// Format only: the file may be mid-edit (an import before its use).
		if out, err = format.Source(out); err != nil {
			return false, fmt.Errorf("update %s: %w\n%s", rel, err, numbered(out))
		}
	}
	if w.DryRun {
		fmt.Fprintf(w.Out, "  update  %s\n", rel)
		return true, nil
	}
	if err := os.WriteFile(full, out, 0o644); err != nil {
		return false, err
	}
	fmt.Fprintf(w.Out, "  update  %s\n", rel)
	return true, nil
}

// Note records a step the developer must take.
func (w *Writer) Note(step string) { w.Manual = append(w.Manual, step) }

// Go drops unused imports and formats Go source. A template that renders
// invalid Go fails here, with the line, instead of in the service.
func Go(src []byte) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("%w\n%s", err, numbered(src))
	}
	used := map[string]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok {
				used[id.Name] = true
			}
		}
		return true
	})
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			continue
		}
		kept := gen.Specs[:0]
		for _, spec := range gen.Specs {
			imp := spec.(*ast.ImportSpec)
			name := importName(imp)
			if name == "_" || name == "." || used[name] {
				kept = append(kept, spec)
			}
		}
		gen.Specs = kept
	}
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, file); err != nil {
		return nil, err
	}
	// format.Node leaves the empty lines of dropped imports; format again to close them.
	return format.Source(dropEmptyImport(buf.Bytes()))
}

var versionSuffix = regexp.MustCompile(`^v[0-9]+$`)

func importName(imp *ast.ImportSpec) string {
	if imp.Name != nil {
		return imp.Name.Name
	}
	p, _ := strconv.Unquote(imp.Path.Value)
	base := path.Base(p)
	if versionSuffix.MatchString(base) {
		base = path.Base(path.Dir(p))
	}
	return strings.TrimPrefix(base, "go-")
}

var emptyImport = regexp.MustCompile(`(?m)^import \(\s*\)\n`)
var blankRuns = regexp.MustCompile(`(?m)^import \(\n(\s*\n)+`)

func dropEmptyImport(src []byte) []byte {
	src = emptyImport.ReplaceAll(src, nil)
	src = blankRuns.ReplaceAll(src, []byte("import (\n"))
	return regexp.MustCompile(`\n(\t*\n)+\)`).ReplaceAll(src, []byte("\n)"))
}

func numbered(src []byte) string {
	var b strings.Builder
	for i, line := range strings.Split(string(src), "\n") {
		fmt.Fprintf(&b, "%4d  %s\n", i+1, line)
	}
	return b.String()
}

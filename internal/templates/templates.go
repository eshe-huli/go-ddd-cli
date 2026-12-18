// Package templates holds the files go-ddd generates. Logic lives in
// internal/spec; templates only place what spec computed.
package templates

import (
	"bytes"
	"embed"
	"fmt"
	"strings"
	"text/template"
)

//go:embed all:files
var files embed.FS

var funcs = template.FuncMap{
	"join":  strings.Join,
	"lower": strings.ToLower,
	"quote": func(s string) string { return fmt.Sprintf("%q", s) },
}

// Render executes the template at files/<name> with data.
func Render(name string, data any) ([]byte, error) {
	src, err := files.ReadFile("files/" + name)
	if err != nil {
		return nil, err
	}
	t, err := template.New(name).Funcs(funcs).Option("missingkey=error").Parse(string(src))
	if err != nil {
		return nil, fmt.Errorf("parse template %s: %w", name, err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("render %s: %w", name, err)
	}
	return buf.Bytes(), nil
}

// List returns the template names under dir, for generating a whole tree.
func List(dir string) ([]string, error) {
	var names []string
	var walk func(string) error
	walk = func(d string) error {
		entries, err := files.ReadDir("files/" + d)
		if err != nil {
			return err
		}
		for _, e := range entries {
			p := d + "/" + e.Name()
			if e.IsDir() {
				if err := walk(p); err != nil {
					return err
				}
				continue
			}
			names = append(names, p)
		}
		return nil
	}
	return names, walk(dir)
}

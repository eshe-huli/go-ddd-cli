package generator

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"text/template"

	"github.com/benbarten/go-ddd-cli/internal/utils"
)

// TemplateData holds all data passed to templates
type TemplateData struct {
	ProjectName    string
	ModulePath     string
	ModuleName     string
	ModuleNamePascal string
	ModuleNameSnake  string
	EntityName     string
	EntityNamePascal string
	EntityNameCamel  string
	EntityNameSnake  string
	EntityNamePlural string
	EntityNamePluralPascal string
	EntityNamePluralSnake  string
	Fields         []utils.Field
	NeedsTime      bool
	NeedsUUID      bool
	NeedsDecimal   bool
	UsecaseName    string
	UsecaseNamePascal string
	ServiceName    string
	ServiceNamePascal string
	EventName      string
	EventNamePascal string
	QueryName      string
	QueryNamePascal string
}

// NewTemplateData creates template data from common parameters
func NewTemplateData(cfg *utils.ProjectConfig, moduleName, entityName string, fields []utils.Field) TemplateData {
	entityPlural := utils.Pluralize(entityName)
	return TemplateData{
		ProjectName:            cfg.ProjectName,
		ModulePath:             cfg.ModulePath,
		ModuleName:             moduleName,
		ModuleNamePascal:       utils.ToPascalCase(moduleName),
		ModuleNameSnake:        utils.ToSnakeCase(moduleName),
		EntityName:             entityName,
		EntityNamePascal:       utils.ToPascalCase(entityName),
		EntityNameCamel:        utils.ToCamelCase(entityName),
		EntityNameSnake:        utils.ToSnakeCase(entityName),
		EntityNamePlural:       entityPlural,
		EntityNamePluralPascal: utils.ToPascalCase(entityPlural),
		EntityNamePluralSnake:  utils.ToSnakeCase(entityPlural),
		Fields:                 fields,
		NeedsTime:              utils.NeedsTimeImport(fields),
		NeedsUUID:              utils.NeedsUUIDImport(fields),
		NeedsDecimal:           utils.NeedsDecimalImport(fields),
	}
}

// RenderTemplate renders a template string with the given data
func RenderTemplate(tmplContent string, data interface{}) (string, error) {
	funcMap := template.FuncMap{
		"pascal":   utils.ToPascalCase,
		"camel":    utils.ToCamelCase,
		"snake":    utils.ToSnakeCase,
		"kebab":    utils.ToKebabCase,
		"plural":   utils.Pluralize,
		"lower":    func(s string) string { return s },
	}

	tmpl, err := template.New("tmpl").Funcs(funcMap).Parse(tmplContent)
	if err != nil {
		return "", fmt.Errorf("template parse error: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("template execute error: %w", err)
	}

	return buf.String(), nil
}

// WriteFile creates directories and writes a file
func WriteFile(path, content string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	if _, err := os.Stat(path); err == nil {
		fmt.Printf("  ⚠ SKIP (exists): %s\n", path)
		return nil
	}

	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return err
	}

	fmt.Printf("  ✅ CREATE: %s\n", path)
	return nil
}

// GenerateFromTemplate renders and writes a template
func GenerateFromTemplate(tmplContent, outputPath string, data interface{}) error {
	content, err := RenderTemplate(tmplContent, data)
	if err != nil {
		return err
	}
	return WriteFile(outputPath, content)
}

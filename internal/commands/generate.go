package commands

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/benbarten/go-ddd-cli/internal/generator"
	"github.com/benbarten/go-ddd-cli/internal/templates"
	"github.com/benbarten/go-ddd-cli/internal/utils"
	"github.com/spf13/cobra"
)

func NewGenerateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "generate",
		Aliases: []string{"g"},
		Short:   "Generate DDD components",
	}

	cmd.AddCommand(newGenModuleCmd())
	cmd.AddCommand(newGenEntityCmd())
	cmd.AddCommand(newGenUsecaseCmd())
	cmd.AddCommand(newGenServiceCmd())
	cmd.AddCommand(newGenEventCmd())
	cmd.AddCommand(newGenQueryCmd())
	cmd.AddCommand(newGenAllCmd())

	return cmd
}

// --- Module ---
func newGenModuleCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "module <name>",
		Short: "Generate a new module",
		Args:  cobra.ExactArgs(1),
		RunE:  runGenModule,
	}
}

func runGenModule(cmd *cobra.Command, args []string) error {
	moduleName := args[0]
	cfg, root, err := utils.LoadConfig()
	if err != nil {
		return err
	}

	fmt.Printf("📦 Generating module: %s\n\n", moduleName)

	dirs := []string{
		"domain/entities",
		"domain/value_objects",
		"domain/events",
		"domain/repositories",
		"domain/services",
		"application/commands",
		"application/queries",
		"application/dto",
		"application/usecases",
		"application/services",
		"infrastructure/persistence",
		"infrastructure/http",
	}

	for _, d := range dirs {
		path := filepath.Join(root, "modules", moduleName, d)
		os.MkdirAll(path, 0755)
		fmt.Printf("  📁 CREATE: %s\n", path)
	}

	// Add to config
	for _, m := range cfg.Modules {
		if m == moduleName {
			fmt.Printf("\n⚠ Module %s already registered\n", moduleName)
			return nil
		}
	}
	cfg.Modules = append(cfg.Modules, moduleName)
	utils.SaveConfig(root, cfg)

	fmt.Printf("\n✅ Module %s created!\n", moduleName)
	return nil
}

// --- Entity ---
func newGenEntityCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "entity <name>",
		Short: "Generate an entity with full CRUD",
		Args:  cobra.ExactArgs(1),
		RunE:  runGenEntity,
	}
	cmd.Flags().StringP("module", "m", "", "Module name (required)")
	cmd.Flags().StringP("fields", "f", "", "Field definitions")
	cmd.MarkFlagRequired("module")
	return cmd
}

func runGenEntity(cmd *cobra.Command, args []string) error {
	entityName := args[0]
	moduleName, _ := cmd.Flags().GetString("module")
	fieldsStr, _ := cmd.Flags().GetString("fields")

	cfg, root, err := utils.LoadConfig()
	if err != nil {
		return err
	}

	fields, err := utils.ParseFields(fieldsStr)
	if err != nil {
		return err
	}

	return generateEntity(cfg, root, moduleName, entityName, fields)
}

func generateEntity(cfg *utils.ProjectConfig, root, moduleName, entityName string, fields []utils.Field) error {
	fmt.Printf("🏗️  Generating entity: %s in module: %s\n\n", entityName, moduleName)

	data := generator.NewTemplateData(cfg, moduleName, entityName, fields)

	moduleDir := filepath.Join(root, "modules", moduleName)

	type tmplFile struct {
		tmplPath string
		outPath  string
	}

	files := []tmplFile{
		{"entity/entity.go.tmpl", filepath.Join(moduleDir, "domain", "entities", utils.ToSnakeCase(entityName)+".go")},
		{"entity/repository.go.tmpl", filepath.Join(moduleDir, "domain", "repositories", utils.ToSnakeCase(entityName)+"_repository.go")},
		{"entity/events.go.tmpl", filepath.Join(moduleDir, "domain", "events", utils.ToSnakeCase(entityName)+"_events.go")},
		{"entity/create_request.go.tmpl", filepath.Join(moduleDir, "application", "dto", "create_"+utils.ToSnakeCase(entityName)+"_request.go")},
		{"entity/update_request.go.tmpl", filepath.Join(moduleDir, "application", "dto", "update_"+utils.ToSnakeCase(entityName)+"_request.go")},
		{"entity/response.go.tmpl", filepath.Join(moduleDir, "application", "dto", utils.ToSnakeCase(entityName)+"_response.go")},
		{"entity/pagination.go.tmpl", filepath.Join(moduleDir, "application", "dto", "pagination.go")},
		{"entity/usecase.go.tmpl", filepath.Join(moduleDir, "application", "usecases", utils.ToSnakeCase(entityName)+"_usecase.go")},
		{"entity/service.go.tmpl", filepath.Join(moduleDir, "application", "services", utils.ToSnakeCase(entityName)+"_service.go")},
		{"entity/gorm_model.go.tmpl", filepath.Join(moduleDir, "infrastructure", "persistence", utils.ToSnakeCase(entityName)+"_gorm_model.go")},
		{"entity/mapper.go.tmpl", filepath.Join(moduleDir, "infrastructure", "persistence", utils.ToSnakeCase(entityName)+"_mapper.go")},
		{"entity/repository_impl.go.tmpl", filepath.Join(moduleDir, "infrastructure", "persistence", utils.ToSnakeCase(entityName)+"_repository_impl.go")},
		{"entity/handler.go.tmpl", filepath.Join(moduleDir, "infrastructure", "http", utils.ToSnakeCase(entityName)+"_handler.go")},
		{"entity/routes.go.tmpl", filepath.Join(moduleDir, "infrastructure", "http", utils.ToSnakeCase(entityName)+"_routes.go")},
		{"entity/module.go.tmpl", filepath.Join(moduleDir, "module.go")},
	}

	for _, f := range files {
		tmplContent, err := templates.ReadTemplate(templates.EntityTemplates, f.tmplPath)
		if err != nil {
			return fmt.Errorf("failed to read template %s: %w", f.tmplPath, err)
		}
		if err := generator.GenerateFromTemplate(tmplContent, f.outPath, data); err != nil {
			return fmt.Errorf("failed to generate %s: %w", f.outPath, err)
		}
	}

	fmt.Printf("\n✅ Entity %s generated in module %s!\n", entityName, moduleName)
	return nil
}

// --- Usecase ---
func newGenUsecaseCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "usecase <name>",
		Short: "Generate a usecase",
		Args:  cobra.ExactArgs(1),
		RunE:  runGenUsecase,
	}
	cmd.Flags().StringP("module", "m", "", "Module name (required)")
	cmd.MarkFlagRequired("module")
	return cmd
}

func runGenUsecase(cmd *cobra.Command, args []string) error {
	name := args[0]
	moduleName, _ := cmd.Flags().GetString("module")
	_, root, err := utils.LoadConfig()
	if err != nil {
		return err
	}

	fmt.Printf("🏗️  Generating usecase: %s\n\n", name)

	data := generator.TemplateData{
		UsecaseName:       name,
		UsecaseNamePascal: utils.ToPascalCase(name),
	}

	tmplContent, err := templates.ReadTemplate(templates.UsecaseTemplates, "usecase/usecase.go.tmpl")
	if err != nil {
		return err
	}

	outPath := filepath.Join(root, "modules", moduleName, "application", "usecases", utils.ToSnakeCase(name)+"_usecase.go")
	return generator.GenerateFromTemplate(tmplContent, outPath, data)
}

// --- Service ---
func newGenServiceCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "service <name>",
		Short: "Generate a domain service",
		Args:  cobra.ExactArgs(1),
		RunE:  runGenService,
	}
	cmd.Flags().StringP("module", "m", "", "Module name (required)")
	cmd.MarkFlagRequired("module")
	return cmd
}

func runGenService(cmd *cobra.Command, args []string) error {
	name := args[0]
	moduleName, _ := cmd.Flags().GetString("module")
	_, root, err := utils.LoadConfig()
	if err != nil {
		return err
	}

	fmt.Printf("🏗️  Generating service: %s\n\n", name)

	data := generator.TemplateData{
		ServiceName:       name,
		ServiceNamePascal: utils.ToPascalCase(name),
	}

	tmplContent, err := templates.ReadTemplate(templates.ServiceTemplates, "service/service.go.tmpl")
	if err != nil {
		return err
	}

	outPath := filepath.Join(root, "modules", moduleName, "domain", "services", utils.ToSnakeCase(name)+"_service.go")
	return generator.GenerateFromTemplate(tmplContent, outPath, data)
}

// --- Event ---
func newGenEventCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "event <name>",
		Short: "Generate a domain event",
		Args:  cobra.ExactArgs(1),
		RunE:  runGenEvent,
	}
	cmd.Flags().StringP("module", "m", "", "Module name (required)")
	cmd.MarkFlagRequired("module")
	return cmd
}

func runGenEvent(cmd *cobra.Command, args []string) error {
	name := args[0]
	moduleName, _ := cmd.Flags().GetString("module")
	_, root, err := utils.LoadConfig()
	if err != nil {
		return err
	}

	fmt.Printf("🏗️  Generating event: %s\n\n", name)

	data := generator.TemplateData{
		EventName:       name,
		EventNamePascal: utils.ToPascalCase(name),
	}

	tmplContent, err := templates.ReadTemplate(templates.EventTemplates, "event/event.go.tmpl")
	if err != nil {
		return err
	}

	outPath := filepath.Join(root, "modules", moduleName, "domain", "events", utils.ToSnakeCase(name)+"_events.go")
	return generator.GenerateFromTemplate(tmplContent, outPath, data)
}

// --- Query ---
func newGenQueryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "query <name>",
		Short: "Generate a query",
		Args:  cobra.ExactArgs(1),
		RunE:  runGenQuery,
	}
	cmd.Flags().StringP("module", "m", "", "Module name (required)")
	cmd.MarkFlagRequired("module")
	return cmd
}

func runGenQuery(cmd *cobra.Command, args []string) error {
	name := args[0]
	moduleName, _ := cmd.Flags().GetString("module")
	_, root, err := utils.LoadConfig()
	if err != nil {
		return err
	}

	fmt.Printf("🏗️  Generating query: %s\n\n", name)

	data := generator.TemplateData{
		QueryName:       name,
		QueryNamePascal: utils.ToPascalCase(name),
	}

	tmplContent, err := templates.ReadTemplate(templates.QueryTemplates, "query/query.go.tmpl")
	if err != nil {
		return err
	}

	outPath := filepath.Join(root, "modules", moduleName, "application", "queries", utils.ToSnakeCase(name)+"_query.go")
	return generator.GenerateFromTemplate(tmplContent, outPath, data)
}

// --- All ---
func newGenAllCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "all <name>",
		Short: "Generate complete CRUD (entity + all layers)",
		Args:  cobra.ExactArgs(1),
		RunE:  runGenAll,
	}
	cmd.Flags().StringP("module", "m", "", "Module name (required)")
	cmd.Flags().StringP("fields", "f", "", "Field definitions")
	cmd.MarkFlagRequired("module")
	return cmd
}

func runGenAll(cmd *cobra.Command, args []string) error {
	entityName := args[0]
	moduleName, _ := cmd.Flags().GetString("module")
	fieldsStr, _ := cmd.Flags().GetString("fields")

	cfg, root, err := utils.LoadConfig()
	if err != nil {
		return err
	}

	fields, err := utils.ParseFields(fieldsStr)
	if err != nil {
		return err
	}

	return generateEntity(cfg, root, moduleName, entityName, fields)
}

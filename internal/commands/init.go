package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/benbarten/go-ddd-cli/internal/generator"
	"github.com/benbarten/go-ddd-cli/internal/templates"
	"github.com/benbarten/go-ddd-cli/internal/utils"
	"github.com/spf13/cobra"
)

func NewInitCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init <project-name>",
		Short: "Initialize a new Go DDD project",
		Args:  cobra.ExactArgs(1),
		RunE:  runInit,
	}
}

func runInit(cmd *cobra.Command, args []string) error {
	projectName := args[0]
	modulePath := fmt.Sprintf("github.com/benbarten/%s", projectName)
	projectDir := projectName

	fmt.Printf("🚀 Initializing Go DDD project: %s\n\n", projectName)

	cfg := &utils.ProjectConfig{
		ProjectName: projectName,
		ModulePath:  modulePath,
		Modules:     []string{},
	}

	data := generator.TemplateData{
		ProjectName: projectName,
		ModulePath:  modulePath,
	}

	// Create directories
	dirs := []string{
		"cmd/server",
		"shared/config",
		"shared/response",
		"modules",
	}
	for _, d := range dirs {
		os.MkdirAll(filepath.Join(projectDir, d), 0755)
	}

	// Generate files from templates
	type tmplFile struct {
		tmplPath string
		outPath  string
	}

	files := []tmplFile{
		{"init/main.go.tmpl", "cmd/server/main.go"},
		{"init/config.go.tmpl", "shared/config/config.go"},
		{"init/response.go.tmpl", "shared/response/response.go"},
		{"init/dockerfile.tmpl", "Dockerfile"},
		{"init/docker_compose.tmpl", "docker-compose.yml"},
		{"init/env.tmpl", ".env.example"},
		{"init/env.tmpl", ".env"},
		{"init/go.mod.tmpl", "go.mod"},
	}

	for _, f := range files {
		tmplContent, err := templates.ReadTemplate(templates.InitTemplates, f.tmplPath)
		if err != nil {
			return fmt.Errorf("failed to read template %s: %w", f.tmplPath, err)
		}
		outPath := filepath.Join(projectDir, f.outPath)
		if err := generator.GenerateFromTemplate(tmplContent, outPath, data); err != nil {
			return fmt.Errorf("failed to generate %s: %w", f.outPath, err)
		}
	}

	// Write .ddd.json
	cfgData, _ := json.MarshalIndent(cfg, "", "  ")
	cfgPath := filepath.Join(projectDir, utils.ConfigFile)
	os.WriteFile(cfgPath, cfgData, 0644)
	fmt.Printf("  ✅ CREATE: %s\n", cfgPath)

	// Write .gitignore
	gitignore := "bin/\n.env\n*.exe\ntmp/\nvendor/\n"
	generator.WriteFile(filepath.Join(projectDir, ".gitignore"), gitignore)

	fmt.Printf("\n✅ Project %s initialized!\n", projectName)
	fmt.Printf("\nNext steps:\n")
	fmt.Printf("  cd %s\n", projectName)
	fmt.Printf("  go mod tidy\n")
	fmt.Printf("  ddd generate module <name>\n")
	fmt.Printf("  ddd generate entity <name> -m <module> -f \"name:string\"\n")

	return nil
}

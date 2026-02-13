package commands

import (
	"fmt"
	"path/filepath"

	"github.com/benbarten/go-ddd-cli/internal/generator"
	"github.com/benbarten/go-ddd-cli/internal/templates"
	"github.com/benbarten/go-ddd-cli/internal/utils"
	"github.com/spf13/cobra"
)

func NewDeployCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "deploy",
		Short: "Generate deployment files (Dockerfile, docker-compose, K8s manifests)",
		RunE:  runDeploy,
	}
}

func runDeploy(cmd *cobra.Command, args []string) error {
	cfg, root, err := utils.LoadConfig()
	if err != nil {
		return err
	}

	fmt.Println("🚀 Generating deployment files...\n")

	data := generator.TemplateData{
		ProjectName: cfg.ProjectName,
		ModulePath:  cfg.ModulePath,
	}

	// Dockerfile
	tmplContent, err := templates.ReadTemplate(templates.InitTemplates, "init/dockerfile.tmpl")
	if err != nil {
		return err
	}
	generator.GenerateFromTemplate(tmplContent, filepath.Join(root, "Dockerfile"), data)

	// docker-compose
	tmplContent, err = templates.ReadTemplate(templates.InitTemplates, "init/docker_compose.tmpl")
	if err != nil {
		return err
	}
	generator.GenerateFromTemplate(tmplContent, filepath.Join(root, "docker-compose.yml"), data)

	// K8s
	tmplContent, err = templates.ReadTemplate(templates.DeployTemplates, "deploy/k8s_deployment.yaml.tmpl")
	if err != nil {
		return err
	}
	generator.GenerateFromTemplate(tmplContent, filepath.Join(root, "k8s", "deployment.yaml"), data)

	fmt.Println("\n✅ Deployment files generated!")
	return nil
}

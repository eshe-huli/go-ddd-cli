package commands

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/benbarten/go-ddd-cli/internal/utils"
	"github.com/spf13/cobra"
)

func NewDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check project health",
		RunE:  runDoctor,
	}
}

func runDoctor(cmd *cobra.Command, args []string) error {
	fmt.Println("🩺 Running project health check...\n")

	cfg, root, err := utils.LoadConfig()
	if err != nil {
		fmt.Println("❌ Not in a DDD project directory")
		return err
	}

	issues := 0

	// Check go.mod
	if _, err := os.Stat(filepath.Join(root, "go.mod")); os.IsNotExist(err) {
		fmt.Println("❌ go.mod not found")
		issues++
	} else {
		fmt.Println("✅ go.mod exists")
	}

	// Check main.go
	if _, err := os.Stat(filepath.Join(root, "cmd", "server", "main.go")); os.IsNotExist(err) {
		fmt.Println("❌ cmd/server/main.go not found")
		issues++
	} else {
		fmt.Println("✅ cmd/server/main.go exists")
	}

	// Check shared packages
	for _, pkg := range []string{"shared/config", "shared/response"} {
		if _, err := os.Stat(filepath.Join(root, pkg)); os.IsNotExist(err) {
			fmt.Printf("❌ %s not found\n", pkg)
			issues++
		} else {
			fmt.Printf("✅ %s exists\n", pkg)
		}
	}

	// Check modules
	fmt.Printf("\n📦 Registered modules: %d\n", len(cfg.Modules))
	for _, mod := range cfg.Modules {
		modDir := filepath.Join(root, "modules", mod)
		if _, err := os.Stat(modDir); os.IsNotExist(err) {
			fmt.Printf("  ❌ Module %s: directory missing\n", mod)
			issues++
		} else {
			// Check module.go
			if _, err := os.Stat(filepath.Join(modDir, "module.go")); os.IsNotExist(err) {
				fmt.Printf("  ⚠ Module %s: module.go missing\n", mod)
			} else {
				fmt.Printf("  ✅ Module %s: OK\n", mod)
			}
		}

		// Check DDD layers
		for _, layer := range []string{"domain", "application", "infrastructure"} {
			if _, err := os.Stat(filepath.Join(modDir, layer)); os.IsNotExist(err) {
				fmt.Printf("    ❌ %s/%s: missing\n", mod, layer)
				issues++
			}
		}
	}

	fmt.Println()
	if issues == 0 {
		fmt.Println("✅ Project is healthy!")
	} else {
		fmt.Printf("⚠ Found %d issue(s)\n", issues)
	}

	return nil
}

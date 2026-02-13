package commands

import (
	"fmt"

	"github.com/benbarten/go-ddd-cli/internal/utils"
	"github.com/spf13/cobra"
)

func NewScaffoldCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "scaffold <name>",
		Short: "Generate a complete module with entity (module + entity + all CRUD)",
		Args:  cobra.ExactArgs(1),
		RunE:  runScaffold,
	}
	cmd.Flags().StringP("fields", "f", "", "Field definitions")
	return cmd
}

func runScaffold(cmd *cobra.Command, args []string) error {
	name := args[0]
	fieldsStr, _ := cmd.Flags().GetString("fields")

	cfg, root, err := utils.LoadConfig()
	if err != nil {
		return err
	}

	fields, err := utils.ParseFields(fieldsStr)
	if err != nil {
		return err
	}

	fmt.Printf("🏗️  Scaffolding module: %s\n\n", name)

	// Create module first
	moduleCmd := newGenModuleCmd()
	moduleCmd.SetArgs([]string{name})
	if err := moduleCmd.RunE(moduleCmd, []string{name}); err != nil {
		return err
	}

	// Generate entity
	return generateEntity(cfg, root, name, name, fields)
}

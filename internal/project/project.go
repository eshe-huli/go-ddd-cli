// Package project reads and writes .ddd.json, the record of what go-ddd
// generated in a service and where it put it.
package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// File is the project file at the service's root.
const File = ".ddd.json"

// Version is the layout this go-ddd writes. Version 0 is go-ddd-cli 0.x:
// modules/<m>/{domain/entities,application/usecases,infrastructure/...}.
const Version = 1

// Config is the content of .ddd.json.
type Config struct {
	Version     int      `json:"version"`
	ProjectName string   `json:"projectName"`
	ModulePath  string   `json:"modulePath"`
	ModulesDir  string   `json:"modulesDir,omitempty"`
	JSONCase    string   `json:"jsonCase,omitempty"`
	Modules     []string `json:"modules"`
	// Migration is set while the service moves off go-ddd-cli 0.x.
	Migration *Migration `json:"migration,omitempty"`
}

// Migration records where a service kept its go-ddd-cli 0.x modules while it
// moves them onto the ring layout. go-ddd upgrade clears it once that folder
// and shared/ are gone.
type Migration struct {
	ModulesDir string `json:"modulesDir"`
}

// Project is a service go-ddd generates into.
type Project struct {
	Root   string
	Config Config
}

// ErrNotFound means no .ddd.json was found from the directory up.
var ErrNotFound = errors.New("no " + File + " here or above: run go-ddd init first, or cd into the service")

// Find looks for .ddd.json from dir up to the filesystem root.
func Find(dir string) (*Project, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	for {
		data, err := os.ReadFile(filepath.Join(dir, File))
		if err == nil {
			var c Config
			if err := json.Unmarshal(data, &c); err != nil {
				return nil, fmt.Errorf("read %s: %w", filepath.Join(dir, File), err)
			}
			if c.ModulesDir == "" {
				c.ModulesDir = "modules" // version 0 kept modules there
			}
			return &Project{Root: dir, Config: c}, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, ErrNotFound
		}
		dir = parent
	}
}

// Legacy reports whether the project still has go-ddd-cli 0.x's layout and no platform.
func (p *Project) Legacy() bool { return p.Config.Version < Version }

// Migrating reports whether the service still moves off go-ddd-cli 0.x.
func (p *Project) Migrating() bool { return p.Config.Migration != nil }

// JSONSnake reports whether the service's JSON keys are snake_case.
func (p *Project) JSONSnake() bool { return p.Config.JSONCase == "snake" }

// ModuleDir is the module's folder, relative to the root.
func (p *Project) ModuleDir(module string) string {
	return filepath.ToSlash(filepath.Join(p.Config.ModulesDir, module))
}

// HasModule reports whether the module's folder exists.
func (p *Project) HasModule(module string) bool {
	info, err := os.Stat(filepath.Join(p.Root, p.ModuleDir(module)))
	return err == nil && info.IsDir()
}

// AddModule records a module in the config.
func (p *Project) AddModule(module string) {
	if !slices.Contains(p.Config.Modules, module) {
		p.Config.Modules = append(p.Config.Modules, module)
	}
}

// Encode is the file's content.
func (c Config) Encode() []byte {
	data, _ := json.MarshalIndent(c, "", "  ")
	return append(data, '\n')
}

// Save writes .ddd.json.
func (p *Project) Save() error {
	return os.WriteFile(filepath.Join(p.Root, File), p.Config.Encode(), 0o644)
}

package modules

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Manifest represents a module manifest
type Manifest struct {
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	Description  string   `json:"description"`
	Author       string   `json:"author"`
	Website      string   `json:"website"`
	Depends      []string `json:"depends"`
	Data         []string `json:"data"`
	AutoInstall  bool     `json:"auto_install"`
	Category     string   `json:"category"`
	License      string   `json:"license"`
	Application  bool     `json:"application"`
}

// Discoverer discovers and loads modules
type Discoverer struct {
	modulePath string
	modules    map[string]*Module
}

// Module represents a discovered module
type Module struct {
	Name     string
	Path     string
	Manifest *Manifest
	State    string
}

// NewDiscoverer creates a new module discoverer
func NewDiscoverer(modulePath string) *Discoverer {
	return &Discoverer{
		modulePath: modulePath,
		modules:    make(map[string]*Module),
	}
}

// Discover discovers all modules in the module path
func (d *Discoverer) Discover() error {
	return filepath.Walk(d.modulePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Check if this is a module directory (contains __manifest__.json)
		manifestPath := filepath.Join(path, "__manifest__.json")
		if _, err := os.Stat(manifestPath); os.IsNotExist(err) {
			return nil
		}

		// Read manifest
		manifest, err := d.readManifest(manifestPath)
		if err != nil {
			return fmt.Errorf("failed to read manifest at %s: %w", manifestPath, err)
		}

		// Create module
		mod := &Module{
			Name:     filepath.Base(path),
			Path:     path,
			Manifest: manifest,
			State:    "uninstalled",
		}

		d.modules[mod.Name] = mod
		return filepath.SkipDir
	})
}

// GetModule returns a module by name
func (d *Discoverer) GetModule(name string) (*Module, error) {
	module, exists := d.modules[name]
	if !exists {
		return nil, fmt.Errorf("module %s not found", name)
	}
	return module, nil
}

// ListModules returns all discovered modules
func (d *Discoverer) ListModules() []*Module {
	modules := make([]*Module, 0, len(d.modules))
	for _, mod := range d.modules {
		modules = append(modules, mod)
	}
	return modules
}

// ResolveDependencies resolves module dependencies
func (d *Discoverer) ResolveDependencies(moduleName string) ([]string, error) {
	_, err := d.GetModule(moduleName)
	if err != nil {
		return nil, err
	}

	visited := make(map[string]bool)
	var resolved []string

	var resolve func(name string) error
	resolve = func(name string) error {
		if visited[name] {
			return nil
		}
		visited[name] = true

		mod, err := d.GetModule(name)
		if err != nil {
			return fmt.Errorf("dependency %s not found", name)
		}

		// Resolve dependencies first
		for _, dep := range mod.Manifest.Depends {
			if err := resolve(dep); err != nil {
				return err
			}
		}

		resolved = append(resolved, name)
		return nil
	}

	if err := resolve(moduleName); err != nil {
		return nil, err
	}

	return resolved, nil
}

// DetectCircularDependencies detects circular dependencies
func (d *Discoverer) DetectCircularDependencies() error {
	visited := make(map[string]bool)
	recStack := make(map[string]bool)

	var hasCycle func(name string) bool
	hasCycle = func(name string) bool {
		visited[name] = true
		recStack[name] = true

		mod, err := d.GetModule(name)
		if err != nil {
			return false
		}

		for _, dep := range mod.Manifest.Depends {
			if !visited[dep] {
				if hasCycle(dep) {
					return true
				}
			} else if recStack[dep] {
				return true
			}
		}

		recStack[name] = false
		return false
	}

	for name := range d.modules {
		if !visited[name] {
			if hasCycle(name) {
				return fmt.Errorf("circular dependency detected involving module: %s", name)
			}
		}
	}

	return nil
}

func (d *Discoverer) readManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}

	return &manifest, nil
}


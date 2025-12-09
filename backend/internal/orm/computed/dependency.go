package computed

import (
	"fmt"
	"sync"
)

// DependencyGraph tracks field dependencies for computed fields
type DependencyGraph struct {
	dependencies map[string][]string // field -> dependencies
	dependents   map[string][]string // field -> dependents
	mu           sync.RWMutex
}

var globalGraph *DependencyGraph
var once sync.Once

// GetGraph returns the global dependency graph
func GetGraph() *DependencyGraph {
	once.Do(func() {
		globalGraph = &DependencyGraph{
			dependencies: make(map[string][]string),
			dependents:   make(map[string][]string),
		}
	})
	return globalGraph
}

// AddDependency adds a dependency relationship
func (g *DependencyGraph) AddDependency(field string, dependsOn []string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.dependencies[field] = dependsOn

	// Update dependents
	for _, dep := range dependsOn {
		if g.dependents[dep] == nil {
			g.dependents[dep] = []string{}
		}
		// Check if field is already in dependents
		found := false
		for _, d := range g.dependents[dep] {
			if d == field {
				found = true
				break
			}
		}
		if !found {
			g.dependents[dep] = append(g.dependents[dep], field)
		}
	}
}

// GetDependencies returns dependencies for a field
func (g *DependencyGraph) GetDependencies(field string) []string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.dependencies[field]
}

// GetDependents returns fields that depend on the given field
func (g *DependencyGraph) GetDependents(field string) []string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.dependents[field]
}

// GetAllDependents returns all fields that need recomputation when a field changes
func (g *DependencyGraph) GetAllDependents(field string) []string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	visited := make(map[string]bool)
	var result []string

	var traverse func(f string)
	traverse = func(f string) {
		if visited[f] {
			return
		}
		visited[f] = true

		dependents := g.dependents[f]
		for _, dep := range dependents {
			if !visited[dep] {
				result = append(result, dep)
				traverse(dep)
			}
		}
	}

	traverse(field)
	return result
}

// ValidateDependencies validates that there are no circular dependencies
func (g *DependencyGraph) ValidateDependencies() error {
	g.mu.RLock()
	defer g.mu.RUnlock()

	visited := make(map[string]bool)
	recStack := make(map[string]bool)

	var hasCycle func(field string) bool
	hasCycle = func(field string) bool {
		visited[field] = true
		recStack[field] = true

		deps := g.dependencies[field]
		for _, dep := range deps {
			if !visited[dep] {
				if hasCycle(dep) {
					return true
				}
			} else if recStack[dep] {
				return true
			}
		}

		recStack[field] = false
		return false
	}

	for field := range g.dependencies {
		if !visited[field] {
			if hasCycle(field) {
				return fmt.Errorf("circular dependency detected involving field: %s", field)
			}
		}
	}

	return nil
}

// Clear clears all dependencies
func (g *DependencyGraph) Clear() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.dependencies = make(map[string][]string)
	g.dependents = make(map[string][]string)
}


package computed

import (
	"fmt"
	"sort"
	"sync"
)

// RelatedDependency tracks cross-model dependencies
type RelatedDependency struct {
	SourceModel string
	SourceField string
	TargetModel string
	RelField    string
	TargetField string
}

// DependencyGraph tracks field dependencies for computed fields
type DependencyGraph struct {
	dependencies      map[string][]string            // field -> dependencies
	dependents        map[string][]string            // field -> dependents
	relatedDependents map[string][]RelatedDependency // source_model.field -> related dependencies
	mu                sync.RWMutex
}

var globalGraph *DependencyGraph
var once sync.Once

// GetGraph returns the global dependency graph
func GetGraph() *DependencyGraph {
	once.Do(func() {
		globalGraph = &DependencyGraph{
			dependencies:      make(map[string][]string),
			dependents:        make(map[string][]string),
			relatedDependents: make(map[string][]RelatedDependency),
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

// TopologicalOrder returns all field keys in dependency order: every field is
// emitted after the fields it depends on. Ties are broken lexically so the
// result is deterministic regardless of Go map iteration order.
func (g *DependencyGraph) TopologicalOrder() []string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	// Collect every node referenced by the dependency edges.
	nodes := make(map[string]bool)
	for field, deps := range g.dependencies {
		nodes[field] = true
		for _, dep := range deps {
			nodes[dep] = true
		}
	}

	keys := make([]string, 0, len(nodes))
	for node := range nodes {
		keys = append(keys, node)
	}
	sort.Strings(keys)

	// edge dep -> field (dep must be processed before field).
	inDegree := make(map[string]int, len(keys))
	edges := make(map[string][]string, len(keys))
	for field, deps := range g.dependencies {
		for _, dep := range deps {
			edges[dep] = append(edges[dep], field)
			inDegree[field]++
		}
	}

	var order []string
	ready := make([]string, 0, len(keys))
	for _, key := range keys {
		if inDegree[key] == 0 {
			ready = append(ready, key)
		}
	}
	sort.Strings(ready)

	for len(ready) > 0 {
		node := ready[0]
		ready = ready[1:]
		order = append(order, node)

		next := append([]string(nil), edges[node]...)
		sort.Strings(next)
		for _, dependent := range next {
			inDegree[dependent]--
			if inDegree[dependent] == 0 {
				ready = append(ready, dependent)
				sort.Strings(ready)
			}
		}
	}

	// A cycle or unreachable node should not happen after ValidateDependencies,
	// but append any leftovers defensively so no field is silently dropped.
	if len(order) != len(keys) {
		for _, key := range keys {
			if !containsString(order, key) {
				order = append(order, key)
			}
		}
	}

	return order
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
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

// AddRelatedDependency adds a cross-model dependency
func (g *DependencyGraph) AddRelatedDependency(sourceModel, sourceField, targetModel, relField, targetField string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	key := fmt.Sprintf("%s.%s", sourceModel, sourceField)
	g.relatedDependents[key] = append(g.relatedDependents[key], RelatedDependency{
		SourceModel: sourceModel,
		SourceField: sourceField,
		TargetModel: targetModel,
		RelField:    relField,
		TargetField: targetField,
	})
}

// GetRelatedDependencies returns related dependencies for a field
func (g *DependencyGraph) GetRelatedDependencies(sourceModel, sourceField string) []RelatedDependency {
	g.mu.RLock()
	defer g.mu.RUnlock()

	key := fmt.Sprintf("%s.%s", sourceModel, sourceField)
	return g.relatedDependents[key]
}

// Clear clears all dependencies
func (g *DependencyGraph) Clear() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.dependencies = make(map[string][]string)
	g.dependents = make(map[string][]string)
	g.relatedDependents = make(map[string][]RelatedDependency)
}

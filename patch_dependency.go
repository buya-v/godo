package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	content, err := os.ReadFile("backend/internal/orm/computed/dependency.go")
	if err != nil {
		panic(err)
	}
	
	str := string(content)
	
	// Add struct and related maps
	structAdd := `// RelatedDependency tracks cross-model dependencies
type RelatedDependency struct {
	SourceModel string
	SourceField string
	TargetModel string
	RelField    string
	TargetField string
}

// DependencyGraph tracks field dependencies for computed fields
type DependencyGraph struct {
	dependencies      map[string][]string // field -> dependencies
	dependents        map[string][]string // field -> dependents
	relatedDependents map[string][]RelatedDependency // source_model.field -> related dependencies
	mu                sync.RWMutex
}`
	str = strings.Replace(str, "// DependencyGraph tracks field dependencies for computed fields\ntype DependencyGraph struct {\n\tdependencies map[string][]string // field -> dependencies\n\tdependents   map[string][]string // field -> dependents\n\tmu           sync.RWMutex\n}", structAdd, 1)
	
	// Update GetGraph
	getGraphAdd := `			dependencies:      make(map[string][]string),
			dependents:        make(map[string][]string),
			relatedDependents: make(map[string][]RelatedDependency),`
	str = strings.Replace(str, "\t\t\tdependencies: make(map[string][]string),\n\t\t\tdependents:   make(map[string][]string),", getGraphAdd, 1)
	
	// Update Clear
	clearAdd := `	g.dependencies = make(map[string][]string)
	g.dependents = make(map[string][]string)
	g.relatedDependents = make(map[string][]RelatedDependency)`
	str = strings.Replace(str, "\tg.dependencies = make(map[string][]string)\n\tg.dependents = make(map[string][]string)", clearAdd, 1)

	// Add methods
	methodsAdd := `// AddRelatedDependency adds a cross-model dependency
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

// Clear clears all dependencies`
	str = strings.Replace(str, "// Clear clears all dependencies", methodsAdd, 1)

	os.WriteFile("backend/internal/orm/computed/dependency.go", []byte(str), 0644)
	fmt.Println("dependency.go patched")
}

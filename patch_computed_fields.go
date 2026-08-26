package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	content, err := os.ReadFile("backend/internal/models/computed_fields.go")
	if err != nil {
		panic(err)
	}
	
	str := string(content)
	
	replaceTarget := `		for fieldName, field := range model.Fields() {
			if field.Compute() != "" && len(field.Depends()) > 0 {
				fullFieldName := fmt.Sprintf("%s.%s", model.Name(), fieldName)
				graph.AddDependency(fullFieldName, field.Depends())
			}
		}`
		
	replacement := `		for fieldName, field := range model.Fields() {
			if field.Compute() != "" && len(field.Depends()) > 0 {
				fullFieldName := fmt.Sprintf("%s.%s", model.Name(), fieldName)
				graph.AddDependency(fullFieldName, field.Depends())
				
				// Resolve related dependencies
				for _, dep := range field.Depends() {
					parts := strings.Split(dep, ".")
					if len(parts) > 1 {
						relFieldName := parts[0]
						targetFieldName := parts[1]
						
						relField, ok := model.Fields()[relFieldName]
						if ok && (relField.Type() == "many2one" || relField.Type() == "one2many" || relField.Type() == "many2many") {
							targetModelName := relField.Relation()
							if targetModelName != "" {
								// When targetModelName.targetFieldName changes, update model.Name().fieldName by finding records via relFieldName
								graph.AddRelatedDependency(targetModelName, targetFieldName, model.Name(), relFieldName, fieldName)
							}
						}
					}
				}
			}
		}`

	str = strings.Replace(str, replaceTarget, replacement, 1)

	os.WriteFile("backend/internal/models/computed_fields.go", []byte(str), 0644)
	fmt.Println("computed_fields.go patched")
}

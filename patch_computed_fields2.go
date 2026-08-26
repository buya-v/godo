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
	
	replaceTarget := `						if ok && (relField.Type() == "many2one" || relField.Type() == "one2many" || relField.Type() == "many2many") {`
	replacement := `						if ok && relField.Type() == "many2one" {`

	str = strings.Replace(str, replaceTarget, replacement, 1)

	os.WriteFile("backend/internal/models/computed_fields.go", []byte(str), 0644)
	fmt.Println("computed_fields.go patched 2")
}

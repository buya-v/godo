package rest

import (
	"testing"
)

// TestFunctionalProductManagement tests the complete product management workflow
// NOTE: This test requires a running server at localhost:8081
// For isolated tests, use TestFunctionalProductManagementSimple instead
func TestFunctionalProductManagement(t *testing.T) {
	t.Skip("Skipping - requires running server. Use TestFunctionalProductManagementSimple for isolated tests")
}

// TestFunctionalModuleManagement tests module installation/uninstallation
// NOTE: This test requires a running server at localhost:8081
func TestFunctionalModuleManagement(t *testing.T) {
	t.Skip("Skipping - requires running server. Use TestFunctionalModuleManagementSimple for isolated tests")
}

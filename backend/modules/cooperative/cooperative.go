// Package cooperative provides cooperative management functionality
// supporting Primary and Joint cooperatives with full membership
// lifecycle, governance, and document management.
package cooperative

import (
	// Import models package to trigger init() registration
	_ "github.com/buya-v/godo/modules/cooperative/models"
)

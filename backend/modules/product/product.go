package product

import (
	// Import models package to trigger init() functions that register models
	_ "github.com/buya-v/godo/modules/product/models"
	// post_install.go is in the same package, so its init() will run automatically
)


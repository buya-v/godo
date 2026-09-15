package mail

import (
	// Import models to register them
	_ "github.com/buya-v/godo/modules/mail/models"
)

// This file imports the models package to trigger its init() function
// which registers the module's models in the registry.

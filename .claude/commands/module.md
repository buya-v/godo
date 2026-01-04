# Create/Modify Module

Work on module: $ARGUMENTS

## Module Structure

Modules live in `backend/modules/<name>/`:

```
<module_name>/
├── __manifest__.json    # Module metadata
├── models/              # Model definitions
│   └── <model>.go
├── data/                # Seed data
│   ├── <model>_data.xml
│   └── security.xml     # Access rights & record rules
├── views/               # View definitions
│   └── <model>_views.xml
└── migrations/          # Module-specific migrations (optional)
```

## Manifest Format

```json
{
  "name": "Module Name",
  "version": "1.0",
  "description": "What this module does",
  "author": "Author Name",
  "website": "https://example.com",
  "category": "Category",
  "depends": ["base"],
  "data": [
    "security.xml",
    "data/initial_data.xml",
    "views/model_views.xml"
  ],
  "application": true,
  "auto_install": false,
  "license": "LGPL-3"
}
```

## Creating a New Module

1. Create directory structure in `backend/modules/<name>/`
2. Create `__manifest__.json` with dependencies
3. Define models in `models/` directory
4. Add security rules in `data/security.xml`
5. Add views in `views/` directory
6. Register models in `backend/internal/models/loader.go` if core
7. Test installation via Apps page or API

## Module Operations

```bash
# Install module
curl -X POST http://localhost:8081/api/v1/modules/<name>/install \
  -H "Authorization: Bearer $TOKEN"

# Uninstall module
curl -X POST http://localhost:8081/api/v1/modules/<name>/uninstall \
  -H "Authorization: Bearer $TOKEN"

# List modules
curl http://localhost:8081/api/v1/modules \
  -H "Authorization: Bearer $TOKEN"
```

## Important Notes

- The `base` module cannot be uninstalled
- Modules with dependents cannot be uninstalled until dependents are removed
- Menu visibility depends on module installation state

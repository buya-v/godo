# Migration Notes

This directory (`~/godo`) contains a copy of the godo project code.

## Migration Date
Tue Dec  9 20:00:15 +08 2025

## Source Location
Original location: `/Users/buv/odoo_development/odoo18`

## What Was Copied
- All source code (backend, frontend, addons, odoo)
- All documentation files (*.md)
- Configuration files
- Scripts and utilities
- GitHub workflows (.github)

## What Was Excluded
- `.git` directory (git history not copied)
- `node_modules` (can be regenerated with `npm install`)
- Test artifacts (*.test files)
- Coverage reports (coverage/)
- Benchmark results (benchmarks/)
- Build artifacts (*.out files)

## Project Structure
- **backend/**: Go backend code (26MB, 73 Go files)
- **frontend/**: React/TypeScript frontend (536KB, 49 TS/TSX files)
- **addons/**: Odoo addons (886MB)
- **odoo/**: Odoo core (94MB)
- **Documentation**: 48 markdown files

## Next Steps
1. Initialize git repository if needed:
   ```bash
   cd ~/godo
   git init
   git add .
   git commit -m "Initial commit - migrated from odoo_development/odoo18"
   ```

2. Install dependencies:
   ```bash
   # Backend (if using Go modules)
   cd backend
   go mod download
   
   # Frontend
   cd frontend
   npm install
   ```

3. Update any hardcoded paths in configuration files

4. Verify the project structure and functionality

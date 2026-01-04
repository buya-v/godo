# Implement Feature

Implement the following feature: $ARGUMENTS

## Process

1. **Understand the requirement**
   - Clarify any ambiguities before starting
   - Identify affected models, APIs, and UI components

2. **Plan the implementation**
   - List the files that need to be created or modified
   - Consider security implications (access rights, record rules)
   - Think about edge cases and error handling

3. **Backend implementation** (if needed)
   - Add/modify models in `backend/internal/models/`
   - Add migrations in `backend/migrations/` if schema changes
   - Add API endpoints in `backend/internal/api/rest/`
   - Add tests for new functionality

4. **Frontend implementation** (if needed)
   - Add/modify components in `frontend/src/components/`
   - Add/modify pages in `frontend/src/pages/`
   - Update API client if new endpoints
   - Handle loading and error states

5. **Testing**
   - Run `go build ./...` to verify backend compiles
   - Run `go test ./...` for backend tests
   - Test manually via the UI or curl

6. **Verify**
   - Rebuild Docker container if needed: `docker compose build backend && docker compose restart backend`
   - Test the feature end-to-end

## Checklist
- [ ] No `any` types in TypeScript
- [ ] All errors handled explicitly
- [ ] Security considered (who can access this?)
- [ ] Tests added for critical paths

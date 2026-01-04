# Fix Bug

Fix the following issue: $ARGUMENTS

## Process

1. **Reproduce the bug**
   - Understand the exact steps to reproduce
   - Check backend logs: `docker compose logs -f backend`
   - Check browser console for frontend errors

2. **Locate the root cause**
   - Search for relevant code using grep/glob
   - Add debug logging if needed
   - Check recent changes that might have introduced the bug

3. **Implement the fix**
   - Make the minimal change needed to fix the issue
   - Don't refactor unrelated code
   - Consider if similar bugs might exist elsewhere

4. **Test the fix**
   - Verify the original issue is resolved
   - Check for regressions in related functionality
   - Run existing tests: `go test ./...`

5. **Clean up**
   - Remove any debug logging added during investigation
   - Rebuild if needed: `docker compose build backend && docker compose restart backend`

## Common Issues

### Backend
- Check security context (is user authenticated/superuser?)
- Check database queries (correct table name, field names?)
- Check JSON serialization (field tags, null handling)

### Frontend
- Check API response handling (loading/error states)
- Check TypeScript types match API response
- Check component props and state management

### Docker
- Stale container? Run: `docker compose build backend --no-cache && docker compose restart backend`
- Check container logs: `docker compose logs backend --tail 50`

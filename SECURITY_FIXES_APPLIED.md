# Security Fixes Applied

## Issues Fixed

### 1. Test User Has Full Access
**Problem**: Test user (`test/test`) was getting full access like admin.

**Root Causes**:
- Test user might have been created with ID 1 (superuser bypass)
- Default security policy was ALLOW when no rights defined
- Access rights might not have been loaded correctly

**Fixes Applied**:
1. ✅ Changed default security policy to **DENY** (secure by default)
2. ✅ Added check to ensure test user is NOT ID 1
3. ✅ If test user is ID 1, delete and recreate with explicit ID > 1
4. ✅ Clean up existing group assignments before assigning to test group
5. ✅ Reload access rights after test security setup

### 2. Empty Model Dropdown
**Problem**: When creating access rights, the model dropdown was empty.

**Root Cause**: Models were registered in the registry but not inserted into the `ir_model` database table.

**Fix Applied**:
1. ✅ Created `BootstrapModels()` function to populate `ir_model` table
2. ✅ Automatically creates `ir_model` entries for all registered models on startup
3. ✅ Models are now available in the dropdown

---

## Changes Made

### Backend Files Modified:

1. **`backend/internal/security/access_rights.go`**
   - Changed default policy from `return true, nil` to `return false, nil`
   - Now denies access by default when no rights are defined

2. **`backend/internal/models/test_security.go`**
   - Added check to ensure test user is not ID 1
   - If test user is ID 1, delete and recreate with explicit ID
   - Clean up existing group assignments before assigning
   - Added access restrictions for `ir.model.access` and `ir.rule`

3. **`backend/internal/models/bootstrap_models.go`** (NEW)
   - Creates `ir_model` entries for all registered models
   - Ensures models are available in database for access rights

4. **`backend/cmd/server/main.go`**
   - Added `BootstrapModels()` call before access rights bootstrap
   - Reordered security service initialization
   - Reload access rights after test security setup

---

## Test User Setup

The test user is now properly configured with **limited permissions**:

- **Username**: `test`
- **Password**: `test`
- **User ID**: NOT 1 (ensures no superuser bypass)
- **Group**: "Test Group"

### Permissions:
- ✅ `res.partner`: READ ONLY
- ✅ `res.company`: READ + WRITE (no create/delete)
- ❌ `res.users`: NO ACCESS
- ❌ `ir.model.access`: NO ACCESS
- ❌ `ir.rule`: NO ACCESS

---

## Verification

After restarting the backend, verify:

1. **Models in Database**:
   ```sql
   SELECT id, model, name FROM ir_model ORDER BY model;
   ```
   Should show all registered models.

2. **Test User**:
   ```sql
   SELECT id, login, name FROM res_users WHERE login = 'test';
   ```
   Should show test user with ID > 1.

3. **Test User Groups**:
   ```sql
   SELECT u.login, g.name 
   FROM res_users u
   JOIN res_groups_users_rel rgu ON u.id = rgu.uid
   JOIN res_groups g ON rgu.gid = g.id
   WHERE u.login = 'test';
   ```
   Should show "Test Group".

4. **Test Group Permissions**:
   ```sql
   SELECT im.model, ima.perm_read, ima.perm_write, ima.perm_create, ima.perm_unlink
   FROM ir_model_access ima
   JOIN ir_model im ON ima.model_id = im.id
   JOIN res_groups g ON ima.group_id = g.id
   WHERE g.name = 'Test Group';
   ```
   Should show limited permissions.

---

## Testing Steps

1. **Restart backend server** (already done)
2. **Login as test/test** in frontend
3. **Verify limited access**:
   - Can view partners ✅
   - Cannot create/edit/delete partners ❌
   - Can view and edit companies ✅
   - Cannot create/delete companies ❌
   - Cannot view users ❌
4. **Login as admin/admin**:
   - Should have full access to everything ✅
5. **Create access rights**:
   - Model dropdown should now be populated ✅
   - Can select any model ✅

---

## Status

✅ **All fixes applied and backend restarted**

The security system should now properly restrict the test user and the model dropdown should be populated.


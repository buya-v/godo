# Security Testing Guide

## Test User Setup

A test user has been created with **limited permissions** to test the security system:

- **Username**: `test`
- **Password**: `test`
- **Permissions**:
  - `res.partner`: **Read only** (cannot create, edit, or delete)
  - `res.company`: **Read and Write** (cannot create or delete)
  - `res.users`: **No access** (cannot read, create, edit, or delete)

## Testing Steps

### 1. Test Login
1. Log out if logged in as admin
2. Log in with `test/test`
3. Verify login succeeds

### 2. Test Partners (Read Only)
1. Navigate to Partners page
2. **Should work**: View partners list
3. **Should fail**: 
   - Create button should be hidden or show error
   - Edit button should be hidden or show error
   - Delete button should be hidden or show error

### 3. Test Companies (Read/Write, No Create/Delete)
1. Navigate to Companies page
2. **Should work**: 
   - View companies list
   - Edit existing companies
3. **Should fail**:
   - Create button should be hidden or show error
   - Delete button should be hidden or show error

### 4. Test Users (No Access)
1. Navigate to Users page (Home)
2. **Should fail**: 
   - Should show "access denied" error
   - Cannot view users list

### 5. Test Access Rights Page
1. Navigate to Access Rights page
2. **Should fail**: 
   - Test user should not have access to security settings
   - Should show permission error

## Expected Behavior

### Backend Enforcement
- All API calls should return `403 Forbidden` or `access denied` errors when permission is denied
- Search operations should return empty results if no read permission
- Create/Update/Delete operations should fail with permission errors

### Frontend Behavior
- Buttons should be hidden if user lacks permission (using PermissionGuard)
- Error messages should be displayed when operations fail
- Pages should show "access denied" if user cannot read the model

## Admin User

The admin user (`admin/admin`) should have **full access** to everything:
- User ID: 1
- Bypasses all security checks (superuser)
- Can access all models and operations

## Verification

To verify security is working:

1. **Login as test user**: Should succeed
2. **Try to create a partner**: Should fail with permission error
3. **Try to view users**: Should fail with access denied
4. **Try to edit a company**: Should succeed
5. **Try to delete a company**: Should fail with permission error

## Debugging

If test user has full access like admin:

1. Check if user ID is 1 (superuser bypass)
2. Check if access rights are loaded correctly
3. Check if user is assigned to correct group
4. Check if access rights are properly configured in database

## Database Queries

Check test user permissions:
```sql
SELECT u.id, u.login, u.name, g.name as group_name
FROM res_users u
LEFT JOIN res_groups_users_rel rgu ON u.id = rgu.uid
LEFT JOIN res_groups g ON rgu.gid = g.id
WHERE u.login = 'test';

SELECT ima.name, im.model, g.name as group_name, 
       ima.perm_read, ima.perm_write, ima.perm_create, ima.perm_unlink
FROM ir_model_access ima
JOIN ir_model im ON ima.model_id = im.id
LEFT JOIN res_groups g ON ima.group_id = g.id
WHERE g.name = 'Test Group';
```


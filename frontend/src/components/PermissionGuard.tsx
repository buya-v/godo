import React, { useEffect, useState } from 'react';
import { Alert, Box, CircularProgress } from '@mui/material';
import { usePermissions } from '../hooks/usePermissions';

export type Permission = 'read' | 'write' | 'create' | 'unlink';

interface PermissionGuardProps {
  model: string;
  permission: Permission;
  children: React.ReactNode;
  fallback?: React.ReactNode;
  showError?: boolean;
}

const PermissionGuard: React.FC<PermissionGuardProps> = ({
  model,
  permission,
  children,
  fallback = null,
  showError = true,
}) => {
  const { hasPermission, checkPermission, loading } = usePermissions();
  const [hasAccess, setHasAccess] = useState<boolean | null>(null);

  useEffect(() => {
    const check = async () => {
      // First check synchronously (from cache)
      const cached = hasPermission(model, permission);
      if (cached !== undefined) {
        setHasAccess(cached);
      } else {
        // If not in cache, check asynchronously
        const result = await checkPermission(model, permission);
        setHasAccess(result);
      }
    };

    check();
  }, [model, permission, hasPermission, checkPermission]);

  if (loading || hasAccess === null) {
    return (
      <Box display="flex" justifyContent="center" alignItems="center" minHeight={100}>
        <CircularProgress size={24} />
      </Box>
    );
  }

  if (!hasAccess) {
    if (showError) {
      return (
        <Alert severity="error" sx={{ m: 2 }}>
          You don't have permission to {permission} {model}
        </Alert>
      );
    }
    return <>{fallback}</>;
  }

  return <>{children}</>;
};

export default PermissionGuard;


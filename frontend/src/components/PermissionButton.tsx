import React from 'react';
import { Button, ButtonProps } from '@mui/material';
import { usePermissions } from '../hooks/usePermissions';

export type Permission = 'read' | 'write' | 'create' | 'unlink';

interface PermissionButtonProps extends ButtonProps {
  model: string;
  permission: Permission;
  children: React.ReactNode;
  fallback?: React.ReactNode;
}

const PermissionButton: React.FC<PermissionButtonProps> = ({
  model,
  permission,
  children,
  fallback = null,
  ...buttonProps
}) => {
  const { hasPermission } = usePermissions();
  const hasAccess = hasPermission(model, permission);

  if (!hasAccess) {
    return <>{fallback}</>;
  }

  return <Button {...buttonProps}>{children}</Button>;
};

export default PermissionButton;


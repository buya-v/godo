import { useState } from 'react';
import { useSelector } from 'react-redux';
import { RootState } from '../store/store';
import apiClient from '../services/api';

export type Permission = 'read' | 'write' | 'create' | 'unlink';

interface UsePermissionsResult {
  hasPermission: (model: string, permission: Permission) => boolean;
  checkPermission: (model: string, permission: Permission) => Promise<boolean>;
  loading: boolean;
  error: string | null;
}

// Cache for permissions to avoid repeated API calls
const permissionCache = new Map<string, boolean>();
const permissionCacheTime = new Map<string, number>();
const CACHE_DURATION = 5 * 60 * 1000; // 5 minutes

export function usePermissions(): UsePermissionsResult {
  const { user, isAuthenticated } = useSelector((state: RootState) => state.auth);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Superuser (user ID 1) has all permissions
  const isSuperuser = user?.id === 1;

  const checkPermission = async (model: string, permission: Permission): Promise<boolean> => {
    // Superuser bypass
    if (isSuperuser) {
      return true;
    }

    if (!isAuthenticated || !user) {
      return false;
    }

    // Check cache first
    const cacheKey = `${model}:${permission}`;
    const cached = permissionCache.get(cacheKey);
    const cacheTime = permissionCacheTime.get(cacheKey);
    
    if (cached !== undefined && cacheTime && Date.now() - cacheTime < CACHE_DURATION) {
      return cached;
    }

    try {
      setLoading(true);
      setError(null);

      // Check permission by attempting a lightweight search_read operation
      // This is a practical way to check permissions without a dedicated endpoint
      // The backend will return an error if the user doesn't have permission
      try {
        // Create a timeout promise that resolves to false (no access)
        const timeoutPromise = new Promise<boolean>((resolve) => {
          setTimeout(() => resolve(false), 2000); // 2 second timeout
        });
        
        // Create the API promise
        const apiPromise = apiClient.searchRead(model, {
          domain: [],
          fields: ['id'],
          limit: 1,
        }).then(() => true).catch((err: unknown) => {
          // Check if it's a permission error
          const errorMessage = err instanceof Error ? err.message : '';
          const isPermissionError = errorMessage.includes('access denied') ||
                                    errorMessage.includes('permission') ||
                                    errorMessage.includes('403');

          if (isPermissionError) {
            return false; // No permission
          } else {
            // Other error - throw to be caught by outer catch
            throw err;
          }
        });

        // Race between API call and timeout
        const hasAccess = await Promise.race([apiPromise, timeoutPromise]);

        // Cache the result
        permissionCache.set(cacheKey, hasAccess);
        permissionCacheTime.set(cacheKey, Date.now());
        return hasAccess;
      } catch {
        // On any error (including timeout), assume no access
        const hasAccess = false;
        permissionCache.set(cacheKey, hasAccess);
        permissionCacheTime.set(cacheKey, Date.now());
        return hasAccess;
      }
    } catch (err: unknown) {
      console.error('Permission check failed:', err);
      const message = err instanceof Error ? err.message : 'Permission check failed';
      setError(message);
      return false;
    } finally {
      setLoading(false);
    }
  };

  const hasPermission = (model: string, permission: Permission): boolean => {
    // Superuser bypass
    if (isSuperuser) {
      return true;
    }

    if (!isAuthenticated || !user) {
      return false;
    }

    // Check cache
    const cacheKey = `${model}:${permission}`;
    const cached = permissionCache.get(cacheKey);
    const cacheTime = permissionCacheTime.get(cacheKey);
    
    if (cached !== undefined && cacheTime && Date.now() - cacheTime < CACHE_DURATION) {
      return cached;
    }

    // If not in cache, return true (optimistic - backend will enforce)
    // In production, you might want to return false and trigger async check
    return true;
  };

  return {
    hasPermission,
    checkPermission,
    loading,
    error,
  };
}

// Clear permission cache
export function clearPermissionCache() {
  permissionCache.clear();
  permissionCacheTime.clear();
}


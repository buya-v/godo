/**
 * Error handling utilities
 */

export interface ApiError {
  error: string;
  message?: string;
  details?: any;
}

export const handleApiError = (error: any): string => {
  if (error instanceof Error) {
    return error.message;
  }
  
  if (typeof error === 'string') {
    return error;
  }
  
  if (error?.error) {
    return error.error;
  }
  
  return 'An unexpected error occurred';
};

export const isNetworkError = (error: any): boolean => {
  return error?.message?.includes('fetch') || 
         error?.message?.includes('network') ||
         error?.message?.includes('Failed to fetch');
};

export const getErrorMessage = (error: any): string => {
  const message = handleApiError(error);
  
  if (isNetworkError(error)) {
    return 'Unable to connect to server. Please check your connection.';
  }
  
  return message;
};


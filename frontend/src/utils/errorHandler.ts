/**
 * Error handling utilities
 */

export interface ApiError {
  error: string;
  message?: string;
  details?: any;
}

/**
 * Checks if an error is expected/benign and should be handled silently
 */
export const isExpectedError = (errorMessage: string): boolean => {
  if (!errorMessage) return false;
  
  const lowerMessage = errorMessage.toLowerCase();
  
  return (
    lowerMessage.includes('access denied') ||
    lowerMessage.includes('permission') ||
    lowerMessage.includes('does not exist') ||
    lowerMessage.includes('relation') ||
    lowerMessage.includes('product_product') ||
    lowerMessage.includes('table') && lowerMessage.includes('not found') ||
    (lowerMessage.includes('model') && lowerMessage.includes('not found')) ||
    errorMessage.includes('404')
  );
};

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
         error?.name === 'TypeError';
};

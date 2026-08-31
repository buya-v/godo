/**
 * Error handling utilities
 */

export interface ApiError {
  error: string;
  message?: string;
  details?: Record<string, unknown>;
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

export const handleApiError = (error: unknown): string => {
  if (error instanceof Error) {
    return error.message;
  }

  if (typeof error === 'string') {
    return error;
  }

  if (error && typeof error === 'object' && 'error' in error) {
    return String((error as { error: unknown }).error);
  }

  return 'An unexpected error occurred';
};

export const isNetworkError = (error: unknown): boolean => {
  if (!error || typeof error !== 'object') return false;

  const candidate = error as { message?: unknown; name?: unknown };
  const message = typeof candidate.message === 'string' ? candidate.message.toLowerCase() : '';
  return message.includes('fetch') ||
         message.includes('network') ||
         candidate.name === 'TypeError';
};

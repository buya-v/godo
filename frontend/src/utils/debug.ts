/**
 * Debug utilities for troubleshooting
 */

export const logApiCall = (method: string, url: string, data?: unknown) => {
  if (import.meta.env.DEV) {
    console.log(`[API] ${method} ${url}`, data || '');
  }
};

export const logError = (context: string, error: unknown) => {
  console.error(`[ERROR] ${context}:`, error);
  if (error && typeof error === 'object') {
    if ('response' in error) {
      console.error('Response:', (error as { response: unknown }).response);
    }
    if (error instanceof Error) {
      console.error('Message:', error.message);
    }
  }
};

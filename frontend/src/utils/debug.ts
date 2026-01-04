/**
 * Debug utilities for troubleshooting
 */

export const logApiCall = (method: string, url: string, data?: any) => {
  if (import.meta.env.DEV) {
    console.log(`[API] ${method} ${url}`, data || '');
  }
};

export const logError = (context: string, error: any) => {
  console.error(`[ERROR] ${context}:`, error);
  if (error?.response) {
    console.error('Response:', error.response);
  }
  if (error?.message) {
    console.error('Message:', error.message);
  }
};


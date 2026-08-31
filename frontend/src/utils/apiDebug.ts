/**
 * API Debugging utilities
 */

export const logRequest = (method: string, url: string, data?: unknown) => {
  console.group(`🔵 [API] ${method} ${url}`);
  if (data) {
    console.log('Request data:', data);
  }
  console.groupEnd();
};

export const logResponse = (method: string, url: string, response: unknown) => {
  console.group(`✅ [API] ${method} ${url} - Success`);
  console.log('Response:', response);
  console.groupEnd();
};

export const logError = (method: string, url: string, error: unknown) => {
  console.group(`❌ [API] ${method} ${url} - Error`);
  console.error('Error details:', error);
  if (error && typeof error === 'object' && 'message' in error) {
    console.error('Error message:', String((error as { message: unknown }).message));
  }
  if (error && typeof error === 'object' && 'response' in error) {
    console.error('Response:', (error as { response: unknown }).response);
  }
  console.groupEnd();
};

/**
 * API Debugging utilities
 */

export const logRequest = (method: string, url: string, data?: any) => {
  console.group(`🔵 [API] ${method} ${url}`);
  if (data) {
    console.log('Request data:', data);
  }
  console.groupEnd();
};

export const logResponse = (method: string, url: string, response: any) => {
  console.group(`✅ [API] ${method} ${url} - Success`);
  console.log('Response:', response);
  console.groupEnd();
};

export const logError = (method: string, url: string, error: any) => {
  console.group(`❌ [API] ${method} ${url} - Error`);
  console.error('Error details:', error);
  if (error?.message) {
    console.error('Error message:', error.message);
  }
  if (error?.response) {
    console.error('Response:', error.response);
  }
  console.groupEnd();
};


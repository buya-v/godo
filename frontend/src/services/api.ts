/**
 * API Client for godo
 */

// API Base URL - use proxy in development (empty string = relative URLs)
// For production, set VITE_API_BASE_URL environment variable
const API_BASE_URL = (import.meta as any).env?.VITE_API_BASE_URL || '';

export interface LoginRequest {
  login: string;
  password: string;
}

export interface LoginResponse {
  token: string;
  user_id: number;
  user: {
    id: number;
    name: string;
    login: string;
    email?: string;
    active: boolean;
  };
  message: string;
}

export interface ApiError {
  error: string;
}

class ApiClient {
  private baseURL: string;
  private token: string | null = null;

  constructor(baseURL: string = API_BASE_URL) {
    this.baseURL = baseURL;
    // Load token from localStorage
    this.token = localStorage.getItem('auth_token');
    if (typeof window !== 'undefined' && window.console) {
      console.log('[ApiClient] Initialized with baseURL:', this.baseURL || '(empty - using Vite proxy)');
    }
  }

  setToken(token: string | null) {
    this.token = token;
    if (token) {
      localStorage.setItem('auth_token', token);
    } else {
      localStorage.removeItem('auth_token');
    }
  }

  getToken(): string | null {
    return this.token;
  }

  private async request<T>(
    endpoint: string,
    options: RequestInit = {}
  ): Promise<T> {
    // If baseURL is empty, use relative URL (will use Vite proxy)
    const url = this.baseURL ? `${this.baseURL}${endpoint}` : endpoint;
    
    // Debug logging
    if (typeof window !== 'undefined' && window.console) {
      console.log(`[API Request] ${options.method || 'GET'} ${url}`);
    }
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      ...(options.headers as Record<string, string> || {}),
    };

    if (this.token) {
      headers['Authorization'] = `Bearer ${this.token}`;
    }

    const response = await fetch(url, {
      ...options,
      headers,
    });

    if (!response.ok) {
      const errorData = await response.json().catch(() => ({
        error: `HTTP ${response.status}: ${response.statusText}`,
      }));
      const errorMessage = errorData.error || `HTTP ${response.status}: ${response.statusText}`;
      
      // Only log non-permission errors to console (permission errors are expected)
      const isPermissionError = errorMessage.includes('access denied') || 
                                errorMessage.includes('permission') ||
                                response.status === 403;
      
      if (!isPermissionError) {
        console.error(`[API Error] ${url}: ${errorMessage}`);
      }
      
      // Create error with response data for constraint errors
      const error = new Error(errorMessage) as any;
      error.response = { data: errorData, status: response.status };
      throw error;
    }

    return response.json();
  }

  // Authentication
  async login(credentials: LoginRequest): Promise<LoginResponse> {
    console.log('[API] Starting login request...');
    try {
      // Login endpoint is at /auth/login, not /api/v1/auth/login
      // Use a direct fetch for auth endpoints to bypass baseURL
      const url = this.baseURL && this.baseURL.includes('/api/v1')
        ? this.baseURL.replace('/api/v1', '') + '/auth/login'
        : this.baseURL 
          ? this.baseURL + '/auth/login'
          : '/auth/login';
      
      console.log('[API] Login URL:', url);
      
      const headers: Record<string, string> = {
        'Content-Type': 'application/json',
      };
      
      if (this.token) {
        headers['Authorization'] = `Bearer ${this.token}`;
      }
      
      const response = await fetch(url, {
        method: 'POST',
        headers,
        body: JSON.stringify(credentials),
      });
      
      if (!response.ok) {
        const error: ApiError = await response.json().catch(() => ({
          error: `HTTP ${response.status}: ${response.statusText}`,
        }));
        
        // Handle rate limiting with helpful message
        if (response.status === 429) {
          const retryAfter = error.retry_after || 300; // Default to 5 minutes
          const minutes = Math.ceil(retryAfter / 60);
          const errorMessage = `Rate limit exceeded. Please wait ${minutes} minute${minutes !== 1 ? 's' : ''} before trying again.`;
          console.error(`[API Error] ${url}: ${errorMessage}`);
          throw new Error(errorMessage);
        }
        
        const errorMessage = error.error || error.message || `HTTP ${response.status}: ${response.statusText}`;
        console.error(`[API Error] ${url}: ${errorMessage}`);
        throw new Error(errorMessage);
      }
      
      const result = await response.json() as LoginResponse;
      
      console.log('[API] Login successful, response:', result);
      
      if (result.token) {
        this.setToken(result.token);
        console.log('[API] Token saved to localStorage');
      }
      
      return result;
    } catch (error: any) {
      console.error('[API] Login failed:', error);
      console.error('[API] Error message:', error?.message);
      console.error('[API] Error stack:', error?.stack);
      throw error;
    }
  }

  async logout(): Promise<void> {
    try {
      // Logout endpoint is at /auth/logout, not /api/v1/auth/logout
      const url = this.baseURL && this.baseURL.includes('/api/v1')
        ? this.baseURL.replace('/api/v1', '') + '/auth/logout'
        : this.baseURL
          ? this.baseURL + '/auth/logout'
          : '/auth/logout';
      
      const headers: Record<string, string> = {
        'Content-Type': 'application/json',
      };
      
      if (this.token) {
        headers['Authorization'] = `Bearer ${this.token}`;
      }
      
      await fetch(url, {
        method: 'POST',
        headers,
      });
    } finally {
      this.setToken(null);
    }
  }

  // CRUD Operations
  async list<T = any>(model: string, params?: {
    limit?: number;
    offset?: number;
    order?: string;
    [key: string]: any;
  }): Promise<{ model: string; count: number; records: T[] }> {
    const queryParams = new URLSearchParams();
    if (params) {
      Object.entries(params).forEach(([key, value]) => {
        if (value !== undefined && value !== null) {
          queryParams.append(key, String(value));
        }
      });
    }
    
    const query = queryParams.toString();
    // baseURL already includes /api/v1, so just use /model
    const endpoint = query ? `/${model}?${query}` : `/${model}`;
    
    return this.request(endpoint);
  }

  async read<T = any>(model: string, id: number): Promise<{ model: string; id: number; record: T }> {
    // baseURL already includes /api/v1
    return this.request(`/${model}/${id}`);
  }

  async create<T = any>(model: string, values: Partial<T>): Promise<{ model: string; id: number; record: T }> {
    // baseURL already includes /api/v1
    return this.request(`/${model}`, {
      method: 'POST',
      body: JSON.stringify(values),
    });
  }

  async update<T = any>(model: string, id: number, values: Partial<T>): Promise<{ model: string; id: number; record: T }> {
    // baseURL already includes /api/v1
    return this.request(`/${model}/${id}`, {
      method: 'PUT',
      body: JSON.stringify(values),
    });
  }

  async delete(model: string, id: number): Promise<void> {
    // baseURL already includes /api/v1
    await this.request(`/${model}/${id}`, {
      method: 'DELETE',
    });
  }

  // Bulk update multiple records
  async bulkUpdate(model: string, ids: number[], values: Record<string, any>): Promise<void> {
    // Update each record individually (backend supports this via Write operation)
    // In the future, we could add a dedicated bulk update endpoint
    const promises = ids.map(id => this.update(model, id, values));
    await Promise.all(promises);
  }

  async searchRead<T = any>(model: string, params: {
    domain?: any[];
    fields?: string[];
    limit?: number;
    offset?: number;
    order?: string;
  }): Promise<{ model: string; count: number; records: T[] }> {
    // baseURL already includes /api/v1
    return this.request(`/${model}/search_read`, {
      method: 'POST',
      body: JSON.stringify(params),
    });
  }

  // Export records to CSV
  async export(model: string, params?: {
    domain?: any[];
    fields?: string[];
    limit?: number;
    order?: string;
  }): Promise<Blob> {
    const queryParams = new URLSearchParams();
    
    if (params) {
      if (params.domain) {
        queryParams.append('domain', JSON.stringify(params.domain));
      }
      if (params.fields && params.fields.length > 0) {
        queryParams.append('fields', params.fields.join(','));
      }
      if (params.limit) {
        queryParams.append('limit', params.limit.toString());
      }
      if (params.order) {
        queryParams.append('order', params.order);
      }
    }
    
    const query = queryParams.toString();
    const endpoint = query ? `/${model}/export?${query}` : `/${model}/export`;
    
    const url = this.baseURL ? `${this.baseURL}${endpoint}` : endpoint;
    const headers: Record<string, string> = {};
    
    if (this.token) {
      headers['Authorization'] = `Bearer ${this.token}`;
    }
    
    const response = await fetch(url, {
      method: 'GET',
      headers,
    });
    
    if (!response.ok) {
      const error = await response.json().catch(() => ({
        error: `HTTP ${response.status}: ${response.statusText}`,
      }));
      throw new Error(error.error || error.message || `HTTP ${response.status}: ${response.statusText}`);
    }
    
    return response.blob();
  }
}

export const apiClient = new ApiClient();
export default apiClient;


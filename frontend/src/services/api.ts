/**
 * API Client for godo
 */

import type { Domain, ListParams, SearchParams, ModelRecord, ApiErrorWithResponse } from '../types';

// Vite import.meta.env type
declare const import_meta_env: { VITE_API_BASE_URL?: string };

// API Base URL - use proxy in development (empty string = relative URLs)
// For production, set VITE_API_BASE_URL environment variable
const API_BASE_URL = (import.meta as typeof import_meta_env & { env?: { VITE_API_BASE_URL?: string } }).env?.VITE_API_BASE_URL || '';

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
    lang?: string;
    company_id?: number | null;
    company_ids?: number[];
  };
  message: string;
}

export interface ApiError {
  error: string;
  retry_after?: number;
  message?: string;
}

// Odoo-shaped answer to a transient onchange. `value` holds only the fields
// whose value moved; `warning` appears only when a model hook raised one.
export interface OnchangeResponse {
  value?: Record<string, unknown>;
  warning?: unknown;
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
    options: RequestInit = {},
    isAuthEndpoint: boolean = false,
  ): Promise<T> {
    // Auth endpoints are not under the /api/v1 prefix
    const base = isAuthEndpoint ? this.baseURL.replace('/api/v1', '') : this.baseURL;
    // Model and application routes are mounted under /api/v1. Keep root
    // probes and JSON-RPC explicit while normalizing legacy relative paths.
    if (!isAuthEndpoint && endpoint.startsWith('/') && !endpoint.startsWith('/api/') &&
        !endpoint.startsWith('/health') && !endpoint.startsWith('/ready') && !endpoint.startsWith('/jsonrpc')) {
      endpoint = `/api/v1${endpoint}`;
    }
    let url = base ? `${base}${endpoint}` : endpoint;
    
    // Add company_id from URL query parameter if present (for multi-company support)
    if (!isAuthEndpoint && typeof window !== 'undefined') {
      const urlParams = new URLSearchParams(window.location.search);
      const companyId = urlParams.get('company_id');
      if (companyId) {
        const separator = url.includes('?') ? '&' : '?';
        url += `${separator}company_id=${companyId}`;
      }
    }
    
    // Debug logging - suppress for endpoints that commonly have expected errors
    // This reduces console noise for missing modules/tables
    const shouldSuppressRequestLog = endpoint.includes('product.product') || 
                                     endpoint.includes('product.category') ||
                                     endpoint.includes('product.uom') ||
                                     endpoint.includes('/i18n');
    if (typeof window !== 'undefined' && window.console && !shouldSuppressRequestLog) {
      console.log(`[API Request] ${options.method || 'GET'} ${url}`);
    }
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      ...(options.headers as Record<string, string> || {}),
    };

    // Always get the latest token from localStorage (in case it was updated)
    const currentToken = localStorage.getItem('auth_token') || this.token;
    if (currentToken) {
      headers['Authorization'] = `Bearer ${currentToken}`;
    }

    try {
      const response = await fetch(url, {
        ...options,
        headers,
        // Never serve API reads from the browser HTTP cache. The backend
        // returns `Cache-Control: private, max-age=60` plus an ETag, and a
        // default-cache fetch would otherwise reuse a stale response for up to
        // a minute, breaking read-after-write flows such as attachment delete.
        cache: 'no-store',
      });
  
      if (!response.ok) {
        const errorData: ApiError = typeof response.json === 'function'
          ? await response.json().catch(() => ({
              error: `HTTP ${response.status}: ${response.statusText}`,
            }))
          : { error: `HTTP ${response.status}: ${response.statusText || 'Error'}` };
        
        // Handle rate limiting with helpful message
        if (response.status === 429) {
          const retryAfter = errorData.retry_after || 300; // Default to 5 minutes
          const minutes = Math.ceil(retryAfter / 60);
          const errorMessage = `Rate limit exceeded. Please wait ${minutes} minute${minutes !== 1 ? 's' : ''} before trying again.`;
          console.error(`[API Error] ${url}: ${errorMessage}`);
          throw new Error(errorMessage);
        }

        const errorMessage = errorData.error || errorData.message || `HTTP ${response.status}: ${response.statusText}`;
        
        // Identify expected/benign errors that shouldn't spam the console
        // Include 500 errors for missing tables/models (module not installed)
        const errorMessageLower = errorMessage.toLowerCase();
        const isExpectedError = 
          errorMessageLower.includes('access denied') || 
          errorMessageLower.includes('permission') ||
          errorMessageLower.includes('does not exist') ||
          errorMessageLower.includes('relation') ||
          errorMessageLower.includes('product_product') ||
          (errorMessageLower.includes('table') && errorMessageLower.includes('not found')) ||
          (errorMessageLower.includes('model') && errorMessageLower.includes('not found')) ||
          response.status === 403 ||
          response.status === 404 ||
          (response.status === 500 && (
            errorMessageLower.includes('does not exist') ||
            errorMessageLower.includes('relation') ||
            errorMessageLower.includes('table') ||
            (errorMessageLower.includes('model') && errorMessageLower.includes('not found'))
          ));
        
        // Only log unexpected errors to console
        if (!isExpectedError) {
          console.error(`[API Error] ${url}: ${errorMessage}`);
        }
        
        // Create error with response data for constraint errors
        const error = new Error(errorMessage) as ApiErrorWithResponse;
        error.response = { data: errorData, status: response.status };
        error.isExpected = isExpectedError; // Flag expected errors
        throw error;
      }
  
      // Handle responses with no content
      const contentType = response.headers?.get ? response.headers.get("content-type") : "application/json";
      if (response.status === 204 || (contentType && !contentType.includes("application/json"))) {
        return {} as T;
      }

      return typeof response.json === 'function' ? response.json() : (response as unknown as T);

    } catch (error: unknown) {
      // Only log unexpected errors (network errors, etc.)
      // Expected errors (404, model not found, etc.) are already handled above
      const apiError = error as ApiErrorWithResponse;
      if (!apiError?.isExpected) {
        // Check if it's a network/fetch error (not an API error response)
        const errorMessage = apiError?.message || '';
        const isNetworkError = errorMessage.includes('fetch') ||
                              errorMessage.includes('network') ||
                              apiError?.name === 'TypeError';
        if (isNetworkError && (errorMessage === 'Failed to fetch' ||
          errorMessage.toLowerCase().includes('networkerror when attempting to fetch'))) {
          // Browser may briefly reject requests while auth navigation swaps
          // pages; component-level retry/loading state handles this race.
        } else if (isNetworkError) {
          console.warn(`[API] Network error for ${url}:`, errorMessage);
        } else {
          // Other unexpected errors
          console.error(`[API] Request to ${url} failed:`, error);
        }
      }
      throw error;
    }
  }

  // Authentication
  async login(credentials: LoginRequest): Promise<LoginResponse> {
    const result = await this.request<LoginResponse>(
      '/auth/login',
      {
        method: 'POST',
        body: JSON.stringify(credentials),
      },
      true // isAuthEndpoint
    );
    
    if (result.token) {
      this.setToken(result.token);
      console.log('[API] Token saved to localStorage');
    }
    
    return result;
  }

  async logout(): Promise<void> {
    try {
      await this.request<void>(
        '/auth/logout',
        {
          method: 'POST',
        },
        true // isAuthEndpoint
      );
    } finally {
      this.setToken(null);
    }
  }

  // CRUD Operations
  async list<T = ModelRecord>(model: string, params?: ListParams): Promise<{ model: string; count: number; records: T[] }> {
    const queryParams = new URLSearchParams();
    if (params) {
      Object.entries(params).forEach(([key, value]) => {
        if (value !== undefined && value !== null) {
          queryParams.append(key, String(value));
        }
      });
    }
    
    const query = queryParams.toString();
    const endpoint = query ? `/${model}?${query}` : `/${model}`;
    
    return this.request(endpoint);
  }

  async read<T = ModelRecord>(model: string, id: number): Promise<{ model: string; id: number; record: T }> {
    return this.request(`/${model}/${id}`);
  }

  // Generic Odoo-style model method call over JSON-RPC. `args` carries the
  // positional arguments (for a model method the first element is the id list,
  // e.g. [[42]] for record 42) and `kwargs` the named ones. defaultGet and
  // onchange are thin wrappers over it, and the chatter calls message_post,
  // message_subscribe and message_unsubscribe through it.
  async callModelMethod<T = unknown>(
    model: string,
    method: string,
    args: unknown[] = [],
    kwargs: Record<string, unknown> = {},
  ): Promise<T> {
    const response = await this.request<{
      result?: T;
      error?: { message?: string };
    }>('/jsonrpc', {
      method: 'POST',
      body: JSON.stringify({
        jsonrpc: '2.0',
        method: 'call',
        id: 1,
        params: { model, method, args, kwargs },
      }),
    });
    if (response?.error) {
      throw new Error(response.error.message || `${method} failed`);
    }
    return response?.result as T;
  }

  // The server's defaults for a new record (Odoo default_get over JSON-RPC):
  // column and model defaults, e.g. account.move state 'draft'. A new form
  // starts from these, as the reference's form does.
  async defaultGet(model: string, fields: string[]): Promise<Record<string, unknown>> {
    const result = await this.callModelMethod<Record<string, unknown> | undefined>(
      model,
      'default_get',
      [fields],
      {},
    );
    return result ?? {};
  }

  // Odoo-style transient onchange over JSON-RPC. The form sends the in-flight
  // values, the field the user just edited, and a fields_spec for every field
  // it renders; the server recomputes dependant fields and answers with the
  // value map that should land back on the form. Unsaved forms pass no ids.
  async onchange(
    model: string,
    ids: number[],
    values: Record<string, unknown>,
    changedFields: string[],
    fieldsSpec: Record<string, unknown>,
  ): Promise<OnchangeResponse> {
    const result = await this.callModelMethod<OnchangeResponse | undefined>(
      model,
      'onchange',
      [ids, values, changedFields, fieldsSpec],
      {},
    );
    return result ?? {};
  }

  // The signed-in user's res.partner id, which the chatter's Follow/Unfollow
  // button subscribes and unsubscribes (message_subscribe / message_unsubscribe
  // take explicit partner_ids). The user id is the one the login flow persists
  // in auth_user; a browser without it or a user with no partner yields null,
  // and the chatter hides the button.
  async getCurrentUserPartnerId(): Promise<number | null> {
    let userId = 0;
    try {
      const raw = localStorage.getItem('auth_user');
      if (raw) {
        const parsed = JSON.parse(raw) as { id?: unknown };
        if (typeof parsed.id === 'number' && parsed.id > 0) {
          userId = parsed.id;
        }
      }
    } catch {
      userId = 0;
    }
    if (userId === 0) {
      return null;
    }
    // JSON-RPC search_read returns the many2one as [id, name]; the REST
    // search_read would return the bare id.
    const records = await this.callModelMethod<Array<{ id: number; partner_id?: [number, string] | false }>>(
      'res.users',
      'search_read',
      [[['id', '=', userId]]],
      { fields: ['id', 'partner_id'], limit: 1 },
    );
    const partner = records?.[0]?.partner_id;
    return Array.isArray(partner) ? partner[0] : null;
  }

  async create<T = ModelRecord>(model: string, values: Partial<T>): Promise<{ model: string; id: number; record: T }> {
    return this.request(`/${model}`, {
      method: 'POST',
      body: JSON.stringify(values),
    });
  }

  async update<T = ModelRecord>(model: string, id: number, values: Partial<T>): Promise<{ model: string; id: number; record: T }> {
    return this.request(`/${model}/${id}`, {
      method: 'PUT',
      body: JSON.stringify(values),
    });
  }

  async delete(model: string, id: number): Promise<void> {
    await this.request(`/${model}/${id}`, {
      method: 'DELETE',
    });
  }

  // Bulk update multiple records
  async bulkUpdate(model: string, ids: number[], values: Record<string, unknown>): Promise<void> {
    // In the future, we could add a dedicated bulk update endpoint
    const promises = ids.map(id => this.update(model, id, values));
    await Promise.all(promises);
  }

  // Reorder records by updating their sequence field
  async reorder(model: string, recordIds: number[], options?: {
    sequenceField?: string;
    startSequence?: number;
    increment?: number;
  }): Promise<{ success: boolean; updated_count: number; message: string }> {
    return this.request(`/${model}/reorder`, {
      method: 'POST',
      body: JSON.stringify({
        record_ids: recordIds,
        sequence_field: options?.sequenceField || 'sequence',
        start_sequence: options?.startSequence || 10,
        increment: options?.increment || 10,
      }),
    });
  }

  async searchRead<T = ModelRecord>(model: string, params: SearchParams): Promise<{ model: string; count: number; records: T[] }> {
    // Suppress request logging for product.product to reduce console noise
    const endpoint = `/${model}/search_read`;
    return this.request(endpoint, {
      method: 'POST',
      body: JSON.stringify(params),
    });
  }

  // Read group - aggregate records by group
  async readGroup(model: string, params: {
    domain?: Domain;
    group_by: string[];
    aggregates?: Record<string, string>;
    order?: string;
    limit?: number;
    offset?: number;
  }): Promise<ReadGroupResponse> {
    const endpoint = `/${model}/read_group`;
    return this.request(endpoint, {
      method: 'POST',
      body: JSON.stringify(params),
    });
  }

  // Import records from CSV file
  async importCSV(model: string, file: File): Promise<ImportResponse> {
    const formData = new FormData();
    formData.append('file', file);

    let endpoint = `/${model}/import`;
    if (!endpoint.startsWith('/api/') && !endpoint.startsWith('/health') &&
        !endpoint.startsWith('/ready') && !endpoint.startsWith('/jsonrpc')) {
      endpoint = `/api/v1${endpoint}`;
    }
    const url = this.baseURL ? `${this.baseURL}${endpoint}` : endpoint;
    const headers: Record<string, string> = {};

    const currentToken = localStorage.getItem('auth_token') || this.token;
    if (currentToken) {
      headers['Authorization'] = `Bearer ${currentToken}`;
    }

    const response = await fetch(url, {
      method: 'POST',
      headers,
      body: formData,
    });

    if (!response.ok) {
      const errorData = await response.json().catch(() => ({
        error: `HTTP ${response.status}: ${response.statusText}`,
      }));
      throw new Error(errorData.error || `HTTP ${response.status}: ${response.statusText}`);
    }

    return response.json();
  }

  // List attachments for a record
  async listAttachments(model: string, id: number): Promise<ListAttachmentsResponse> {
    return this.request(`/${model}/${id}/attachments`);
  }

  // Upload an attachment to a record (multipart form)
  async uploadAttachment(
    model: string,
    id: number,
    file: File,
    description?: string,
  ): Promise<UploadAttachmentResponse> {
    const formData = new FormData();
    formData.append('file', file);
    if (description) {
      formData.append('description', description);
    }

    let endpoint = `/${model}/${id}/attachments`;
    if (!endpoint.startsWith('/api/') && !endpoint.startsWith('/health') &&
        !endpoint.startsWith('/ready') && !endpoint.startsWith('/jsonrpc')) {
      endpoint = `/api/v1${endpoint}`;
    }
    const url = this.baseURL ? `${this.baseURL}${endpoint}` : endpoint;
    const headers: Record<string, string> = {};

    const currentToken = localStorage.getItem('auth_token') || this.token;
    if (currentToken) {
      headers['Authorization'] = `Bearer ${currentToken}`;
    }

    const response = await fetch(url, {
      method: 'POST',
      headers,
      body: formData,
    });

    if (!response.ok) {
      const errorData = await response.json().catch(() => ({
        error: `HTTP ${response.status}: ${response.statusText}`,
      }));
      throw new Error(errorData.error || `HTTP ${response.status}: ${response.statusText}`);
    }

    return response.json();
  }

  // Download an attachment's binary content
  async downloadAttachment(id: number): Promise<Blob> {
    let endpoint = `/attachments/${id}/download`;
    if (!endpoint.startsWith('/api/') && !endpoint.startsWith('/health') &&
        !endpoint.startsWith('/ready') && !endpoint.startsWith('/jsonrpc')) {
      endpoint = `/api/v1${endpoint}`;
    }
    const url = this.baseURL ? `${this.baseURL}${endpoint}` : endpoint;
    const headers: Record<string, string> = {};

    const currentToken = localStorage.getItem('auth_token') || this.token;
    if (currentToken) {
      headers['Authorization'] = `Bearer ${currentToken}`;
    }

    const response = await fetch(url, {
      method: 'GET',
      headers,
      cache: 'no-store',
    });

    if (!response.ok) {
      const errorData = await response.json().catch(() => ({
        error: `HTTP ${response.status}: ${response.statusText}`,
      }));
      throw new Error(errorData.error || errorData.message || `HTTP ${response.status}: ${response.statusText}`);
    }

    return response.blob();
  }

  // Delete an attachment
  async deleteAttachment(id: number): Promise<void> {
    await this.request(`/attachments/${id}`, {
      method: 'DELETE',
    });
  }

  // Get menus
  async getMenus(): Promise<{ menus: MenuItem[] }> {
    return this.request<{ menus: MenuItem[] }>('/menus');
  }

  // Execute action
  async executeAction(type: string, id: number): Promise<MenuAction> {
    return this.request(`/actions/${type}/${id}`);
  }

  // Export records to CSV
  async export(model: string, params?: {
    domain?: Domain;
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
      const errorData: ApiError = await response.json().catch(() => ({
        error: `HTTP ${response.status}: ${response.statusText}`,
      }));
      throw new Error(errorData.error || errorData.message || `HTTP ${response.status}: ${response.statusText}`);
    }
    
    return response.blob();
  }

  // Generic request method for custom endpoints
  async customRequest<T>(endpoint: string, options: RequestInit = {}): Promise<T> {
    return this.request<T>(endpoint, options, false);
  }

  // View definition and column preferences
  async getViewDefinition(model: string, viewType: string): Promise<ViewDefinition> {
    return this.request<ViewDefinition>(`/views/${model}/${viewType}`);
  }

  async saveViewPreferences(model: string, viewType: string, visibleFields: string[]): Promise<{ status: string }> {
    return this.request(`/views/${model}/${viewType}/preferences`, {
      method: 'POST',
      body: JSON.stringify({ visible_fields: visibleFields }),
    });
  }

  async resetViewPreferences(model: string, viewType: string): Promise<{ status: string }> {
    return this.request(`/views/${model}/${viewType}/preferences`, {
      method: 'DELETE',
    });
  }

  // Model metadata
  async getModelInfo(model: string): Promise<{ model: string; name: string; description?: string }> {
    return this.request(`/meta/models/${model}`);
  }

  // Favorites API
  async getFavorites(params?: {
    model?: string;
    limit?: number;
  }): Promise<FavoritesResponse> {
    const queryParams = new URLSearchParams();
    if (params?.model) {
      queryParams.append('model', params.model);
    }
    if (params?.limit) {
      queryParams.append('limit', params.limit.toString());
    }
    const query = queryParams.toString();
    const endpoint = query ? `/favorites?${query}` : '/favorites';
    return this.request(endpoint);
  }

  async addFavorite(resModel: string, resId: number): Promise<AddFavoriteResponse> {
    return this.request('/favorites', {
      method: 'POST',
      body: JSON.stringify({ res_model: resModel, res_id: resId }),
    });
  }

  async removeFavorite(resModel: string, resId: number): Promise<RemoveFavoriteResponse> {
    return this.request('/favorites', {
      method: 'DELETE',
      body: JSON.stringify({ res_model: resModel, res_id: resId }),
    });
  }

  async checkFavorite(resModel: string, resId: number): Promise<CheckFavoriteResponse> {
    return this.request(`/favorites/check?res_model=${encodeURIComponent(resModel)}&res_id=${resId}`);
  }

  // i18n API
  async getTranslations(lang: string): Promise<GetTranslationsResponse> {
    return this.request(`/i18n/${encodeURIComponent(lang)}`);
  }

  async setTranslation(data: SetTranslationRequest): Promise<{ message: string }> {
    return this.request('/i18n/translation', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async getAvailableLanguages(): Promise<{ languages: string[] | null }> {
    return this.request('/i18n/languages');
  }

  async getSupportedLocales(): Promise<{ locales: LocaleInfo[] }> {
    return this.request('/i18n/locales');
  }

  async listTranslations(params?: ListTranslationsParams): Promise<ListTranslationsResponse> {
    const queryParams = new URLSearchParams();
    if (params?.lang) queryParams.append('lang', params.lang);
    if (params?.search) queryParams.append('search', params.search);
    if (params?.limit !== undefined) queryParams.append('limit', String(params.limit));
    if (params?.offset !== undefined) queryParams.append('offset', String(params.offset));

    const query = queryParams.toString();
    const endpoint = query ? `/i18n/translations?${query}` : '/i18n/translations';
    return this.request(endpoint);
  }

  async deleteTranslation(id: number): Promise<{ message: string }> {
    return this.request(`/i18n/translation/${id}`, {
      method: 'DELETE',
    });
  }

  async getLocale(lang: string): Promise<LocaleInfo> {
    return this.request(`/i18n/locale/${encodeURIComponent(lang)}`);
  }

  async formatDate(params: FormatDateParams): Promise<FormatDateResponse> {
    const queryParams = new URLSearchParams();
    queryParams.append('date', params.date);
    if (params.lang) queryParams.append('lang', params.lang);
    return this.request(`/i18n/format/date?${queryParams.toString()}`);
  }

  async formatTime(params: FormatTimeParams): Promise<FormatTimeResponse> {
    const queryParams = new URLSearchParams();
    queryParams.append('time', params.time);
    if (params.lang) queryParams.append('lang', params.lang);
    return this.request(`/i18n/format/time?${queryParams.toString()}`);
  }

  async formatDateTime(params: FormatDateTimeParams): Promise<FormatDateTimeResponse> {
    const queryParams = new URLSearchParams();
    queryParams.append('datetime', params.datetime);
    if (params.lang) queryParams.append('lang', params.lang);
    return this.request(`/i18n/format/datetime?${queryParams.toString()}`);
  }

  async formatNumber(params: FormatNumberParams): Promise<FormatNumberResponse> {
    const queryParams = new URLSearchParams();
    queryParams.append('number', String(params.number));
    if (params.lang) queryParams.append('lang', params.lang);
    if (params.decimals !== undefined) queryParams.append('decimals', String(params.decimals));
    return this.request(`/i18n/format/number?${queryParams.toString()}`);
  }

  async formatCurrency(params: FormatCurrencyParams): Promise<FormatCurrencyResponse> {
    const queryParams = new URLSearchParams();
    queryParams.append('amount', String(params.amount));
    if (params.lang) queryParams.append('lang', params.lang);
    return this.request(`/i18n/format/currency?${queryParams.toString()}`);
  }

  // Workflow (TECH-005). The transitions the record's current state allows,
  // the execution of one of them, and the record's transition history. The
  // transitions endpoint answers with an empty list when the model has no
  // active workflow, so "no workflow" and "no transition available" look the
  // same to the caller.
  async getAvailableTransitions(model: string, id: number): Promise<WorkflowTransitionsResponse> {
    return this.request<WorkflowTransitionsResponse>(`/workflow/${model}/${id}/transitions`, {
      method: 'POST',
    });
  }

  async executeTransition(
    model: string,
    id: number,
    toState: string,
    reason?: string,
  ): Promise<WorkflowExecuteResponse> {
    const payload: { to_state: string; reason?: string } = { to_state: toState };
    if (reason !== undefined) {
      payload.reason = reason;
    }
    return this.request<WorkflowExecuteResponse>(`/workflow/${model}/${id}/execute`, {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  async getWorkflowHistory(model: string, id: number): Promise<WorkflowHistoryResponse> {
    return this.request<WorkflowHistoryResponse>(`/workflow/${model}/${id}/history`);
  }
}

// Menu action types
export interface MenuAction {
  id: number;
  name: string;
  type: string;
  res_model?: string;
  view_mode?: string;
  domain?: Domain;
  context?: Record<string, unknown>;
}

// Menu types
export interface MenuItem {
  id: number;
  name: string;
  parent_id?: number | null;
  sequence: number;
  action?: MenuAction;
  action_id?: number;
  action_type?: string;
  children?: MenuItem[];
}

// View definition types
export interface ViewField {
  name: string;
  label: string;
  type?: string;
  widget?: string;
  relation?: string;         // target model for many2one/many2many/one2many fields
  optional?: string | null;  // null = always show, "show" = optional default visible, "hide" = optional default hidden
  visible: boolean;
  invisible?: string;        // raw arch modifier expression; field hidden when it evaluates true
  readonly?: boolean;
  required?: boolean;
  fields?: ViewField[];      // child fields of an x2many field's editor
}

// Form layout types (for structured form views like Odoo)
export interface FormGroup {
  label?: string;
  fields: ViewField[];
  cols?: number; // number of columns (default 2)
}

export interface FormPage {
  label: string;
  groups?: FormGroup[];
  fields?: ViewField[];
}

export interface FormNotebook {
  pages: FormPage[];
}

export interface FormLayout {
  header?: ViewField[];    // statusbar fields
  sheet?: FormGroup[];     // top-level groups
  notebook?: FormNotebook; // tabs if present
}

export interface ViewDefinition {
  view_id: number;
  model: string;
  type: string;
  name: string;
  fields: ViewField[];
  layout?: FormLayout;     // structured layout (for form views)
  has_optional: boolean;
  date_field?: string;     // calendar arch date_start
}

// Read group response types
export interface GroupData {
  [key: string]: unknown;  // Group field values and aggregates
  __count?: number;        // Record count in group
  __domain?: Domain;       // Domain to fetch records in this group
}

export interface ReadGroupResponse {
  model: string;
  count: number;
  group_by: string[];
  groups: GroupData[];
}

// Import response types
export interface ImportResponse {
  model: string;
  total_rows: number;
  imported: number;
  failed: number;
  created_ids: number[];
  errors?: string[];
  more_errors?: number;
  parse_errors?: string[];
}

// Attachment types
export interface AttachmentRecord {
  id: number;
  name: string;
  type: string;
  file_size?: number;
  mimetype?: string;
  public?: boolean;
  create_date?: string;
  description?: string;
}

export interface ListAttachmentsResponse {
  model: string;
  res_id: number;
  count: number;
  records: AttachmentRecord[];
}

export interface UploadAttachmentResponse {
  id: number;
  name?: string;
  file_size?: number;
  mimetype?: string;
  message?: string;
}

// Mail thread records the chatter reads and renders. A many2one comes back as
// [id, name] (or false when unset).
export type Many2oneValue = [number, string] | false | null;

export interface MailMessageRecord {
  id: number;
  model?: string;
  res_id?: number;
  body?: string | null;
  message_type?: string;
  author_id?: Many2oneValue;
  date?: string;
  record_name?: string;
}

export interface MailFollowerRecord {
  id: number;
  res_model?: string;
  res_id?: number;
  partner_id?: Many2oneValue;
}

// Favorites types
export interface Favorite {
  id: number;
  user_id: number;
  res_model: string;
  res_id: number;
  res_name?: string;
  create_date: string;
  model_name?: string;
}

export interface FavoritesResponse {
  favorites: Favorite[];
  count: number;
}

export interface AddFavoriteResponse {
  id: number;
  success: boolean;
  existing?: boolean;
}

export interface RemoveFavoriteResponse {
  deleted: number;
  success: boolean;
}

export interface CheckFavoriteResponse {
  is_favorite: boolean;
  res_model: string;
  res_id: number;
}

// i18n types
export interface LocaleInfo {
  code: string;
  language: string;
  country: string;
  dateFormat: string;
  timeFormat: string;
  dateTimeFormat: string;
  decimalPoint: string;
  thousandsSep: string;
  currency: string;
}

export interface TranslationItem {
  id: number;
  name: string;
  res_id?: number;
  lang: string;
  src: string;
  value: string;
  state: string;
  create_date?: string;
  write_date?: string;
}

export interface GetTranslationsResponse {
  lang: string;
  translations: Record<string, string>;
  recordTranslations?: Record<string, Record<string, string>>;
  locale: LocaleInfo;
}

export interface SetTranslationRequest {
  name: string;
  res_id?: number | null;
  lang: string;
  value: string;
}

export interface ListTranslationsParams {
  lang?: string;
  search?: string;
  limit?: number;
  offset?: number;
}

export interface ListTranslationsResponse {
  translations: TranslationItem[];
  total: number;
  limit: number;
  offset: number;
}

export interface FormatDateParams {
  date: string;
  lang?: string;
}

export interface FormatDateResponse {
  date: string;
  formatted: string;
  locale: string;
}

export interface FormatTimeParams {
  time: string;
  lang?: string;
}

export interface FormatTimeResponse {
  time: string;
  formatted: string;
  locale: string;
}

export interface FormatDateTimeParams {
  datetime: string;
  lang?: string;
}

export interface FormatDateTimeResponse {
  datetime: string;
  formatted: string;
  locale: string;
}

export interface FormatNumberParams {
  number: number | string;
  lang?: string;
  decimals?: number;
}

export interface FormatNumberResponse {
  number: string;
  formatted: string;
  locale: string;
}

export interface FormatCurrencyParams {
  amount: number | string;
  lang?: string;
}

export interface FormatCurrencyResponse {
  amount: string;
  formatted: string;
  locale: string;
  currency: string;
}

// Workflow types. They mirror the JSON the workflow engine's Transition and
// State structs marshal (backend/internal/workflow/engine.go) and the three
// REST handlers in backend/internal/api/rest/router_workflow.go.
export interface WorkflowState {
  id: number;
  name: string;
  label: string;
  sequence: number;
  description?: string;
  fold?: boolean;
  is_start?: boolean;
  is_terminal?: boolean;
}

export interface WorkflowTransition {
  id: number;
  name: string;
  from_state_id: number;
  from_state: string;
  to_state_id: number;
  to_state: string;
  condition?: Domain | null;
  action_type?: string;
  action_data?: string;
  group_ids?: number[] | null;
  sequence: number;
  active: boolean;
}

export interface WorkflowDefinition {
  id: number;
  name: string;
  model: string;
  state_field: string;
  active: boolean;
  states?: WorkflowState[];
  transitions?: WorkflowTransition[];
}

export interface WorkflowTransitionsResponse {
  model: string;
  record_id: number;
  current_state?: string;
  transitions: WorkflowTransition[];
  message?: string;
}

export interface WorkflowExecuteResponse {
  success: boolean;
  model: string;
  record_id: number;
  from_state: string;
  to_state: string;
  message?: string;
}

export interface WorkflowHistoryEntry {
  id: number;
  workflow_id: number;
  model: string;
  record_id: number;
  from_state?: string;
  to_state: string;
  transition_id?: number;
  user_id?: number;
  reason?: string;
  create_date?: string;
}

export interface WorkflowHistoryResponse {
  model: string;
  record_id: number;
  history: WorkflowHistoryEntry[];
  count: number;
}

export const apiClient = new ApiClient();
export default apiClient;

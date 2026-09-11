import { createSlice, createAsyncThunk, PayloadAction } from '@reduxjs/toolkit';
import apiClient, { LoginRequest, LoginResponse } from '../../services/api';
import { i18n } from '../../i18n';

// Helper function to get user from localStorage
const getUserFromStorage = () => {
  try {
    const userString = localStorage.getItem('auth_user');
    if (userString) {
      return JSON.parse(userString);
    }
    return null;
  } catch (error) {
    return null;
  }
};

interface User {
  id: number;
  name: string;
  login: string;
  email?: string;
  active: boolean;
  lang?: string;
  company_id?: number | null;
  company_ids?: number[];
}

interface AuthState {
  token: string | null;
  user: User | null;
  loading: boolean;
  error: string | null;
  isAuthenticated: boolean;
}

const initialState: AuthState = {
  token: apiClient.getToken(),
  user: getUserFromStorage(),
  loading: false,
  error: null,
  isAuthenticated: !!apiClient.getToken(),
};

// Async thunks
export const login = createAsyncThunk(
  'auth/login',
  async (credentials: LoginRequest, { rejectWithValue }) => {
    try {
      const response = await apiClient.login(credentials);
      return response;
    } catch (error: unknown) {
      const message = error instanceof Error ? error.message : 'Login failed';
      return rejectWithValue(message);
    }
  }
);

export const logout = createAsyncThunk(
  'auth/logout',
  async (_, { rejectWithValue }) => {
    try {
      await apiClient.logout();
    } catch (error: unknown) {
      // Even if logout API call fails, clear local state
      const message = error instanceof Error ? error.message : 'Logout failed';
      return rejectWithValue(message);
    }
  }
);

const authSlice = createSlice({
  name: 'auth',
  initialState,
  reducers: {
    clearError: (state) => {
      state.error = null;
    },
    setUser: (state, action: PayloadAction<AuthState['user']>) => {
      state.user = action.payload;
      if (action.payload) {
        localStorage.setItem('auth_user', JSON.stringify(action.payload));
      } else {
        localStorage.removeItem('auth_user');
      }
    },
  },
  extraReducers: (builder) => {
    // Login
    builder
      .addCase(login.pending, (state) => {
        state.loading = true;
        state.error = null;
      })
      .addCase(login.fulfilled, (state, action: PayloadAction<LoginResponse>) => {
        state.loading = false;
        state.token = action.payload.token;
        
        const user = action.payload.user || { id: action.payload.user_id };
        const fullUser: User = {
          id: user.id,
          name: user.name || 'User',
          login: user.login || '',
          email: user.email,
          active: user.active !== false,
          lang: user.lang || 'en_US',
          company_id: user.company_id ?? null,
          company_ids: user.company_ids,
        };
        
        state.user = fullUser;
        state.isAuthenticated = true;
        state.error = null;

        // Persist user to localStorage
        localStorage.setItem('auth_user', JSON.stringify(fullUser));
        
        // Apply user's language preference
        if (fullUser.lang) {
          i18n.setLanguage(fullUser.lang);
          // Load translations for user's language
          i18n.loadTranslations(fullUser.lang).catch(() => {
            // Silently fail - translations are optional
          });
        }
      })
      .addCase(login.rejected, (state, action) => {
        state.loading = false;
        state.error = action.payload as string;
        state.isAuthenticated = false;
        state.token = null;
        state.user = null;
        localStorage.removeItem('auth_user');
      });

    // Logout
    builder
      .addCase(logout.pending, (state) => {
        state.loading = true;
      })
      .addCase(logout.fulfilled, (state) => {
        state.loading = false;
        state.token = null;
        state.user = null;
        state.isAuthenticated = false;
        state.error = null;
        localStorage.removeItem('auth_user');
      })
      .addCase(logout.rejected, (state) => {
        // Even if logout fails, clear local state
        state.loading = false;
        state.token = null;
        state.user = null;
        state.isAuthenticated = false;
        localStorage.removeItem('auth_user');
      });
  },
});

export const { clearError, setUser } = authSlice.actions;
export default authSlice.reducer;


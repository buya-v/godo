import React from 'react';
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { Provider } from 'react-redux';
import { configureStore } from '@reduxjs/toolkit';
import App from './App';
import authReducer from './store/slices/authSlice';
import themeReducer from './store/slices/themeSlice';
import recordReducer from './store/slices/recordSlice';
import viewReducer from './store/slices/viewSlice';
import uiReducer from './store/slices/uiSlice';

const { mockApiClient } = vi.hoisted(() => {
  const mockClient = {
    getToken: vi.fn(() => 'test-token'),
    setToken: vi.fn(),
    removeToken: vi.fn(),
    getTranslations: vi.fn().mockResolvedValue({}),
    getMenus: vi.fn().mockResolvedValue({
      menus: [
        {
          id: 1,
          name: 'Partners',
          action_id: 1,
          action_type: 'ir.actions.act_window',
          action: { id: 1, res_model: 'res.partner', name: 'Partners' },
        },
        {
          id: 2,
          name: 'Products',
          action_id: 2,
          action_type: 'ir.actions.act_window',
          action: { id: 2, res_model: 'product.product', name: 'Products' },
        },
        {
          id: 3,
          name: 'Settings',
          children: [
            { id: 4, name: 'Users', action: { id: 4, res_model: 'res.users', name: 'Users' } },
            { id: 5, name: 'Organisations', action: { id: 5, res_model: 'res.company', name: 'Organisations' } },
          ],
        },
      ],
    }),
    getFavorites: vi.fn().mockResolvedValue({ favorites: [] }),
    addFavorite: vi.fn().mockResolvedValue({}),
    removeFavorite: vi.fn().mockResolvedValue({}),
    getRecentRecords: vi.fn().mockResolvedValue({ records: [] }),
    addRecentRecord: vi.fn().mockResolvedValue({}),
    searchRead: vi.fn().mockResolvedValue({
      records: [
        { id: 1, name: 'Admin User', login: 'admin', email: 'admin@example.com', active: true },
      ],
      count: 1,
    }),
    login: vi.fn().mockResolvedValue({
      token: 'test-token',
      user: { id: 1, name: 'Admin User', login: 'admin', email: 'admin@example.com', active: true, lang: 'en_US' },
    }),
    logout: vi.fn().mockResolvedValue({}),
    delete: vi.fn().mockResolvedValue({}),
    executeAction: vi.fn().mockResolvedValue({}),
  };
  return { mockApiClient: mockClient };
});

// Mock API client for App Shell and Navigation tests
vi.mock('./services/api', () => ({
  apiClient: mockApiClient,
  default: mockApiClient,
}));

// Helper to create test store with custom initial state
const createTestStore = (preloadedState = {}) => {
  return configureStore({
    reducer: {
      auth: authReducer,
      theme: themeReducer,
      records: recordReducer,
      views: viewReducer,
      ui: uiReducer,
    },
    preloadedState,
  });
};

const renderApp = (storeState = {}, route = '/') => {
  window.history.pushState({}, '', route);
  const store = createTestStore(storeState);
  return {
    store,
    ...render(
      <Provider store={store}>
        <App />
      </Provider>
    ),
  };
};

describe('App Shell & Navigation', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    global.fetch = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({ results: [], records: [], data: [] }),
    } as unknown as Response);
  });

  describe('Unauthenticated Layout', () => {
    it('should render login page when user is not authenticated', async () => {
      mockApiClient.getToken.mockReturnValueOnce(null);
      renderApp(
        {
          auth: {
            token: null,
            user: null,
            loading: false,
            error: null,
            isAuthenticated: false,
          },
        },
        '/login'
      );

      expect(screen.getByText('godo')).toBeInTheDocument();
      expect(screen.getByText('Sign in to your account')).toBeInTheDocument();
      expect(screen.getByTestId('login-input')).toBeInTheDocument();
      expect(screen.getByTestId('password-input')).toBeInTheDocument();
    });

    it('should redirect unauthenticated user from protected route to login', async () => {
      mockApiClient.getToken.mockReturnValueOnce(null);
      renderApp(
        {
          auth: {
            token: null,
            user: null,
            loading: false,
            error: null,
            isAuthenticated: false,
          },
        },
        '/partners'
      );

      await waitFor(() => {
        expect(screen.getByText('Sign in to your account')).toBeInTheDocument();
      });
    });
  });

  describe('Authenticated App Shell & Left Sidebar', () => {
    const authenticatedState = {
      auth: {
        token: 'test-token',
        user: {
          id: 1,
          name: 'Test Admin',
          login: 'admin',
          email: 'admin@godo.local',
          active: true,
          lang: 'en_US',
        },
        loading: false,
        error: null,
        isAuthenticated: true,
      },
      theme: {
        mode: 'light' as const,
      },
      ui: {
        loading: false,
        notifications: [],
        sidebarOpen: true,
      },
    };

    it('should render authenticated app shell layout with left sidebar and main content', async () => {
      renderApp(authenticatedState, '/');

      // Main content area should be rendered
      await waitFor(() => {
        expect(screen.getByText('Users Management')).toBeInTheDocument();
      });

      // Left sidebar items
      await waitFor(() => {
        expect(screen.getByText('Partners')).toBeInTheDocument();
        expect(screen.getByText('Products')).toBeInTheDocument();
        expect(screen.getByText('Settings')).toBeInTheDocument();
      });

      // User info in navigation drawer bottom section
      expect(screen.getByText('admin@godo.local')).toBeInTheDocument();
      expect(screen.getAllByText('Test Admin').length).toBeGreaterThan(0);
    });

    it('should render global search input in the left sidebar', async () => {
      renderApp(authenticatedState, '/');

      await waitFor(() => {
        expect(screen.getByPlaceholderText('Search...')).toBeInTheDocument();
      });
    });

    it('should expand and collapse submenu items in left sidebar', async () => {
      renderApp(authenticatedState, '/');

      await waitFor(() => {
        expect(screen.getByText('Settings')).toBeInTheDocument();
      });

      const settingsButton = screen.getByRole('button', { name: /settings/i });
      fireEvent.click(settingsButton);

      await waitFor(() => {
        expect(screen.getByText('Organisations')).toBeInTheDocument();
        expect(screen.getAllByText('Users').length).toBeGreaterThan(1);
      });

      // Collapse submenu
      fireEvent.click(settingsButton);
      await waitFor(() => {
        expect(screen.queryByText('Organisations')).not.toBeInTheDocument();
        expect(screen.getAllByText('Users').length).toBe(1);
      });
    });

    it('should toggle sidebar collapse state via sidebar toggle button', async () => {
      const { store } = renderApp(authenticatedState, '/');

      await waitFor(() => {
        expect(screen.getByText('Partners')).toBeInTheDocument();
      });

      const collapseButton = screen.getByRole('button', { name: /collapse sidebar/i });
      fireEvent.click(collapseButton);

      await waitFor(() => {
        expect(store.getState().ui.sidebarOpen).toBe(false);
        expect(screen.getByRole('button', { name: /expand sidebar/i })).toBeInTheDocument();
      });

      // Expand sidebar again
      const expandButton = screen.getByRole('button', { name: /expand sidebar/i });
      fireEvent.click(expandButton);

      await waitFor(() => {
        expect(store.getState().ui.sidebarOpen).toBe(true);
        expect(screen.getByRole('button', { name: /collapse sidebar/i })).toBeInTheDocument();
      });
    });

    it('should open user menu from sidebar and display user options', async () => {
      renderApp(authenticatedState, '/');

      await waitFor(() => {
        expect(screen.getByText('admin@godo.local')).toBeInTheDocument();
      });

      const userEmail = screen.getByText('admin@godo.local');
      const userButton = userEmail.closest('div[role="button"]') || userEmail;
      fireEvent.click(userButton);

      await waitFor(() => {
        expect(screen.getByText('My Profile')).toBeInTheDocument();
        expect(screen.getByText('Logout')).toBeInTheDocument();
      });
    });

    it('should handle logout action from sidebar user menu', async () => {
      const { store } = renderApp(authenticatedState, '/');

      await waitFor(() => {
        expect(screen.getByText('admin@godo.local')).toBeInTheDocument();
      });

      const userEmail = screen.getByText('admin@godo.local');
      const userButton = userEmail.closest('div[role="button"]') || userEmail;
      fireEvent.click(userButton);

      await waitFor(() => {
        expect(screen.getByText('Logout')).toBeInTheDocument();
      });

      const logoutOption = screen.getByText('Logout');
      fireEvent.click(logoutOption);

      await waitFor(() => {
        const state = store.getState();
        expect(state.auth.isAuthenticated).toBe(false);
      });
    });
  });

  describe('Dark Mode & Theme Layout', () => {
    it('should render App Shell in dark mode when theme state is dark', async () => {
      const darkState = {
        auth: {
          token: 'test-token',
          user: {
            id: 1,
            name: 'Dark User',
            login: 'darkuser',
            active: true,
          },
          loading: false,
          error: null,
          isAuthenticated: true,
        },
        theme: {
          mode: 'dark' as const,
        },
      };

      renderApp(darkState, '/');

      await waitFor(() => {
        expect(screen.getByText('Users Management')).toBeInTheDocument();
      });

      // In dark mode, ThemeToggle tooltip suggests switching to light mode
      const toggleButton = screen.getByRole('button', { name: /switch to light mode/i });
      expect(toggleButton).toBeInTheDocument();
    });

    it('should toggle theme mode between light and dark when theme button is clicked', async () => {
      const lightState = {
        auth: {
          token: 'test-token',
          user: {
            id: 1,
            name: 'Theme User',
            login: 'themeuser',
            active: true,
          },
          loading: false,
          error: null,
          isAuthenticated: true,
        },
        theme: {
          mode: 'light' as const,
        },
      };

      const { store } = renderApp(lightState, '/');

      await waitFor(() => {
        expect(screen.getByRole('button', { name: /switch to dark mode/i })).toBeInTheDocument();
      });

      const toggleButton = screen.getByRole('button', { name: /switch to dark mode/i });
      fireEvent.click(toggleButton);

      await waitFor(() => {
        expect(store.getState().theme.mode).toBe('dark');
      });
    });
  });
});

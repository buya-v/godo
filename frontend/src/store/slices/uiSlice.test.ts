import { describe, it, expect, vi, beforeEach } from 'vitest';
import uiReducer, { setLoading, addNotification, removeNotification, toggleSidebar } from './uiSlice';

// Mock crypto.randomUUID
vi.stubGlobal('crypto', {
  randomUUID: vi.fn(() => 'test-uuid-123'),
});

describe('uiSlice', () => {
  const initialState = {
    loading: false,
    notifications: [],
    sidebarOpen: true,
  };

  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe('initial state', () => {
    it('should return the initial state', () => {
      const state = uiReducer(undefined, { type: 'unknown' });
      expect(state).toEqual(initialState);
    });
  });

  describe('setLoading', () => {
    it('should set loading to true', () => {
      const state = uiReducer(initialState, setLoading(true));
      expect(state.loading).toBe(true);
    });

    it('should set loading to false', () => {
      const loadingState = { ...initialState, loading: true };
      const state = uiReducer(loadingState, setLoading(false));
      expect(state.loading).toBe(false);
    });
  });

  describe('addNotification', () => {
    it('should add a success notification', () => {
      const state = uiReducer(initialState, addNotification({
        message: 'Success message',
        type: 'success',
      }));

      expect(state.notifications).toHaveLength(1);
      expect(state.notifications[0]).toEqual({
        id: 'test-uuid-123',
        message: 'Success message',
        type: 'success',
      });
    });

    it('should add an error notification', () => {
      const state = uiReducer(initialState, addNotification({
        message: 'Error message',
        type: 'error',
      }));

      expect(state.notifications).toHaveLength(1);
      expect(state.notifications[0].type).toBe('error');
    });

    it('should add a warning notification', () => {
      const state = uiReducer(initialState, addNotification({
        message: 'Warning message',
        type: 'warning',
      }));

      expect(state.notifications[0].type).toBe('warning');
    });

    it('should add an info notification', () => {
      const state = uiReducer(initialState, addNotification({
        message: 'Info message',
        type: 'info',
      }));

      expect(state.notifications[0].type).toBe('info');
    });

    it('should add multiple notifications', () => {
      let state = uiReducer(initialState, addNotification({
        message: 'First',
        type: 'success',
      }));
      state = uiReducer(state, addNotification({
        message: 'Second',
        type: 'error',
      }));

      expect(state.notifications).toHaveLength(2);
    });
  });

  describe('removeNotification', () => {
    it('should remove a notification by id', () => {
      const stateWithNotification = {
        ...initialState,
        notifications: [
          { id: 'notification-1', message: 'Test', type: 'success' as const },
          { id: 'notification-2', message: 'Test 2', type: 'error' as const },
        ],
      };

      const state = uiReducer(stateWithNotification, removeNotification('notification-1'));

      expect(state.notifications).toHaveLength(1);
      expect(state.notifications[0].id).toBe('notification-2');
    });

    it('should do nothing when notification id does not exist', () => {
      const stateWithNotification = {
        ...initialState,
        notifications: [
          { id: 'notification-1', message: 'Test', type: 'success' as const },
        ],
      };

      const state = uiReducer(stateWithNotification, removeNotification('non-existent'));

      expect(state.notifications).toHaveLength(1);
    });

    it('should handle removing from empty notifications', () => {
      const state = uiReducer(initialState, removeNotification('any-id'));
      expect(state.notifications).toHaveLength(0);
    });
  });

  describe('toggleSidebar', () => {
    it('should toggle sidebar from open to closed', () => {
      const state = uiReducer(initialState, toggleSidebar());
      expect(state.sidebarOpen).toBe(false);
    });

    it('should toggle sidebar from closed to open', () => {
      const closedState = { ...initialState, sidebarOpen: false };
      const state = uiReducer(closedState, toggleSidebar());
      expect(state.sidebarOpen).toBe(true);
    });

    it('should toggle multiple times correctly', () => {
      let state = uiReducer(initialState, toggleSidebar());
      expect(state.sidebarOpen).toBe(false);

      state = uiReducer(state, toggleSidebar());
      expect(state.sidebarOpen).toBe(true);

      state = uiReducer(state, toggleSidebar());
      expect(state.sidebarOpen).toBe(false);
    });
  });

  describe('state immutability', () => {
    it('should not mutate the original state', () => {
      const originalState = { ...initialState };
      uiReducer(originalState, setLoading(true));

      expect(originalState.loading).toBe(false);
    });
  });
});

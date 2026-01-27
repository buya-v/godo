import { describe, it, expect } from 'vitest';
import viewReducer, { setCurrentView, setViewData, clearView } from './viewSlice';

describe('viewSlice', () => {
  const initialState = {
    currentView: null,
    viewData: {},
  };

  describe('initial state', () => {
    it('should return the initial state', () => {
      const state = viewReducer(undefined, { type: 'unknown' });
      expect(state).toEqual(initialState);
    });
  });

  describe('setCurrentView', () => {
    it('should set the current view', () => {
      const state = viewReducer(initialState, setCurrentView('list-view-1'));
      expect(state.currentView).toBe('list-view-1');
    });

    it('should overwrite the previous current view', () => {
      const stateWithView = { ...initialState, currentView: 'old-view' };
      const state = viewReducer(stateWithView, setCurrentView('new-view'));
      expect(state.currentView).toBe('new-view');
    });
  });

  describe('setViewData', () => {
    it('should set view data for a new view', () => {
      const viewData = { columns: ['name', 'email'], filters: [] };
      const state = viewReducer(initialState, setViewData({
        viewId: 'view-1',
        data: viewData,
      }));

      expect(state.viewData['view-1']).toEqual(viewData);
    });

    it('should overwrite existing view data', () => {
      const existingState = {
        ...initialState,
        viewData: { 'view-1': { columns: ['old'] } },
      };
      const newData = { columns: ['new'], filters: ['active'] };

      const state = viewReducer(existingState, setViewData({
        viewId: 'view-1',
        data: newData,
      }));

      expect(state.viewData['view-1']).toEqual(newData);
    });

    it('should store multiple view data independently', () => {
      let state = viewReducer(initialState, setViewData({
        viewId: 'view-1',
        data: { type: 'list' },
      }));
      state = viewReducer(state, setViewData({
        viewId: 'view-2',
        data: { type: 'form' },
      }));

      expect(state.viewData['view-1']).toEqual({ type: 'list' });
      expect(state.viewData['view-2']).toEqual({ type: 'form' });
    });

    it('should handle complex data structures', () => {
      const complexData = {
        records: [{ id: 1, name: 'Test' }],
        pagination: { page: 1, limit: 50 },
        nested: { deep: { value: true } },
      };

      const state = viewReducer(initialState, setViewData({
        viewId: 'complex-view',
        data: complexData,
      }));

      expect(state.viewData['complex-view']).toEqual(complexData);
    });
  });

  describe('clearView', () => {
    it('should remove view data for specified view', () => {
      const stateWithData = {
        currentView: 'view-1',
        viewData: {
          'view-1': { data: 'test' },
          'view-2': { data: 'other' },
        },
      };

      const state = viewReducer(stateWithData, clearView('view-1'));

      expect(state.viewData['view-1']).toBeUndefined();
      expect(state.viewData['view-2']).toEqual({ data: 'other' });
    });

    it('should set currentView to null if clearing current view', () => {
      const stateWithData = {
        currentView: 'view-1',
        viewData: { 'view-1': { data: 'test' } },
      };

      const state = viewReducer(stateWithData, clearView('view-1'));

      expect(state.currentView).toBeNull();
    });

    it('should not change currentView if clearing a different view', () => {
      const stateWithData = {
        currentView: 'view-1',
        viewData: {
          'view-1': { data: 'test' },
          'view-2': { data: 'other' },
        },
      };

      const state = viewReducer(stateWithData, clearView('view-2'));

      expect(state.currentView).toBe('view-1');
    });

    it('should handle clearing non-existent view gracefully', () => {
      const state = viewReducer(initialState, clearView('non-existent'));

      expect(state.viewData).toEqual({});
      expect(state.currentView).toBeNull();
    });
  });

  describe('state immutability', () => {
    it('should not mutate the original state on setCurrentView', () => {
      const originalState = { ...initialState };
      viewReducer(originalState, setCurrentView('new-view'));

      expect(originalState.currentView).toBeNull();
    });

    it('should not mutate the original state on setViewData', () => {
      const originalState = { currentView: null, viewData: {} };
      viewReducer(originalState, setViewData({ viewId: 'view-1', data: {} }));

      expect(originalState.viewData).toEqual({});
    });
  });
});

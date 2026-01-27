import { describe, it, expect, vi, beforeEach } from 'vitest';
import { configureStore } from '@reduxjs/toolkit';
import recordReducer, {
  fetchRecords,
  updateRecord,
  clearRecords,
  selectRecordsByModel,
} from './recordSlice';
import { modelService } from '../../services/model/modelService';

// Mock modelService
vi.mock('../../services/model/modelService', () => ({
  modelService: {
    searchReadWithCount: vi.fn(),
    write: vi.fn(),
    read: vi.fn(),
  },
}));

describe('recordSlice', () => {
  const initialModelState = {
    records: [],
    cache: {},
    loading: false,
    error: null,
    count: 0,
  };

  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe('initial state', () => {
    it('should return an empty object as initial state', () => {
      const state = recordReducer(undefined, { type: 'unknown' });
      expect(state).toEqual({});
    });
  });

  describe('clearRecords', () => {
    it('should clear a specific model when model name is provided', () => {
      const stateWithData = {
        'res.partner': { ...initialModelState, records: [{ id: 1, name: 'Test' }] },
        'product.product': { ...initialModelState, records: [{ id: 2, name: 'Product' }] },
      };

      const state = recordReducer(stateWithData, clearRecords('res.partner'));

      expect(state['res.partner']).toBeUndefined();
      expect(state['product.product']).toBeDefined();
    });

    it('should clear all records when no model is provided', () => {
      const stateWithData = {
        'res.partner': { ...initialModelState, records: [{ id: 1 }] },
        'product.product': { ...initialModelState, records: [{ id: 2 }] },
      };

      const state = recordReducer(stateWithData, clearRecords(undefined));

      expect(state).toEqual({});
    });
  });

  describe('selectRecordsByModel', () => {
    it('should return model data if it exists', () => {
      const mockState = {
        records: {
          'res.partner': {
            records: [{ id: 1, name: 'Test' }],
            cache: { '1': { id: 1, name: 'Test' } },
            loading: false,
            error: null,
            count: 1,
          },
        },
      };

      const result = selectRecordsByModel(mockState as never, 'res.partner');

      expect(result.records).toHaveLength(1);
      expect(result.count).toBe(1);
    });

    it('should return initial model state if model does not exist', () => {
      const mockState = { records: {} };

      const result = selectRecordsByModel(mockState as never, 'non.existent');

      expect(result).toEqual(initialModelState);
    });
  });

  describe('fetchRecords async thunk', () => {
    const createTestStore = () => configureStore({
      reducer: { records: recordReducer },
    });

    it('should set loading true when pending', async () => {
      vi.mocked(modelService.searchReadWithCount).mockImplementation(
        () => new Promise(() => {}) // Never resolves
      );

      const store = createTestStore();
      store.dispatch(fetchRecords({ model: 'res.partner' }));

      const state = store.getState().records['res.partner'];
      expect(state.loading).toBe(true);
      expect(state.error).toBeNull();
    });

    it('should store records and count when fulfilled', async () => {
      const mockRecords = [
        { id: 1, name: 'Partner 1' },
        { id: 2, name: 'Partner 2' },
      ];
      vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
        records: mockRecords,
        count: 2,
      });

      const store = createTestStore();
      await store.dispatch(fetchRecords({ model: 'res.partner' }));

      const state = store.getState().records['res.partner'];
      expect(state.loading).toBe(false);
      expect(state.records).toEqual(mockRecords);
      expect(state.count).toBe(2);
      expect(state.cache['1']).toEqual(mockRecords[0]);
      expect(state.cache['2']).toEqual(mockRecords[1]);
    });

    it('should pass params to searchReadWithCount', async () => {
      vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
        records: [],
        count: 0,
      });

      const store = createTestStore();
      const params = {
        domain: [['active', '=', true]],
        limit: 10,
        offset: 0,
      };

      await store.dispatch(fetchRecords({ model: 'res.partner', params }));

      expect(modelService.searchReadWithCount).toHaveBeenCalledWith('res.partner', params);
    });

    it('should set error when rejected', async () => {
      vi.mocked(modelService.searchReadWithCount).mockRejectedValue(
        new Error('Network error')
      );

      const store = createTestStore();
      await store.dispatch(fetchRecords({ model: 'res.partner' }));

      const state = store.getState().records['res.partner'];
      expect(state.loading).toBe(false);
      expect(state.error).toBe('Network error');
    });

    it('should handle non-Error rejection', async () => {
      vi.mocked(modelService.searchReadWithCount).mockRejectedValue('String error');

      const store = createTestStore();
      await store.dispatch(fetchRecords({ model: 'res.partner' }));

      const state = store.getState().records['res.partner'];
      expect(state.error).toBe('Failed to fetch records');
    });
  });

  describe('updateRecord async thunk', () => {
    const createTestStore = (preloadedState = {}) => configureStore({
      reducer: { records: recordReducer },
      preloadedState: { records: preloadedState },
    });

    it('should set loading true when pending', async () => {
      vi.mocked(modelService.write).mockImplementation(
        () => new Promise(() => {}) // Never resolves
      );

      const store = createTestStore({
        'res.partner': { ...initialModelState },
      });

      store.dispatch(updateRecord({
        model: 'res.partner',
        id: 1,
        values: { name: 'Updated' },
      }));

      const state = store.getState().records['res.partner'];
      expect(state.loading).toBe(true);
    });

    it('should update record in state when fulfilled', async () => {
      const originalRecord = { id: 1, name: 'Original' };
      const updatedRecord = { id: 1, name: 'Updated' };

      vi.mocked(modelService.write).mockResolvedValue(undefined);
      vi.mocked(modelService.read).mockResolvedValue(updatedRecord);

      const store = createTestStore({
        'res.partner': {
          ...initialModelState,
          records: [originalRecord],
          cache: { '1': originalRecord },
        },
      });

      await store.dispatch(updateRecord({
        model: 'res.partner',
        id: 1,
        values: { name: 'Updated' },
      }));

      const state = store.getState().records['res.partner'];
      expect(state.loading).toBe(false);
      expect(state.records[0]).toEqual(updatedRecord);
      expect(state.cache['1']).toEqual(updatedRecord);
    });

    it('should call write with correct parameters', async () => {
      vi.mocked(modelService.write).mockResolvedValue(undefined);
      vi.mocked(modelService.read).mockResolvedValue({ id: 1, name: 'Updated' });

      const store = createTestStore({
        'res.partner': { ...initialModelState },
      });

      await store.dispatch(updateRecord({
        model: 'res.partner',
        id: 1,
        values: { name: 'Updated', email: 'test@test.com' },
      }));

      expect(modelService.write).toHaveBeenCalledWith(
        'res.partner',
        [1],
        { name: 'Updated', email: 'test@test.com' }
      );
    });

    it('should set error when rejected', async () => {
      vi.mocked(modelService.write).mockRejectedValue(new Error('Update failed'));

      const store = createTestStore({
        'res.partner': { ...initialModelState },
      });

      await store.dispatch(updateRecord({
        model: 'res.partner',
        id: 1,
        values: { name: 'Updated' },
      }));

      const state = store.getState().records['res.partner'];
      expect(state.loading).toBe(false);
      expect(state.error).toBe('Update failed');
    });

    it('should handle non-Error rejection', async () => {
      vi.mocked(modelService.write).mockRejectedValue('String error');

      const store = createTestStore({
        'res.partner': { ...initialModelState },
      });

      await store.dispatch(updateRecord({
        model: 'res.partner',
        id: 1,
        values: { name: 'Updated' },
      }));

      const state = store.getState().records['res.partner'];
      expect(state.error).toBe('Failed to update record');
    });

    it('should update cache even if record not in records array', async () => {
      const updatedRecord = { id: 99, name: 'New Record' };

      vi.mocked(modelService.write).mockResolvedValue(undefined);
      vi.mocked(modelService.read).mockResolvedValue(updatedRecord);

      const store = createTestStore({
        'res.partner': {
          ...initialModelState,
          records: [{ id: 1, name: 'Other' }],
        },
      });

      await store.dispatch(updateRecord({
        model: 'res.partner',
        id: 99,
        values: { name: 'New Record' },
      }));

      const state = store.getState().records['res.partner'];
      expect(state.cache['99']).toEqual(updatedRecord);
      // Original record should still be there
      expect(state.records[0]).toEqual({ id: 1, name: 'Other' });
    });
  });

  describe('state immutability', () => {
    it('should not mutate original state on clearRecords', () => {
      const originalState = {
        'res.partner': { ...initialModelState },
      };
      const stateCopy = JSON.parse(JSON.stringify(originalState));

      recordReducer(originalState, clearRecords('res.partner'));

      expect(originalState).toEqual(stateCopy);
    });
  });
});

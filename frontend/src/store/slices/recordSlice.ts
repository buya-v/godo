import { createSlice, createAsyncThunk, PayloadAction } from '@reduxjs/toolkit';
import { modelService, ModelRecord, SearchReadParams } from '../../services/model/modelService';
import { RootState } from '../store';

// State shape for a single model
interface ModelData {
  records: ModelRecord[];
  cache: { [key: string]: ModelRecord }; // Cache by ID for quick lookups
  loading: boolean;
  error: string | null;
  count: number;
}

// The overall state shape, keyed by model name
interface RecordState {
  [model: string]: ModelData;
}

const initialState: RecordState = {};

const initialModelState: ModelData = {
  records: [],
  cache: {},
  loading: false,
  error: null,
  count: 0,
};

// Generic async thunk for fetching a list of records
export const fetchRecords = createAsyncThunk(
  'records/fetchRecords',
  async ({ model, params }: { model: string; params?: SearchReadParams }, { rejectWithValue }) => {
    try {
      // We use searchReadWithCount to get both records and count
      const response = await modelService.searchReadWithCount(model, params || {});
      return { model, ...response };
    } catch (error: unknown) {
      const message = error instanceof Error ? error.message : 'Failed to fetch records';
      return rejectWithValue(message);
    }
  }
);

// Generic async thunk for updating a record
export const updateRecord = createAsyncThunk(
  'records/updateRecord',
  async ({ model, id, values }: { model: string; id: number; values: Partial<ModelRecord> }, { rejectWithValue }) => {
    try {
      // Use write for updating - it's a bulk operation but works for single records too
      await modelService.write(model, [id], values);
      // Re-fetch the record to get the updated values
      const record = await modelService.read(model, id);
      return { model, record };
    } catch (error: unknown) {
      const message = error instanceof Error ? error.message : 'Failed to update record';
      return rejectWithValue(message);
    }
  }
);

const recordSlice = createSlice({
  name: 'records',
  initialState,
  reducers: {
    // Reducer to clear a specific model's state or the entire record state
    clearRecords: (state, action: PayloadAction<string | undefined>) => {
      if (action.payload) {
        delete state[action.payload];
      } else {
        return initialState;
      }
    },
  },
  extraReducers: (builder) => {
    builder
      // Reducers for fetchRecords
      .addCase(fetchRecords.pending, (state, action) => {
        const model = action.meta.arg.model;
        if (!state[model]) {
          state[model] = { ...initialModelState };
        }
        state[model].loading = true;
        state[model].error = null;
      })
      .addCase(fetchRecords.fulfilled, (state, action) => {
        const { model, records, count } = action.payload;
        if (!state[model]) {
          state[model] = { ...initialModelState };
        }
        state[model].loading = false;
        state[model].records = records;
        state[model].count = count;
        // Update the cache with the new records
        records.forEach(record => {
          state[model].cache[String(record.id)] = record;
        });
      })
      .addCase(fetchRecords.rejected, (state, action) => {
        const model = action.meta.arg.model;
        if (state[model]) {
          state[model].loading = false;
          state[model].error = action.payload as string;
        }
      })
      // Reducers for updateRecord
      .addCase(updateRecord.pending, (state, action) => {
        const model = action.meta.arg.model;
        if (state[model]) {
          state[model].loading = true; // Or use a specific 'updating' flag
        }
      })
      .addCase(updateRecord.fulfilled, (state, action) => {
        const { model, record } = action.payload;
        if (state[model]) {
          state[model].loading = false;
          // Update the record in the list if it exists
          const index = state[model].records.findIndex(r => r.id === record.id);
          if (index !== -1) {
            state[model].records[index] = record;
          }
          // Always update the cache
          state[model].cache[String(record.id)] = record;
        }
      })
      .addCase(updateRecord.rejected, (state, action) => {
        const model = action.meta.arg.model;
        if (state[model]) {
          state[model].loading = false;
          state[model].error = action.payload as string;
        }
      });
  },
});

export const { clearRecords } = recordSlice.actions;

// Selector to get data for a specific model
export const selectRecordsByModel = (state: RootState, model: string) => 
  state.records[model] || initialModelState;

export default recordSlice.reducer;


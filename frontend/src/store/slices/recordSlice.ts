import { createSlice, createAsyncThunk, PayloadAction } from '@reduxjs/toolkit';
import { modelService, Record, SearchReadParams } from '../../services/model/modelService';
import { RootState } from '../store';

// State shape for a single model
interface ModelData {
  records: Record[];
  cache: Record<string, Record>; // Cache by ID for quick lookups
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
      // We use searchRead to get both records and count
      const response = await modelService.client.searchRead(model, params);
      return { model, ...response };
    } catch (error: any) {
      return rejectWithValue(error.message || 'Failed to fetch records');
    }
  }
);

// Generic async thunk for updating a record
export const updateRecord = createAsyncThunk(
  'records/updateRecord',
  async ({ model, id, values }: { model: string; id: number; values: Partial<Record> }, { rejectWithValue }) => {
    try {
      const response = await modelService.client.update(model, id, values);
      return { model, record: response.record };
    } catch (error: any) {
      return rejectWithValue(error.message || 'Failed to update record');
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


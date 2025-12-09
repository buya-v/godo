import { createSlice, PayloadAction } from '@reduxjs/toolkit'

interface Record {
  id: number
  [key: string]: any
}

interface RecordState {
  records: Record[]
  cache: Record<string, Record>
}

const initialState: RecordState = {
  records: [],
  cache: {},
}

const recordSlice = createSlice({
  name: 'records',
  initialState,
  reducers: {
    setRecords: (state, action: PayloadAction<Record[]>) => {
      state.records = action.payload
      action.payload.forEach(record => {
        state.cache[`${record.id}`] = record
      })
    },
    addRecord: (state, action: PayloadAction<Record>) => {
      state.records.push(action.payload)
      state.cache[`${action.payload.id}`] = action.payload
    },
    updateRecord: (state, action: PayloadAction<Record>) => {
      const index = state.records.findIndex(r => r.id === action.payload.id)
      if (index !== -1) {
        state.records[index] = action.payload
      }
      state.cache[`${action.payload.id}`] = action.payload
    },
    removeRecord: (state, action: PayloadAction<number>) => {
      state.records = state.records.filter(r => r.id !== action.payload)
      delete state.cache[`${action.payload}`]
    },
    clearCache: (state) => {
      state.cache = {}
    },
  },
})

export const { setRecords, addRecord, updateRecord, removeRecord, clearCache } = recordSlice.actions
export default recordSlice.reducer


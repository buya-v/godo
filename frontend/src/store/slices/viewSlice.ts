import { createSlice, PayloadAction } from '@reduxjs/toolkit'

interface ViewState {
  currentView: string | null
  viewData: Record<string, unknown>
}

const initialState: ViewState = {
  currentView: null,
  viewData: {},
}

const viewSlice = createSlice({
  name: 'views',
  initialState,
  reducers: {
    setCurrentView: (state, action: PayloadAction<string>) => {
      state.currentView = action.payload
    },
    setViewData: (state, action: PayloadAction<{ viewId: string; data: unknown }>) => {
      state.viewData[action.payload.viewId] = action.payload.data
    },
    clearView: (state, action: PayloadAction<string>) => {
      delete state.viewData[action.payload]
      if (state.currentView === action.payload) {
        state.currentView = null
      }
    },
  },
})

export const { setCurrentView, setViewData, clearView } = viewSlice.actions
export default viewSlice.reducer

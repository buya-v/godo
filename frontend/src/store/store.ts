import { configureStore } from '@reduxjs/toolkit'
import recordReducer from './slices/recordSlice'
import viewReducer from './slices/viewSlice'
import uiReducer from './slices/uiSlice'
import authReducer from './slices/authSlice'
import themeReducer from './slices/themeSlice'

export const store = configureStore({
  reducer: {
    auth: authReducer,
    records: recordReducer,
    views: viewReducer,
    ui: uiReducer,
    theme: themeReducer,
  },
})

export type RootState = ReturnType<typeof store.getState>
export type AppDispatch = typeof store.dispatch


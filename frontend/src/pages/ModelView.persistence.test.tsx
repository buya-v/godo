import React from 'react';
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { MemoryRouter, Routes, Route } from 'react-router-dom';
import { Provider } from 'react-redux';
import { configureStore } from '@reduxjs/toolkit';
import ModelView from './ModelView';
import authReducer from '../store/slices/authSlice';
import { readListState, writeListState } from '../hooks/useListStatePersistence';

const { mockApiClient } = vi.hoisted(() => {
  const mockClient = {
    getToken: vi.fn(() => null),
    setToken: vi.fn(),
    removeToken: vi.fn(),
    getTranslations: vi.fn().mockResolvedValue({}),
    getModelInfo: vi.fn().mockResolvedValue({ model: 'res.partner', name: 'Partners' }),
    getViewDefinition: vi.fn().mockResolvedValue({
      fields: [
        { name: 'name', label: 'Name', type: 'char', visible: true },
        { name: 'email', label: 'Email', type: 'char', visible: true },
      ],
    }),
    searchRead: vi.fn().mockResolvedValue({
      model: 'res.partner',
      count: 60,
      records: [{ id: 1, name: 'Acme' }],
    }),
    delete: vi.fn(),
    bulkUpdate: vi.fn(),
    export: vi.fn(),
    update: vi.fn(),
  };
  return { mockApiClient: mockClient };
});

vi.mock('../services/api', () => ({
  default: mockApiClient,
  apiClient: mockApiClient,
}));

const store = configureStore({ reducer: { auth: authReducer } });

const renderAt = (path: string) =>
  render(
    <Provider store={store}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="*" element={<ModelView modelPath={path.replace(/^\//, '')} />} />
        </Routes>
      </MemoryRouter>
    </Provider>
  );

describe('ModelView list state persistence', () => {
  beforeEach(() => {
    window.sessionStorage.clear();
    vi.clearAllMocks();
  });

  it('restores the search, filter and page state stored for its route', async () => {
    writeListState('/res/partner', {
      searchQuery: 'Acme',
      advancedDomain: [['name', 'ilike', 'Acme']],
      page: 2,
      rowsPerPage: 25,
    });

    renderAt('/res/partner');

    const input = await screen.findByPlaceholderText('Search... (/)');
    expect(input).toHaveValue('Acme');

    await waitFor(() => {
      expect(mockApiClient.searchRead).toHaveBeenCalledWith(
        'res.partner',
        expect.objectContaining({
          domain: [['name', 'ilike', 'Acme']],
          limit: 25,
          offset: 50,
        })
      );
    });
  });

  it('restores only the state stored for the current route', async () => {
    writeListState('/res/partner', { searchQuery: 'Acme', page: 1, rowsPerPage: 25 });
    writeListState('/res/company', { searchQuery: 'Globex', page: 3, rowsPerPage: 50 });

    renderAt('/res/partner');

    const input = await screen.findByPlaceholderText('Search... (/)');
    expect(input).toHaveValue('Acme');

    await waitFor(() => {
      expect(mockApiClient.searchRead).toHaveBeenCalledWith(
        'res.partner',
        expect.objectContaining({ limit: 25, offset: 25 })
      );
    });
  });

  it('persists its state to its route key on unmount', async () => {
    const { unmount } = renderAt('/res/partner');
    const input = await screen.findByPlaceholderText('Search... (/)');

    fireEvent.change(input, { target: { value: 'Widget' } });
    unmount();

    expect(readListState('/res/partner')).toEqual(
      expect.objectContaining({ searchQuery: 'Widget', page: 0, rowsPerPage: 25 })
    );
    expect(readListState('/res/company')).toBeNull();
  });
});

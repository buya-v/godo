import { describe, it, expect, beforeEach, vi } from 'vitest';
import { renderHook } from '@testing-library/react';
import {
  clearListState,
  listStateStorageKey,
  readListState,
  usePersistListState,
  writeListState,
} from './useListStatePersistence';

const PATH = '/partners';

describe('list state persistence', () => {
  beforeEach(() => {
    window.sessionStorage.clear();
  });

  it('round-trips state through sessionStorage', () => {
    const state = {
      searchQuery: 'Acme',
      advancedDomain: [['name', 'ilike', 'Acme']],
      activeFilters: ['Name contains Acme'],
      page: 2,
      rowsPerPage: 25,
    };

    writeListState(PATH, state);

    expect(readListState(PATH)).toEqual(state);
  });

  it('scopes state to the route path', () => {
    writeListState('/partners', { searchQuery: 'Acme' });
    writeListState('/products', { searchQuery: 'Widget' });

    expect(readListState('/partners')).toEqual({ searchQuery: 'Acme' });
    expect(readListState('/products')).toEqual({ searchQuery: 'Widget' });
  });

  it('returns null when nothing was stored', () => {
    expect(readListState(PATH)).toBeNull();
  });

  it('returns null instead of throwing on corrupt JSON', () => {
    window.sessionStorage.setItem(listStateStorageKey(PATH), '{not json');

    expect(readListState(PATH)).toBeNull();
  });

  it('returns null for stored values that are not a JSON object', () => {
    window.sessionStorage.setItem(listStateStorageKey(PATH), '[1,2,3]');
    expect(readListState(PATH)).toBeNull();

    window.sessionStorage.setItem(listStateStorageKey(PATH), '"just a string"');
    expect(readListState(PATH)).toBeNull();
  });

  it('clears a stored state', () => {
    writeListState(PATH, { searchQuery: 'Acme' });
    clearListState(PATH);

    expect(readListState(PATH)).toBeNull();
  });

  it('does not throw when storage rejects a write', () => {
    const setItem = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('QuotaExceededError');
    });

    expect(() => writeListState(PATH, { searchQuery: 'Acme' })).not.toThrow();

    setItem.mockRestore();
  });

  it('writes the latest state when the list unmounts', () => {
    const { result, rerender, unmount } = renderHook(
      ({ query }: { query: string }) =>
        usePersistListState(PATH, () => ({ searchQuery: query, page: 1 })),
      { initialProps: { query: 'first' } }
    );

    // The hook only persists on unmount, so nothing is stored while mounted.
    expect(readListState(PATH)).toBeNull();
    expect(result.current).toBeUndefined();

    rerender({ query: 'second' });
    unmount();

    expect(readListState(PATH)).toEqual({ searchQuery: 'second', page: 1 });
  });
});

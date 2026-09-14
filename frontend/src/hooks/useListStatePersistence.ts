import { useEffect, useRef } from 'react';
import { Domain, isDomain } from '../types';

/**
 * List state remembered per route so browser Back or a breadcrumb return can
 * re-open the list with the search, filters and page the user left.
 *
 * The state is written to sessionStorage when the list unmounts (navigating to
 * a record, another page, or away) and read back by the list on mount. It is
 * intentionally session-scoped: a new browser tab starts clean, and the state
 * never outlives the tab.
 */
export interface PersistedListState {
  searchQuery: string;
  advancedDomain: Domain;
  activeFilters: string[];
  page: number;
  rowsPerPage: number;
  // The list/kanban/graph/... view the user switched to. Restored on Back so a
  // remount lands on the same view rather than the default list (ACT-002).
  viewType?: string;
}

const STORAGE_PREFIX = 'godo:list-state:';

export function listStateStorageKey(path: string): string {
  return `${STORAGE_PREFIX}${path}`;
}

function sessionStorageOrNull(): Storage | null {
  try {
    return typeof window !== 'undefined' ? window.sessionStorage : null;
  } catch {
    // Accessing sessionStorage can throw when storage is disabled; list-state
    // restoration is best-effort and must never break rendering.
    return null;
  }
}

export function readListState(path: string): Partial<PersistedListState> | null {
  const storage = sessionStorageOrNull();
  if (!storage) {
    return null;
  }
  try {
    const raw = storage.getItem(listStateStorageKey(path));
    if (!raw) {
      return null;
    }
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return null;
    }
    const state = parsed as Partial<PersistedListState>;
    // Stored state is untrusted input: drop a domain that is not a domain
    // rather than restoring it into a live search.
    if (state.advancedDomain !== undefined && !isDomain(state.advancedDomain)) {
      delete state.advancedDomain;
    }
    return state;
  } catch {
    return null;
  }
}

export function writeListState(path: string, state: Partial<PersistedListState>): void {
  const storage = sessionStorageOrNull();
  if (!storage) {
    return;
  }
  try {
    storage.setItem(listStateStorageKey(path), JSON.stringify(state));
  } catch {
    // Quota or disabled storage: dropping the restore is preferable to a crash.
  }
}

export function clearListState(path: string): void {
  const storage = sessionStorageOrNull();
  if (!storage) {
    return;
  }
  try {
    storage.removeItem(listStateStorageKey(path));
  } catch {
    // Ignore: there is nothing to recover if storage rejects the removal.
  }
}

/**
 * Persist the list state when the component unmounts. `getState` is called at
 * unmount time so the latest state is captured without triggering a storage
 * write on every keystroke.
 */
export function usePersistListState(
  path: string,
  getState: () => Partial<PersistedListState>
): void {
  const getStateRef = useRef(getState);
  getStateRef.current = getState;
  useEffect(() => {
    return () => writeListState(path, getStateRef.current());
  }, [path]);
}

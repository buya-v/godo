import { useEffect, useCallback } from 'react';
import { useNavigate } from 'react-router-dom';

export interface Shortcut {
  key: string;
  ctrl?: boolean;
  shift?: boolean;
  alt?: boolean;
  action: () => void;
  description?: string;
  global?: boolean; // Works even in input fields
  category?: string; // For grouping in help dialog
}

interface UseKeyboardShortcutsOptions {
  enabled?: boolean;
}

export const useKeyboardShortcuts = (
  shortcuts: Shortcut[],
  options: UseKeyboardShortcutsOptions = {}
) => {
  const { enabled = true } = options;

  const handleKeyDown = useCallback(
    (e: KeyboardEvent) => {
      if (!enabled) return;

      // Check if user is typing in an input field
      const target = e.target as HTMLElement;
      const isInputField =
        target.tagName === 'INPUT' ||
        target.tagName === 'TEXTAREA' ||
        target.tagName === 'SELECT' ||
        target.isContentEditable;

      for (const shortcut of shortcuts) {
        // Skip non-global shortcuts when in input fields (except Escape)
        if (isInputField && !shortcut.global && shortcut.key !== 'Escape') {
          continue;
        }

        const ctrlMatch = shortcut.ctrl ? (e.ctrlKey || e.metaKey) : !(e.ctrlKey || e.metaKey);
        const shiftMatch = shortcut.shift ? e.shiftKey : !e.shiftKey;
        const altMatch = shortcut.alt ? e.altKey : !e.altKey;
        const keyMatch = e.key.toLowerCase() === shortcut.key.toLowerCase();

        if (ctrlMatch && shiftMatch && altMatch && keyMatch) {
          e.preventDefault();
          e.stopPropagation();
          shortcut.action();
          return;
        }
      }
    },
    [shortcuts, enabled]
  );

  useEffect(() => {
    if (enabled) {
      window.addEventListener('keydown', handleKeyDown);
      return () => window.removeEventListener('keydown', handleKeyDown);
    }
  }, [handleKeyDown, enabled]);
};

// Format shortcut for display
export const formatShortcut = (shortcut: Shortcut): string => {
  const parts: string[] = [];
  if (shortcut.ctrl) parts.push('Ctrl');
  if (shortcut.alt) parts.push('Alt');
  if (shortcut.shift) parts.push('Shift');

  let key = shortcut.key;
  // Format special keys
  if (key === 'ArrowLeft') key = '←';
  else if (key === 'ArrowRight') key = '→';
  else if (key === 'ArrowUp') key = '↑';
  else if (key === 'ArrowDown') key = '↓';
  else if (key === 'Escape') key = 'Esc';
  else if (key === ' ') key = 'Space';
  else key = key.toUpperCase();

  parts.push(key);
  return parts.join('+');
};

// Common shortcuts hook for app-wide shortcuts
export const useCommonShortcuts = (onShowHelp?: () => void) => {
  const navigate = useNavigate();

  useKeyboardShortcuts([
    {
      key: 'k',
      ctrl: true,
      action: () => {
        // Focus search bar if available
        const searchInput = document.querySelector('input[type="search"], input[placeholder*="Search"]') as HTMLInputElement;
        if (searchInput) {
          searchInput.focus();
        }
      },
      description: 'Focus search',
      category: 'Navigation',
      global: true,
    },
    {
      key: 'h',
      ctrl: true,
      action: () => {
        navigate('/');
      },
      description: 'Go to home',
      category: 'Navigation',
    },
    {
      key: '?',
      shift: true,
      action: () => {
        if (onShowHelp) {
          onShowHelp();
        }
      },
      description: 'Show keyboard shortcuts',
      category: 'General',
    },
  ]);
};

// List view shortcuts
export const getListViewShortcuts = (handlers: {
  onNew?: () => void;
  onSearch?: () => void;
  onRefresh?: () => void;
  onNextPage?: () => void;
  onPrevPage?: () => void;
  onEscape?: () => void;
}): Shortcut[] => {
  const shortcuts: Shortcut[] = [];

  if (handlers.onNew) {
    shortcuts.push({
      key: 'n',
      alt: true,
      action: handlers.onNew,
      description: 'Create new record',
      category: 'Actions',
    });
  }

  if (handlers.onSearch) {
    shortcuts.push({
      key: '/',
      action: handlers.onSearch,
      description: 'Focus search',
      category: 'Navigation',
    });
  }

  if (handlers.onRefresh) {
    shortcuts.push({
      key: 'r',
      alt: true,
      action: handlers.onRefresh,
      description: 'Refresh list',
      category: 'Actions',
    });
  }

  if (handlers.onNextPage) {
    shortcuts.push({
      key: 'ArrowRight',
      alt: true,
      action: handlers.onNextPage,
      description: 'Next page',
      category: 'Navigation',
    });
  }

  if (handlers.onPrevPage) {
    shortcuts.push({
      key: 'ArrowLeft',
      alt: true,
      action: handlers.onPrevPage,
      description: 'Previous page',
      category: 'Navigation',
    });
  }

  if (handlers.onEscape) {
    shortcuts.push({
      key: 'Escape',
      action: handlers.onEscape,
      description: 'Clear / Close',
      category: 'General',
      global: true,
    });
  }

  return shortcuts;
};

// Form view shortcuts
export const getFormViewShortcuts = (handlers: {
  onSave?: () => void;
  onCancel?: () => void;
  onEdit?: () => void;
}): Shortcut[] => {
  const shortcuts: Shortcut[] = [];

  if (handlers.onSave) {
    shortcuts.push({
      key: 's',
      ctrl: true,
      action: handlers.onSave,
      description: 'Save record',
      category: 'Actions',
      global: true,
    });
  }

  if (handlers.onCancel) {
    shortcuts.push({
      key: 'Escape',
      action: handlers.onCancel,
      description: 'Cancel / Go back',
      category: 'Navigation',
      global: true,
    });
  }

  if (handlers.onEdit) {
    shortcuts.push({
      key: 'e',
      alt: true,
      action: handlers.onEdit,
      description: 'Edit record',
      category: 'Actions',
    });
  }

  return shortcuts;
};

// All shortcuts for help dialog
export const getAllShortcuts = (): Shortcut[] => [
  // Navigation
  { key: 'k', ctrl: true, action: () => {}, description: 'Focus search', category: 'Navigation' },
  { key: 'h', ctrl: true, action: () => {}, description: 'Go to home', category: 'Navigation' },
  { key: '/', action: () => {}, description: 'Focus search (in list)', category: 'Navigation' },
  { key: 'ArrowLeft', alt: true, action: () => {}, description: 'Previous page', category: 'Navigation' },
  { key: 'ArrowRight', alt: true, action: () => {}, description: 'Next page', category: 'Navigation' },
  { key: 'Escape', action: () => {}, description: 'Clear / Close / Cancel', category: 'Navigation' },
  // Actions
  { key: 'n', alt: true, action: () => {}, description: 'Create new record', category: 'Actions' },
  { key: 'r', alt: true, action: () => {}, description: 'Refresh list', category: 'Actions' },
  { key: 's', ctrl: true, action: () => {}, description: 'Save record (in form)', category: 'Actions' },
  { key: 'e', alt: true, action: () => {}, description: 'Edit record', category: 'Actions' },
  // General
  { key: '?', shift: true, action: () => {}, description: 'Show keyboard shortcuts', category: 'General' },
];


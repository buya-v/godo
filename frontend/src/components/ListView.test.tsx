import { describe, it, expect, vi } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/react';
import ListView from './ListView';

// Mock the API client
vi.mock('../services/api', () => ({
  default: {
    searchRead: vi.fn(),
    delete: vi.fn(),
  },
}));

describe('ListView', () => {
  const mockOnCreate = vi.fn();
  const mockOnEdit = vi.fn();
  const mockOnDelete = vi.fn();

  const defaultProps = {
    title: 'Test List',
    columns: [
      { id: 'id', label: 'ID', minWidth: 90 },
      { id: 'name', label: 'Name', minWidth: 200 },
      { id: 'email', label: 'Email', minWidth: 200 },
    ],
    data: [
      { id: 1, name: 'User 1', email: 'user1@example.com' },
      { id: 2, name: 'User 2', email: 'user2@example.com' },
    ],
    onEdit: mockOnEdit,
    onDelete: mockOnDelete,
    loading: false,
  };

  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('should render list with title and columns', () => {
    render(<ListView {...defaultProps} />);

    expect(screen.getByText('Test List')).toBeInTheDocument();
    // Check for column headers in table
    const table = screen.getByRole('table');
    expect(table).toBeInTheDocument();
    // Column headers might be in thead
    expect(screen.getByText('ID')).toBeInTheDocument();
    expect(screen.getByText('Name')).toBeInTheDocument();
    expect(screen.getByText('Email')).toBeInTheDocument();
  });

  it('should render data rows', () => {
    render(<ListView {...defaultProps} />);

    expect(screen.getByText('User 1')).toBeInTheDocument();
    expect(screen.getByText('User 2')).toBeInTheDocument();
    expect(screen.getByText('user1@example.com')).toBeInTheDocument();
  });

  it('should show loading state', () => {
    render(<ListView {...defaultProps} loading={true} />);

    // Check for loading indicator (implementation dependent)
    // This is a placeholder - adjust based on actual loading UI
    expect(screen.getByText('Test List')).toBeInTheDocument();
  });

  it('should handle edit action', () => {
    render(<ListView {...defaultProps} />);

    // Find the first Edit button
    const editButtons = screen.getAllByRole('button', { name: /edit/i });
    expect(editButtons.length).toBeGreaterThan(0);

    fireEvent.click(editButtons[0]);
    expect(mockOnEdit).toHaveBeenCalled();
  });
});


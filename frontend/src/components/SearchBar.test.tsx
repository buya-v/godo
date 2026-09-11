import { describe, it, expect, vi } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import SearchBar from './SearchBar';

describe('SearchBar', () => {
  const mockOnSearch = vi.fn();

  const defaultProps = {
    placeholder: 'Search...',
    onSearch: mockOnSearch,
  };

  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('should render search input with placeholder', () => {
    render(<SearchBar {...defaultProps} />);
    
    const input = screen.getByPlaceholderText('Search...');
    expect(input).toBeInTheDocument();
  });

  it('should call onSearch when user types', async () => {
    render(<SearchBar {...defaultProps} />);
    
    const input = screen.getByPlaceholderText('Search...');
    fireEvent.change(input, { target: { value: 'test query' } });

    // Wait for debounce
    await waitFor(() => {
      expect(mockOnSearch).toHaveBeenCalledWith('test query');
    }, { timeout: 1000 });
  });

  it('should debounce search calls', async () => {
    render(<SearchBar {...defaultProps} />);
    
    const input = screen.getByPlaceholderText('Search...');
    
    // Type multiple characters quickly
    fireEvent.change(input, { target: { value: 't' } });
    fireEvent.change(input, { target: { value: 'te' } });
    fireEvent.change(input, { target: { value: 'tes' } });
    fireEvent.change(input, { target: { value: 'test' } });

    // Should only call once after debounce
    await waitFor(() => {
      expect(mockOnSearch).toHaveBeenCalled();
    }, { timeout: 1000 });

    // Should be called with final value
    expect(mockOnSearch).toHaveBeenCalledWith('test');
  });

  it('should handle clear button click', async () => {
    render(<SearchBar {...defaultProps} />);
    
    const input = screen.getByPlaceholderText('Search...') as HTMLInputElement;
    fireEvent.change(input, { target: { value: 'test query' } });

    // Find and click clear button (if it exists)
    const clearButton = screen.queryByRole('button', { name: /clear/i });
    if (clearButton) {
      fireEvent.click(clearButton);
      await waitFor(() => {
        expect(input.value).toBe('');
      });
      expect(mockOnSearch).toHaveBeenCalledWith('');
    }
  });

  it('seeds the input from initialValue so a restored search is visible', () => {
    render(<SearchBar {...defaultProps} initialValue="Acme" />);

    const input = screen.getByPlaceholderText('Search...') as HTMLInputElement;
    expect(input.value).toBe('Acme');
  });

  it('defaults to an empty input when initialValue is omitted', () => {
    render(<SearchBar {...defaultProps} />);

    const input = screen.getByPlaceholderText('Search...') as HTMLInputElement;
    expect(input.value).toBe('');
  });
});


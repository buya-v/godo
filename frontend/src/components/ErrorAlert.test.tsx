import { describe, it, expect, vi } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/react';
import ErrorAlert from './ErrorAlert';

describe('ErrorAlert', () => {
  const mockOnClose = vi.fn();

  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('should render error message', () => {
    render(<ErrorAlert error="Test error message" onClose={mockOnClose} />);
    
    expect(screen.getByText('Test error message')).toBeInTheDocument();
  });

  it('should not render when error is null', () => {
    const { container } = render(<ErrorAlert error={null} onClose={mockOnClose} />);
    
    expect(container.firstChild).toBeNull();
  });

  it('should not render when error is empty string', () => {
    const { container } = render(<ErrorAlert error="" onClose={mockOnClose} />);
    
    expect(container.firstChild).toBeNull();
  });

  it('should call onClose when close button is clicked', () => {
    render(<ErrorAlert error="Test error" onClose={mockOnClose} />);
    
    const closeButton = screen.getByRole('button', { name: /close/i });
    fireEvent.click(closeButton);
    
    expect(mockOnClose).toHaveBeenCalledTimes(1);
  });

  it('should render with severity error by default', () => {
    render(<ErrorAlert error="Test error" onClose={mockOnClose} />);
    
    // Material-UI Alert with severity="error" should be present
    const alert = screen.getByRole('alert');
    expect(alert).toBeInTheDocument();
  });

  it('should handle error string', () => {
    render(<ErrorAlert error="Simple error string" onClose={mockOnClose} />);
    
    expect(screen.getByText('Simple error string')).toBeInTheDocument();
  });
});


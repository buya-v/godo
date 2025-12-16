import { describe, it, expect, vi } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/react';
import SuccessAlert from './SuccessAlert';

describe('SuccessAlert', () => {
  const mockOnClose = vi.fn();

  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('should render success message', () => {
    render(<SuccessAlert message="Operation successful" onClose={mockOnClose} />);
    
    expect(screen.getByText('Operation successful')).toBeInTheDocument();
  });

  it('should not render when message is null', () => {
    const { container } = render(<SuccessAlert message={null} onClose={mockOnClose} />);
    
    expect(container.firstChild).toBeNull();
  });

  it('should not render when message is empty string', () => {
    const { container } = render(<SuccessAlert message="" onClose={mockOnClose} />);
    
    expect(container.firstChild).toBeNull();
  });

  it('should call onClose when close button is clicked', () => {
    render(<SuccessAlert message="Success message" onClose={mockOnClose} />);
    
    const closeButton = screen.getByRole('button', { name: /close/i });
    fireEvent.click(closeButton);
    
    expect(mockOnClose).toHaveBeenCalledTimes(1);
  });

  it('should render with severity success', () => {
    render(<SuccessAlert message="Success message" onClose={mockOnClose} />);
    
    // Material-UI Alert with severity="success" should be present
    const alert = screen.getByRole('alert');
    expect(alert).toBeInTheDocument();
  });
});


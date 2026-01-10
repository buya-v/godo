import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import QuickCreateDialog from './QuickCreateDialog';
import apiClient from '../services/api';

// Mock the API client
vi.mock('../services/api', () => ({
  default: {
    create: vi.fn(),
  },
}));

describe('QuickCreateDialog', () => {
  const mockOnClose = vi.fn();
  const mockOnCreated = vi.fn();

  const defaultProps = {
    open: true,
    onClose: mockOnClose,
    onCreated: mockOnCreated,
    model: 'res.partner',
  };

  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('should render dialog when open', () => {
    render(<QuickCreateDialog {...defaultProps} />);

    expect(screen.getByText('Create Partner')).toBeInTheDocument();
  });

  it('should not render when closed', () => {
    render(<QuickCreateDialog {...defaultProps} open={false} />);

    expect(screen.queryByText('Create Partner')).not.toBeInTheDocument();
  });

  it('should use custom title when provided', () => {
    render(<QuickCreateDialog {...defaultProps} title="Add New Customer" />);

    expect(screen.getByText('Add New Customer')).toBeInTheDocument();
  });

  it('should render default fields for res.partner', () => {
    render(<QuickCreateDialog {...defaultProps} />);

    expect(screen.getByLabelText(/Name/i)).toBeInTheDocument();
    expect(screen.getByLabelText(/Email/i)).toBeInTheDocument();
    expect(screen.getByLabelText(/Phone/i)).toBeInTheDocument();
    expect(screen.getByLabelText(/Is Company/i)).toBeInTheDocument();
  });

  it('should render default fields for product.product', () => {
    render(<QuickCreateDialog {...defaultProps} model="product.product" />);

    expect(screen.getByLabelText(/Name/i)).toBeInTheDocument();
    expect(screen.getByLabelText(/Price/i)).toBeInTheDocument();
    // Type is a Select field, check by text
    expect(screen.getByText('Consumable')).toBeInTheDocument(); // Default type value
  });

  it('should render custom fields when provided', () => {
    const customFields = [
      { name: 'custom_field', label: 'Custom Field', type: 'char' as const, required: true },
      { name: 'custom_number', label: 'Custom Number', type: 'integer' as const },
    ];

    render(<QuickCreateDialog {...defaultProps} fields={customFields} />);

    expect(screen.getByLabelText(/Custom Field/i)).toBeInTheDocument();
    expect(screen.getByLabelText(/Custom Number/i)).toBeInTheDocument();
  });

  it('should show fallback fields for unknown models', () => {
    render(<QuickCreateDialog {...defaultProps} model="custom.model" />);

    // Should show just the name field as fallback
    expect(screen.getByLabelText(/Name/i)).toBeInTheDocument();
  });

  it('should call onClose when cancel button is clicked', () => {
    render(<QuickCreateDialog {...defaultProps} />);

    const cancelButton = screen.getByRole('button', { name: /cancel/i });
    fireEvent.click(cancelButton);

    expect(mockOnClose).toHaveBeenCalled();
  });

  it('should show error when required field is empty', async () => {
    render(<QuickCreateDialog {...defaultProps} />);

    // Click create without filling required name field
    const createButton = screen.getByRole('button', { name: /create/i });
    fireEvent.click(createButton);

    await waitFor(() => {
      expect(screen.getByText('Name is required')).toBeInTheDocument();
    });

    expect(apiClient.create).not.toHaveBeenCalled();
  });

  it('should call API and onCreated when form is valid', async () => {
    (apiClient.create as any).mockResolvedValue({ id: 123, record: { id: 123, name: 'Test Partner' } });

    render(<QuickCreateDialog {...defaultProps} />);

    // Fill in the name field
    const nameInput = screen.getByLabelText(/Name/i);
    fireEvent.change(nameInput, { target: { value: 'Test Partner' } });

    // Click create
    const createButton = screen.getByRole('button', { name: /create/i });
    fireEvent.click(createButton);

    await waitFor(() => {
      expect(apiClient.create).toHaveBeenCalledWith('res.partner', expect.objectContaining({
        name: 'Test Partner',
      }));
    });

    await waitFor(() => {
      expect(mockOnCreated).toHaveBeenCalledWith(123, 'Test Partner');
    });

    expect(mockOnClose).toHaveBeenCalled();
  });

  it('should show error message when API call fails', async () => {
    (apiClient.create as any).mockRejectedValue(new Error('Server error'));

    render(<QuickCreateDialog {...defaultProps} />);

    // Fill in the name field
    const nameInput = screen.getByLabelText(/Name/i);
    fireEvent.change(nameInput, { target: { value: 'Test Partner' } });

    // Click create
    const createButton = screen.getByRole('button', { name: /create/i });
    fireEvent.click(createButton);

    await waitFor(() => {
      expect(screen.getByText('Server error')).toBeInTheDocument();
    });

    expect(mockOnClose).not.toHaveBeenCalled();
  });

  it('should handle boolean field toggle', () => {
    render(<QuickCreateDialog {...defaultProps} />);

    // Find the Is Company switch
    const isCompanySwitch = screen.getByLabelText(/Is Company/i);

    // Initially should be unchecked (default false)
    expect(isCompanySwitch).not.toBeChecked();

    // Toggle it
    fireEvent.click(isCompanySwitch);
    expect(isCompanySwitch).toBeChecked();
  });

  it('should render product form with all expected fields', () => {
    render(<QuickCreateDialog {...defaultProps} model="product.product" />);

    // Verify the dialog title is for Product
    expect(screen.getByText('Create Product')).toBeInTheDocument();

    // Verify name field exists
    expect(screen.getByLabelText(/Name/i)).toBeInTheDocument();

    // Check there's a number input for price
    const numberInputs = screen.getAllByRole('spinbutton');
    expect(numberInputs.length).toBeGreaterThan(0);

    // Check the default value 'Consumable' is shown (for type field)
    expect(screen.getByText('Consumable')).toBeInTheDocument();
  });

  it('should handle number field input for price', () => {
    render(<QuickCreateDialog {...defaultProps} model="product.product" />);

    // Find the price input - first spinbutton in product form
    const priceInputs = screen.getAllByRole('spinbutton');
    expect(priceInputs.length).toBeGreaterThan(0);

    const priceInput = priceInputs[0];
    fireEvent.change(priceInput, { target: { value: '99.99' } });

    expect(priceInput).toHaveValue(99.99);
  });

  it('should reset form when dialog reopens', async () => {
    const { rerender } = render(<QuickCreateDialog {...defaultProps} />);

    // Fill in a value
    const nameInput = screen.getByLabelText(/Name/i);
    fireEvent.change(nameInput, { target: { value: 'Test' } });

    // Close dialog
    rerender(<QuickCreateDialog {...defaultProps} open={false} />);

    // Reopen dialog
    rerender(<QuickCreateDialog {...defaultProps} open={true} />);

    // Value should be reset
    const newNameInput = screen.getByLabelText(/Name/i);
    expect(newNameInput).toHaveValue('');
  });

  it('should close error alert when dismissed', async () => {
    (apiClient.create as any).mockRejectedValue(new Error('Test error'));

    render(<QuickCreateDialog {...defaultProps} />);

    // Fill in name and trigger error
    const nameInput = screen.getByLabelText(/Name/i);
    fireEvent.change(nameInput, { target: { value: 'Test' } });

    const createButton = screen.getByRole('button', { name: /create/i });
    fireEvent.click(createButton);

    await waitFor(() => {
      expect(screen.getByText('Test error')).toBeInTheDocument();
    });

    // Close the alert
    const closeButton = screen.getByRole('button', { name: /close/i });
    fireEvent.click(closeButton);

    expect(screen.queryByText('Test error')).not.toBeInTheDocument();
  });

  it('should disable form fields while loading', async () => {
    // Make the API call hang
    (apiClient.create as any).mockImplementation(() => new Promise(() => {}));

    render(<QuickCreateDialog {...defaultProps} />);

    const nameInput = screen.getByLabelText(/Name/i);
    fireEvent.change(nameInput, { target: { value: 'Test' } });

    const createButton = screen.getByRole('button', { name: /create/i });
    fireEvent.click(createButton);

    await waitFor(() => {
      expect(nameInput).toBeDisabled();
      expect(createButton).toBeDisabled();
    });
  });

  it('should format model name correctly for title', () => {
    render(<QuickCreateDialog {...defaultProps} model="sale.order.line" />);

    // Should format "sale.order.line" -> "Line"
    expect(screen.getByText('Create Line')).toBeInTheDocument();
  });
});

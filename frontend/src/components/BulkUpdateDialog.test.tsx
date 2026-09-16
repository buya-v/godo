import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor, act } from '@testing-library/react';
import BulkUpdateDialog from './BulkUpdateDialog';

describe('BulkUpdateDialog', () => {
  const mockOnClose = vi.fn();
  const mockOnConfirm = vi.fn().mockResolvedValue(undefined);

  const mockFields = [
    { name: 'name', label: 'Name', type: 'text', required: true },
    { name: 'email', label: 'Email', type: 'email', required: false },
    { name: 'active', label: 'Active', type: 'boolean', required: false },
    { name: 'status', label: 'Status', type: 'select', required: false, options: [
      { value: 'draft', label: 'Draft' },
      { value: 'active', label: 'Active' },
    ]},
  ];

  const defaultProps = {
    open: true,
    onClose: mockOnClose,
    onConfirm: mockOnConfirm,
    fields: mockFields,
    selectedCount: 5,
  };

  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('should render dialog when open is true', () => {
    render(<BulkUpdateDialog {...defaultProps} />);
    
    expect(screen.getByText('Bulk Update 5 Records')).toBeInTheDocument();
    expect(screen.getByText(/Select the fields you want to update for all 5 selected records/i)).toBeInTheDocument();
  });

  it('should not render dialog when open is false', () => {
    render(<BulkUpdateDialog {...defaultProps} open={false} />);
    
    expect(screen.queryByText('Bulk Update')).not.toBeInTheDocument();
  });

  it('should display correct singular form for single record', () => {
    render(<BulkUpdateDialog {...defaultProps} selectedCount={1} />);
    
    expect(screen.getByText('Bulk Update 1 Record')).toBeInTheDocument();
    expect(screen.getByText(/selected record/i)).toBeInTheDocument();
  });

  it('should render field selection chips', () => {
    render(<BulkUpdateDialog {...defaultProps} />);
    
    expect(screen.getByText('Name')).toBeInTheDocument();
    expect(screen.getByText('Email')).toBeInTheDocument();
    expect(screen.getByText('Active')).toBeInTheDocument();
    expect(screen.getByText('Status')).toBeInTheDocument();
  });

  it('should filter out system fields from selection', () => {
    const fieldsWithSystem = [
      ...mockFields,
      { name: 'create_date', label: 'Created on', type: 'datetime' },
      { name: 'write_date', label: 'Last Updated on', type: 'datetime' },
      { name: 'id', label: 'ID', type: 'integer' },
    ];
    
    render(<BulkUpdateDialog {...defaultProps} fields={fieldsWithSystem} />);
    
    // System fields should not appear
    expect(screen.queryByText('Created on')).not.toBeInTheDocument();
    expect(screen.queryByText('Last Updated on')).not.toBeInTheDocument();
    expect(screen.queryByText('ID')).not.toBeInTheDocument();
  });

  it('should toggle field selection when chip is clicked', async () => {
    render(<BulkUpdateDialog {...defaultProps} />);

    const nameChip = screen.getByText('Name').closest('[role="button"]');
    fireEvent.click(nameChip!);

    // After selecting, the input field should appear (use textbox role to find input)
    await waitFor(() => {
      expect(screen.getByRole('textbox', { name: /name/i })).toBeInTheDocument();
    });
  });

  it('should show field input when field is selected', async () => {
    render(<BulkUpdateDialog {...defaultProps} />);

    // Select Name field
    const nameChip = screen.getByText('Name').closest('[role="button"]');
    fireEvent.click(nameChip!);

    await waitFor(() => {
      expect(screen.getByRole('textbox', { name: /name/i })).toBeInTheDocument();
    });
  });

  it('should show text field for text type', async () => {
    render(<BulkUpdateDialog {...defaultProps} />);

    const nameChip = screen.getByText('Name').closest('[role="button"]');
    fireEvent.click(nameChip!);

    await waitFor(() => {
      const input = screen.getByRole('textbox', { name: /name/i });
      expect(input).toBeInTheDocument();
      expect(input.tagName).toBe('INPUT');
    });
  });

  it('should show switch for boolean type', async () => {
    render(<BulkUpdateDialog {...defaultProps} />);
    
    const activeChip = screen.getByText('Active').closest('[role="button"]');
    fireEvent.click(activeChip!);
    
    await waitFor(() => {
      const switchElement = screen.getByRole('checkbox');
      expect(switchElement).toBeInTheDocument();
    });
  });

  it('should show select for select type', async () => {
    render(<BulkUpdateDialog {...defaultProps} />);

    const statusChip = screen.getByText('Status').closest('[role="button"]');
    fireEvent.click(statusChip!);

    // MUI Select renders as a combobox with the label text in various places
    // Check for the Select component presence by looking for the label
    await waitFor(() => {
      // Look for the "Update Values:" heading which appears when fields are selected
      expect(screen.getByText('Update Values:')).toBeInTheDocument();
      // And verify the status label is visible in the form
      expect(screen.getAllByText('Status').length).toBeGreaterThan(1);
    });
  });

  it('should validate required fields', async () => {
    render(<BulkUpdateDialog {...defaultProps} />);

    // Select required field but don't fill it
    const nameChip = screen.getByText('Name').closest('[role="button"]');
    fireEvent.click(nameChip!);

    await waitFor(() => {
      expect(screen.getByRole('textbox', { name: /name/i })).toBeInTheDocument();
    });

    // Try to confirm without filling required field
    const confirmButton = screen.getByRole('button', { name: /update 5 records/i });
    fireEvent.click(confirmButton);

    await waitFor(() => {
      expect(screen.getByText(/Name is required/i)).toBeInTheDocument();
    });

    expect(mockOnConfirm).not.toHaveBeenCalled();
  });

  it('should validate email format', async () => {
    render(<BulkUpdateDialog {...defaultProps} />);

    const emailChip = screen.getByText('Email').closest('[role="button"]');
    fireEvent.click(emailChip!);

    await waitFor(() => {
      const emailInput = screen.getByRole('textbox', { name: /email/i });
      fireEvent.change(emailInput, { target: { value: 'invalid-email' } });
    });

    const confirmButton = screen.getByRole('button', { name: /update 5 records/i });
    fireEvent.click(confirmButton);

    await waitFor(() => {
      expect(screen.getByText(/Invalid email format/i)).toBeInTheDocument();
    });

    expect(mockOnConfirm).not.toHaveBeenCalled();
  });

  it('should disable confirm button when no fields are selected', () => {
    render(<BulkUpdateDialog {...defaultProps} />);

    // The button should be disabled when no fields are selected
    const confirmButton = screen.getByRole('button', { name: /update 5 records/i });
    expect(confirmButton).toBeDisabled();
    expect(mockOnConfirm).not.toHaveBeenCalled();
  });

  it('should call onConfirm with correct values', async () => {
    render(<BulkUpdateDialog {...defaultProps} />);

    // Select and fill Name field
    const nameChip = screen.getByText('Name').closest('[role="button"]');
    fireEvent.click(nameChip!);

    await waitFor(() => {
      const nameInput = screen.getByRole('textbox', { name: /name/i });
      fireEvent.change(nameInput, { target: { value: 'Test Name' } });
    });

    // Select and fill Email field
    const emailChip = screen.getByText('Email').closest('[role="button"]');
    fireEvent.click(emailChip!);

    await waitFor(() => {
      const emailInput = screen.getByRole('textbox', { name: /email/i });
      fireEvent.change(emailInput, { target: { value: 'test@example.com' } });
    });

    const confirmButton = screen.getByRole('button', { name: /update 5 records/i });
    fireEvent.click(confirmButton);

    await waitFor(() => {
      expect(mockOnConfirm).toHaveBeenCalledWith({
        name: 'Test Name',
        email: 'test@example.com',
      });
    });
  });

  it('should submit null when a selected text field is typed then cleared', async () => {
    const fields = [
      { name: 'note', label: 'Note', type: 'text', required: false },
    ];
    render(<BulkUpdateDialog {...defaultProps} fields={fields} />);

    const noteChip = screen.getByText('Note').closest('[role="button"]');
    fireEvent.click(noteChip!);

    await waitFor(() => {
      expect(screen.getByRole('textbox', { name: /note/i })).toBeInTheDocument();
    });

    const noteInput = screen.getByRole('textbox', { name: /note/i });
    fireEvent.change(noteInput, { target: { value: 'typed' } });
    // Clear it again: this is the case that used to submit "" and store an
    // empty string instead of clearing the column to NULL.
    fireEvent.change(noteInput, { target: { value: '' } });

    fireEvent.click(screen.getByRole('button', { name: /update 5 records/i }));

    await waitFor(() => {
      expect(mockOnConfirm).toHaveBeenCalledWith({ note: null });
    });
  });

  it('should call onClose after successful update', async () => {
    render(<BulkUpdateDialog {...defaultProps} />);

    const nameChip = screen.getByText('Name').closest('[role="button"]');
    fireEvent.click(nameChip!);

    await waitFor(() => {
      const nameInput = screen.getByRole('textbox', { name: /name/i });
      fireEvent.change(nameInput, { target: { value: 'Test Name' } });
    });

    const confirmButton = screen.getByRole('button', { name: /update 5 records/i });
    fireEvent.click(confirmButton);

    await waitFor(() => {
      expect(mockOnConfirm).toHaveBeenCalled();
      expect(mockOnClose).toHaveBeenCalled();
    });
  });

  it('should handle cancel button click', () => {
    render(<BulkUpdateDialog {...defaultProps} />);
    
    const cancelButton = screen.getByRole('button', { name: /cancel/i });
    fireEvent.click(cancelButton);
    
    expect(mockOnClose).toHaveBeenCalled();
    expect(mockOnConfirm).not.toHaveBeenCalled();
  });

  it('should reset form when dialog opens', async () => {
    const { rerender } = render(<BulkUpdateDialog {...defaultProps} open={false} />);

    // Open dialog and select a field
    rerender(<BulkUpdateDialog {...defaultProps} open={true} />);

    const nameChip = screen.getByText('Name').closest('[role="button"]');
    fireEvent.click(nameChip!);

    await waitFor(() => {
      const nameInput = screen.getByRole('textbox', { name: /name/i }) as HTMLInputElement;
      fireEvent.change(nameInput, { target: { value: 'Test' } });
      expect(nameInput.value).toBe('Test');
    });

    // Close and reopen
    rerender(<BulkUpdateDialog {...defaultProps} open={false} />);
    rerender(<BulkUpdateDialog {...defaultProps} open={true} />);

    // Form should be reset
    const nameChipAfterReopen = screen.getByText('Name').closest('[role="button"]');
    expect(nameChipAfterReopen).toBeInTheDocument();
    // Name input should not be visible (field not selected)
    expect(screen.queryByRole('textbox', { name: /name/i })).not.toBeInTheDocument();
  });

  it('should handle onConfirm error', async () => {
    const errorMessage = 'Update failed';
    mockOnConfirm.mockRejectedValueOnce(new Error(errorMessage));

    render(<BulkUpdateDialog {...defaultProps} />);

    const nameChip = screen.getByText('Name').closest('[role="button"]');
    fireEvent.click(nameChip!);

    await waitFor(() => {
      const nameInput = screen.getByRole('textbox', { name: /name/i });
      fireEvent.change(nameInput, { target: { value: 'Test Name' } });
    });

    const confirmButton = screen.getByRole('button', { name: /update 5 records/i });
    fireEvent.click(confirmButton);

    await waitFor(() => {
      expect(screen.getByText(errorMessage)).toBeInTheDocument();
    });

    // Should not close on error
    expect(mockOnClose).not.toHaveBeenCalled();
  });

  it('should show loading state during update', async () => {
    let resolveConfirm: () => void;
    const confirmPromise = new Promise<void>((resolve) => {
      resolveConfirm = resolve;
    });
    mockOnConfirm.mockReturnValueOnce(confirmPromise);

    render(<BulkUpdateDialog {...defaultProps} />);

    const nameChip = screen.getByText('Name').closest('[role="button"]');
    fireEvent.click(nameChip!);

    await waitFor(() => {
      const nameInput = screen.getByRole('textbox', { name: /name/i });
      fireEvent.change(nameInput, { target: { value: 'Test Name' } });
    });

    const confirmButton = screen.getByRole('button', { name: /update 5 records/i });
    fireEvent.click(confirmButton);

    await waitFor(() => {
      expect(screen.getByText(/updating/i)).toBeInTheDocument();
      expect(confirmButton).toBeDisabled();
    });

    // Resolve the pending update inside act() so the subsequent onClose and
    // loading-state reset are flushed without leaking act warnings.
    await act(async () => {
      resolveConfirm!();
    });

    await waitFor(() => {
      expect(mockOnClose).toHaveBeenCalled();
    });
  });
});


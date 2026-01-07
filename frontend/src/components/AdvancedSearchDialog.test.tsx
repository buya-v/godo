import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import AdvancedSearchDialog from './AdvancedSearchDialog';

describe('AdvancedSearchDialog', () => {
  const mockOnClose = vi.fn();
  const mockOnApply = vi.fn();

  const mockFields = [
    { name: 'name', label: 'Name', type: 'text' },
    { name: 'email', label: 'Email', type: 'email' },
    { name: 'age', label: 'Age', type: 'integer' },
    { name: 'active', label: 'Active', type: 'boolean' },
  ];

  const defaultProps = {
    open: true,
    onClose: mockOnClose,
    onApply: mockOnApply,
    fields: mockFields,
  };

  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('should render dialog when open is true', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    expect(screen.getByText('Advanced Search')).toBeInTheDocument();
    expect(screen.getByText(/Add filter conditions to search for records/i)).toBeInTheDocument();
  });

  it('should not render dialog when open is false', () => {
    render(<AdvancedSearchDialog {...defaultProps} open={false} />);

    expect(screen.queryByText('Advanced Search')).not.toBeInTheDocument();
  });

  it('should render initial condition row', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // MUI Select components with InputLabel - look for the labels as text
    // Use getAllByText since MUI renders both label and legend elements
    expect(screen.getAllByText('Field').length).toBeGreaterThan(0);
    expect(screen.getAllByText('Operator').length).toBeGreaterThan(0);
    expect(screen.getAllByText('Value').length).toBeGreaterThan(0);
  });

  it('should populate fields dropdown', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Find all comboboxes - first is Field, second is Operator
    const comboboxes = screen.getAllByRole('combobox');
    const fieldSelect = comboboxes[0];

    fireEvent.mouseDown(fieldSelect);

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'Name' })).toBeInTheDocument();
      expect(screen.getByRole('option', { name: 'Email' })).toBeInTheDocument();
      expect(screen.getByRole('option', { name: 'Age' })).toBeInTheDocument();
      expect(screen.getByRole('option', { name: 'Active' })).toBeInTheDocument();
    });
  });

  it('should populate operators dropdown', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Find all comboboxes - first is Field, second is Operator
    const comboboxes = screen.getAllByRole('combobox');
    const operatorSelect = comboboxes[1];

    fireEvent.mouseDown(operatorSelect);

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'Equals' })).toBeInTheDocument();
      expect(screen.getByRole('option', { name: 'Not Equals' })).toBeInTheDocument();
      expect(screen.getByRole('option', { name: 'Greater Than' })).toBeInTheDocument();
      expect(screen.getByRole('option', { name: 'Contains' })).toBeInTheDocument();
    });
  });

  it('should add new condition when Add Condition button is clicked', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    const addButton = screen.getByRole('button', { name: /add condition/i });
    fireEvent.click(addButton);

    // Should now have 4 comboboxes (2 conditions x 2 selects each)
    const comboboxes = screen.getAllByRole('combobox');
    expect(comboboxes).toHaveLength(4);
  });

  it('should remove condition when delete button is clicked', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Add a condition first
    const addButton = screen.getByRole('button', { name: /add condition/i });
    fireEvent.click(addButton);

    // Should have 4 comboboxes now (2 conditions)
    expect(screen.getAllByRole('combobox')).toHaveLength(4);

    // Find delete buttons (they have DeleteIcon)
    const deleteButtons = screen.getAllByTestId('DeleteIcon');
    if (deleteButtons.length > 0) {
      // Click the parent button of the first delete icon
      const deleteButton = deleteButtons[0].closest('button');
      if (deleteButton) {
        fireEvent.click(deleteButton);
      }
    }

    // Should have 2 comboboxes now (1 condition)
    await waitFor(() => {
      expect(screen.getAllByRole('combobox')).toHaveLength(2);
    });
  });

  it('should not show delete button for the last condition', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Should have only 1 condition, no delete button should be visible
    const deleteIcons = screen.queryAllByTestId('DeleteIcon');
    expect(deleteIcons).toHaveLength(0);
  });

  it('should update condition when field is changed', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Find all comboboxes - first is Field
    const comboboxes = screen.getAllByRole('combobox');
    const fieldSelect = comboboxes[0];

    fireEvent.mouseDown(fieldSelect);

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'Name' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'Name' }));

    // Field should be selected (verify via the combobox value)
    await waitFor(() => {
      expect(fieldSelect).toHaveTextContent('Name');
    });
  });

  it('should update condition when operator is changed', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Find all comboboxes - second is Operator
    const comboboxes = screen.getAllByRole('combobox');
    const operatorSelect = comboboxes[1];

    fireEvent.mouseDown(operatorSelect);

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'Contains' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'Contains' }));

    await waitFor(() => {
      expect(operatorSelect).toHaveTextContent('Contains');
    });
  });

  it('should update condition when value is changed', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Find the value input (TextField)
    const valueInput = screen.getByRole('textbox');
    fireEvent.change(valueInput, { target: { value: 'test value' } });

    expect(valueInput).toHaveValue('test value');
  });

  it('should show placeholder for in/not in operators', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Find all comboboxes - second is Operator
    const comboboxes = screen.getAllByRole('combobox');
    const operatorSelect = comboboxes[1];

    fireEvent.mouseDown(operatorSelect);

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'In' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'In' }));

    await waitFor(() => {
      const valueInput = screen.getByRole('textbox');
      expect(valueInput).toHaveAttribute('placeholder', 'Comma-separated values (e.g., value1, value2)');
    });
  });

  it('should show helper text for in/not in operators', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Find all comboboxes - second is Operator
    const comboboxes = screen.getAllByRole('combobox');
    const operatorSelect = comboboxes[1];

    fireEvent.mouseDown(operatorSelect);

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'In' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'In' }));

    await waitFor(() => {
      expect(screen.getByText(/Separate multiple values with commas/i)).toBeInTheDocument();
    });
  });

  it('should clear all conditions when clear button is clicked', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Add a condition
    const addButton = screen.getByRole('button', { name: /add condition/i });
    fireEvent.click(addButton);

    // Should have 4 comboboxes (2 conditions)
    expect(screen.getAllByRole('combobox')).toHaveLength(4);

    // Click clear button (icon button in header)
    const clearButton = screen.getByTitle(/clear all filters/i);
    fireEvent.click(clearButton);

    // Should reset to 2 comboboxes (1 condition)
    await waitFor(() => {
      expect(screen.getAllByRole('combobox')).toHaveLength(2);
    });
  });

  it('should call onApply with domain when Apply is clicked', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Find all comboboxes - first is Field
    const comboboxes = screen.getAllByRole('combobox');
    const fieldSelect = comboboxes[0];

    fireEvent.mouseDown(fieldSelect);

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'Name' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'Name' }));

    // Set value
    const valueInput = screen.getByRole('textbox');
    fireEvent.change(valueInput, { target: { value: 'test' } });

    // Click Apply
    const applyButton = screen.getByRole('button', { name: /apply filters/i });
    fireEvent.click(applyButton);

    await waitFor(() => {
      expect(mockOnApply).toHaveBeenCalledWith([['name', '=', 'test']]);
    });
  });

  it('should call onClose when Apply is clicked', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Find all comboboxes - first is Field
    const comboboxes = screen.getAllByRole('combobox');
    const fieldSelect = comboboxes[0];

    fireEvent.mouseDown(fieldSelect);

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'Name' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'Name' }));

    const valueInput = screen.getByRole('textbox');
    fireEvent.change(valueInput, { target: { value: 'test' } });

    const applyButton = screen.getByRole('button', { name: /apply filters/i });
    fireEvent.click(applyButton);

    await waitFor(() => {
      expect(mockOnClose).toHaveBeenCalled();
    });
  });

  it('should call onClose when Cancel is clicked', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    const cancelButton = screen.getByRole('button', { name: /cancel/i });
    fireEvent.click(cancelButton);

    expect(mockOnClose).toHaveBeenCalled();
    expect(mockOnApply).not.toHaveBeenCalled();
  });

  it('should convert numeric values for integer fields', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Find all comboboxes - first is Field
    const comboboxes = screen.getAllByRole('combobox');
    const fieldSelect = comboboxes[0];

    fireEvent.mouseDown(fieldSelect);

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'Age' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'Age' }));

    const valueInput = screen.getByRole('textbox');
    fireEvent.change(valueInput, { target: { value: '25' } });

    const applyButton = screen.getByRole('button', { name: /apply filters/i });
    fireEvent.click(applyButton);

    await waitFor(() => {
      expect(mockOnApply).toHaveBeenCalledWith([['age', '=', 25]]);
    });
  });

  it('should convert boolean values for boolean fields', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Find all comboboxes - first is Field
    const comboboxes = screen.getAllByRole('combobox');
    const fieldSelect = comboboxes[0];

    fireEvent.mouseDown(fieldSelect);

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'Active' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'Active' }));

    const valueInput = screen.getByRole('textbox');
    fireEvent.change(valueInput, { target: { value: 'true' } });

    const applyButton = screen.getByRole('button', { name: /apply filters/i });
    fireEvent.click(applyButton);

    await waitFor(() => {
      expect(mockOnApply).toHaveBeenCalledWith([['active', '=', true]]);
    });
  });

  it('should handle in operator with comma-separated values', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Find all comboboxes - first is Field, second is Operator
    const comboboxes = screen.getAllByRole('combobox');
    const fieldSelect = comboboxes[0];
    const operatorSelect = comboboxes[1];

    // Select field
    fireEvent.mouseDown(fieldSelect);

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'Name' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'Name' }));

    // Change operator to 'in'
    fireEvent.mouseDown(operatorSelect);

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'In' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'In' }));

    // Enter comma-separated values
    const valueInput = screen.getByRole('textbox');
    fireEvent.change(valueInput, { target: { value: 'value1, value2, value3' } });

    const applyButton = screen.getByRole('button', { name: /apply filters/i });
    fireEvent.click(applyButton);

    await waitFor(() => {
      expect(mockOnApply).toHaveBeenCalledWith([['name', 'in', ['value1', 'value2', 'value3']]]);
    });
  });

  it('should parse currentDomain prop into conditions', () => {
    const currentDomain = [
      ['name', '=', 'test'],
      ['email', '!=', 'test@example.com'],
    ];

    render(<AdvancedSearchDialog {...defaultProps} currentDomain={currentDomain} />);

    // Should have 4 comboboxes (2 conditions x 2 selects each)
    expect(screen.getAllByRole('combobox')).toHaveLength(4);
  });

  it('should skip empty conditions when applying', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Add a second condition but leave it empty
    const addButton = screen.getByRole('button', { name: /add condition/i });
    fireEvent.click(addButton);

    // Fill only the first condition - get all comboboxes, first is Field of first condition
    const comboboxes = screen.getAllByRole('combobox');
    const firstFieldSelect = comboboxes[0];

    fireEvent.mouseDown(firstFieldSelect);

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'Name' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'Name' }));

    // Find the first value input (there should be 2 textboxes now)
    const valueInputs = screen.getAllByRole('textbox');
    fireEvent.change(valueInputs[0], { target: { value: 'test' } });

    const applyButton = screen.getByRole('button', { name: /apply filters/i });
    fireEvent.click(applyButton);

    await waitFor(() => {
      // Should only include the filled condition
      expect(mockOnApply).toHaveBeenCalledWith([['name', '=', 'test']]);
    });
  });

  it('should show info message when multiple conditions are present', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);

    // Add a second condition
    const addButton = screen.getByRole('button', { name: /add condition/i });
    fireEvent.click(addButton);

    // Should show note about AND logic (look for partial text)
    // Use getAllByText since there may be multiple matches
    const andNotes = screen.getAllByText(/All conditions are combined with AND/i);
    expect(andNotes.length).toBeGreaterThan(0);
  });
});

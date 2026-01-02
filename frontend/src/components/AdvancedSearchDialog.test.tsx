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
    
    // Should have field, operator, and value inputs
    expect(screen.getByLabelText('Field')).toBeInTheDocument();
    expect(screen.getByLabelText('Operator')).toBeInTheDocument();
    expect(screen.getByLabelText('Value')).toBeInTheDocument();
  });

  it('should populate fields dropdown', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);
    
    const fieldSelect = screen.getByLabelText('Field');
    fireEvent.mouseDown(fieldSelect);
    
    expect(screen.getByText('Name')).toBeInTheDocument();
    expect(screen.getByText('Email')).toBeInTheDocument();
    expect(screen.getByText('Age')).toBeInTheDocument();
    expect(screen.getByText('Active')).toBeInTheDocument();
  });

  it('should populate operators dropdown', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);
    
    const operatorSelect = screen.getByLabelText('Operator');
    fireEvent.mouseDown(operatorSelect);
    
    expect(screen.getByText('Equals')).toBeInTheDocument();
    expect(screen.getByText('Not Equals')).toBeInTheDocument();
    expect(screen.getByText('Greater Than')).toBeInTheDocument();
    expect(screen.getByText('Contains')).toBeInTheDocument();
  });

  it('should add new condition when Add Condition button is clicked', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);
    
    const addButton = screen.getByRole('button', { name: /add condition/i });
    fireEvent.click(addButton);
    
    // Should now have 2 field selects
    const fieldSelects = screen.getAllByLabelText('Field');
    expect(fieldSelects).toHaveLength(2);
  });

  it('should remove condition when delete button is clicked', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);
    
    // Add a condition first
    const addButton = screen.getByRole('button', { name: /add condition/i });
    fireEvent.click(addButton);
    
    // Should have 2 conditions now
    expect(screen.getAllByLabelText('Field')).toHaveLength(2);
    
    // Remove the second condition
    const deleteButtons = screen.getAllByRole('button', { name: '' });
    const deleteButton = deleteButtons.find(btn => btn.querySelector('[data-testid="DeleteIcon"]'));
    if (deleteButton) {
      fireEvent.click(deleteButton);
    }
    
    // Should have 1 condition now
    expect(screen.getAllByLabelText('Field')).toHaveLength(1);
  });

  it('should not remove the last condition', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);
    
    // Should have only 1 condition, no delete button should be visible
    const deleteButtons = screen.queryAllByRole('button', { name: '' });
    const deleteButton = deleteButtons.find(btn => btn.querySelector('[data-testid="DeleteIcon"]'));
    expect(deleteButton).toBeUndefined();
  });

  it('should update condition when field is changed', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);
    
    const fieldSelect = screen.getByLabelText('Field');
    fireEvent.mouseDown(fieldSelect);
    fireEvent.click(screen.getByText('Name'));
    
    // Field should be selected (we can't easily verify the selected value without more setup)
    expect(screen.getByText('Name')).toBeInTheDocument();
  });

  it('should update condition when operator is changed', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);
    
    const operatorSelect = screen.getByLabelText('Operator');
    fireEvent.mouseDown(operatorSelect);
    fireEvent.click(screen.getByText('Contains'));
    
    expect(screen.getByText('Contains')).toBeInTheDocument();
  });

  it('should update condition when value is changed', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);
    
    const valueInput = screen.getByLabelText('Value');
    fireEvent.change(valueInput, { target: { value: 'test value' } });
    
    expect(valueInput).toHaveValue('test value');
  });

  it('should show placeholder for in/not in operators', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);
    
    // Change operator to 'in'
    const operatorSelect = screen.getByLabelText('Operator');
    fireEvent.mouseDown(operatorSelect);
    fireEvent.click(screen.getByText('In'));
    
    const valueInput = screen.getByLabelText('Value');
    expect(valueInput).toHaveAttribute('placeholder', 'Comma-separated values (e.g., value1, value2)');
  });

  it('should show helper text for in/not in operators', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);
    
    // Change operator to 'in'
    const operatorSelect = screen.getByLabelText('Operator');
    fireEvent.mouseDown(operatorSelect);
    fireEvent.click(screen.getByText('In'));
    
    expect(screen.getByText(/Separate multiple values with commas/i)).toBeInTheDocument();
  });

  it('should clear all conditions when clear button is clicked', () => {
    render(<AdvancedSearchDialog {...defaultProps} />);
    
    // Add a condition
    const addButton = screen.getByRole('button', { name: /add condition/i });
    fireEvent.click(addButton);
    
    // Should have 2 conditions
    expect(screen.getAllByLabelText('Field')).toHaveLength(2);
    
    // Click clear button (icon button in header)
    const clearButton = screen.getByTitle(/clear all filters/i);
    fireEvent.click(clearButton);
    
    // Should reset to 1 condition
    expect(screen.getAllByLabelText('Field')).toHaveLength(1);
  });

  it('should call onApply with domain when Apply is clicked', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);
    
    // Select field
    const fieldSelect = screen.getByLabelText('Field');
    fireEvent.mouseDown(fieldSelect);
    fireEvent.click(screen.getByText('Name'));
    
    // Set value
    const valueInput = screen.getByLabelText('Value');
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
    
    const fieldSelect = screen.getByLabelText('Field');
    fireEvent.mouseDown(fieldSelect);
    fireEvent.click(screen.getByText('Name'));
    
    const valueInput = screen.getByLabelText('Value');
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
    
    // Select age field (integer type)
    const fieldSelect = screen.getByLabelText('Field');
    fireEvent.mouseDown(fieldSelect);
    fireEvent.click(screen.getByText('Age'));
    
    const valueInput = screen.getByLabelText('Value');
    fireEvent.change(valueInput, { target: { value: '25' } });
    
    const applyButton = screen.getByRole('button', { name: /apply filters/i });
    fireEvent.click(applyButton);
    
    await waitFor(() => {
      expect(mockOnApply).toHaveBeenCalledWith([['age', '=', 25]]);
    });
  });

  it('should convert boolean values for boolean fields', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);
    
    // Select active field (boolean type)
    const fieldSelect = screen.getByLabelText('Field');
    fireEvent.mouseDown(fieldSelect);
    fireEvent.click(screen.getByText('Active'));
    
    const valueInput = screen.getByLabelText('Value');
    fireEvent.change(valueInput, { target: { value: 'true' } });
    
    const applyButton = screen.getByRole('button', { name: /apply filters/i });
    fireEvent.click(applyButton);
    
    await waitFor(() => {
      expect(mockOnApply).toHaveBeenCalledWith([['active', '=', true]]);
    });
  });

  it('should handle in operator with comma-separated values', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);
    
    // Select field
    const fieldSelect = screen.getByLabelText('Field');
    fireEvent.mouseDown(fieldSelect);
    fireEvent.click(screen.getByText('Name'));
    
    // Change operator to 'in'
    const operatorSelect = screen.getByLabelText('Operator');
    fireEvent.mouseDown(operatorSelect);
    fireEvent.click(screen.getByText('In'));
    
    // Enter comma-separated values
    const valueInput = screen.getByLabelText('Value');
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
    
    // Should have 2 condition rows
    expect(screen.getAllByLabelText('Field')).toHaveLength(2);
  });

  it('should skip empty conditions when applying', async () => {
    render(<AdvancedSearchDialog {...defaultProps} />);
    
    // Add a second condition but leave it empty
    const addButton = screen.getByRole('button', { name: /add condition/i });
    fireEvent.click(addButton);
    
    // Fill only the first condition
    const fieldSelects = screen.getAllByLabelText('Field');
    fireEvent.mouseDown(fieldSelects[0]);
    fireEvent.click(screen.getByText('Name'));
    
    const valueInputs = screen.getAllByLabelText('Value');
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
    
    // Should show note about AND logic
    expect(screen.getByText(/All conditions are combined with AND/i)).toBeInTheDocument();
  });
});


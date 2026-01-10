import { describe, it, expect, vi } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/react';
import ActiveFilterChips, { Domain, DomainTuple } from './ActiveFilterChips';

describe('ActiveFilterChips', () => {
  const mockOnRemoveFilter = vi.fn();
  const mockOnClearAll = vi.fn();

  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('should render nothing when domain is empty', () => {
    const { container } = render(
      <ActiveFilterChips
        domain={[]}
        onRemoveFilter={mockOnRemoveFilter}
        onClearAll={mockOnClearAll}
      />
    );

    expect(container.firstChild).toBeNull();
  });

  it('should render filter chips for domain tuples', () => {
    const domain: Domain = [
      ['name', 'ilike', '%test%'],
      ['active', '=', true],
    ];

    render(
      <ActiveFilterChips
        domain={domain}
        onRemoveFilter={mockOnRemoveFilter}
        onClearAll={mockOnClearAll}
      />
    );

    // Check that filters label is shown
    expect(screen.getByText('Filters:')).toBeInTheDocument();

    // Check that field names are displayed (formatted from snake_case)
    expect(screen.getByText('Name')).toBeInTheDocument();
    expect(screen.getByText('Active')).toBeInTheDocument();
  });

  it('should display operator labels correctly', () => {
    const domain: Domain = [
      ['email', '=', 'test@example.com'],
      ['name', 'ilike', '%search%'],
      ['count', '>', 10],
    ];

    render(
      <ActiveFilterChips
        domain={domain}
        onRemoveFilter={mockOnRemoveFilter}
        onClearAll={mockOnClearAll}
      />
    );

    // = should display as "is"
    expect(screen.getByText('is')).toBeInTheDocument();
    // ilike should display as "contains"
    expect(screen.getByText('contains')).toBeInTheDocument();
    // > should stay as ">"
    expect(screen.getByText('>')).toBeInTheDocument();
  });

  it('should format boolean values correctly', () => {
    const domain: Domain = [
      ['active', '=', true],
      ['is_company', '=', false],
    ];

    render(
      <ActiveFilterChips
        domain={domain}
        onRemoveFilter={mockOnRemoveFilter}
        onClearAll={mockOnClearAll}
      />
    );

    expect(screen.getByText('Yes')).toBeInTheDocument();
    expect(screen.getByText('No')).toBeInTheDocument();
  });

  it('should format array values correctly', () => {
    const domain: Domain = [
      ['status', 'in', ['draft', 'pending', 'active']],
    ];

    render(
      <ActiveFilterChips
        domain={domain}
        onRemoveFilter={mockOnRemoveFilter}
        onClearAll={mockOnClearAll}
      />
    );

    expect(screen.getByText('draft, pending, active')).toBeInTheDocument();
  });

  it('should truncate large arrays', () => {
    const domain: Domain = [
      ['ids', 'in', [1, 2, 3, 4, 5]],
    ];

    render(
      <ActiveFilterChips
        domain={domain}
        onRemoveFilter={mockOnRemoveFilter}
        onClearAll={mockOnClearAll}
      />
    );

    // Should show first 2 and "+3 more"
    expect(screen.getByText('1, 2 +3 more')).toBeInTheDocument();
  });

  it('should use custom field labels when provided', () => {
    const domain: Domain = [
      ['partner_id', '=', 1],
    ];

    const fieldLabels = {
      partner_id: 'Customer',
    };

    render(
      <ActiveFilterChips
        domain={domain}
        onRemoveFilter={mockOnRemoveFilter}
        onClearAll={mockOnClearAll}
        fieldLabels={fieldLabels}
      />
    );

    expect(screen.getByText('Customer')).toBeInTheDocument();
  });

  it('should call onRemoveFilter when chip delete is clicked', () => {
    const domain: Domain = [
      ['name', 'ilike', '%test%'],
      ['active', '=', true],
    ];

    render(
      <ActiveFilterChips
        domain={domain}
        onRemoveFilter={mockOnRemoveFilter}
        onClearAll={mockOnClearAll}
      />
    );

    // Find delete buttons (MUI Chip delete icons)
    const deleteButtons = screen.getAllByTestId('CancelIcon');
    expect(deleteButtons).toHaveLength(2);

    // Click the first delete button
    fireEvent.click(deleteButtons[0]);
    expect(mockOnRemoveFilter).toHaveBeenCalledWith(0);
  });

  it('should show clear all button when multiple filters exist', () => {
    const domain: Domain = [
      ['name', 'ilike', '%test%'],
      ['active', '=', true],
    ];

    render(
      <ActiveFilterChips
        domain={domain}
        onRemoveFilter={mockOnRemoveFilter}
        onClearAll={mockOnClearAll}
      />
    );

    // Clear all button should be visible
    const clearAllButton = screen.getByRole('button', { name: /clear all filters/i });
    expect(clearAllButton).toBeInTheDocument();

    fireEvent.click(clearAllButton);
    expect(mockOnClearAll).toHaveBeenCalled();
  });

  it('should not show clear all button with only one filter', () => {
    const domain: Domain = [
      ['name', 'ilike', '%test%'],
    ];

    render(
      <ActiveFilterChips
        domain={domain}
        onRemoveFilter={mockOnRemoveFilter}
        onClearAll={mockOnClearAll}
      />
    );

    // Clear all button should not be visible with single filter
    const clearAllButton = screen.queryByRole('button', { name: /clear all filters/i });
    expect(clearAllButton).not.toBeInTheDocument();
  });

  it('should skip logical operators in domain', () => {
    const domain: Domain = [
      ['name', 'ilike', '%test%'],
      '|',
      ['email', 'ilike', '%test%'],
    ];

    render(
      <ActiveFilterChips
        domain={domain}
        onRemoveFilter={mockOnRemoveFilter}
        onClearAll={mockOnClearAll}
      />
    );

    // Should have 2 chips (not 3)
    const deleteButtons = screen.getAllByTestId('CancelIcon');
    expect(deleteButtons).toHaveLength(2);
  });

  it('should truncate long values', () => {
    const domain: Domain = [
      ['description', 'ilike', '%this is a very long search term that should be truncated%'],
    ];

    render(
      <ActiveFilterChips
        domain={domain}
        onRemoveFilter={mockOnRemoveFilter}
        onClearAll={mockOnClearAll}
      />
    );

    // Value should be truncated with "..."
    expect(screen.getByText('%this is a very long search...')).toBeInTheDocument();
  });

  it('should handle null and undefined values', () => {
    const domain: Domain = [
      ['field1', '=', null],
      ['field2', '=', undefined],
    ];

    render(
      <ActiveFilterChips
        domain={domain}
        onRemoveFilter={mockOnRemoveFilter}
        onClearAll={mockOnClearAll}
      />
    );

    // Both should display as "empty"
    const emptyTexts = screen.getAllByText('empty');
    expect(emptyTexts).toHaveLength(2);
  });

  it('should format snake_case field names to Title Case', () => {
    const domain: Domain = [
      ['partner_shipping_address', '=', 'test'],
    ];

    render(
      <ActiveFilterChips
        domain={domain}
        onRemoveFilter={mockOnRemoveFilter}
        onClearAll={mockOnClearAll}
      />
    );

    expect(screen.getByText('Partner Shipping Address')).toBeInTheDocument();
  });
});

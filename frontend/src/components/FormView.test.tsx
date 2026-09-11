import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';

// Mock the api module to avoid localStorage issues at import time
vi.mock('../services/api', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn(),
    searchRead: vi.fn(),
  },
}));

// Expose the target model prop so we can assert relation propagation without
// exercising Many2oneSelect's asynchronous API calls.
vi.mock('./Many2oneSelect', () => ({
  default: ({ model, label }: { model: string; label: string }) => (
    <div data-testid="many2one-select" data-model={model} aria-label={label} />
  ),
}));

import FormView from './FormView';

describe('FormView', () => {
  const mockOnSubmit = vi.fn();
  const mockOnCancel = vi.fn();

  const defaultProps = {
    title: 'Test Form',
    fields: [
      {
        name: 'name',
        label: 'Name',
        type: 'text' as const,
        required: true,
      },
      {
        name: 'email',
        label: 'Email',
        type: 'email' as const,
      },
    ],
    onSubmit: mockOnSubmit,
    onCancel: mockOnCancel,
  };

  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('should render form with title and fields', () => {
    render(<FormView {...defaultProps} />);

    expect(screen.getByText('Test Form')).toBeInTheDocument();
    expect(screen.getByLabelText('Name')).toBeInTheDocument();
    expect(screen.getByLabelText('Email')).toBeInTheDocument();
  });

  it('should show required field indicator', () => {
    render(<FormView {...defaultProps} />);

    const nameField = screen.getByLabelText('Name');
    expect(nameField).toBeRequired();
  });

  it('should handle form submission', async () => {
    render(<FormView {...defaultProps} />);

    const nameField = screen.getByLabelText('Name');
    const emailField = screen.getByLabelText('Email');
    const submitButton = screen.getByRole('button', { name: /save/i });

    fireEvent.change(nameField, { target: { value: 'Test User' } });
    fireEvent.change(emailField, { target: { value: 'test@example.com' } });
    fireEvent.click(submitButton);

    await waitFor(() => {
      expect(mockOnSubmit).toHaveBeenCalledWith({
        name: 'Test User',
        email: 'test@example.com',
      });
    });
  });

  it('should omit empty non-text fields on submit', async () => {
    render(
      <FormView
        {...defaultProps}
        fields={[
          { name: 'name', label: 'Name', type: 'text' as const, required: true },
          { name: 'probability', label: 'Probability', type: 'float' as const },
          { name: 'stage_id', label: 'Stage', type: 'many2one' as const },
        ]}
      />,
    );

    const nameField = screen.getByLabelText('Name');
    const submitButton = screen.getByRole('button', { name: /save/i });

    fireEvent.change(nameField, { target: { value: 'Test Lead' } });
    fireEvent.click(submitButton);

    await waitFor(() => {
      expect(mockOnSubmit).toHaveBeenCalledWith({ name: 'Test Lead' });
    });
  });

  it('should skip unresolved (unknown) fields from rendering and submission', async () => {
    render(
      <FormView
        {...defaultProps}
        fields={[
          { name: 'name', label: 'Name', type: 'text' as const, required: true },
          { name: 'order_lines', label: 'Order Lines', type: 'unknown' as const },
          { name: 'company_id', label: 'Company', type: 'unknown' as const },
        ]}
      />,
    );

    // Unknown-type fields are not rendered, even if a value were supplied.
    expect(screen.queryByLabelText('Order Lines')).not.toBeInTheDocument();
    expect(screen.queryByLabelText('Company')).not.toBeInTheDocument();

    const nameField = screen.getByLabelText('Name');
    const submitButton = screen.getByRole('button', { name: /save/i });

    fireEvent.change(nameField, { target: { value: 'Test Order' } });
    fireEvent.click(submitButton);

    await waitFor(() => {
      expect(mockOnSubmit).toHaveBeenCalledWith({ name: 'Test Order' });
    });
  });

  it('should validate required fields', async () => {
    render(<FormView {...defaultProps} />);

    const submitButton = screen.getByRole('button', { name: /save/i });
    fireEvent.click(submitButton);

    await waitFor(() => {
      expect(screen.getByText(/name is required/i)).toBeInTheDocument();
    });

    expect(mockOnSubmit).not.toHaveBeenCalled();
  });

  it('should handle cancel', () => {
    render(<FormView {...defaultProps} />);

    const cancelButton = screen.getByRole('button', { name: /cancel/i });
    fireEvent.click(cancelButton);

    expect(mockOnCancel).toHaveBeenCalled();
  });

  it('should display computed field indicator', () => {
    const fieldsWithComputed = [
      {
        name: 'total',
        label: 'Total',
        type: 'number' as const,
        computed: true,
      },
    ];

    render(
      <FormView
        {...defaultProps}
        fields={fieldsWithComputed}
      />
    );

    expect(screen.getByText(/computed/i)).toBeInTheDocument();
  });

  it('should disable computed fields', () => {
    const fieldsWithComputed = [
      {
        name: 'total',
        label: 'Total',
        type: 'number' as const,
        computed: true,
      },
    ];

    render(
      <FormView
        {...defaultProps}
        fields={fieldsWithComputed}
      />
    );

    const totalField = screen.getByLabelText('Total');
    expect(totalField).toBeDisabled();
  });

  it('should display server errors', () => {
    const serverErrors = {
      email: 'Email already exists',
    };

    render(
      <FormView
        {...defaultProps}
        serverErrors={serverErrors}
      />
    );

    expect(screen.getByText('Email already exists')).toBeInTheDocument();
  });

  // Sticky Header and Scrolling Tests
  it('should render sticky header', () => {
    render(<FormView {...defaultProps} />);

    const header = screen.getByText('Test Form');
    expect(header).toHaveClass('sticky-header');
  });

  it('should handle scrolling and sticky header', async () => {
    render(<FormView {...defaultProps} />);

    const form = screen.getByRole('form');
    fireEvent.scroll(form, { target: { scrollTop: 1000 } });

    await waitFor(() => {
      expect(screen.getByText('Test Form')).toHaveClass('sticky-header');
    });
  });

  it('should propagate relation to many2one widget in view layout', () => {
    render(
      <FormView
        {...defaultProps}
        layout={{
          sheet: [
            {
              label: 'Main',
              fields: [
                {
                  name: 'partner_id',
                  label: 'Partner',
                  type: 'many2one',
                  relation: 'res.partner',
                  visible: true,
                },
              ],
            },
          ],
        }}
      />,
    );

    const widget = screen.getByTestId('many2one-select');
    expect(widget.getAttribute('data-model')).toBe('res.partner');
  });

  it('should attach nested x2many columns from the view layout', () => {
    render(
      <FormView
        {...defaultProps}
        fields={[
          { name: 'name', label: 'Name', type: 'text' as const, required: true },
          {
            name: 'order_line',
            label: 'Order Lines',
            type: 'one2many' as const,
            relation: 'sale.order.line',
            fields: [
              { name: 'product_id', label: 'Product', type: 'many2one' },
              { name: 'quantity', label: 'Quantity', type: 'float' },
            ],
          },
        ]}
        initialValues={{
          order_line: [{ id: 1, product_id: 'Test Product', quantity: 3 }],
        }}
        layout={{
          notebook: {
            pages: [
              {
                label: 'Order Lines',
                fields: [
                  {
                    name: 'order_line',
                    label: 'Order Lines',
                    type: 'one2many',
                    relation: 'sale.order.line',
                    visible: true,
                    fields: [
                      {
                        name: 'product_id',
                        label: 'Product',
                        type: 'many2one',
                        relation: 'product.product',
                        visible: true,
                      },
                      { name: 'quantity', label: 'Quantity', type: 'float', visible: true },
                    ],
                  },
                ],
              },
            ],
          },
        }}
      />,
    );

    // Column headers come from the child field metadata carried on the
    // one2many's `fields`, not from whatever keys the child records happen
    // to have.
    expect(screen.getByRole('columnheader', { name: 'Product' })).toBeInTheDocument();
    expect(screen.getByRole('columnheader', { name: 'Quantity' })).toBeInTheDocument();
  });
});

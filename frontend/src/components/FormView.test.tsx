import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor, act } from '@testing-library/react';

// Mock the api module to avoid localStorage issues at import time
const { onchangeMock } = vi.hoisted(() => ({ onchangeMock: vi.fn() }));

vi.mock('../services/api', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn(),
    searchRead: vi.fn(),
    onchange: onchangeMock,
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
    onchangeMock.mockReset();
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

  it('should submit null for empty text-like fields instead of ""', async () => {
    render(
      <FormView
        {...defaultProps}
        fields={[
          { name: 'name', label: 'Name', type: 'text' as const, required: true },
          { name: 'note', label: 'Note', type: 'textarea' as const },
          { name: 'email', label: 'Email', type: 'email' as const },
          { name: 'phone', label: 'Phone', type: 'tel' as const },
        ]}
      />,
    );

    const submitButton = screen.getByRole('button', { name: /save/i });

    // Only the required text field is filled; the others are untouched.
    fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'Test Order' } });
    fireEvent.click(submitButton);

    // An empty char/text column must be stored as NULL so the JSON-RPC read
    // reports false, matching the Odoo web client. Submitting "" would store a
    // real empty string that reads back as "".
    await waitFor(() => {
      expect(mockOnSubmit).toHaveBeenCalledWith({
        name: 'Test Order',
        note: null,
        email: null,
        phone: null,
      });
    });
  });

  it('should keep a non-empty text value on submit', async () => {
    render(
      <FormView
        {...defaultProps}
        fields={[
          { name: 'note', label: 'Note', type: 'textarea' as const },
        ]}
      />,
    );

    fireEvent.change(screen.getByLabelText('Note'), { target: { value: 'Terms' } });
    fireEvent.click(screen.getByRole('button', { name: /save/i }));

    await waitFor(() => {
      expect(mockOnSubmit).toHaveBeenCalledWith({ note: 'Terms' });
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

  it('dispatches onchange on text commit and applies the returned value map', async () => {
    onchangeMock.mockResolvedValue({ value: { amount_total: 42 } });

    render(
      <FormView
        title="Sales Order"
        fields={[
          { name: 'name', label: 'Order Reference', type: 'text' as const },
          {
            name: 'partner_id',
            label: 'Customer',
            type: 'many2one' as const,
            relation: 'res.partner',
          },
          { name: 'amount_total', label: 'Total', type: 'float' as const, computed: true },
        ]}
        onCancel={mockOnCancel}
        onchangeModel="sale.order"
        onchangeRecordId={7}
      />,
    );

    // Typing alone must not call the server: Odoo commits a text input on
    // change/blur, not on every keystroke.
    fireEvent.change(screen.getByLabelText('Order Reference'), { target: { value: 'SO001' } });
    expect(onchangeMock).not.toHaveBeenCalled();

    fireEvent.blur(screen.getByLabelText('Order Reference'));

    await waitFor(() => expect(onchangeMock).toHaveBeenCalledTimes(1));

    // The RPC carries the in-flight values, the edited field, and a
    // fields_spec covering every field on the form.
    expect(onchangeMock).toHaveBeenCalledWith(
      'sale.order',
      [7],
      { name: 'SO001', partner_id: '', amount_total: '' },
      ['name'],
      { name: {}, partner_id: {}, amount_total: {} },
    );

    // The value map returned by the server lands back on the form.
    await waitFor(() => expect(screen.getByLabelText('Total')).toHaveValue(42));
  });

  it('dispatches immediately for a checkbox without waiting for a commit', async () => {
    onchangeMock.mockResolvedValue({ value: {} });

    render(
      <FormView
        title="Sales Order"
        fields={[{ name: 'active', label: 'Active', type: 'boolean' as const }]}
        onCancel={mockOnCancel}
        onchangeModel="sale.order"
      />,
    );

    fireEvent.click(screen.getByRole('checkbox'));

    await waitFor(() => expect(onchangeMock).toHaveBeenCalledTimes(1));
    expect(onchangeMock).toHaveBeenCalledWith(
      'sale.order',
      [],
      expect.objectContaining({ active: true }),
      ['active'],
      { active: {} },
    );
  });

  it('does not dispatch onchange when no onchange model is provided', () => {
    render(<FormView {...defaultProps} />);

    const input = screen.getByLabelText('Name');
    fireEvent.change(input, { target: { value: 'x' } });
    fireEvent.blur(input);

    expect(onchangeMock).not.toHaveBeenCalled();
  });

  it('keeps the typed value when onchange rejects', async () => {
    onchangeMock.mockRejectedValue(new Error('onchange unavailable'));

    render(
      <FormView
        title="Sales Order"
        fields={[{ name: 'name', label: 'Order Reference', type: 'text' as const }]}
        onCancel={mockOnCancel}
        onchangeModel="sale.order"
      />,
    );

    const input = screen.getByLabelText('Order Reference');
    fireEvent.change(input, { target: { value: 'SO002' } });
    fireEvent.blur(input);

    await waitFor(() => expect(onchangeMock).toHaveBeenCalledTimes(1));
    expect(screen.getByLabelText('Order Reference')).toHaveValue('SO002');
  });

  it('keeps the newest onchange answer when responses arrive out of order', async () => {
    let resolveFirst!: (value: unknown) => void;
    let resolveSecond!: (value: unknown) => void;
    onchangeMock
      .mockImplementationOnce(() => new Promise((resolve) => { resolveFirst = resolve; }))
      .mockImplementationOnce(() => new Promise((resolve) => { resolveSecond = resolve; }));

    render(
      <FormView
        title="Sales Order"
        fields={[
          { name: 'name', label: 'Order Reference', type: 'text' as const },
          { name: 'amount_total', label: 'Total', type: 'float' as const, computed: true },
        ]}
        onCancel={mockOnCancel}
        onchangeModel="sale.order"
      />,
    );

    const input = screen.getByLabelText('Order Reference');

    fireEvent.change(input, { target: { value: 'SO-OLD' } });
    fireEvent.blur(input);
    await waitFor(() => expect(onchangeMock).toHaveBeenCalledTimes(1));

    fireEvent.change(input, { target: { value: 'SO-NEW' } });
    fireEvent.blur(input);
    await waitFor(() => expect(onchangeMock).toHaveBeenCalledTimes(2));

    // The newer request answers first and its value lands on the form.
    await act(async () => {
      resolveSecond({ value: { amount_total: 2 } });
    });
    await waitFor(() => expect(screen.getByLabelText('Total')).toHaveValue(2));

    // The slow, superseded first answer arrives last and must be dropped
    // instead of overwriting the newer value.
    await act(async () => {
      resolveFirst({ value: { amount_total: 1 } });
    });
    await waitFor(() => expect(onchangeMock).toHaveBeenCalledTimes(2));
    expect(screen.getByLabelText('Total')).toHaveValue(2);
  });

  it('hides a field whose invisible expression is true and shows it once the value changes', async () => {
    render(
      <FormView
        title="Conditional Form"
        fields={[
          { name: 'state', label: 'State', type: 'text' },
          { name: 'note', label: 'Note', type: 'text', invisible: "state == 'draft'" },
        ]}
        initialValues={{ state: 'draft' }}
        layout={{
          sheet: [
            {
              label: 'Main',
              fields: [
                { name: 'state', label: 'State', type: 'text', visible: true },
                {
                  name: 'note',
                  label: 'Note',
                  type: 'text',
                  visible: true,
                  invisible: "state == 'draft'",
                },
              ],
            },
          ],
        }}
        onSubmit={mockOnSubmit}
        onCancel={mockOnCancel}
      />,
    );

    // While state is draft the hidden field is not rendered at all.
    expect(screen.getByLabelText('State')).toBeInTheDocument();
    expect(screen.queryByLabelText('Note')).not.toBeInTheDocument();

    // Changing the value re-evaluates the modifier: state == 'posted' is false,
    // so the field becomes visible.
    fireEvent.change(screen.getByLabelText('State'), { target: { value: 'posted' } });
    await waitFor(() => expect(screen.getByLabelText('Note')).toBeInTheDocument());

    // Going back to draft hides it again.
    fireEvent.change(screen.getByLabelText('State'), { target: { value: 'draft' } });
    await waitFor(() => expect(screen.queryByLabelText('Note')).not.toBeInTheDocument());
  });

  it('hides a field with an unparseable invisible expression and says so on screen', () => {
    // 'amount > 100' is outside the supported subset: the tokenizer accepts '>'
    // but parseComparison handles only ==, =, !=, in and not in, so parse()
    // throws. The old evaluator treated that as visible, which showed the field
    // with nothing to say it had failed. It must now fail CLOSED and be loud.
    render(
      <FormView
        title="Broken Modifier Form"
        fields={[
          { name: 'amount', label: 'Amount', type: 'integer' },
          { name: 'note', label: 'Note', type: 'text', invisible: 'amount > 100' },
        ]}
        initialValues={{ amount: 500 }}
        layout={{
          sheet: [
            {
              label: 'Main',
              fields: [
                { name: 'amount', label: 'Amount', type: 'integer', visible: true },
                {
                  name: 'note',
                  label: 'Note',
                  type: 'text',
                  visible: true,
                  invisible: 'amount > 100',
                },
              ],
            },
          ],
        }}
        onSubmit={mockOnSubmit}
        onCancel={mockOnCancel}
      />,
    );

    // Fails closed: the field itself is not rendered.
    expect(screen.queryByLabelText('Note')).not.toBeInTheDocument();

    // And loudly: a marker takes its place, naming the field and the expression
    // the evaluator could not handle.
    const marker = screen.getByTestId('modifier-error-note');
    expect(marker).toBeInTheDocument();

    // It names the field by its LABEL, not its technical name: the marker sits
    // in the field's own slot on the form, so it reads in the form's language.
    expect(marker).toHaveTextContent('Note');
    expect(marker.textContent).not.toContain('"note"');

    // And it keeps the expression that failed, verbatim — that is the only
    // thing on screen that tells whoever fixes the arch what to fix.
    expect(marker).toHaveTextContent('amount > 100');

    // A field with no modifier at all is untouched by any of this.
    expect(screen.getByLabelText('Amount')).toBeInTheDocument();
    expect(screen.queryByTestId('modifier-error-amount')).not.toBeInTheDocument();
  });
});

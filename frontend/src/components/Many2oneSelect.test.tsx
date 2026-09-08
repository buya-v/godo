/**
 * Many2oneSelect Component Tests
 *
 * Note: This component has async behavior (API calls on mount) that makes
 * testing with vitest/jsdom challenging. These tests cover the static
 * rendering aspects that can be reliably tested.
 *
 * For full integration testing, see the e2e tests.
 */
import { describe, it, expect, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';

// Mock API to prevent actual calls
vi.mock('../services/api', () => ({
  default: {
    // Keep the implicit mount request pending in static tests; async tests
    // explicitly resolve it and await the resulting state update.
    searchRead: vi.fn(() => new Promise(() => {})),
    create: vi.fn(() => Promise.resolve({ id: 1 })),
  },
}));

import Many2oneSelect from './Many2oneSelect';
import apiClient from '../services/api';

describe('Many2oneSelect - Static Rendering', () => {
  const renderComponent = (props = {}) => {
    const defaultProps = {
      label: 'Partner',
      value: null as number | null,
      onChange: vi.fn(),
      model: 'res.partner',
      ...props,
    };

    return render(
      <MemoryRouter>
        <Many2oneSelect {...defaultProps} />
      </MemoryRouter>
    );
  };

  it('renders without crashing', () => {
    const { container } = renderComponent();
    expect(container).toBeInTheDocument();
  });

  it('renders an autocomplete input', () => {
    renderComponent();
    // MUI Autocomplete renders a combobox role
    expect(screen.getByRole('combobox')).toBeInTheDocument();
  });

  it('renders quick create button by default (enableQuickCreate=true)', () => {
    renderComponent({ enableQuickCreate: true });
    // The Add button has aria-label "Create new"
    expect(screen.getByRole('button', { name: /create new/i })).toBeInTheDocument();
  });

  it('does not render quick create button when enableQuickCreate=false', () => {
    renderComponent({ enableQuickCreate: false });
    expect(screen.queryByRole('button', { name: /create new/i })).not.toBeInTheDocument();
  });

  it('renders refresh button', () => {
    renderComponent();
    expect(screen.getByRole('button', { name: /refresh/i })).toBeInTheDocument();
  });

  it('renders open record button when value is provided', () => {
    renderComponent({ value: 123, enableOpenRecord: true });
    expect(screen.getByRole('button', { name: /open record/i })).toBeInTheDocument();
  });

  it('does not render open record button when value is null', () => {
    renderComponent({ value: null, enableOpenRecord: true });
    expect(screen.queryByRole('button', { name: /open record/i })).not.toBeInTheDocument();
  });

  it('renders disabled input when disabled=true', () => {
    renderComponent({ disabled: true });
    expect(screen.getByRole('combobox')).toBeDisabled();
  });

  it('renders helper text when provided', () => {
    renderComponent({ error: true, helperText: 'Required field' });
    expect(screen.getByText('Required field')).toBeInTheDocument();
  });

  it('accepts ReactNode as label', () => {
    const customLabel = <span data-testid="custom-label">Custom Partner</span>;
    renderComponent({ label: customLabel });
    // May render in multiple places (label and shrunk label), just check one exists
    expect(screen.getAllByTestId('custom-label').length).toBeGreaterThan(0);
  });
});

describe('Many2oneSelect - Async option loading', () => {
  const renderAsync = (props = {}) => render(
    <MemoryRouter>
      <Many2oneSelect
        label="Partner"
        value={null}
        onChange={vi.fn()}
        model="res.partner"
        enableQuickCreate={false}
        {...props}
      />
    </MemoryRouter>,
  );

  it('loads and renders options returned by the relation API', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValueOnce({
      records: [{ id: 7, name: 'Acme' }],
      count: 1,
    });

    renderAsync();

    await waitFor(() => expect(apiClient.searchRead).toHaveBeenCalledWith('res.partner', expect.objectContaining({
      fields: ['id', 'name'],
      limit: 50,
      order: 'name',
    })));

    const input = screen.getByRole('combobox');
    fireEvent.mouseDown(input);
    await waitFor(() => expect(screen.getByText('Acme')).toBeInTheDocument());
  });

  it('passes typed search text into the relation domain', async () => {
    vi.mocked(apiClient.searchRead)
      .mockResolvedValueOnce({ records: [], count: 0 })
      .mockResolvedValueOnce({ records: [{ id: 8, name: 'Beta' }], count: 1 });

    renderAsync();
    const input = screen.getByRole('combobox');
    fireEvent.change(input, { target: { value: 'bet' } });

    await waitFor(() => expect(apiClient.searchRead).toHaveBeenCalledWith('res.partner', expect.objectContaining({
      domain: [['name', 'ilike', '%bet%']],
    })));
  });
});

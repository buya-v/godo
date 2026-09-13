import React from 'react';
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, act, fireEvent } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';

const { mockApiClient } = vi.hoisted(() => ({
  mockApiClient: {
    getModelInfo: vi.fn(),
    getViewDefinition: vi.fn(),
    searchRead: vi.fn(),
    delete: vi.fn(),
  },
}));

vi.mock('../services/api', () => ({
  default: mockApiClient,
}));

// Surface the columns/rows ModelView actually passes down, without pulling in
// the real table (which talks to the API on its own).
vi.mock('../components/ListView', () => ({
  default: ({ columns, data }: any) => (
    <div>
      <div data-testid="column-labels">{columns.map((c: any) => c.label).join('|')}</div>
      <div data-testid="record-count">{data.length}</div>
    </div>
  ),
}));

vi.mock('../components/GroupedListView', () => ({ default: () => null }));

// Surface the context ModelView passes to the calendar so the test can pin the
// arch-derived date_start the calendar is driven by (VIEW-003).
vi.mock('../views/calendar/CalendarView', () => ({
  default: ({ context }: any) => (
    <div data-testid="calendar-context">{JSON.stringify(context ?? {})}</div>
  ),
}));
vi.mock('../components/AdvancedSearchDialog', () => ({ default: () => null }));
vi.mock('../components/ImportDialog', () => ({ default: () => null }));
vi.mock('../components/KeyboardShortcutsDialog', () => ({ default: () => null }));

import ModelView from './ModelView';

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

const records = {
  model: 'sale.order',
  count: 1,
  records: [{ id: 1, order_id: 42, product_uom_qty: 3 }],
};

const viewDefinition = {
  view_id: 1,
  model: 'sale.order',
  type: 'list',
  name: 'sale.order',
  has_optional: false,
  fields: [
    { name: 'order_id', label: 'Order', visible: true },
    { name: 'product_uom_qty', label: 'Quantity', visible: true },
  ],
};

const renderModelView = () =>
  render(
    <MemoryRouter>
      <ModelView modelPath="sale/order" />
    </MemoryRouter>
  );

describe('ModelView list columns vs view definition ordering (VIEW-001)', () => {
  beforeEach(() => {
    mockApiClient.getModelInfo.mockResolvedValue({ model: 'sale.order', name: 'Sales Order' });
    mockApiClient.searchRead.mockResolvedValue(records);
    mockApiClient.getViewDefinition.mockReset();
  });

  it('renders no record-derived columns while the view definition is pending', async () => {
    const view = deferred<any>();
    mockApiClient.getViewDefinition.mockReturnValue(view.promise);

    renderModelView();

    // Records arrive first; the arch request is still in flight.
    await waitFor(() => expect(screen.getByTestId('record-count')).toHaveTextContent('1'));
    expect(screen.getByTestId('column-labels').textContent).toBe('');

    // When the arch lands it supplies the labels, not the record keys.
    await act(async () => {
      view.resolve(viewDefinition);
    });
    await waitFor(() =>
      expect(screen.getByTestId('column-labels')).toHaveTextContent('Order|Quantity')
    );
  });

  it('falls back to record keys only after the view request settles with no arch', async () => {
    const view = deferred<any>();
    mockApiClient.getViewDefinition.mockReturnValue(view.promise);

    renderModelView();

    await waitFor(() => expect(screen.getByTestId('record-count')).toHaveTextContent('1'));
    expect(screen.getByTestId('column-labels').textContent).toBe('');

    await act(async () => {
      view.resolve({ ...viewDefinition, fields: [] });
    });
    await waitFor(() =>
      expect(screen.getByTestId('column-labels')).toHaveTextContent('Order Id|Product Uom Qty')
    );
  });

  it('falls back to record keys after a failed view request settles', async () => {
    const view = deferred<any>();
    mockApiClient.getViewDefinition.mockReturnValue(view.promise);

    renderModelView();

    await waitFor(() => expect(screen.getByTestId('record-count')).toHaveTextContent('1'));
    expect(screen.getByTestId('column-labels').textContent).toBe('');

    await act(async () => {
      view.reject(new Error('views list unavailable'));
    });
    await waitFor(() =>
      expect(screen.getByTestId('column-labels')).toHaveTextContent('Order Id|Product Uom Qty')
    );
  });
});

describe('ModelView calendar date field (VIEW-003)', () => {
  beforeEach(() => {
    mockApiClient.getModelInfo.mockResolvedValue({ model: 'sale.order', name: 'Sales Order' });
    mockApiClient.searchRead.mockResolvedValue(records);
    mockApiClient.getViewDefinition.mockReset();
  });

  it("passes the calendar arch's date_start to CalendarView", async () => {
    mockApiClient.getViewDefinition.mockImplementation((_model: string, viewType: string) =>
      viewType === 'calendar'
        ? Promise.resolve({ ...viewDefinition, type: 'calendar', date_field: 'date_order', fields: [] })
        : Promise.resolve(viewDefinition)
    );

    renderModelView();
    await waitFor(() => expect(screen.getByTestId('record-count')).toHaveTextContent('1'));

    fireEvent.click(screen.getByTestId('CalendarMonthIcon').closest('button')!);

    expect(mockApiClient.getViewDefinition).toHaveBeenCalledWith('sale.order', 'calendar');
    await waitFor(() =>
      expect(screen.getByTestId('calendar-context')).toHaveTextContent('date_order')
    );
  });
});

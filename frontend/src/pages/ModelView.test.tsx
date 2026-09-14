import React from 'react';
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, act, fireEvent } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';

const { mockApiClient } = vi.hoisted(() => ({
  mockApiClient: {
    getModelInfo: vi.fn(),
    getViewDefinition: vi.fn(),
    searchRead: vi.fn(),
    getMenus: vi.fn(),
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
// Surface the board itself so a test can assert the view the action opened on
// without loading dnd-kit.
vi.mock('../views/kanban/KanbanView', () => ({
  default: ({ model }: any) => <div data-testid="kanban-board">{model}</div>,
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

const renderModelViewFor = (modelPath: string) =>
  render(
    <MemoryRouter>
      <ModelView modelPath={modelPath} />
    </MemoryRouter>
  );

// ModelView now asks ir.actions.act_window which view modes the model's window
// action offers (ACT-002); the list read keeps returning the sale.order rows.
const mockSearchRead = (viewMode = 'list,form,kanban,graph,pivot,calendar') =>
  mockApiClient.searchRead.mockImplementation((model: string) =>
    Promise.resolve(
      model === 'ir.actions.act_window'
        ? { model: 'ir.actions.act_window', count: 1, records: [{ id: 1, name: 'Action', view_mode: viewMode }] }
        : records
    )
  );

describe('ModelView list columns vs view definition ordering (VIEW-001)', () => {
  beforeEach(() => {
    mockApiClient.getModelInfo.mockResolvedValue({ model: 'sale.order', name: 'Sales Order' });
    mockSearchRead();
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
    mockSearchRead();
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

    fireEvent.click((await screen.findByTestId('CalendarMonthIcon')).closest('button')!);

    expect(mockApiClient.getViewDefinition).toHaveBeenCalledWith('sale.order', 'calendar');
    await waitFor(() =>
      expect(screen.getByTestId('calendar-context')).toHaveTextContent('date_order')
    );
  });
});

describe('ModelView view switcher offers only the action view modes (ACT-002)', () => {
  beforeEach(() => {
    mockApiClient.getModelInfo.mockResolvedValue({ model: 'res.partner', name: 'Partner' });
    mockSearchRead('list,form');
    mockApiClient.getViewDefinition.mockReset();
    mockApiClient.getViewDefinition.mockResolvedValue({ ...viewDefinition, model: 'res.partner', fields: [] });
  });

  it('shows no graph/pivot/calendar toggles when the action view_mode is list,form', async () => {
    renderModelViewFor('res/partner');

    // The action lookup drives the toggles: list only (form is not a toggle).
    await screen.findByTestId('ViewListIcon');
    expect(mockApiClient.searchRead).toHaveBeenCalledWith(
      'ir.actions.act_window',
      expect.objectContaining({ domain: [['res_model', '=', 'res.partner']] })
    );
    expect(screen.queryByTestId('ViewKanbanIcon')).not.toBeInTheDocument();
    expect(screen.queryByTestId('BarChartIcon')).not.toBeInTheDocument();
    expect(screen.queryByTestId('TableChartIcon')).not.toBeInTheDocument();
    expect(screen.queryByTestId('CalendarMonthIcon')).not.toBeInTheDocument();
  });
});

describe('ModelView view switcher without access to ir.actions.act_window (ACT-002)', () => {
  beforeEach(() => {
    mockApiClient.getModelInfo.mockResolvedValue({ model: 'res.partner', name: 'Partner' });
    // A user outside the settings group cannot read ir.actions.act_window; the
    // toggles then come from the menu tree's actions for the model.
    mockApiClient.searchRead.mockImplementation((model: string) =>
      model === 'ir.actions.act_window'
        ? Promise.reject(new Error('access denied'))
        : Promise.resolve(records)
    );
    mockApiClient.getMenus.mockResolvedValue({
      menus: [
        {
          id: 1,
          name: 'Contacts',
          sequence: 1,
          children: [
            {
              id: 2,
              name: 'Contacts',
              sequence: 1,
              action: { id: 7, name: 'Contacts', type: 'ir.actions.act_window', res_model: 'res.partner', view_mode: 'kanban,list,form' },
            },
            {
              id: 3,
              name: 'Orders',
              sequence: 2,
              action: { id: 8, name: 'Orders', type: 'ir.actions.act_window', res_model: 'sale.order', view_mode: 'list,graph' },
            },
          ],
        },
      ],
    });
    mockApiClient.getViewDefinition.mockReset();
    mockApiClient.getViewDefinition.mockResolvedValue({ ...viewDefinition, model: 'res.partner', fields: [] });
  });

  it('offers the view modes of the menu actions for the model', async () => {
    renderModelViewFor('res/partner');

    await screen.findByTestId('ViewKanbanIcon');
    expect(mockApiClient.getMenus).toHaveBeenCalled();
    expect(screen.getByTestId('ViewListIcon')).toBeInTheDocument();
    // sale.order's graph mode belongs to another model's action.
    expect(screen.queryByTestId('BarChartIcon')).not.toBeInTheDocument();
    expect(screen.queryByTestId('TableChartIcon')).not.toBeInTheDocument();
    expect(screen.queryByTestId('CalendarMonthIcon')).not.toBeInTheDocument();
  });
});

describe('ModelView opens a menu action on its first toggle-able view mode (ACT-002)', () => {
  beforeEach(() => {
    mockApiClient.getModelInfo.mockResolvedValue({ model: 'res.partner', name: 'Partner' });
    mockSearchRead('kanban,list,form');
    mockApiClient.getViewDefinition.mockReset();
    mockApiClient.getViewDefinition.mockResolvedValue({ ...viewDefinition, model: 'res.partner', fields: [] });
  });

  it('opens kanban for a menu action whose view_mode is kanban,list,form', async () => {
    render(
      <MemoryRouter
        initialEntries={[{ pathname: '/res/partner', state: { viewMode: 'kanban,list,form' } }]}
      >
        <ModelView modelPath="res/partner" />
      </MemoryRouter>
    );

    // view_mode names kanban before list, so the reference opens the board and
    // the kanban toggle is the pressed one.
    await screen.findByTestId('kanban-board');
    expect(screen.getByTestId('ViewKanbanIcon').closest('button')).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByTestId('ViewListIcon').closest('button')).toHaveAttribute('aria-pressed', 'false');
  });

  it('keeps a deep link without action state on the list view', async () => {
    renderModelViewFor('res/partner');

    await waitFor(() => expect(screen.getByTestId('record-count')).toHaveTextContent('1'));
    expect(screen.getByTestId('ViewListIcon').closest('button')).toHaveAttribute('aria-pressed', 'true');
    expect(screen.queryByTestId('kanban-board')).not.toBeInTheDocument();
  });
});

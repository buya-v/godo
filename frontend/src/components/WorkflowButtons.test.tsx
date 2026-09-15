import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';

vi.mock('../services/api', () => ({
  default: {
    getAvailableTransitions: vi.fn(),
    executeTransition: vi.fn(),
  },
}));

import apiClient, { WorkflowTransition } from '../services/api';
import WorkflowButtons from './WorkflowButtons';

const mockedApi = apiClient as unknown as {
  getAvailableTransitions: ReturnType<typeof vi.fn>;
  executeTransition: ReturnType<typeof vi.fn>;
};

const transition = (id: number, name: string, toState: string): WorkflowTransition => ({
  id,
  name,
  from_state_id: 1,
  from_state: 'contact',
  to_state_id: 2,
  to_state: toState,
  sequence: 10,
  active: true,
});

const serveTransitions = (transitions: WorkflowTransition[]) => {
  mockedApi.getAvailableTransitions.mockResolvedValue({
    model: 'res.partner',
    record_id: 5,
    current_state: 'contact',
    transitions,
  });
};

describe('WorkflowButtons', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('lists the transitions available from the record state', async () => {
    serveTransitions([transition(1, 'Make Invoice', 'invoice'), transition(2, 'Set Delivery', 'delivery')]);

    render(<WorkflowButtons model="res.partner" recordId={5} />);

    expect(await screen.findByRole('button', { name: 'Make Invoice' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Set Delivery' })).toBeInTheDocument();
    expect(mockedApi.getAvailableTransitions).toHaveBeenCalledWith('res.partner', 5);
  });

  it('executes the clicked transition then reloads the record and the transitions', async () => {
    serveTransitions([transition(1, 'Make Invoice', 'invoice')]);
    mockedApi.executeTransition.mockResolvedValue({
      success: true,
      model: 'res.partner',
      record_id: 5,
      from_state: 'contact',
      to_state: 'invoice',
    });
    const onTransition = vi.fn();

    render(<WorkflowButtons model="res.partner" recordId={5} onTransition={onTransition} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Make Invoice' }));

    await waitFor(() => expect(mockedApi.executeTransition).toHaveBeenCalledWith('res.partner', 5, 'invoice'));
    await waitFor(() => expect(mockedApi.getAvailableTransitions).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(onTransition).toHaveBeenCalledTimes(1));
  });

  it('shows the server error when execution fails instead of failing silently', async () => {
    serveTransitions([transition(1, 'Make Invoice', 'invoice')]);
    mockedApi.executeTransition.mockRejectedValue(
      new Error('transition to invoice is not allowed from current state contact'),
    );

    render(<WorkflowButtons model="res.partner" recordId={5} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Make Invoice' }));

    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('transition to invoice is not allowed from current state contact');
    // A failed execution must not pretend to have reloaded: the transition
    // list is fetched once, on mount.
    expect(mockedApi.getAvailableTransitions).toHaveBeenCalledTimes(1);
  });

  it('renders nothing when no transition is available', async () => {
    serveTransitions([]);

    const { container } = render(<WorkflowButtons model="res.partner" recordId={5} />);

    await waitFor(() => expect(mockedApi.getAvailableTransitions).toHaveBeenCalledWith('res.partner', 5));
    expect(container).toBeEmptyDOMElement();
  });
});

import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor, act } from '@testing-library/react';

vi.mock('../services/api', () => ({
  default: {
    callModelMethod: vi.fn(),
    getCurrentUserPartnerId: vi.fn(),
  },
}));

vi.mock('../services/bus', () => ({
  subscribe: vi.fn(() => () => {}),
}));

import apiClient from '../services/api';
import { subscribe } from '../services/bus';
import type { BusEvent } from '../services/bus';
import Chatter from './Chatter';

const mockedApi = apiClient as unknown as {
  callModelMethod: ReturnType<typeof vi.fn>;
  getCurrentUserPartnerId: ReturnType<typeof vi.fn>;
};

type Row = Record<string, unknown>;

// The chatter reads through JSON-RPC search_read, which returns a many2one as
// [id, name] (the REST search_read returns the bare id, so the names would be
// lost). The mock serves the reads by model and answers message_post.
const serveThread = (messages: Row[], followers: Row[], postResult: unknown = 42) => {
  mockedApi.callModelMethod.mockImplementation((model: string, method: string) => {
    if (method === 'search_read' && model === 'mail.message') return Promise.resolve(messages);
    if (method === 'search_read' && model === 'mail.followers') return Promise.resolve(followers);
    if (method === 'message_post') return Promise.resolve(postResult);
    return Promise.reject(new Error(`unexpected ${model}.${method}`));
  });
};

const searchReadCalls = () =>
  mockedApi.callModelMethod.mock.calls.filter((call: unknown[]) => call[1] === 'search_read');

describe('Chatter', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockedApi.getCurrentUserPartnerId.mockResolvedValue(null);
    vi.mocked(subscribe).mockReturnValue(() => {});
  });

  it('renders the record messages newest first with their author', async () => {
    mockedApi.getCurrentUserPartnerId.mockResolvedValue(7);
    serveThread(
      [
        { id: 2, author_id: [7, 'Administrator'], date: '2026-09-15 11:00:00', body: '<p>Second</p>' },
        { id: 1, author_id: [8, 'Jane Doe'], date: '2026-09-15 10:00:00', body: '<p>First</p>' },
      ],
      [{ id: 3, partner_id: [7, 'Administrator'] }],
    );

    render(<Chatter model="res.partner" recordId={5} />);

    expect(await screen.findByText('Second')).toBeInTheDocument();
    expect(screen.getByText('First')).toBeInTheDocument();
    expect(screen.getByText('Jane Doe')).toBeInTheDocument();

    const rendered = screen.getAllByTestId('chatter-message');
    expect(rendered[0]).toHaveTextContent('Second');
    expect(rendered[1]).toHaveTextContent('First');

    // The current user's partner already follows, so the button offers to
    // unfollow.
    expect(screen.getByTestId('chatter-follow-button')).toHaveTextContent('Unfollow');

    expect(mockedApi.callModelMethod).toHaveBeenCalledWith(
      'mail.message',
      'search_read',
      [[['model', '=', 'res.partner'], ['res_id', '=', 5]]],
      expect.objectContaining({ order: 'id desc' }),
    );
  });

  it('posts the composer body through message_post and reloads', async () => {
    mockedApi.getCurrentUserPartnerId.mockResolvedValue(7);
    serveThread([], []);

    render(<Chatter model="res.partner" recordId={5} />);
    await screen.findByText('No messages');

    fireEvent.change(screen.getByTestId('chatter-composer-input'), {
      target: { value: 'Hello from the test' },
    });
    fireEvent.click(screen.getByTestId('chatter-post-button'));

    await waitFor(() => {
      expect(mockedApi.callModelMethod).toHaveBeenCalledWith(
        'res.partner',
        'message_post',
        [[5]],
        expect.objectContaining({ body: 'Hello from the test' }),
      );
    });

    // The list reloads after posting: two reads on mount, two more after.
    await waitFor(() => {
      expect(searchReadCalls()).toHaveLength(4);
    });
  });

  it('shows a load error when the messages cannot be read', async () => {
    mockedApi.callModelMethod.mockRejectedValue(new Error('mail.message read failed'));

    render(<Chatter model="res.partner" recordId={5} />);

    expect(await screen.findByText('mail.message read failed')).toBeInTheDocument();
    expect(screen.queryByTestId('chatter-message')).not.toBeInTheDocument();
  });

  it('reloads the thread when a notification for this record arrives', async () => {
    serveThread(
      [{ id: 1, author_id: [7, 'Administrator'], date: '2026-09-15 10:00:00', body: '<p>First</p>' }],
      [],
    );

    let listener: ((event: BusEvent) => void) | undefined;
    const unsubscribe = vi.fn();
    vi.mocked(subscribe).mockImplementation((next) => {
      listener = next;
      return unsubscribe;
    });

    const { unmount } = render(<Chatter model="res.partner" recordId={5} />);
    await screen.findByText('First');
    const afterMount = searchReadCalls().length;

    // A notification for another record is ignored...
    act(() => {
      listener?.({ id: 9, channel: 'res.partner,7', message: { model: 'res.partner', res_id: 6 }, create_date: '2026-09-15 11:00:00' });
    });
    expect(searchReadCalls()).toHaveLength(afterMount);

    // ...one for this record reloads the messages.
    act(() => {
      listener?.({ id: 10, channel: 'res.partner,7', message: { model: 'res.partner', res_id: 5 }, create_date: '2026-09-15 11:00:01' });
    });
    await waitFor(() => {
      expect(searchReadCalls()).toHaveLength(afterMount + 2);
    });

    // Unmounting releases the subscription.
    unmount();
    expect(unsubscribe).toHaveBeenCalledTimes(1);
  });
});

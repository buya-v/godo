import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor, act, within } from '@testing-library/react';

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
const serveThread = (
  messages: Row[],
  followers: Row[],
  activities: Row[] = [],
  activityTypes: Row[] = [],
  postResult: unknown = 42,
) => {
  mockedApi.callModelMethod.mockImplementation((model: string, method: string) => {
    if (method === 'search_read' && model === 'mail.message') return Promise.resolve(messages);
    if (method === 'search_read' && model === 'mail.followers') return Promise.resolve(followers);
    if (method === 'search_read' && model === 'mail.activity') return Promise.resolve(activities);
    if (method === 'search_read' && model === 'mail.activity.type') return Promise.resolve(activityTypes);
    if (method === 'message_post') return Promise.resolve(postResult);
    if (method === 'activity_schedule') return Promise.resolve(41);
    if (method === 'action_feedback') return Promise.resolve(true);
    return Promise.reject(new Error(`unexpected ${model}.${method}`));
  });
};

const searchReadCalls = () =>
  mockedApi.callModelMethod.mock.calls.filter((call: unknown[]) => call[1] === 'search_read');

const readsFor = (model: string) =>
  mockedApi.callModelMethod.mock.calls.filter(
    (call: unknown[]) => call[1] === 'search_read' && call[0] === model,
  );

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

    // The thread reloads after posting: the message and follower reads each run
    // once on mount and again after the post.
    await waitFor(() => {
      expect(readsFor('mail.message')).toHaveLength(2);
      expect(readsFor('mail.followers')).toHaveLength(2);
    });
  });

  it('shows a load error when the messages cannot be read', async () => {
    mockedApi.callModelMethod.mockImplementation((model: string, method: string) => {
      if (method === 'search_read' && model === 'mail.followers') return Promise.resolve([]);
      if (method === 'search_read' && model === 'mail.activity') return Promise.resolve([]);
      if (method === 'search_read' && model === 'mail.activity.type') return Promise.resolve([]);
      return Promise.reject(new Error('mail.message read failed'));
    });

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

  it("lists the record's open activities as text", async () => {
    serveThread(
      [],
      [],
      [
        {
          id: 21,
          activity_type_id: [3, 'To-Do'],
          summary: 'ZQ7 call back',
          note: '<b>Call the customer</b>',
          date_deadline: '2030-01-15',
          user_id: [7, 'Administrator'],
        },
      ],
      [{ id: 3, name: 'To-Do' }],
    );

    render(<Chatter model="res.partner" recordId={5} />);

    const item = await screen.findByTestId('chatter-activity');
    expect(item).toHaveTextContent('To-Do');
    expect(item).toHaveTextContent('ZQ7 call back');
    expect(item).toHaveTextContent('Call the customer');
    expect(item).toHaveTextContent('2030-01-15');
    expect(item).toHaveTextContent('Administrator');
    // The note is shown as text: its markup is parsed, never injected.
    expect(item.querySelector('b')).toBeNull();

    expect(mockedApi.callModelMethod).toHaveBeenCalledWith(
      'mail.activity',
      'search_read',
      [[['res_model', '=', 'res.partner'], ['res_id', '=', 5]]],
      expect.objectContaining({
        fields: ['id', 'activity_type_id', 'summary', 'note', 'date_deadline', 'user_id'],
      }),
    );
  });

  it('schedules an activity through activity_schedule and reloads', async () => {
    serveThread([], [], [], [{ id: 3, name: 'To-Do' }]);

    render(<Chatter model="res.partner" recordId={5} />);
    await screen.findByText('No activities');

    fireEvent.change(screen.getByTestId('chatter-schedule-type'), { target: { value: '3' } });
    fireEvent.change(screen.getByTestId('chatter-schedule-summary'), {
      target: { value: 'ZQ7 schedule me' },
    });
    fireEvent.change(screen.getByTestId('chatter-schedule-deadline'), {
      target: { value: '2030-01-15' },
    });
    fireEvent.click(screen.getByTestId('chatter-schedule-button'));

    await waitFor(() => {
      expect(mockedApi.callModelMethod).toHaveBeenCalledWith(
        'res.partner',
        'activity_schedule',
        [[5]],
        expect.objectContaining({
          activity_type_id: 3,
          summary: 'ZQ7 schedule me',
          date_deadline: '2030-01-15',
        }),
      );
    });

    // Both the activities and the messages reload after scheduling.
    await waitFor(() => {
      expect(readsFor('mail.activity')).toHaveLength(2);
      expect(readsFor('mail.message')).toHaveLength(2);
    });
  });

  it('marks an activity done with feedback and reloads both lists', async () => {
    let messageReads = 0;
    let activityReads = 0;
    const activity = {
      id: 21,
      activity_type_id: [3, 'To-Do'],
      summary: 'ZQ7 finish me',
      note: '',
      date_deadline: '2030-01-15',
      user_id: [7, 'Administrator'],
    };
    mockedApi.callModelMethod.mockImplementation((model: string, method: string) => {
      if (method === 'search_read' && model === 'mail.message') {
        messageReads += 1;
        return Promise.resolve(
          messageReads === 1
            ? []
            : [
                {
                  id: 9,
                  author_id: [7, 'Administrator'],
                  date: '2030-01-15 12:00:00',
                  body: '<p>ZQ7 done</p>',
                },
              ],
        );
      }
      if (method === 'search_read' && model === 'mail.followers') return Promise.resolve([]);
      if (method === 'search_read' && model === 'mail.activity') {
        activityReads += 1;
        return Promise.resolve(activityReads === 1 ? [activity] : []);
      }
      if (method === 'search_read' && model === 'mail.activity.type') {
        return Promise.resolve([{ id: 3, name: 'To-Do' }]);
      }
      if (method === 'action_feedback') return Promise.resolve(true);
      return Promise.reject(new Error(`unexpected ${model}.${method}`));
    });

    render(<Chatter model="res.partner" recordId={5} />);
    const item = await screen.findByTestId('chatter-activity');

    fireEvent.change(within(item).getByTestId('chatter-activity-feedback'), {
      target: { value: 'ZQ7 feedback' },
    });
    fireEvent.click(within(item).getByTestId('chatter-activity-done'));

    await waitFor(() => {
      expect(mockedApi.callModelMethod).toHaveBeenCalledWith(
        'mail.activity',
        'action_feedback',
        [[21]],
        expect.objectContaining({ feedback: 'ZQ7 feedback' }),
      );
    });

    // The activity is gone (activities reloaded) and the completion message
    // action_feedback posted is listed (messages reloaded).
    await waitFor(() => {
      expect(screen.queryByTestId('chatter-activity')).not.toBeInTheDocument();
    });
    expect(await screen.findByText('ZQ7 done')).toBeInTheDocument();
    expect(readsFor('mail.activity')).toHaveLength(2);
    expect(readsFor('mail.message')).toHaveLength(2);
  });

  it('shows a load error when the activities cannot be read', async () => {
    mockedApi.callModelMethod.mockImplementation((model: string, method: string) => {
      if (method === 'search_read' && model === 'mail.message') return Promise.resolve([]);
      if (method === 'search_read' && model === 'mail.followers') return Promise.resolve([]);
      if (method === 'search_read' && model === 'mail.activity') {
        return Promise.reject(new Error('mail.activity read failed'));
      }
      if (method === 'search_read' && model === 'mail.activity.type') return Promise.resolve([]);
      return Promise.reject(new Error(`unexpected ${model}.${method}`));
    });

    render(<Chatter model="res.partner" recordId={5} />);

    expect(await screen.findByText('mail.activity read failed')).toBeInTheDocument();
    expect(screen.queryByTestId('chatter-activity')).not.toBeInTheDocument();
  });
});

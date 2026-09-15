import { describe, it, expect, vi, beforeEach } from 'vitest';
import { BusClient, SseFrameParser, parseFrame } from './bus';

interface ReadResult {
  value?: Uint8Array;
  done: boolean;
}

const encoder = new TextEncoder();

// A reader that yields the given chunks in order and then ends. The chunks are
// intentionally arbitrary: a frame may be split anywhere.
const responseFromChunks = (chunks: string[]): Response => {
  let index = 0;
  const reader = {
    read: async (): Promise<ReadResult> => {
      if (index < chunks.length) {
        const chunk = chunks[index];
        index += 1;
        return { value: encoder.encode(chunk), done: false };
      }
      return { done: true };
    },
    releaseLock: () => {},
    cancel: async () => {},
  };
  return { ok: true, status: 200, body: { getReader: () => reader } } as unknown as Response;
};

// A stream that never ends, so the client stays connected without reconnecting.
const pendingResponse = (): Response =>
  ({
    ok: true,
    status: 200,
    body: { getReader: () => ({ read: () => new Promise<ReadResult>(() => {}) }) },
  }) as unknown as Response;

// A stream the test drives chunk by chunk.
const manualStream = (): { response: Response; push: (chunk: string) => void } => {
  const queue: string[] = [];
  let resolveRead: ((result: ReadResult) => void) | null = null;
  const read = (): Promise<ReadResult> => {
    if (queue.length > 0) {
      const chunk = queue.shift() as string;
      return Promise.resolve({ value: encoder.encode(chunk), done: false });
    }
    return new Promise<ReadResult>((resolve) => {
      resolveRead = resolve;
    });
  };
  const push = (chunk: string): void => {
    if (resolveRead) {
      const resolve = resolveRead;
      resolveRead = null;
      resolve({ value: encoder.encode(chunk), done: false });
    } else {
      queue.push(chunk);
    }
  };
  return {
    response: { ok: true, status: 200, body: { getReader: () => ({ read }) } } as unknown as Response,
    push,
  };
};

// Each entry is either a prepared response or a function producing one (used
// for rejections, so the rejection is not created until the client asks).
type ResponseStep = Response | (() => Promise<Response>);

let responses: ResponseStep[] = [];
let requestedUrls: string[] = [];
let signals: AbortSignal[] = [];

const createFetchMock = () =>
  vi.fn((input: string | URL | Request, init?: RequestInit): Promise<Response> => {
    requestedUrls.push(String(input));
    if (init?.signal) signals.push(init.signal);
    const next = responses.shift();
    if (next === undefined) return Promise.resolve(pendingResponse());
    return typeof next === 'function' ? next() : Promise.resolve(next);
  });

let fetchMock: ReturnType<typeof createFetchMock>;

const failure = () => (): Promise<Response> => Promise.reject(new Error('connection down'));

const eventChunk = (id: number, model: string, resId: number): string =>
  `id: ${id}\nevent: message\ndata: ${JSON.stringify({
    id,
    channel: 'res.partner,7',
    message: { type: 'mail.message', model, res_id: resId, message_type: 'comment', body: '<p>hi</p>' },
    create_date: '2026-09-15 11:00:00',
  })}\n\n`;

beforeEach(() => {
  responses = [];
  requestedUrls = [];
  signals = [];
  fetchMock = createFetchMock();
  vi.stubGlobal('fetch', fetchMock);
});

describe('SseFrameParser', () => {
  it('parses a frame split anywhere across chunks', () => {
    const parser = new SseFrameParser();
    expect(parser.push('id: 7\nev')).toEqual([]);
    expect(parser.push('ent: message\ndata: {"id":7,')).toEqual([]);

    const frames = parser.push('"model":"res.partner"}\n\n');
    expect(frames).toHaveLength(1);
    expect(frames[0]).toEqual({
      id: '7',
      event: 'message',
      data: '{"id":7,"model":"res.partner"}',
    });
  });

  it('ignores keepalives and yields several frames from one chunk', () => {
    const parser = new SseFrameParser();
    const frames = parser.push(
      ': keepalive\n\n' + eventChunk(1, 'res.partner', 5) + eventChunk(2, 'res.partner', 5),
    );
    expect(frames.map((frame) => frame.id)).toEqual(['1', '2']);
    expect(frames.every((frame) => frame.event === 'message')).toBe(true);
  });

  it('normalizes a CRLF that spans two chunks', () => {
    const parser = new SseFrameParser();
    expect(parser.push('id: 3\r')).toEqual([]);
    const frames = parser.push('\nevent: message\ndata: {"id":3}\r\n\r\n');
    expect(frames).toHaveLength(1);
    expect(frames[0]).toEqual({ id: '3', event: 'message', data: '{"id":3}' });
  });

  it('drops comment-only and blank frames', () => {
    expect(parseFrame(': keepalive')).toBeNull();
    expect(parseFrame('')).toBeNull();
  });
});

describe('BusClient', () => {
  it('sends the api token in the header, never the URL', () => {
    responses.push(pendingResponse());
    const client = new BusClient({ getToken: () => 'secret-token', sleep: async () => {} });

    const unsubscribe = client.subscribe(() => {});
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(requestedUrls[0]).toContain('/api/v1/bus/stream');
    expect(requestedUrls[0]).not.toContain('secret-token');

    const init = fetchMock.mock.calls[0]?.[1];
    expect(init?.headers).toMatchObject({
      Accept: 'text/event-stream',
      Authorization: 'Bearer secret-token',
    });
    unsubscribe();
  });

  it('opens one shared connection for two listeners and delivers to both', async () => {
    const stream = manualStream();
    responses.push(stream.response);
    const client = new BusClient({ getToken: () => 'tok', sleep: async () => {} });
    const first = vi.fn();
    const second = vi.fn();

    const unsubscribeFirst = client.subscribe(first);
    const unsubscribeSecond = client.subscribe(second);

    // Still one connection with two listeners.
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(signals[0]?.aborted).toBe(false);

    stream.push(eventChunk(5, 'res.partner', 5));
    await vi.waitFor(() => {
      expect(first).toHaveBeenCalledTimes(1);
      expect(second).toHaveBeenCalledTimes(1);
    });
    expect(first.mock.calls[0]?.[0]).toMatchObject({
      id: 5,
      channel: 'res.partner,7',
      message: { type: 'mail.message', model: 'res.partner', res_id: 5 },
    });
    expect(client.getLastId()).toBe(5);

    // One listener leaving keeps the shared connection; the last one closes it.
    unsubscribeFirst();
    expect(signals[0]?.aborted).toBe(false);
    unsubscribeSecond();
    expect(signals[0]?.aborted).toBe(true);
  });

  it('reconnects with the last id it saw after the stream drops', async () => {
    responses.push(responseFromChunks([eventChunk(4, 'res.partner', 5)]), pendingResponse());
    const client = new BusClient({ getToken: () => 'tok', sleep: async () => {} });
    const listener = vi.fn();

    const unsubscribe = client.subscribe(listener);

    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
    expect(requestedUrls[0]).not.toContain('last_id');
    expect(requestedUrls[1]).toContain('last_id=4');
    await vi.waitFor(() => expect(listener).toHaveBeenCalledTimes(1));
    unsubscribe();
  });

  it('backs off 1s doubling, caps at the maximum, and resets on a served stream', async () => {
    const sleeps: number[] = [];
    responses.push(
      failure(), // -> 20
      failure(), // -> 40
      failure(), // -> 60
      failure(), // -> 60 (capped)
      responseFromChunks([eventChunk(1, 'res.partner', 5)]), // served: back to 20
      failure(), // -> 20
      pendingResponse(),
    );
    const client = new BusClient({
      getToken: () => 'tok',
      baseDelayMs: 20,
      maxDelayMs: 60,
      sleep: async (ms) => {
        sleeps.push(ms);
      },
    });

    const unsubscribe = client.subscribe(() => {});
    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(7));
    expect(sleeps.slice(0, 5)).toEqual([20, 40, 60, 60, 20]);
    unsubscribe();
  });

  it('opens a fresh connection for a subscriber arriving after the last left', () => {
    const stream = manualStream();
    responses.push(stream.response, stream.response);
    const client = new BusClient({ getToken: () => 'tok', sleep: async () => {} });

    const unsubscribe = client.subscribe(() => {});
    expect(fetchMock).toHaveBeenCalledTimes(1);
    unsubscribe();
    expect(signals[0]?.aborted).toBe(true);

    const resubscribe = client.subscribe(() => {});
    expect(fetchMock).toHaveBeenCalledTimes(2);
    resubscribe();
  });
});

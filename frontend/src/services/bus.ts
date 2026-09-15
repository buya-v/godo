/**
 * Realtime bus client.
 *
 * The backend serves the caller's own notifications as Server-Sent Events at
 * GET /api/v1/bus/stream, authenticated by the normal Authorization header.
 * EventSource cannot carry that header (the token would end up in the URL), so
 * the stream is opened with fetch and its body stream is parsed here.
 */

import apiClient from './api';

// Mirrors services/api.ts: the Vite dev proxy forwards /api to the backend, so
// an unset base means relative URLs.
declare const import_meta_env: { VITE_API_BASE_URL?: string };
const API_BASE_URL = (import.meta as typeof import_meta_env & { env?: { VITE_API_BASE_URL?: string } }).env?.VITE_API_BASE_URL || '';

const STREAM_PATH = '/api/v1/bus/stream';
const DEFAULT_BASE_DELAY_MS = 1000;
const DEFAULT_MAX_DELAY_MS = 30_000;

// The notification payload message_post queues per follower.
export interface BusMessage {
  type?: string;
  model?: string;
  res_id?: number;
  message_id?: number;
  message_type?: string;
  body?: string | null;
}

export interface BusEvent {
  id: number;
  channel: string;
  message: BusMessage;
  create_date: string;
}

export type BusListener = (event: BusEvent) => void;

// One parsed SSE frame: fields the stream emits (id, event) plus the joined
// data lines. Absent fields stay undefined.
export interface SseFrame {
  id?: string;
  event?: string;
  data?: string;
}

// parseFrame turns the text between two blank lines into its fields. Comment
// lines (": keepalive") and blank lines are ignored; a field name runs to the
// first ":" and one optional leading space is stripped from the value, per the
// SSE grammar.
export const parseFrame = (raw: string): SseFrame | null => {
  const frame: SseFrame = {};
  const data: string[] = [];
  for (const line of raw.split('\n')) {
    if (line === '' || line.startsWith(':')) continue;
    const colon = line.indexOf(':');
    const field = colon === -1 ? line : line.slice(0, colon);
    let value = colon === -1 ? '' : line.slice(colon + 1);
    if (value.startsWith(' ')) value = value.slice(1);
    if (field === 'id') frame.id = value;
    else if (field === 'event') frame.event = value;
    else if (field === 'data') data.push(value);
  }
  if (data.length > 0) frame.data = data.join('\n');
  if (frame.id === undefined && frame.event === undefined && frame.data === undefined) {
    return null;
  }
  return frame;
};

// SseFrameParser buffers arbitrary chunks -- a frame may be split anywhere --
// and yields whole frames. CRLF is normalized (a "\r\n" spanning two chunks
// would otherwise look like a blank line and cut a frame early).
export class SseFrameParser {
  private buffer = '';

  push(chunk: string): SseFrame[] {
    this.buffer = (this.buffer + chunk).replace(/\r\n/g, '\n');
    const frames: SseFrame[] = [];
    let separator = this.buffer.indexOf('\n\n');
    while (separator !== -1) {
      const raw = this.buffer.slice(0, separator);
      this.buffer = this.buffer.slice(separator + 2);
      const frame = parseFrame(raw);
      if (frame) frames.push(frame);
      separator = this.buffer.indexOf('\n\n');
    }
    return frames;
  }
}

export interface BusClientOptions {
  baseUrl?: string;
  getToken?: () => string | null;
  baseDelayMs?: number;
  maxDelayMs?: number;
  // Injectable pause so tests can observe the backoff schedule deterministically.
  sleep?: (ms: number, signal: AbortSignal) => Promise<void>;
}

const defaultSleep = (ms: number, signal: AbortSignal): Promise<void> =>
  new Promise((resolve) => {
    const timer = setTimeout(resolve, ms);
    signal.addEventListener(
      'abort',
      () => {
        clearTimeout(timer);
        resolve();
      },
      { once: true },
    );
  });

/**
 * BusClient owns at most one stream connection shared by every listener. The
 * first subscriber opens it and the last one leaving closes it; a dropped or
 * failed connection reconnects with the id it last saw, after an exponential
 * backoff (1s doubling to 30s) that resets when a connection is served.
 */
export class BusClient {
  private readonly listeners = new Set<BusListener>();
  private readonly baseUrl: string;
  private readonly getToken: () => string | null;
  private readonly baseDelayMs: number;
  private readonly maxDelayMs: number;
  private readonly sleep: (ms: number, signal: AbortSignal) => Promise<void>;

  private controller: AbortController | null = null;
  private running = false;
  private lastId = 0;
  private delayMs: number;

  constructor(options: BusClientOptions = {}) {
    this.baseUrl = options.baseUrl ?? API_BASE_URL;
    this.getToken = options.getToken ?? (() => apiClient.getToken());
    this.baseDelayMs = options.baseDelayMs ?? DEFAULT_BASE_DELAY_MS;
    this.maxDelayMs = options.maxDelayMs ?? DEFAULT_MAX_DELAY_MS;
    this.sleep = options.sleep ?? defaultSleep;
    this.delayMs = this.baseDelayMs;
  }

  /** Registers a listener, opening the shared stream for the first one. */
  subscribe(listener: BusListener): () => void {
    this.listeners.add(listener);
    if (this.listeners.size === 1) this.open();
    return () => {
      if (!this.listeners.delete(listener)) return;
      if (this.listeners.size === 0) this.close();
    };
  }

  /** The id of the last notification delivered (0 before the first one). */
  getLastId(): number {
    return this.lastId;
  }

  private open(): void {
    if (this.running) return;
    this.running = true;
    this.controller = new AbortController();
    void this.run(this.controller.signal);
  }

  private close(): void {
    this.running = false;
    this.controller?.abort();
    this.controller = null;
  }

  private async run(signal: AbortSignal): Promise<void> {
    while (this.running && !signal.aborted) {
      try {
        await this.consume(signal);
      } catch {
        if (signal.aborted || !this.running) return;
      }
      if (!this.running || signal.aborted) return;
      const wait = this.delayMs;
      this.delayMs = Math.min(this.delayMs * 2, this.maxDelayMs);
      await this.sleep(wait, signal);
    }
  }

  private async consume(signal: AbortSignal): Promise<void> {
    const token = this.getToken();
    const headers: Record<string, string> = { Accept: 'text/event-stream' };
    if (token) headers.Authorization = `Bearer ${token}`;

    const response = await fetch(this.streamUrl(), { method: 'GET', headers, signal });
    if (!response.ok || !response.body) {
      throw new Error(`bus: stream request failed with status ${response.status}`);
    }
    // A served stream means the connection and its token were accepted, so the
    // next reconnect starts from the shortest delay again.
    this.delayMs = this.baseDelayMs;

    const reader = response.body.getReader();
    const decoder = new TextDecoder();
    const parser = new SseFrameParser();
    for (;;) {
      const { value, done } = await reader.read();
      if (done) return;
      if (value) {
        for (const frame of parser.push(decoder.decode(value, { stream: true }))) {
          this.handleFrame(frame);
        }
      }
    }
  }

  private handleFrame(frame: SseFrame): void {
    // The id advances the replay cursor even when the data is unusable, so a
    // malformed frame is never replayed forever.
    this.rememberId(frame.id);
    if (frame.data === undefined) return;
    let event: BusEvent;
    try {
      event = JSON.parse(frame.data) as BusEvent;
    } catch {
      return;
    }
    this.rememberId(event.id !== undefined ? String(event.id) : undefined);
    for (const listener of [...this.listeners]) listener(event);
  }

  private rememberId(raw: string | undefined): void {
    if (raw === undefined) return;
    const id = Number(raw);
    if (Number.isFinite(id) && id > this.lastId) this.lastId = id;
  }

  private streamUrl(): string {
    const base = `${this.baseUrl}${STREAM_PATH}`;
    return this.lastId > 0 ? `${base}?last_id=${this.lastId}` : base;
  }
}

export const busClient = new BusClient();

/** Subscribes to the shared stream; returns an unsubscribe function. */
export const subscribe = (listener: BusListener): (() => void) => busClient.subscribe(listener);

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, render, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import { LiveUpdatesProvider, useLiveSubscription } from './live-updates';

class MockWebSocket {
  static CONNECTING = 0;
  static OPEN = 1;
  static CLOSING = 2;
  static CLOSED = 3;
  static instances: MockWebSocket[] = [];

  readyState = MockWebSocket.CONNECTING;
  onopen: ((event: Event) => void) | null = null;
  onmessage: ((event: MessageEvent) => void) | null = null;
  onclose: ((event: CloseEvent) => void) | null = null;
  onerror: ((event: Event) => void) | null = null;
  sent: string[] = [];

  readonly url: string

  constructor(url: string) {
    this.url = url
    MockWebSocket.instances.push(this);
  }

  send(data: string) {
    this.sent.push(data);
  }

  close() {
    this.readyState = MockWebSocket.CLOSED;
    this.onclose?.({} as CloseEvent);
  }

  triggerOpen() {
    this.readyState = MockWebSocket.OPEN;
    this.onopen?.(new Event('open'));
  }

  triggerMessage(payload: unknown) {
    const data = typeof payload === 'string' ? payload : JSON.stringify(payload);
    this.onmessage?.({ data } as MessageEvent);
  }

  triggerClose() {
    this.readyState = MockWebSocket.CLOSED;
    this.onclose?.({} as CloseEvent);
  }

  static reset() {
    MockWebSocket.instances = [];
  }
}

function SubscriptionProbe({
  fallbackIntervalMs = false,
}: {
  fallbackIntervalMs?: number | false;
}) {
  useLiveSubscription({
    topics: ['jobs'],
    refs: [{ kind: 'job', id: 'job-1' }],
    queryKeys: [['jobs']],
    fallbackIntervalMs,
  });
  return null;
}

function renderLiveTree({
  fallbackIntervalMs = false,
}: {
  fallbackIntervalMs?: number | false;
} = {}) {
  const queryClient = new QueryClient();
  const invalidateSpy = vi
    .spyOn(queryClient, 'invalidateQueries')
    .mockImplementation(async () => undefined);

  render(
    <QueryClientProvider client={queryClient}>
      <LiveUpdatesProvider>
        <SubscriptionProbe fallbackIntervalMs={fallbackIntervalMs} />
      </LiveUpdatesProvider>
    </QueryClientProvider>,
  );

  return { queryClient, invalidateSpy };
}

describe('live updates provider', () => {
  let visibilityState: DocumentVisibilityState;

  beforeEach(() => {
    visibilityState = 'visible';
    Object.defineProperty(document, 'visibilityState', {
      configurable: true,
      get: () => visibilityState,
    });
    MockWebSocket.reset();
    vi.stubGlobal('WebSocket', MockWebSocket);
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it('sends the active subscription set over the socket', async () => {
    renderLiveTree();

    const socket = MockWebSocket.instances[0];
    expect(socket).toBeDefined();

    act(() => {
      socket.triggerOpen();
    });

    await waitFor(() => {
      expect(socket.sent.length).toBeGreaterThan(0);
    });

    const payload = JSON.parse(socket.sent.at(-1) ?? '{}');
    expect(payload).toEqual({
      type: 'subscribe',
      topics: ['jobs'],
      refs: [{ kind: 'job', id: 'job-1' }],
    });
  });

  it('buffers matching updates while hidden and flushes on visibility return', async () => {
    const { invalidateSpy } = renderLiveTree();
    const socket = MockWebSocket.instances[0];

    act(() => {
      socket.triggerOpen();
    });

    visibilityState = 'hidden';
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'));
      socket.triggerMessage({
        type: 'update',
        id: 'evt-1',
        at: new Date().toISOString(),
        topics: ['jobs'],
        refs: [{ kind: 'job', id: 'job-1' }],
        reason: 'job_status_changed',
      });
    });

    expect(invalidateSpy).not.toHaveBeenCalled();

    visibilityState = 'visible';
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'));
    });

    await waitFor(() => {
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['jobs'] });
    });
  });

  it('invalidates mounted queries once after reconnecting', async () => {
    vi.useFakeTimers();
    vi.spyOn(Math, 'random').mockReturnValue(0);

    const { invalidateSpy } = renderLiveTree();
    const firstSocket = MockWebSocket.instances[0];

    act(() => {
      firstSocket.triggerOpen();
    });

    invalidateSpy.mockClear();

    act(() => {
      firstSocket.triggerClose();
    });

    act(() => {
      vi.advanceTimersByTime(2_100);
    });

    const secondSocket = MockWebSocket.instances[1];
    expect(secondSocket).toBeDefined();

    act(() => {
      secondSocket.triggerOpen();
    });

    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['jobs'] });
  });

  it('falls back to interval invalidation while the socket is unavailable', async () => {
    vi.useFakeTimers();

    const { invalidateSpy } = renderLiveTree({ fallbackIntervalMs: 1_000 });

    act(() => {
      vi.advanceTimersByTime(1_000);
    });

    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['jobs'] });
  });
});

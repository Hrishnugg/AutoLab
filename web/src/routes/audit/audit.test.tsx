import { vi, describe, it, expect, afterEach, beforeEach } from 'vitest';
import { screen, cleanup, waitFor } from '@testing-library/react';

import { makeRouterMock, renderWithQuery } from '@/test/route-harness';
import { ApiError } from '@/lib/api-client';

const apiMockState: { handlers: Record<string, unknown>; error: ApiError | null } = {
  handlers: {},
  error: null,
};

vi.mock('@tanstack/react-router', () => makeRouterMock());

vi.mock('@/lib/live-updates', () => ({
  useLiveSubscription: () => ({ status: 'offline', lastUpdateAt: null, isVisible: true, isLive: false }),
  useLiveStatus: () => ({ status: 'offline', lastUpdateAt: null, isVisible: true }),
  useLiveUpdates: () => ({ status: 'offline', lastUpdateAt: null, isVisible: true, register: () => undefined, unregister: () => undefined, invalidateQueryKeys: () => undefined }),
  LiveUpdatesProvider: ({ children }: { children: React.ReactNode }) => children,
}));

vi.mock('@/lib/api-client', async () => {
  const actual = await vi.importActual<typeof import('@/lib/api-client')>('@/lib/api-client');
  const dispatch = async (endpoint: string) => {
    if (apiMockState.error) throw apiMockState.error;
    const key = Object.keys(apiMockState.handlers).find((prefix) => endpoint.startsWith(prefix));
    return key ? apiMockState.handlers[key] : { items: [] };
  };
  return { ...actual, fetchApi: vi.fn(dispatch), fetchApiParsed: vi.fn(dispatch), postApi: vi.fn(dispatch), putApi: vi.fn(dispatch), deleteApi: vi.fn(dispatch) };
});

beforeEach(() => { apiMockState.handlers = {}; apiMockState.error = null; });
afterEach(cleanup);

describe('AuditPage', () => {
  it('renders empty state with zero events', async () => {
    const { AuditPage } = await import('./index');
    renderWithQuery(<AuditPage />);
    await waitFor(() => expect(screen.getByText(/No audit events recorded/i)).toBeDefined());
  });

  it('does not crash on a 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { AuditPage } = await import('./index');
    renderWithQuery(<AuditPage />);
    // The page renders its shell; useInfiniteQuery error just keeps items empty.
    await waitFor(() => expect(screen.getByText(/Audit/)).toBeDefined());
  });

  it('renders nested payloads as JSON, never as [object Object]', async () => {
    apiMockState.handlers = {
      '/api/v1/audit-events': {
        items: [
          {
            id: 'a1',
            actor_kind: 'human',
            actor_ref: 'operator-ui',
            event_type: 'allocation.override.applied',
            target_kind: 'thread',
            target_id: 't1',
            payload: { effective_allocation: { tier: 'moonshot', budget_cents: 4500 } },
            created_at: new Date().toISOString(),
          },
        ],
        next_cursor: '',
      },
    };
    const { AuditPage } = await import('./index');
    const { container } = renderWithQuery(<AuditPage />);
    await waitFor(() => expect(screen.getByText(/allocation\.override\.applied/)).toBeDefined());
    // WS1.1 regression guard: no raw [object Object] anywhere in the document.
    expect(container.textContent?.includes('[object Object]')).toBe(false);
  });
});

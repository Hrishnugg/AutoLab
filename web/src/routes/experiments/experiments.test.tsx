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

describe('ExperimentsPage', () => {
  it('renders without crashing on empty payload', async () => {
    const { ExperimentsPage } = await import('./index');
    renderWithQuery(<ExperimentsPage />);
    await waitFor(() => expect(screen.getByText(/tracked experiments|no experiments/i)).toBeDefined());
  });

  it('does not crash on a 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { ExperimentsPage } = await import('./index');
    renderWithQuery(<ExperimentsPage />);
    // Empty render surface is sufficient — no throw.
  });

  it('renders experiment rows from a happy-path payload', async () => {
    apiMockState.handlers = {
      '/api/v1/experiments': {
        items: [
          { id: 'e1', proposal_id: 'p1', thread_id: 't1', name: 'moe-scaling-reproduce-v1', status: 'succeeded', provider_name: 'modal', latest_run_status: 'succeeded', latest_run_failure_class: '', updated_at: new Date().toISOString() },
        ],
      },
    };
    const { ExperimentsPage } = await import('./index');
    renderWithQuery(<ExperimentsPage />);
    await waitFor(() => expect(screen.getByText(/moe-scaling-reproduce-v1/)).toBeDefined());
  });
});

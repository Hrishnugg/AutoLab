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

describe('ManifestExplorerPage', () => {
  it('renders the shell on empty manifests', async () => {
    const { ManifestExplorerPage } = await import('./index');
    renderWithQuery(<ManifestExplorerPage />);
    await waitFor(() => expect(screen.getAllByText(/All Scopes|Global|Thread|Proposal/i).length).toBeGreaterThan(0));
  });

  it('does not crash on 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { ManifestExplorerPage } = await import('./index');
    renderWithQuery(<ManifestExplorerPage />);
  });

  it('renders manifest rows on happy path', async () => {
    apiMockState.handlers = {
      '/api/v1/manifests': {
        items: [
          { id: 'm1', thread_id: null, scope: 'global', version: 1, status: 'published', summary: 'Global summary', storage_uri: '', created_at: new Date().toISOString() },
        ],
        next_cursor: '',
      },
      '/api/v1/manifests/current': { manifest: null },
      '/api/v1/control-plane/overview': { overview: null },
      '/api/v1/jobs': { items: [], next_cursor: '' },
    };
    const { ManifestExplorerPage } = await import('./index');
    renderWithQuery(<ManifestExplorerPage />);
    await waitFor(() => expect(screen.getAllByText(/Global|Thread/i).length).toBeGreaterThan(0));
  });
});

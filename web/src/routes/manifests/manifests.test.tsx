import { vi, describe, it, expect, afterEach, beforeEach } from 'vitest';
import { screen, cleanup, waitFor } from '@testing-library/react';

import { renderWithQuery } from '@/test/route-harness';
import { ApiError } from '@/lib/api-client';

const { apiMockState } = vi.hoisted(() => ({
  apiMockState: { handlers: {} as Record<string, unknown>, error: null as Error | null },
}));

vi.mock('@tanstack/react-router', async () => (await import('@/test/mocks')).routerMock());
vi.mock('@/lib/live-updates', async () => (await import('@/test/mocks')).liveUpdatesMock());
vi.mock('@/lib/api-client', async () => (await import('@/test/mocks')).apiClientMock(apiMockState));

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

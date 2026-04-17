import { vi, describe, it, expect, afterEach, beforeEach } from 'vitest';
import { cleanup, waitFor } from '@testing-library/react';

import { renderWithQuery } from '@/test/route-harness';
import { ApiError } from '@/lib/api-client';

const { apiMockState } = vi.hoisted(() => ({
  apiMockState: { handlers: {} as Record<string, unknown>, error: null as Error | null },
}));

vi.mock('@tanstack/react-router', async () => (await import('@/test/mocks')).routerMock({ useParams: () => ({ manifestId: 'm1' }) }));
vi.mock('@/lib/live-updates', async () => (await import('@/test/mocks')).liveUpdatesMock());
vi.mock('@/lib/api-client', async () => (await import('@/test/mocks')).apiClientMock(apiMockState));

beforeEach(() => { apiMockState.handlers = {}; apiMockState.error = null; });
afterEach(cleanup);

describe('ManifestDetailPage', () => {
  it('renders the shell on empty payload', async () => {
    const { ManifestDetailPage } = await import('./$manifestId');
    renderWithQuery(<ManifestDetailPage />);
    await waitFor(() => expect(document.body.textContent?.length ?? 0).toBeGreaterThan(0));
  });

  it('does not crash on 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { ManifestDetailPage } = await import('./$manifestId');
    renderWithQuery(<ManifestDetailPage />);
  });

  it('renders the manifest summary on happy path', async () => {
    apiMockState.handlers = {
      '/api/v1/manifests/m1': {
        manifest: {
          id: 'm1', thread_id: null, scope: 'global', version: 1, status: 'published',
          summary: 'Seeded global summary', storage_uri: '',
          source_refs: [], payload: {}, metadata: {},
          created_at: new Date().toISOString(),
        },
      },
    };
    const { ManifestDetailPage } = await import('./$manifestId');
    renderWithQuery(<ManifestDetailPage />);
    await waitFor(() => expect(document.body.textContent?.includes('Seeded global summary')).toBe(true));
  });
});

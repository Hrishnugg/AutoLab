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

describe('ArtifactsPage', () => {
  it('renders the shell on empty list', async () => {
    const { ArtifactsPage } = await import('./index');
    renderWithQuery(<ArtifactsPage />);
    await waitFor(() => expect(document.body.textContent?.length ?? 0).toBeGreaterThan(0));
  });

  it('does not crash on 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { ArtifactsPage } = await import('./index');
    renderWithQuery(<ArtifactsPage />);
  });

  it('renders artifact rows on happy path', async () => {
    apiMockState.handlers = {
      '/api/v1/artifacts': {
        items: [
          {
            id: 'a1', owner_kind: 'research_item', owner_id: 'r1',
            artifact_kind: 'source_pdf', storage_uri: 'file:///tmp/x.pdf',
            content_type: 'application/pdf', checksum: 'sha256:abc',
            size_bytes: 1024, metadata: {}, created_at: new Date().toISOString(),
          },
        ],
        next_cursor: '',
      },
    };
    const { ArtifactsPage } = await import('./index');
    renderWithQuery(<ArtifactsPage />);
    await waitFor(() => expect(screen.getAllByText(/source_pdf|research_item/i).length).toBeGreaterThan(0));
  });
});

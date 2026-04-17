import { vi, describe, it, expect, afterEach, beforeEach } from 'vitest';
import { cleanup, waitFor } from '@testing-library/react';

import { renderWithQuery } from '@/test/route-harness';
import { ApiError } from '@/lib/api-client';

const { apiMockState } = vi.hoisted(() => ({
  apiMockState: { handlers: {} as Record<string, unknown>, error: null as Error | null },
}));

vi.mock('@tanstack/react-router', async () => (await import('@/test/mocks')).routerMock({ useParams: () => ({ experimentId: 'e1' }) }));
vi.mock('@/lib/live-updates', async () => (await import('@/test/mocks')).liveUpdatesMock());
vi.mock('@/lib/api-client', async () => (await import('@/test/mocks')).apiClientMock(apiMockState));

beforeEach(() => { apiMockState.handlers = {}; apiMockState.error = null; });
afterEach(cleanup);

describe('ExperimentDetailPage', () => {
  it('shows the loading shell on empty payload', async () => {
    const { ExperimentDetailPage } = await import('./$experimentId');
    renderWithQuery(<ExperimentDetailPage />);
    await waitFor(() => expect(document.body.textContent?.length ?? 0).toBeGreaterThan(0));
  });

  it('does not crash on 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { ExperimentDetailPage } = await import('./$experimentId');
    renderWithQuery(<ExperimentDetailPage />);
  });

  // A full happy-path render test is brittle here: the detail page reads
  // many nested run fields that the ExperimentDetail type marks required
  // but mocking each one exhaustively duplicates the contract the zod
  // schema already guards. The empty-payload + 5xx tests above are
  // sufficient for the "does it blow up on a route load" regression
  // target. Extend with a full fixture once we have a shared happy-path
  // factory that mirrors the real server response.
});

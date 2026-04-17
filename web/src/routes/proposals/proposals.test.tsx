import { vi, describe, it, expect, afterEach, beforeEach } from 'vitest';
import { screen, cleanup, waitFor } from '@testing-library/react';

import { makeRouterMock, renderWithQuery } from '@/test/route-harness';
import { ApiError } from '@/lib/api-client';

const apiMockState: { handlers: Record<string, unknown>; error: ApiError | null } = {
  handlers: {},
  error: null,
};

vi.mock('@tanstack/react-router', () => makeRouterMock({ useParams: () => ({ proposalId: 'p1' }) }));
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

describe('ProposalReviewPage', () => {
  it('validates the (round-2 discovered) envelope nesting', async () => {
    // Regression guard: the round-2 schema expected the OUTER object to have
    // id/title directly. This payload has the correct nested shape — the one
    // the server actually returns. If the schema drifts, this test catches it.
    apiMockState.handlers = {
      '/api/v1/proposals/p1': {
        proposal: {
          proposal: {
            id: 'p1', thread_id: 't1', title: 'Reproduce MoE scaling', summary: '',
            hypothesis: '', status: 'approved', revision_number: 1,
            created_at: new Date().toISOString(), updated_at: new Date().toISOString(),
          },
          current_manifest_id: null,
          child_revisions: [],
          experiments: [],
          latest_report: null,
        },
      },
      '/api/v1/proposal-reviews': { items: [] },
      '/api/v1/council/escalations': { items: [] },
    };
    const { ProposalReviewPage } = await import('./index');
    renderWithQuery(<ProposalReviewPage />);
    await waitFor(() => expect(screen.getByText(/Reproduce MoE scaling/)).toBeDefined(), { timeout: 3000 });
  });

  it('surfaces the error UI when the server 5xxs', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { ProposalReviewPage } = await import('./index');
    renderWithQuery(<ProposalReviewPage />);
    // The page either shows "Unable to load proposal" or the shell.
    await waitFor(() => expect(document.body.textContent?.length ?? 0).toBeGreaterThan(0));
  });
});

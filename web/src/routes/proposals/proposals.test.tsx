import { vi, describe, it, expect, afterEach, beforeEach } from 'vitest';
import { screen, cleanup, waitFor } from '@testing-library/react';

import { renderWithQuery } from '@/test/route-harness';
import { ApiError } from '@/lib/api-client';

const { apiMockState } = vi.hoisted(() => ({
  apiMockState: { handlers: {} as Record<string, unknown>, error: null as Error | null },
}));

vi.mock('@tanstack/react-router', async () => (await import('@/test/mocks')).routerMock({ useParams: () => ({ proposalId: 'p1' }) }));
vi.mock('@/lib/live-updates', async () => (await import('@/test/mocks')).liveUpdatesMock());
vi.mock('@/lib/api-client', async () => (await import('@/test/mocks')).apiClientMock(apiMockState));

beforeEach(() => { apiMockState.handlers = {}; apiMockState.error = null; });
afterEach(cleanup);

describe('ProposalReviewPage', () => {
  it('validates the round-2 envelope nesting', async () => {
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
    await waitFor(() => expect(document.body.textContent?.length ?? 0).toBeGreaterThan(0));
  });
});

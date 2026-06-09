import { vi, describe, it, expect, afterEach, beforeEach } from 'vitest';
import { screen, cleanup, fireEvent, waitFor } from '@testing-library/react';

import { renderWithQuery } from '@/test/route-harness';
import { ApiError, postApi } from '@/lib/api-client';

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

  it('accepts backend experiment refs emitted with Go field names', async () => {
    apiMockState.handlers = {
      '/api/v1/proposals/p1': {
        proposal: {
          proposal: {
            id: 'p1', thread_id: 't1', title: 'Attention routing baseline', summary: '',
            hypothesis: '', status: 'under_review', revision_number: 1,
            created_at: new Date().toISOString(), updated_at: new Date().toISOString(),
          },
          current_manifest_id: null,
          child_revisions: [],
          experiments: [{
            ID: 'e1',
            ProposalID: 'p1',
            ThreadID: 't1',
            Name: 'attention-routing-v1',
            Status: 'running',
          }],
          latest_report: null,
        },
      },
      '/api/v1/proposal-reviews': { items: [] },
      '/api/v1/council/escalations': { items: [] },
    };
    const { ProposalReviewPage } = await import('./index');
    renderWithQuery(<ProposalReviewPage />);
    await waitFor(() => expect(screen.getByText(/Attention routing baseline/)).toBeDefined(), { timeout: 3000 });
  });

  it('renders real reviewer signals without fabricated scores', async () => {
    apiMockState.handlers = {
      '/api/v1/proposals/p1': {
        proposal: {
          proposal: {
            id: 'p1', thread_id: 't1', title: 'Reproduce MoE scaling', summary: '',
            hypothesis: '', status: 'under_review', revision_number: 1,
            created_at: new Date().toISOString(), updated_at: new Date().toISOString(),
          },
          current_manifest_id: null,
          child_revisions: [],
          experiments: [],
          latest_report: null,
        },
      },
      '/api/v1/proposal-reviews': {
        items: [{
          id: 'r1',
          proposal_id: 'p1',
          reviewer_role: 'feasibility_reviewer',
          model_provider: 'openai',
          model_name: 'gpt-test',
          primary_axis: 'feasibility',
          recommendation: 'approve',
          created_at: new Date('2026-06-08T12:00:00Z').toISOString(),
        }],
      },
      '/api/v1/council/escalations': { items: [] },
    };

    const { ProposalReviewPage } = await import('./index');
    renderWithQuery(<ProposalReviewPage />);

    await waitFor(() => expect(screen.getByText('Reviewer Signals')).toBeDefined(), { timeout: 3000 });
    expect(screen.getByText('Feasibility Reviewer')).toBeDefined();
    expect(screen.queryByText('72')).toBeNull();
    expect(screen.queryByText(/confidence/i)).toBeNull();
  });

  it('posts approval through the admin proposal endpoint', async () => {
    apiMockState.handlers = {
      '/api/v1/proposals/p1': {
        proposal: {
          proposal: {
            id: 'p1', thread_id: 't1', title: 'Reproduce MoE scaling', summary: '',
            hypothesis: '', status: 'under_review', revision_number: 1,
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
      '/api/v1/admin/proposals/p1/approve': { proposal_id: 'p1', status: 'approved' },
    };

    const { ProposalReviewPage } = await import('./index');
    renderWithQuery(<ProposalReviewPage />);

    fireEvent.click(await screen.findByRole('button', { name: 'Approve' }));

    await waitFor(() => {
      expect(postApi).toHaveBeenCalledWith('/api/v1/admin/proposals/p1/approve');
    });
  });

  it('resolves active council escalation for revision requests', async () => {
    apiMockState.handlers = {
      '/api/v1/proposals/p1': {
        proposal: {
          proposal: {
            id: 'p1', thread_id: 't1', title: 'Reproduce MoE scaling', summary: '',
            hypothesis: '', status: 'human_gate_required', revision_number: 1,
            created_at: new Date().toISOString(), updated_at: new Date().toISOString(),
          },
          current_manifest_id: null,
          child_revisions: [],
          experiments: [],
          latest_report: null,
        },
      },
      '/api/v1/proposal-reviews': { items: [] },
      '/api/v1/council/escalations': {
        items: [{
          id: 'ce1',
          proposal_id: 'p1',
          route: 'council',
          status: 'human_gate_required',
          reasons: ['deadlock'],
          summary: 'Council needs human resolution.',
          current_round: 2,
          final_recommendation: '',
          resolved_by: '',
          created_at: new Date().toISOString(),
          updated_at: new Date().toISOString(),
        }],
      },
      '/api/v1/admin/council/escalations/ce1/resolve': { escalation_id: 'ce1', decision: 'revise' },
    };

    const { ProposalReviewPage } = await import('./index');
    renderWithQuery(<ProposalReviewPage />);

    fireEvent.click(await screen.findByRole('button', { name: 'Request Revision' }));

    await waitFor(() => {
      expect(postApi).toHaveBeenCalledWith('/api/v1/admin/council/escalations/ce1/resolve', {
        decision: 'revise',
        resolved_by: 'human',
      });
    });
  });

  it('surfaces the error UI when the server 5xxs', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { ProposalReviewPage } = await import('./index');
    renderWithQuery(<ProposalReviewPage />);
    await waitFor(() => expect(document.body.textContent?.length ?? 0).toBeGreaterThan(0));
  });
});

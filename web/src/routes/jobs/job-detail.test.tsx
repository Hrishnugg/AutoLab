import { vi, describe, it, expect, afterEach, beforeEach } from 'vitest';
import { screen, cleanup, waitFor } from '@testing-library/react';

import { renderWithQuery } from '@/test/route-harness';
import { ApiError } from '@/lib/api-client';

const { apiMockState } = vi.hoisted(() => ({
  apiMockState: { handlers: {} as Record<string, unknown>, error: null as Error | null },
}));

vi.mock('@tanstack/react-router', async () => (await import('@/test/mocks')).routerMock({ useParams: () => ({ jobId: 'j1' }) }));
vi.mock('@/lib/live-updates', async () => (await import('@/test/mocks')).liveUpdatesMock());
vi.mock('@/lib/api-client', async () => (await import('@/test/mocks')).apiClientMock(apiMockState));

beforeEach(() => { apiMockState.handlers = {}; apiMockState.error = null; });
afterEach(cleanup);

describe('JobDetailPage', () => {
  it('renders a loading/shell state on empty payload', async () => {
    const { JobDetailPage } = await import('./$jobId');
    renderWithQuery(<JobDetailPage />);
    await waitFor(() => expect(document.body.textContent?.length ?? 0).toBeGreaterThan(0));
  });

  it('does not crash on 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { JobDetailPage } = await import('./$jobId');
    renderWithQuery(<JobDetailPage />);
  });

  it('renders the job when fetched', async () => {
    apiMockState.handlers = {
      '/api/v1/jobs/j1': {
        job: {
          id: 'j1', workflow_kind: 'scout', target_kind: 'system', target_id: null,
          status: 'succeeded', attempt: 1,
          scheduled_for: new Date().toISOString(),
          started_at: new Date().toISOString(), finished_at: new Date().toISOString(),
          failure_class: '', failure_stage: '', retryable: false, recommended_operator_action: '',
          target_label: '', linked_discovery_task_id: null, linked_discovery_task_kind: null,
          linked_discovery_direction_key: null, linked_llm_run_ids: [],
          linked_experiment_ids: [], linked_experiment_run_ids: [], summary: '', created_at: new Date().toISOString(),
        },
      },
    };
    const { JobDetailPage } = await import('./$jobId');
    renderWithQuery(<JobDetailPage />);
    await waitFor(() => expect(screen.getAllByText(/scout/i).length).toBeGreaterThan(0));
  });
});

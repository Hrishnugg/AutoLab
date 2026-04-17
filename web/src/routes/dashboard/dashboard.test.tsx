import { vi, describe, it, expect, afterEach, beforeEach } from 'vitest';
import { screen, cleanup, waitFor } from '@testing-library/react';

import { makeRouterMock, renderWithQuery } from '@/test/route-harness';
import { ApiError } from '@/lib/api-client';

// Shared mock state — tests mutate `apiMockState` to change responses.
const apiMockState: {
  handlers: Record<string, unknown>;
  error: ApiError | null;
} = { handlers: {}, error: null };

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
  return {
    ...actual,
    fetchApi: vi.fn(dispatch),
    fetchApiParsed: vi.fn(dispatch),
    postApi: vi.fn(dispatch),
    putApi: vi.fn(dispatch),
    deleteApi: vi.fn(dispatch),
  };
});

beforeEach(() => {
  apiMockState.handlers = {};
  apiMockState.error = null;
});
afterEach(cleanup);

describe('PipelineDashboardPage', () => {
  it('renders the Pipeline Control shell on an empty payload', async () => {
    apiMockState.handlers = {
      '/api/v1/control-plane/overview': { overview: null },
      '/api/v1/experiments': { items: [] },
      '/api/v1/reports': { items: [] },
    };
    const { PipelineDashboardPage } = await import('./index');
    renderWithQuery(<PipelineDashboardPage />);
    await waitFor(() => expect(screen.getByText(/Pipeline Control/i)).toBeDefined());
  });

  it('does not crash on a 5xx server error', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { PipelineDashboardPage } = await import('./index');
    renderWithQuery(<PipelineDashboardPage />);
    await waitFor(() => expect(screen.getByText(/Pipeline Control/i)).toBeDefined());
  });

  it('renders scout triaged percentage on a happy-path payload', async () => {
    apiMockState.handlers = {
      '/api/v1/control-plane/overview': {
        overview: {
          generated_at: new Date().toISOString(),
          inbox: { under_review_proposals: 2, council_required_proposals: 1, pending_council_escalations: 0 },
          discovery: { active_direction_watches: 3, queued_tasks: 0, running_tasks: 0, failed_tasks: 0 },
          scout: { research_items_total: 10, research_items_triaged: 8 },
          governance: { pending_strategic_sessions: 0, human_gate_strategic_sessions: 0, pending_council_escalations: 0 },
          experiments: { active_runs: 1, failed_runs_24h: 0, retryable_failed_runs: 0 },
          cost: { total_run_cost_cents: 4850, last_7d_run_cost_cents: 4850 },
          manifests: { published_count: 2, published_global_count: 1, published_thread_count: 1 },
          taste: { comparison_runs: 0, backtest_runs: 0, convergence_events: 0, internal_consistency_events: 0 },
          failures: { failed_workflow_runs: 0, failed_experiment_runs: 0, classified_experiment_runs: 0 },
        },
      },
      '/api/v1/experiments': { items: [] },
      '/api/v1/reports': { items: [] },
    };
    const { PipelineDashboardPage } = await import('./index');
    renderWithQuery(<PipelineDashboardPage />);
    await waitFor(() => expect(screen.getByText(/80% triaged/i)).toBeDefined(), { timeout: 3000 });
  });
});

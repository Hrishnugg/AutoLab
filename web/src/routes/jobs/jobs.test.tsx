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

describe('JobsPage', () => {
  it('renders the Run Pipeline action bar on empty queue', async () => {
    const { JobsPage } = await import('./index');
    renderWithQuery(<JobsPage />);
    await waitFor(() => expect(screen.getByText(/Run Pipeline/i)).toBeDefined());
  });

  it('does not crash when the jobs list errors', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { JobsPage } = await import('./index');
    renderWithQuery(<JobsPage />);
    await waitFor(() => expect(screen.getByText(/Workflow Execution/i)).toBeDefined());
  });

  it('renders a seeded workflow row', async () => {
    apiMockState.handlers = {
      '/api/v1/jobs': {
        items: [
          {
            id: 'j1',
            workflow_kind: 'scout',
            target_kind: 'system',
            target_id: null,
            status: 'succeeded',
            attempt: 1,
            scheduled_for: new Date().toISOString(),
            started_at: new Date().toISOString(),
            finished_at: new Date().toISOString(),
            failure_class: '',
            failure_stage: '',
            retryable: false,
            recommended_operator_action: '',
            target_label: '',
            linked_discovery_task_id: null,
            linked_discovery_task_kind: null,
            linked_discovery_direction_key: null,
            linked_llm_run_ids: [],
            linked_experiment_ids: [],
            linked_experiment_run_ids: [],
            summary: '',
          },
        ],
        next_cursor: '',
      },
    };
    const { JobsPage } = await import('./index');
    renderWithQuery(<JobsPage />);
    await waitFor(() => expect(screen.getAllByText(/scout/).length).toBeGreaterThan(0));
  });
});

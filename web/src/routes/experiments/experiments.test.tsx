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

describe('ExperimentsPage', () => {
  it('renders without crashing on empty payload', async () => {
    const { ExperimentsPage } = await import('./index');
    renderWithQuery(<ExperimentsPage />);
    await waitFor(() => expect(screen.getByText(/tracked experiments|no experiments/i)).toBeDefined());
  });

  it('does not crash on a 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { ExperimentsPage } = await import('./index');
    renderWithQuery(<ExperimentsPage />);
  });

  it('renders experiment rows from a happy-path payload', async () => {
    apiMockState.handlers = {
      '/api/v1/experiments': {
        items: [
          { id: 'e1', proposal_id: 'p1', thread_id: 't1', name: 'moe-scaling-reproduce-v1', status: 'succeeded', provider_name: 'modal', latest_run_status: 'succeeded', latest_run_failure_class: '', updated_at: new Date().toISOString() },
        ],
      },
    };
    const { ExperimentsPage } = await import('./index');
    renderWithQuery(<ExperimentsPage />);
    await waitFor(() => expect(screen.getByText(/moe-scaling-reproduce-v1/)).toBeDefined());
  });
});

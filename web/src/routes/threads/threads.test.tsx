import { vi, describe, it, expect, afterEach, beforeEach } from 'vitest';
import { screen, cleanup, waitFor } from '@testing-library/react';

import { renderWithQuery } from '@/test/route-harness';
import { ApiError } from '@/lib/api-client';

const { apiMockState } = vi.hoisted(() => ({
  apiMockState: { handlers: {} as Record<string, unknown>, error: null as Error | null },
}));

vi.mock('@tanstack/react-router', async () => (await import('@/test/mocks')).routerMock({ useParams: () => ({ threadId: 't1' }) }));
vi.mock('@/lib/live-updates', async () => (await import('@/test/mocks')).liveUpdatesMock());
vi.mock('@/lib/api-client', async () => (await import('@/test/mocks')).apiClientMock(apiMockState));

beforeEach(() => { apiMockState.handlers = {}; apiMockState.error = null; });
afterEach(cleanup);

describe('ThreadOverviewPage', () => {
  it('renders the shell on empty payload', async () => {
    const { ThreadOverviewPage } = await import('./index');
    renderWithQuery(<ThreadOverviewPage />);
    await waitFor(() => expect(document.body.textContent?.length ?? 0).toBeGreaterThan(0));
  });

  it('does not crash on 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { ThreadOverviewPage } = await import('./index');
    renderWithQuery(<ThreadOverviewPage />);
  });

  it('renders thread details on happy path', async () => {
    apiMockState.handlers = {
      '/api/v1/threads/t1': {
        thread: {
          thread: {
            id: 't1', slug: 'moe-scaling', title: 'MoE Scaling Laws',
            goal: 'Reproduce Chinchilla', status: 'active', priority: 80, domain: 'ai_ml',
            metadata: {}, created_at: new Date().toISOString(), updated_at: new Date().toISOString(),
          },
          program_revision_count: 0,
        },
      },
    };
    const { ThreadOverviewPage } = await import('./index');
    renderWithQuery(<ThreadOverviewPage />);
    await waitFor(() => expect(screen.getByText(/MoE Scaling/i)).toBeDefined());
  });
});

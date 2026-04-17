import { vi, describe, it, expect, afterEach, beforeEach } from 'vitest';
import { cleanup, waitFor } from '@testing-library/react';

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

describe('TasteAnalyticsPage', () => {
  it('renders the shell on empty payload', async () => {
    const { TasteAnalyticsPage } = await import('./index');
    renderWithQuery(<TasteAnalyticsPage />);
    await waitFor(() => expect(document.body.textContent?.length ?? 0).toBeGreaterThan(0));
  });

  it('does not crash on 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { TasteAnalyticsPage } = await import('./index');
    renderWithQuery(<TasteAnalyticsPage />);
  });

  it('renders diagnostics on happy path', async () => {
    apiMockState.handlers = {
      '/api/v1/taste/diagnostics': { latest_metrics: {} },
      '/api/v1/taste/backtests': { items: [] },
      '/api/v1/taste/internal-consistency': { items: [] },
      '/api/v1/taste/threads': { items: [] },
    };
    const { TasteAnalyticsPage } = await import('./index');
    renderWithQuery(<TasteAnalyticsPage />);
    await waitFor(() => expect(document.body.textContent?.length ?? 0).toBeGreaterThan(0));
  });
});

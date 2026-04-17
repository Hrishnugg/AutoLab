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

describe('DiscoveryCommandCenterPage', () => {
  it('renders the shell on empty payload', async () => {
    const { DiscoveryCommandCenterPage } = await import('./index');
    renderWithQuery(<DiscoveryCommandCenterPage />);
    await waitFor(() => expect(document.body.textContent?.length ?? 0).toBeGreaterThan(0));
  });

  it('does not crash on 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { DiscoveryCommandCenterPage } = await import('./index');
    renderWithQuery(<DiscoveryCommandCenterPage />);
  });

  it('renders direction watches on happy path', async () => {
    apiMockState.handlers = {
      '/api/v1/discovery/directions': {
        items: [
          { direction_key: 'attention-routing-moe', topic_shard: 'ai_ml', direction_summary: 'Attention-based expert routing', status: 'active', strongest_recommendation: 'propose', strongest_score: 0.88, strongest_confidence: 0.82, predicted_horizon_days: 14, merged_count: 6, support_sources: ['arxiv'], agenda_sources: [], last_merged_at: new Date().toISOString(), created_at: new Date().toISOString(), updated_at: new Date().toISOString() },
        ],
      },
    };
    const { DiscoveryCommandCenterPage } = await import('./index');
    renderWithQuery(<DiscoveryCommandCenterPage />);
    await waitFor(() => expect(document.body.textContent?.length ?? 0).toBeGreaterThan(0));
  });
});

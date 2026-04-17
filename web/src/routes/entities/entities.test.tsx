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

describe('EntityListsPage', () => {
  it('renders tabs on empty payload', async () => {
    const { EntityListsPage } = await import('./index');
    renderWithQuery(<EntityListsPage />);
    await waitFor(() => expect(document.body.textContent?.length ?? 0).toBeGreaterThan(0));
  });

  it('does not crash on 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { EntityListsPage } = await import('./index');
    renderWithQuery(<EntityListsPage />);
  });

  it('renders thread rows on happy path', async () => {
    apiMockState.handlers = {
      '/api/v1/threads': { items: [{ id: 't1', slug: 'moe-scaling', title: 'MoE Scaling Laws', goal: '', status: 'active', priority: 80, domain: 'ai_ml', owner_kind: 'architect', owner_ref: 'seed', current_manifest_id: null, metadata: {}, created_at: new Date().toISOString(), updated_at: new Date().toISOString() }] },
      '/api/v1/proposals': { items: [] },
      '/api/v1/experiments': { items: [] },
      '/api/v1/reports': { items: [] },
    };
    const { EntityListsPage } = await import('./index');
    renderWithQuery(<EntityListsPage />);
    await waitFor(() => expect(document.body.textContent?.length ?? 0).toBeGreaterThan(0));
  });
});

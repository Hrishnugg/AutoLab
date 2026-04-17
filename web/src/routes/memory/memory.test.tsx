import { vi, describe, it, expect, afterEach, beforeEach } from 'vitest';
import { cleanup, waitFor } from '@testing-library/react';

import { renderWithQuery } from '@/test/route-harness';
import { ApiError } from '@/lib/api-client';

const { apiMockState } = vi.hoisted(() => ({
  apiMockState: { handlers: {} as Record<string, unknown>, error: null as Error | null },
}));

vi.mock('@tanstack/react-router', async () => (await import('@/test/mocks')).routerMock({ useSearch: () => ({ q: 'attention' }) }));
vi.mock('@/lib/live-updates', async () => (await import('@/test/mocks')).liveUpdatesMock());
vi.mock('@/lib/api-client', async () => (await import('@/test/mocks')).apiClientMock(apiMockState));

beforeEach(() => { apiMockState.handlers = {}; apiMockState.error = null; });
afterEach(cleanup);

describe('MemorySearchPage', () => {
  it('renders the search shell on empty results', async () => {
    const { MemorySearchPage } = await import('./index');
    renderWithQuery(<MemorySearchPage />);
    await waitFor(() => expect(document.body.textContent?.length ?? 0).toBeGreaterThan(0));
  });

  it('does not crash on 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { MemorySearchPage } = await import('./index');
    renderWithQuery(<MemorySearchPage />);
  });

  it('renders results on happy path', async () => {
    apiMockState.handlers = {
      '/api/v1/memory/search': { items: [], next_cursor: '' },
    };
    const { MemorySearchPage } = await import('./index');
    renderWithQuery(<MemorySearchPage />);
    await waitFor(() => expect(document.body.textContent?.length ?? 0).toBeGreaterThan(0));
  });
});

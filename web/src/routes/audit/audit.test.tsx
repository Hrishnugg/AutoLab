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

describe('AuditPage', () => {
  it('renders empty state with zero events', async () => {
    const { AuditPage } = await import('./index');
    renderWithQuery(<AuditPage />);
    await waitFor(() => expect(screen.getByText(/No audit events recorded/i)).toBeDefined());
  });

  it('does not crash on a 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { AuditPage } = await import('./index');
    renderWithQuery(<AuditPage />);
    await waitFor(() => expect(screen.getByText(/Audit/)).toBeDefined());
  });

  it('renders nested payloads as JSON, never as [object Object]', async () => {
    apiMockState.handlers = {
      '/api/v1/audit-events': {
        items: [
          {
            id: 'a1',
            actor_kind: 'human',
            actor_ref: 'operator-ui',
            event_type: 'allocation.override.applied',
            target_kind: 'thread',
            target_id: 't1',
            payload: { effective_allocation: { tier: 'moonshot', budget_cents: 4500 } },
            created_at: new Date().toISOString(),
          },
        ],
        next_cursor: '',
      },
    };
    const { AuditPage } = await import('./index');
    const { container } = renderWithQuery(<AuditPage />);
    await waitFor(() => expect(screen.getByText(/allocation\.override\.applied/)).toBeDefined());
    expect(container.textContent?.includes('[object Object]')).toBe(false);
  });
});

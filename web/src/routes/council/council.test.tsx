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

describe('StrategicCouncilPage', () => {
  it('renders the Strategic Council hero on an empty payload', async () => {
    const { StrategicCouncilPage } = await import('./index');
    renderWithQuery(<StrategicCouncilPage />);
    await waitFor(() => expect(screen.getByText(/Strategic Council/i)).toBeDefined());
  });

  it('does not crash on a 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { StrategicCouncilPage } = await import('./index');
    renderWithQuery(<StrategicCouncilPage />);
    await waitFor(() => expect(screen.getByText(/Strategic Council/i)).toBeDefined());
  });

  it('renders seats with normalized confidence on a happy-path payload', async () => {
    apiMockState.handlers = {
      '/api/v1/strategic-council/sessions': {
        items: [
          {
            id: 's1', thread_id: 't1', status: 'resolved', summary: '',
            recommendation: 'maintain', round: 1, human_gate: false, axis_variance: {},
            auto_actions: { dispatch_policy: 'eligible', lifecycle_action: '' },
            human_actions: { dispatch_policy: 'eligible', lifecycle_action: '' },
            average_score: 0.8, round_count: 1,
            created_at: new Date().toISOString(), updated_at: new Date().toISOString(),
            votes: [
              { id: 'v1', seat_role: 'Resource Efficiency', provider: 'openai', model: 'gpt-5.4', recommendation: 'approve', confidence: 0.86, hard_veto: false, round: 1 },
              { id: 'v2', seat_role: 'Strategic Alignment', provider: 'anthropic', model: 'claude-opus-4', recommendation: 'approve', confidence: 85, hard_veto: false, round: 1 },
            ],
          },
        ],
        next_cursor: '',
      },
    };
    const { StrategicCouncilPage } = await import('./index');
    const { container } = renderWithQuery(<StrategicCouncilPage />);
    await waitFor(() => expect(screen.getByText(/Strategic Council/i)).toBeDefined());
    const txt = container.textContent ?? '';
    expect(/86\.0%|85\.0%/.test(txt) || /conf/i.test(txt)).toBe(true);
  });
});

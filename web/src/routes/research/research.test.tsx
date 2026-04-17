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

describe('ResearchPage', () => {
  it('renders the empty state on no items', async () => {
    const { ResearchPage } = await import('./index');
    const { container } = renderWithQuery(<ResearchPage />);
    await waitFor(() => expect(container.textContent?.includes('arXiv') || container.textContent?.includes('research')).toBe(true));
  });

  it('does not crash on a 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { ResearchPage } = await import('./index');
    renderWithQuery(<ResearchPage />);
  });

  it('renders the 4-metric scout scores side panel per item', async () => {
    apiMockState.handlers = {
      '/api/v1/research-items': {
        items: [
          {
            id: 'r1', kind: 'paper', source: 'arxiv', title: 'Scaling Laws for Modern MoE',
            status: 'triaged', domain: 'ai_ml', scout_key: 'merged__all',
            scout_recommendation: 'propose',
            scout_relevance: 88, scout_novelty: 72, scout_urgency: 65, scout_confidence: 88,
            taste_version: 'scout-v2', taste_score: 88, taste_confidence: 88,
            has_pdf_artifact: false, has_full_text: false,
            published_at: new Date().toISOString(),
            created_at: new Date().toISOString(),
          },
        ],
      },
    };
    const { ResearchPage } = await import('./index');
    renderWithQuery(<ResearchPage />);
    await waitFor(() => expect(screen.getByText(/Scaling Laws for Modern MoE/)).toBeDefined());
    await waitFor(() => expect(screen.getByText(/relevance/i)).toBeDefined());
    await waitFor(() => expect(screen.getByText(/novelty/i)).toBeDefined());
  });
});

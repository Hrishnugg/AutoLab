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

describe('LLMObservabilityPage', () => {
  it('renders the observability shell on empty payload', async () => {
    const { LLMObservabilityPage } = await import('./index');
    renderWithQuery(<LLMObservabilityPage />);
    await waitFor(() => expect(screen.getByText(/LLM Observability/i)).toBeDefined());
  });

  it('does not crash on a 5xx', async () => {
    apiMockState.error = new ApiError(500, 'internal_error', 'boom');
    const { LLMObservabilityPage } = await import('./index');
    renderWithQuery(<LLMObservabilityPage />);
    await waitFor(() => expect(screen.getByText(/LLM Observability/i)).toBeDefined());
  });

  it('renders runs from a happy-path payload', async () => {
    apiMockState.handlers = {
      '/api/v1/llm-runs': {
        items: [
          { id: '1', workflow_run_id: null, prompt_version_id: 'pv1', model_provider: 'openai', model_name: 'gpt-5.4', input_tokens: 100, output_tokens: 50, latency_ms: 300, prompt_role: 'scout', status: 'succeeded', created_at: new Date().toISOString() },
        ],
        next_cursor: '',
      },
      '/api/v1/prompt-versions': { items: [] },
    };
    const { LLMObservabilityPage } = await import('./index');
    renderWithQuery(<LLMObservabilityPage />);
    await waitFor(() => expect(screen.getByText(/gpt-5\.4/i)).toBeDefined());
  });
});

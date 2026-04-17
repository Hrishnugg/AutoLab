import { vi, describe, it, expect, afterEach, beforeEach } from 'vitest';
import { screen, cleanup, waitFor } from '@testing-library/react';

import { makeRouterMock, renderWithQuery } from '@/test/route-harness';
import { ApiError } from '@/lib/api-client';

const apiMockState: { handlers: Record<string, unknown>; error: ApiError | null } = {
  handlers: {},
  error: null,
};

vi.mock('@tanstack/react-router', () => makeRouterMock());

vi.mock('@/lib/live-updates', () => ({
  useLiveSubscription: () => ({ status: 'offline', lastUpdateAt: null, isVisible: true, isLive: false }),
  useLiveStatus: () => ({ status: 'offline', lastUpdateAt: null, isVisible: true }),
  useLiveUpdates: () => ({ status: 'offline', lastUpdateAt: null, isVisible: true, register: () => undefined, unregister: () => undefined, invalidateQueryKeys: () => undefined }),
  LiveUpdatesProvider: ({ children }: { children: React.ReactNode }) => children,
}));

vi.mock('@/lib/api-client', async () => {
  const actual = await vi.importActual<typeof import('@/lib/api-client')>('@/lib/api-client');
  const dispatch = async (endpoint: string) => {
    if (apiMockState.error) throw apiMockState.error;
    const key = Object.keys(apiMockState.handlers).find((prefix) => endpoint.startsWith(prefix));
    return key ? apiMockState.handlers[key] : { items: [] };
  };
  return { ...actual, fetchApi: vi.fn(dispatch), fetchApiParsed: vi.fn(dispatch), postApi: vi.fn(dispatch), putApi: vi.fn(dispatch), deleteApi: vi.fn(dispatch) };
});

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

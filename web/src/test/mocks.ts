// Shared factories for vi.mock in route tests. Each factory returns the
// module shape `vi.mock` expects; use them like:
//
//   const apiMockState = { handlers: {}, error: null };
//   vi.mock('@tanstack/react-router', async () => (await import('@/test/mocks')).routerMock());
//   vi.mock('@/lib/live-updates',     async () => (await import('@/test/mocks')).liveUpdatesMock());
//   vi.mock('@/lib/api-client',       async () => (await import('@/test/mocks')).apiClientMock(apiMockState));
//
// Each test file owns its own apiMockState so tests can mutate handlers /
// error between cases without bleed-through. The router mock can be
// customized with `overrides` (e.g. pass a useParams stub for detail pages).

import { vi } from 'vitest';
import { createElement, type ReactNode } from 'react';

export interface ApiMockState {
  handlers: Record<string, unknown>;
  error: Error | null;
}

export function routerMock(overrides: Record<string, unknown> = {}) {
  return {
    Link: ({ children, to, ...rest }: { children: ReactNode; to?: string; [k: string]: unknown }) =>
      createElement('a', { href: typeof to === 'string' ? to : '#', ...rest }, children),
    useParams: () => ({}),
    useSearch: () => ({}),
    useNavigate: () => () => undefined,
    useRouterState: () => ({ location: { pathname: '/' } }),
    ...overrides,
  };
}

export function liveUpdatesMock() {
  return {
    useLiveSubscription: () => ({ status: 'offline', lastUpdateAt: null, isVisible: true, isLive: false }),
    useLiveStatus: () => ({ status: 'offline', lastUpdateAt: null, isVisible: true }),
    useLiveUpdates: () => ({
      status: 'offline',
      lastUpdateAt: null,
      isVisible: true,
      register: () => undefined,
      unregister: () => undefined,
      invalidateQueryKeys: () => undefined,
    }),
    LiveUpdatesProvider: ({ children }: { children: ReactNode }) => children,
  };
}

export async function apiClientMock(state: ApiMockState) {
  const actual = await vi.importActual<typeof import('@/lib/api-client')>('@/lib/api-client');
  const dispatch = async (endpoint: string) => {
    if (state.error) throw state.error;
    const key = Object.keys(state.handlers).find((prefix) => endpoint.startsWith(prefix));
    return key ? state.handlers[key] : { items: [] };
  };
  return {
    ...actual,
    fetchApi: vi.fn(dispatch),
    fetchApiParsed: vi.fn(dispatch),
    postApi: vi.fn(dispatch),
    putApi: vi.fn(dispatch),
    deleteApi: vi.fn(dispatch),
  };
}

import { type FC, type ReactNode } from 'react';
import { vi } from 'vitest';
import { render } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { ApiError } from '@/lib/api-client';

// Router hook mocks used by route components. Each test file opts in by
// calling vi.mock('@tanstack/react-router', () => makeRouterMock(...)) at
// module top — we can't invoke vi.mock from a helper because vi.mock is
// hoisted statically. The factory below returns a consistent stub shape.
export function makeRouterMock(overrides: Record<string, unknown> = {}) {
  return {
    Link: ({ children, to, ...rest }: { children: ReactNode; to?: string; [k: string]: unknown }) => (
      <a href={typeof to === 'string' ? to : '#'} {...rest}>
        {children}
      </a>
    ),
    useParams: () => ({}),
    useSearch: () => ({}),
    useNavigate: () => () => undefined,
    useRouterState: () => ({ location: { pathname: '/' } }),
    ...overrides,
  };
}

/**
 * Mock the api-client module. Use in the test file:
 *
 *   vi.mock('@/lib/api-client', async () => makeApiClientMock({ ... }));
 *
 * Returns an object keyed by URL prefix; the mock dispatches each fetchApi
 * call to the matching handler. Pass { __error: new ApiError(...) } to make
 * every call throw.
 */
export interface ApiMockHandlers {
  // Map: URL prefix -> response payload (or (params) => payload).
  [prefix: string]: unknown | ((params?: Record<string, unknown>) => unknown);
}

export interface ApiMockOptions {
  handlers?: ApiMockHandlers;
  error?: ApiError;
}

export async function makeApiClientMock(opts: ApiMockOptions = {}) {
  const actual = await vi.importActual<typeof import('@/lib/api-client')>('@/lib/api-client');
  const dispatch = async (endpoint: string, params?: Record<string, unknown>) => {
    if (opts.error) throw opts.error;
    const handlers = opts.handlers ?? {};
    const matchedKey = Object.keys(handlers).find((prefix) => endpoint.startsWith(prefix));
    if (matchedKey == null) {
      return { items: [] };
    }
    const resolver = handlers[matchedKey];
    return typeof resolver === 'function'
      ? (resolver as (p?: Record<string, unknown>) => unknown)(params)
      : resolver;
  };
  return {
    ...actual,
    fetchApi: vi.fn(dispatch),
    fetchApiParsed: vi.fn(async (endpoint: string, params: Record<string, unknown> | undefined) => dispatch(endpoint, params)),
    postApi: vi.fn(dispatch),
    putApi: vi.fn(dispatch),
    deleteApi: vi.fn(dispatch),
  };
}

/**
 * Wrap a route component under a fresh QueryClient. Individual tests handle
 * router mocking via vi.mock at the top of their file (see any *.test.tsx
 * next to a route component for the template).
 */
export function renderWithQuery(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: {
      queries: { retry: false, gcTime: 0 },
      mutations: { retry: false },
    },
  });
  return {
    client,
    ...render(<QueryClientProvider client={client}>{ui}</QueryClientProvider>),
  };
}

export function asComponent<T>(Comp: FC<T>): FC<T> {
  return Comp;
}

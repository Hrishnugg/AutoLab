import type { ZodTypeAny, z } from 'zod';

const BASE_URL = import.meta.env.VITE_API_URL ?? '';

// Operator admin token. Loaded from the build env; pass on admin writes so
// the backend token-check middleware accepts the request. Dev: usually
// populated via VITE_OPERATOR_TOKEN in web/.env.local (git-ignored).
const OPERATOR_TOKEN: string = import.meta.env.VITE_OPERATOR_TOKEN ?? '';

function isAdminEndpoint(endpoint: string): boolean {
  return (
    endpoint.startsWith('/api/v1/admin/') ||
    /^\/api\/v1\/experiments\/[^/]+\/(cancel|pause|rerun)$/.test(endpoint)
  );
}

// Dev-only once-per-session guards surface likely misconfigurations — easier
// to diagnose than a silent 401 from the backend.
let warnedMissingToken = false;
let warned401FromAdmin = false;
function warnIfTokenMissing(): void {
  if (!import.meta.env.DEV || warnedMissingToken || OPERATOR_TOKEN) return;
  warnedMissingToken = true;
  console.warn(
    '[api-client] VITE_OPERATOR_TOKEN is unset. Admin writes will 401 from ' +
      'the backend. Copy OPERATOR_ADMIN_TOKEN from .env into web/.env.local as ' +
      'VITE_OPERATOR_TOKEN=... and restart the dev server.',
  );
}
function warnIf401AdminMismatch(endpoint: string): void {
  if (!import.meta.env.DEV || warned401FromAdmin || !isAdminEndpoint(endpoint)) return;
  warned401FromAdmin = true;
  console.warn(
    `[api-client] 401 on ${endpoint}: the frontend VITE_OPERATOR_TOKEN ` +
      'likely does not match the backend OPERATOR_ADMIN_TOKEN. Confirm both ' +
      'files have the same value and restart both servers.',
  );
}

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message?: string) {
    super(message ?? code);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }
}

async function requestApi<T>(
  endpoint: string,
  {
    method = 'GET',
    params,
    body,
  }: {
    method?: 'GET' | 'POST' | 'PUT' | 'DELETE';
    params?: Record<string, string | number | boolean | undefined | null>;
    body?: unknown;
  } = {},
): Promise<T> {
  const url = new URL(`${BASE_URL}${endpoint}`, window.location.origin);

  if (params) {
    for (const [key, value] of Object.entries(params)) {
      if (value !== undefined && value !== null && value !== '') {
        url.searchParams.set(key, String(value));
      }
    }
  }

  const headers: Record<string, string> = {};
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  // Send the admin token on every request to /admin/* (not just writes).
  // GET /admin/tokens is auth-gated; the diagnostic GETs (/admin/live-stats,
  // /admin/metrics) ignore the header, so a universal send is harmless.
  if (isAdminEndpoint(endpoint)) {
    if (OPERATOR_TOKEN) {
      headers['X-Operator-Token'] = OPERATOR_TOKEN;
    } else if (method !== 'GET') {
      warnIfTokenMissing();
    }
  }

  const response = await fetch(url.toString(), {
    method,
    headers: Object.keys(headers).length > 0 ? headers : undefined,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });

  if (!response.ok) {
    if (response.status === 401) {
      warnIf401AdminMismatch(endpoint);
    }
    const body = await response.json().catch(() => ({} as Record<string, unknown>));
    const code = typeof body.code === 'string'
      ? body.code
      : typeof body.error === 'string'
        ? body.error
        : `http_${response.status}`;
    const message = typeof body.message === 'string'
      ? body.message
      : typeof body.error === 'string'
        ? body.error
        : `Request failed with status ${response.status}`;
    throw new ApiError(response.status, code, message);
  }

  if (response.status === 204) {
    return undefined as T;
  }

  const text = await response.text();
  if (!text) {
    return undefined as T;
  }

  return JSON.parse(text) as T;
}

export async function fetchApi<T>(
  endpoint: string,
  params?: Record<string, string | number | boolean | undefined | null>,
): Promise<T> {
  return requestApi<T>(endpoint, { params });
}

export async function postApi<T>(endpoint: string, body?: unknown): Promise<T> {
  return requestApi<T>(endpoint, { method: 'POST', body });
}

export async function putApi<T>(endpoint: string, body?: unknown): Promise<T> {
  return requestApi<T>(endpoint, { method: 'PUT', body });
}

export async function deleteApi<T>(endpoint: string): Promise<T> {
  return requestApi<T>(endpoint, { method: 'DELETE' });
}

/**
 * Fetch and validate a response against a zod schema. Throws ApiError with
 * code `contract_violation` if the response shape doesn't match. Use this at
 * the API boundary for pages that previously hand-parsed nested JSON with
 * defensive helpers (asRecord / readString / readNumber).
 */
export async function fetchApiParsed<S extends ZodTypeAny>(
  endpoint: string,
  params: Record<string, string | number | boolean | undefined | null> | undefined,
  schema: S,
): Promise<z.infer<S>> {
  const raw = await requestApi<unknown>(endpoint, { params });
  const parsed = schema.safeParse(raw);
  if (!parsed.success) {
    throw new ApiError(
      400,
      'contract_violation',
      `Server response did not match the expected shape for ${endpoint}: ${parsed.error.message}`,
    );
  }
  return parsed.data;
}

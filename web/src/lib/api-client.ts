const BASE_URL = import.meta.env.VITE_API_URL ?? '';

export class ApiError extends Error {
  status: number;

  constructor(status: number, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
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

  const response = await fetch(url.toString(), {
    method,
    headers: body !== undefined ? { 'Content-Type': 'application/json' } : undefined,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });

  if (!response.ok) {
    const body = await response.json().catch(() => ({}));
    throw new ApiError(
      response.status,
      body.error ?? `Request failed with status ${response.status}`,
    );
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

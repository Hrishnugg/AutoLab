import { postApi, ApiError } from './api-client';

interface ClientErrorPayload {
  type: 'client_error';
  route: string;
  error: { name: string; message: string; stack?: string };
  user_agent: string;
  at: string;
  component_stack?: string;
}

// Rate-limit: no more than one error post per second per session to prevent
// a rendering loop from DoS-ing the backend. The limit is intentionally
// coarse — we're recording operator errors, not high-frequency events.
let lastPostAt = 0;
const MIN_INTERVAL_MS = 1000;

export function reportClientError(error: Error, meta?: { componentStack?: string }): void {
  const now = Date.now();
  if (now - lastPostAt < MIN_INTERVAL_MS) {
    return;
  }
  lastPostAt = now;

  const payload: ClientErrorPayload = {
    type: 'client_error',
    route: typeof window === 'undefined' ? '' : window.location.pathname,
    error: {
      name: error.name,
      message: error.message,
      stack: error.stack,
    },
    user_agent: typeof navigator === 'undefined' ? '' : navigator.userAgent,
    at: new Date().toISOString(),
    component_stack: meta?.componentStack,
  };

  // Dev: also log to console so we don't lose visibility during local dev.
  if (import.meta.env.DEV) {
    console.error('[telemetry.reportClientError]', payload);
  }

  // Fire-and-forget. Never let telemetry failure surface to the UI.
  postApi('/api/v1/client-errors', payload).catch((err: unknown) => {
    if (import.meta.env.DEV) {
      if (err instanceof ApiError) {
        console.warn('[telemetry] backend rejected error report', err.code, err.message);
      } else {
        console.warn('[telemetry] failed to deliver error report', err);
      }
    }
  });
}

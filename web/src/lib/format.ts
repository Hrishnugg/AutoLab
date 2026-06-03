export function formatDuration(startedAt: string | null | undefined, finishedAt: string | null | undefined): string {
  if (!startedAt) return '—';

  const start = new Date(startedAt).getTime();
  const end = finishedAt ? new Date(finishedAt).getTime() : Date.now();
  const diffMs = Math.max(0, end - start);

  return formatMs(diffMs);
}

export function formatMs(ms: number): string {
  const seconds = Math.floor(ms / 1000);

  if (seconds < 60) return `${seconds}s`;

  const minutes = Math.floor(seconds / 60);
  const remainingSeconds = seconds % 60;

  if (minutes < 60) {
    return remainingSeconds > 0 ? `${minutes}m ${remainingSeconds}s` : `${minutes}m`;
  }

  const hours = Math.floor(minutes / 60);
  const remainingMinutes = minutes % 60;
  return remainingMinutes > 0 ? `${hours}h ${remainingMinutes}m` : `${hours}h`;
}

export function formatRelativeTime(timestamp: string): string {
  const now = Date.now();
  const then = new Date(timestamp).getTime();
  const diffMs = now - then;

  if (diffMs < 0) return 'just now';

  const seconds = Math.floor(diffMs / 1000);
  if (seconds < 60) return `${seconds}s ago`;

  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m ago`;

  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h ago`;

  const days = Math.floor(hours / 24);
  return `${days}d ago`;
}

export function truncateId(id: string, len = 8): string {
  return id.length > len ? id.slice(0, len) : id;
}

export function truncate(value: string, max: number): string {
  return value.length > max ? `${value.slice(0, max - 1)}…` : value;
}

export function formatConfidence(value: number): string {
  if (!Number.isFinite(value)) return '—';
  const pct = value <= 1 ? value * 100 : value;
  return `${pct.toFixed(1)}%`;
}

const FAILURE_CLASS_LABELS: Record<string, string> = {
  provider_run_expired: 'Provider run expired',
  engineer_iteration_cap: 'Engineer hit iteration cap',
  engineer_budget_exceeded: 'Engineer budget exceeded',
  engineer_timeout: 'Engineer session timed out',
  engineer_disk_exhausted: 'Workspace disk quota exceeded',
  critic_block: 'Critic blocked experiment',
  architect_escalation: 'Architect revision requested',
  operator_cancelled: 'Operator cancelled',
  engineer_session: 'Engineer session failed',
};

export function formatFailureClass(value: string | null | undefined): string {
  const key = String(value ?? '').trim();
  if (!key) return '—';
  const mapped = FAILURE_CLASS_LABELS[key];
  if (mapped) return mapped;
  return key
    .replace(/_/g, ' ')
    .replace(/\b\w/g, (char) => char.toUpperCase());
}

const API_ERROR_MESSAGES: Record<string, string> = {
  internal_error: "The server couldn't complete the request — check the job detail logs.",
  not_implemented: "This action isn't wired up yet.",
  database_not_configured: 'Database is not configured on the server.',
  provider_unavailable: 'The compute provider is unavailable. Try again shortly.',
  contract_violation: 'The server returned an unexpected response shape.',
  invalid_json: 'The request payload was malformed.',
  not_found: 'Resource not found.',
  missing_query: 'A required parameter was missing.',
  missing_llm_run_id: 'Missing LLM run identifier.',
};

export function formatApiError(error: unknown, fallback = 'Action failed'): string {
  if (!error) return fallback;
  if (typeof error === 'object' && 'code' in error && 'message' in error) {
    const code = String((error as { code: unknown }).code);
    const message = String((error as { message: unknown }).message);
    const mapped = API_ERROR_MESSAGES[code];
    if (mapped) return mapped;
    if (message && message !== code) return message;
    return code || fallback;
  }
  if (error instanceof Error && error.message) return error.message;
  return fallback;
}

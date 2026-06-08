import type { CriticReview } from '@/lib/schemas/engineer';

export function labelize(value: string | null | undefined): string {
  if (!value) return 'not set';
  return value.replace(/_/g, ' ');
}

export function formatCents(cents: number): string {
  return `$${(cents / 100).toFixed(2)}`;
}

export function formatInteger(value: number): string {
  return new Intl.NumberFormat('en-US').format(value);
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KiB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MiB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(1)} GiB`;
}

export function truncateMiddle(value: string, maxLength: number): string {
  if (value.length <= maxLength) return value;
  const keep = Math.max(4, Math.floor((maxLength - 1) / 2));
  return `${value.slice(0, keep)}...${value.slice(-keep)}`;
}

export function formatShortDate(timestamp: string | null | undefined): string {
  if (!timestamp) return 'not set';
  const date = new Date(timestamp);
  if (Number.isNaN(date.getTime())) return timestamp;
  return date.toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function readFeedbackSummary(review: CriticReview | undefined): string {
  if (!review) return '';
  return readString(review.feedback, 'summary') ||
    readString(review.feedback, 'feedback') ||
    readString(review.feedback, 'rationale');
}

export function readFeedbackSteps(review: CriticReview | undefined): string[] {
  if (!review) return [];
  return readStringArray(review.feedback, 'next_steps')
    .concat(readStringArray(review.feedback, 'suggested_next_steps'))
    .slice(0, 4);
}

export function statusPillClass(status: string | null | undefined): string {
  switch (status) {
    case 'running':
    case 'completed':
    case 'ready_for_review':
    case 'reviewed':
    case 'launch_full':
    case 'conclusive':
      return 'border-forest/35 bg-forest/15 text-forest';
    case 'blocked':
    case 'killed':
    case 'block':
    case 'error':
      return 'border-coral/35 bg-coral/15 text-coral';
    case 'budget_exceeded':
    case 'timeout':
    case 'revise':
    case 'escalate_to_architect':
      return 'border-amber/40 bg-amber/20 text-text-primary';
    default:
      return 'border-white/35 bg-white/35 text-text-secondary';
  }
}

function readString(record: Record<string, unknown>, key: string): string {
  const value = record[key];
  return typeof value === 'string' ? value : '';
}

function readStringArray(record: Record<string, unknown>, key: string): string[] {
  const value = record[key];
  if (!Array.isArray(value)) return [];
  return value.filter((item): item is string => typeof item === 'string' && item.trim().length > 0);
}

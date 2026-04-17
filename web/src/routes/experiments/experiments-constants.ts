export const STATUS_OPTIONS = [
  { value: '', label: 'All' },
  { value: 'pending', label: 'Pending' },
  { value: 'running', label: 'Running' },
  { value: 'succeeded', label: 'Succeeded' },
  { value: 'failed', label: 'Failed' },
  { value: 'cancelled', label: 'Cancelled' },
  { value: 'paused', label: 'Paused' },
];

const RUN_STATUS_COLORS: Record<string, string> = {
  succeeded: 'bg-forest/15 text-forest border-forest/30',
  running: 'bg-amber/15 text-amber border-amber/30',
  queued: 'bg-white/30 text-text-muted border-white/40',
  pending: 'bg-white/30 text-text-muted border-white/40',
  failed: 'bg-coral/15 text-coral border-coral/30',
  cancelled: 'bg-text-muted/15 text-text-muted border-text-muted/30',
};

export function getRunCircleClass(status: string): string {
  return RUN_STATUS_COLORS[status] ?? 'bg-white/30 text-text-muted border-white/40';
}

export const STATUS_BG: Record<string, string> = {
  pending: 'bg-amber/10 text-amber',
  running: 'bg-forest/10 text-forest',
  succeeded: 'bg-forest/10 text-forest',
  failed: 'bg-coral/10 text-coral',
  cancelled: 'bg-text-muted/10 text-text-muted',
  paused: 'bg-amber/10 text-amber',
};

export function formatCents(cents: number): string {
  return `$${(cents / 100).toFixed(2)}`;
}

import { useLiveStatus } from '@/lib/live-updates';

function formatLastUpdate(ts: number | null): string {
  if (!ts) return 'awaiting';
  const deltaMs = Date.now() - ts;
  if (deltaMs < 5_000) return 'just now';
  if (deltaMs < 60_000) return `${Math.max(1, Math.round(deltaMs / 1_000))}s ago`;
  return `${Math.max(1, Math.round(deltaMs / 60_000))}m ago`;
}

function badgeTone(status: 'live' | 'reconnecting' | 'offline') {
  switch (status) {
    case 'live':
      return 'border-forest/20 bg-forest/10 text-forest';
    case 'reconnecting':
      return 'border-amber/30 bg-amber/12 text-amber';
    default:
      return 'border-coral/25 bg-coral/10 text-coral';
  }
}

function statusLabel(status: 'live' | 'reconnecting' | 'offline') {
  switch (status) {
    case 'live':
      return 'Live';
    case 'reconnecting':
      return 'Reconnecting';
    default:
      return 'Offline';
  }
}

export function LiveBadge({ compact = false }: { compact?: boolean }) {
  const { status, lastUpdateAt } = useLiveStatus();

  if (compact) {
    return (
      <span className={`inline-flex items-center rounded-full border px-3 py-[6px] font-body text-[11px] font-medium tracking-[0.04em] ${badgeTone(status)}`}>
        {statusLabel(status)}
      </span>
    );
  }

  return (
    <span className={`inline-flex items-center gap-2 rounded-full border px-3.5 py-[7px] font-body text-[11px] font-medium tracking-[0.04em] ${badgeTone(status)}`}>
      <span>{statusLabel(status)}</span>
      <span className="text-current/70">Updated {formatLastUpdate(lastUpdateAt)}</span>
    </span>
  );
}

import type { JobStatus } from '@/types/jobs';

const STATUS_COLORS: Record<JobStatus, string> = {
  succeeded: 'bg-forest',
  running: 'bg-amber status-pulse',
  queued: 'bg-amber',
  failed: 'bg-coral',
  cancelled: 'bg-text-muted',
};

export function StatusDot({ status }: { status: JobStatus }) {
  return (
    <span
      className={`inline-block h-2 w-2 rounded-full ${STATUS_COLORS[status] ?? 'bg-text-muted'}`}
      title={status}
    />
  );
}

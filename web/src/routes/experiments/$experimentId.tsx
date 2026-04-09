import { Link, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { truncateId } from '@/lib/format';
import { getRunCircleClass, STATUS_BG, formatCents } from './experiments-constants';
import type { ExperimentDetail } from '@/types/experiments';

function formatRunTime(ts: string | null | undefined): string {
  if (!ts) return 'pending';
  const d = new Date(ts);
  const month = d.toLocaleString('en-US', { month: 'short' });
  const day = d.getDate();
  const time = d.toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit', hour12: false });
  return `${month} ${day} ${time}`;
}

export function ExperimentDetailPage() {
  const { experimentId } = useParams({ from: '/experiments/$experimentId' });

  const { data, isLoading, isError } = useQuery({
    queryKey: ['experiments', 'detail', experimentId],
    queryFn: () =>
      fetchApi<{ experiment: ExperimentDetail }>(`/api/v1/experiments/${experimentId}`),
    refetchInterval: (query) => {
      const status = query.state.data?.experiment.status;
      return status === 'running' || status === 'pending' ? 5000 : false;
    },
  });

  if (isLoading) {
    return <div className="py-24 text-center"><p className="font-body text-sm text-text-muted">Loading experiment...</p></div>;
  }

  if (isError || !data) {
    return (
      <div className="py-24 text-center">
        <p className="font-body text-sm text-coral">Failed to load experiment</p>
        <Link to="/experiments" className="font-body text-xs text-text-secondary underline mt-2 inline-block">Back to experiments</Link>
      </div>
    );
  }

  const exp = data.experiment;
  const totalCostCents = exp.runs.reduce((sum, r) => sum + r.cost_cents, 0);
  const latestRun = exp.runs.length > 0 ? exp.runs[exp.runs.length - 1] : null;
  const metrics = latestRun?.metrics && typeof latestRun.metrics === 'object' ? latestRun.metrics : null;

  return (
    <div className="pb-12">
      {/* ── Header ── */}
      <div className="mb-8">
        <div className="flex items-center gap-3 mb-3">
          <span className={`glass-pill text-xs font-medium ${STATUS_BG[exp.status] ?? 'bg-white/40 text-text-secondary'}`}>
            {exp.status.charAt(0).toUpperCase() + exp.status.slice(1)}
          </span>
          <span className="font-data text-xs text-text-muted">EXP-{truncateId(exp.id)}</span>
        </div>

        <h1 className="font-editorial text-[42px] font-light leading-tight text-text-primary mb-3">
          {exp.name}
        </h1>

        {exp.objective && (
          <p className="font-body text-sm text-text-secondary leading-relaxed max-w-[720px] mb-4">
            {exp.objective}
          </p>
        )}

        <div className="flex items-center gap-6 flex-wrap">
          <MetaPair label="Proposal" value={`PRO-${truncateId(exp.proposal_id)}`} />
          {exp.thread_id && <MetaPair label="Thread" value={truncateId(exp.thread_id)} />}
          {exp.runs.length > 0 && <MetaPair label="Provider" value={exp.runs[0].provider_name} bold />}
          <MetaPair label="Budget" value={`${formatCents(totalCostCents)} / ${formatCents(exp.budget_cents)}`} />
        </div>
      </div>

      {/* ── Execution Runs ── */}
      <div className="glass-panel p-6 mb-6">
        <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-6">
          Execution Runs
        </h2>
        {exp.runs.length === 0 ? (
          <p className="font-body text-sm text-text-muted py-4">No runs yet</p>
        ) : (
          <div className="flex items-start justify-between px-4">
            {exp.runs.map((run, i) => (
              <div key={run.id} className="flex items-start flex-1">
                <div className="flex flex-col items-center text-center flex-1">
                  <div className={`w-10 h-10 rounded-full flex items-center justify-center font-editorial text-lg font-light mb-3 border ${getRunCircleClass(run.status)}`}>
                    {i + 1}
                  </div>
                  <span className={`font-body text-sm font-medium mb-1 ${run.status === 'failed' ? 'text-coral' : run.status === 'running' ? 'text-forest' : 'text-text-primary'}`}>
                    {run.status}
                  </span>
                  <span className="font-body text-xs text-text-muted mb-0.5">
                    {run.provider_name}{run.environment_ref ? ` / ${run.environment_ref}` : ''}
                  </span>
                  <span className="font-body text-xs text-text-muted mb-0.5">
                    {formatRunTime(run.started_at)}
                  </span>
                  <span className="font-body text-xs text-text-secondary">
                    {run.failure_summary || (run.status === 'succeeded' ? 'Completed' : run.status === 'running' ? 'In progress' : '')}
                  </span>
                </div>
                {i < exp.runs.length - 1 && (
                  <div className="flex items-center pt-5 px-2 shrink-0">
                    <div className={`w-16 h-px ${run.status === 'succeeded' || run.status === 'failed' ? 'bg-text-muted/30' : 'border-t border-dashed border-text-muted/30'}`} />
                  </div>
                )}
              </div>
            ))}
          </div>
        )}
      </div>

      {/* ── Metrics + Cost + Controls ── */}
      <div className="flex gap-5">
        {/* Metrics */}
        <div className="glass-panel p-6 flex-1 min-w-0">
          <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-4">
            Live Metrics{latestRun ? ` — Run ${exp.runs.length}` : ''}
          </h2>
          {metrics && Object.keys(metrics).length > 0 ? (
            <div className="space-y-0">
              {Object.entries(metrics).map(([key, value]) => (
                <div key={key} className="flex items-baseline justify-between gap-4 py-2.5 border-b border-white/20 last:border-0">
                  <span className="font-body text-sm text-text-secondary">{key}</span>
                  <span className="font-data text-sm font-medium text-text-primary">{String(value)}</span>
                </div>
              ))}
            </div>
          ) : (
            <p className="font-body text-sm text-text-muted py-4">No metrics available</p>
          )}
        </div>

        {/* Right column: Cost + Controls */}
        <div className="w-[380px] shrink-0 flex flex-col gap-5">
          {/* Cost */}
          <div className="glass-panel p-6">
            <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-3">
              Cost
            </h2>
            <div className="flex items-baseline gap-2 mb-1">
              <span className="font-editorial text-[40px] font-light text-text-primary leading-none">
                {formatCents(totalCostCents)}
              </span>
              <span className="font-body text-sm text-text-muted">of {formatCents(exp.budget_cents)}</span>
            </div>
            {exp.runs.length > 0 && (
              <p className="font-body text-xs text-text-muted">
                {exp.runs.length} run{exp.runs.length > 1 ? 's' : ''}
              </p>
            )}
          </div>

          {/* Controls */}
          <div className="glass-panel p-6">
            <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-4">
              Controls
            </h2>
            <div className="flex flex-wrap gap-2">
              <button className="glass-pill font-body text-sm font-medium text-text-primary cursor-pointer hover:bg-white/70 transition-colors">
                Pause
              </button>
              <button className="glass-pill font-body text-sm font-medium text-coral border-coral/30 cursor-pointer hover:bg-coral/10 transition-colors">
                Cancel
              </button>
              <button className="glass-pill font-body text-sm font-medium text-text-primary cursor-pointer hover:bg-white/70 transition-colors">
                Sync
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

function MetaPair({ label, value, bold }: { label: string; value: string; bold?: boolean }) {
  return (
    <div className="flex items-center gap-1.5">
      <span className="font-body text-xs text-text-muted">{label}</span>
      <span className={`font-body text-xs ${bold ? 'text-text-primary font-medium' : 'text-text-secondary'}`}>{value}</span>
    </div>
  );
}

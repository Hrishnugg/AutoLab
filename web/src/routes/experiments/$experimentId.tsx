import { Link, useParams } from '@tanstack/react-router';
import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { fetchApi, fetchApiParsed, postApi } from '@/lib/api-client';
import { LiveBadge } from '@/components/ui/live-badge';
import { EngineerSessionPanel } from '@/components/panels/engineer-session-panel';
import { formatApiError, truncateId } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import { ExperimentDetailSchema } from '@/lib/schemas/experiments';
import { getRunCircleClass, STATUS_BG, formatCents } from './experiments-constants';
import type { ExperimentDetail } from '@/types/experiments';

const ACTIVE_RUN_STATUSES = new Set(['queued', 'pending', 'running']);

function formatRunTime(ts: string | null | undefined): string {
  if (!ts) return 'pending';
  const d = new Date(ts);
  const month = d.toLocaleString('en-US', { month: 'short' });
  const day = d.getDate();
  const time = d.toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit', hour12: false });
  return `${month} ${day} ${time}`;
}

function formatTokenLabel(value: string | null | undefined): string {
  if (!value) return '—';
  return value.replace(/_/g, ' ');
}

function compactExperimentTitle(name: string, fallback?: string): string {
  const source = fallback || name;
  return source
    .replace(/^Experiment:\s*/i, '')
    .replace(/^Reproduce and (extend|stress-test)\s*:?\s*/i, '')
    .trim();
}

function getRunMoment(run: ExperimentDetail['runs'][number]): string {
  return run.started_at ?? run.created_at ?? run.finished_at;
}

function getRunResourceLabel(run: ExperimentDetail['runs'][number]): string {
  if (!run.environment_ref || run.environment_ref === run.provider_name) {
    return run.provider_name;
  }
  return `${run.provider_name} / ${run.environment_ref}`;
}

function formatMetricValue(value: unknown): string {
  if (typeof value === 'number') {
    return Number.isInteger(value) ? `${value}` : value.toFixed(2);
  }
  return String(value);
}

function truncateText(value: string, maxLength: number): string {
  if (value.length <= maxLength) return value;
  return `${value.slice(0, maxLength - 1).trimEnd()}…`;
}

function describeRun(run: ExperimentDetail['runs'][number]): string {
  const launchPhase = run.provider_metadata && typeof run.provider_metadata === 'object'
    ? run.provider_metadata.launch_phase
    : null;

  if (typeof launchPhase === 'string' && launchPhase === 'replaced_before_provider_launch') {
    return 'Queued launch replaced';
  }

  if (run.failure_summary) {
    return truncateText(run.failure_summary, 56);
  }

  const metricPrimary = run.metrics && typeof run.metrics === 'object' ? run.metrics.primary_metric : null;
  if (typeof metricPrimary === 'number') {
    return `Primary metric ${metricPrimary.toFixed(2)}`;
  }

  if (run.status === 'succeeded') return 'Run completed';
  if (run.status === 'running') return 'Metrics streaming';
  if (run.status === 'queued' || run.status === 'pending') return 'Pending launch';
  if (run.status === 'failed') return 'Operator review advised';
  return 'Awaiting update';
}

function hasEstimatedCost(runs: ExperimentDetail['runs']): boolean {
  return runs.some((run) => run.cost_source === 'modal_resource_estimate');
}

export function ExperimentDetailPage() {
  const { experimentId } = useParams({ from: '/experiments/$experimentId' });
  const queryClient = useQueryClient();
  const [pendingAction, setPendingAction] = useState<string | null>(null);
  const [actionFeedback, setActionFeedback] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);

  const { data, isLoading, isError } = useQuery({
    queryKey: ['experiments', 'detail', experimentId],
    queryFn: async () => {
      return fetchApiParsed(`/api/v1/experiments/${experimentId}`, undefined, ExperimentDetailSchema);
    },
  });
  const experiment = data?.experiment;
  useLiveSubscription({
    topics: ['experiments', 'proposals', 'threads', 'artifacts', 'audit'],
    refs: [{ kind: 'experiment', id: experimentId }],
    queryKeys: [
      ['experiments'],
      ['experiments', 'detail', experimentId],
      ['proposals'],
      ['threads'],
      ['artifacts'],
      ['audit'],
    ],
    fallbackIntervalMs: experiment && ACTIVE_RUN_STATUSES.has(experiment.status) ? 5000 : false,
  });

  const exp = experiment;
  const { data: proposalData } = useQuery({
    queryKey: ['proposals', 'detail', exp?.proposal_id, 'experiment-header'],
    queryFn: () => fetchApi<{ proposal: { proposal: { title: string; summary?: string } } }>(`/api/v1/proposals/${exp!.proposal_id}`),
    enabled: Boolean(exp?.proposal_id),
    staleTime: 60_000,
  });
  const { data: threadData } = useQuery({
    queryKey: ['threads', 'detail', exp?.thread_id, 'experiment-header'],
    queryFn: () => fetchApi<{ thread: { thread: { slug: string; title: string } } }>(`/api/v1/threads/${exp!.thread_id}`),
    enabled: Boolean(exp?.thread_id),
    staleTime: 60_000,
  });

  if (isLoading) {
    return <div className="py-24 text-center"><p className="font-body text-sm text-text-muted">Loading experiment...</p></div>;
  }

  if (isError || !exp) {
    return (
      <div className="py-24 text-center">
        <p className="font-body text-sm text-coral">Failed to load experiment</p>
        <Link to="/experiments" className="font-body text-xs text-text-secondary underline mt-2 inline-block">Back to experiments</Link>
      </div>
    );
  }

  const orderedRuns = [...exp.runs].sort((left, right) => (
    new Date(getRunMoment(left)).getTime() - new Date(getRunMoment(right)).getTime()
  ));
  const totalCostCents = orderedRuns.reduce((sum, run) => sum + run.cost_cents, 0);
  const latestRun = orderedRuns.length > 0 ? orderedRuns[orderedRuns.length - 1] : null;
  const metricRun = [...orderedRuns].reverse().find((run) => (
    !!run.metrics && typeof run.metrics === 'object' && Object.keys(run.metrics).length > 0
  )) ?? latestRun;
  const rawMetrics = metricRun?.metrics && typeof metricRun.metrics === 'object' ? metricRun.metrics : null;
  const displayMetrics = [
    ...Object.entries(rawMetrics ?? {}).map(([key, value]) => ({
      label: formatTokenLabel(key),
      value: formatMetricValue(value),
    })),
    {
      label: 'budget used',
      value: `${Math.round((totalCostCents / Math.max(exp.budget_cents, 1)) * 100)}%`,
    },
    {
      label: 'recorded attempts',
      value: `${orderedRuns.length}`,
    },
  ].slice(0, 6);
  const metricRunNumber = metricRun ? orderedRuns.findIndex((run) => run.id === metricRun.id) + 1 : null;
  const hasActiveRun = orderedRuns.some((run) => ACTIVE_RUN_STATUSES.has(run.status));
  const displayTitle = compactExperimentTitle(
    exp.name,
    proposalData?.proposal.proposal.title
      || (exp.spec && typeof exp.spec.title === 'string' ? exp.spec.title : undefined),
  );
  const displayObjective = truncateText(
    proposalData?.proposal.proposal.summary
      || (exp.spec && typeof exp.spec.summary === 'string' ? exp.spec.summary : undefined)
      || exp.objective,
    180,
  );
  const budgetUsedPercent = Math.round((totalCostCents / Math.max(exp.budget_cents, 1)) * 100);
  const costEstimateLabel = hasEstimatedCost(orderedRuns) ? ' · Modal estimate' : '';
  const costCaption = `${orderedRuns.length} recorded attempt${orderedRuns.length === 1 ? '' : 's'} · ${budgetUsedPercent}% of budget consumed${costEstimateLabel}`;
  const proposalLabel = proposalData?.proposal.proposal.title
    ? compactExperimentTitle(proposalData.proposal.proposal.title)
    : `PRO-${truncateId(exp.proposal_id)}`;
  const threadLabel = threadData?.thread.thread.slug
    ? compactThreadSlug(threadData.thread.thread.slug)
    : truncateId(exp.thread_id);

  const invalidateExperimentData = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ['experiments'] }),
      queryClient.invalidateQueries({ queryKey: ['experiments', 'detail', experimentId] }),
      queryClient.invalidateQueries({ queryKey: ['jobs'] }),
      queryClient.invalidateQueries({ queryKey: ['artifacts'] }),
      queryClient.invalidateQueries({ queryKey: ['audit'] }),
    ]);
  };

  const runAction = async (key: string, endpoint: string, successMessage: string, body?: unknown) => {
    setPendingAction(key);
    setActionFeedback(null);
    setActionError(null);

    try {
      await postApi(endpoint, body);
      await invalidateExperimentData();
      setActionFeedback(successMessage);
    } catch (error) {
      setActionError(formatApiError(error, 'Action failed'));
    } finally {
      setPendingAction(null);
    }
  };

  return (
    <div className="pb-12">
      <div className="mb-8">
        <div className="flex items-center gap-3 mb-3">
          <span className={`glass-pill text-xs font-medium ${STATUS_BG[exp.status] ?? 'bg-white/40 text-text-secondary'}`}>
            {exp.status.charAt(0).toUpperCase() + exp.status.slice(1)}
          </span>
          <span className="font-data text-xs text-text-muted">EXP-{truncateId(exp.id)}</span>
          <LiveBadge compact />
        </div>

        <h1 className="font-editorial text-[42px] font-light leading-[1.04] tracking-[-0.02em] text-text-primary mb-3 max-w-[1180px] text-balance">
          {displayTitle}
        </h1>

        {displayObjective && (
          <p className="font-body text-sm text-text-secondary leading-[1.55] max-w-[760px] mb-4">
            {displayObjective}
          </p>
        )}

        <div className="flex items-center gap-6 flex-wrap">
          <MetaLink label="Proposal" to="/proposals/$proposalId" params={{ proposalId: exp.proposal_id }} value={proposalLabel} />
          {exp.thread_id && (
            <MetaLink label="Thread" to="/threads/$threadId" params={{ threadId: exp.thread_id }} value={threadLabel} />
          )}
          {exp.runs.length > 0 && <MetaPair label="Provider" value={exp.runs[0].provider_name} bold />}
          <MetaPair label="Budget" value={`${formatCents(totalCostCents)} / ${formatCents(exp.budget_cents)}`} />
        </div>
      </div>

      <div className="glass-panel p-6 mb-6">
        <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-6">
          Execution Runs
        </h2>
        {exp.runs.length === 0 ? (
          <p className="font-body text-sm text-text-muted py-4">No runs yet</p>
        ) : (
          <div className="flex items-start justify-between gap-4 px-4">
            {orderedRuns.map((run, index) => (
              <div key={run.id} className="flex items-start flex-1">
                <div className="flex flex-col items-center text-center flex-1">
                  <div className={`w-10 h-10 rounded-full flex items-center justify-center font-editorial text-lg font-light mb-3 border ${getRunCircleClass(run.status)}`}>
                    {index + 1}
                  </div>
                  <span className={`font-body text-sm font-medium mb-1 ${run.status === 'failed' ? 'text-coral' : run.status === 'running' ? 'text-forest' : 'text-text-primary'}`}>
                    {run.status}
                  </span>
                  <span className="font-body text-xs text-text-muted mb-0.5">
                    {getRunResourceLabel(run)}
                  </span>
                  <span className="font-body text-xs text-text-muted mb-0.5">
                    {formatRunTime(getRunMoment(run))}
                  </span>
                  {run.cost_source === 'modal_resource_estimate' && (
                    <span className="font-body text-[11px] text-text-muted mb-0.5">
                      estimated cost
                    </span>
                  )}
                  <span className="font-body text-xs leading-[1.45] text-text-secondary max-w-[220px]">
                    {describeRun(run)}
                  </span>
                </div>
                {index < orderedRuns.length - 1 && (
                  <div className="flex items-center pt-5 px-2 shrink-0">
                    <div className={`w-16 h-px ${run.status === 'succeeded' || run.status === 'failed' ? 'bg-text-muted/30' : 'border-t border-dashed border-text-muted/30'}`} />
                  </div>
                )}
              </div>
            ))}
          </div>
        )}
      </div>

      <div className="flex gap-5">
        <div className="glass-panel p-6 flex-1 min-w-0">
          <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-4">
            Live Metrics{metricRunNumber ? ` — Run ${metricRunNumber}` : ''}
          </h2>
          {displayMetrics.length > 0 ? (
            <div className="space-y-0">
              {displayMetrics.map((metric) => (
                <div key={metric.label} className="flex items-baseline justify-between gap-4 py-2.5 border-b border-white/20 last:border-0">
                  <span className="font-body text-sm text-text-secondary capitalize">{metric.label}</span>
                  <span className="font-data text-sm font-medium text-text-primary">{metric.value}</span>
                </div>
              ))}
            </div>
          ) : (
            <p className="font-body text-sm text-text-muted py-4">No metrics available</p>
          )}
        </div>

        <div className="w-[380px] shrink-0 flex flex-col gap-5">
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
            <p className="font-body text-xs text-text-muted">
              {costCaption}
            </p>
          </div>

          <EngineerSessionPanel experimentId={experimentId} />

          <div className="glass-panel p-6">
            <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-4">
              Controls
            </h2>
            {(actionFeedback || actionError) && (
              <p className={`font-body text-sm mb-4 ${actionError ? 'text-coral' : 'text-text-secondary'}`}>
                {actionError ?? actionFeedback}
              </p>
            )}
            <div className="flex flex-wrap gap-2">
              {hasActiveRun ? (
                <>
                  <button
                    type="button"
                    onClick={() => void runAction('pause', `/api/v1/experiments/${experimentId}/pause`, 'Pause request queued.')}
                    disabled={!!pendingAction}
                    className="glass-pill font-body text-sm font-medium text-text-primary cursor-pointer hover:bg-white/70 transition-colors disabled:opacity-50"
                  >
                    {pendingAction === 'pause' ? 'Pausing…' : 'Pause'}
                  </button>
                  <button
                    type="button"
                    onClick={() => void runAction('cancel', `/api/v1/experiments/${experimentId}/cancel`, 'Cancel request queued.')}
                    disabled={!!pendingAction}
                    className="glass-pill font-body text-sm font-medium text-coral border-coral/30 cursor-pointer hover:bg-coral/10 transition-colors disabled:opacity-50"
                  >
                    {pendingAction === 'cancel' ? 'Cancelling…' : 'Cancel'}
                  </button>
                </>
              ) : (
                <button
                  type="button"
                  onClick={() => void runAction('rerun', `/api/v1/experiments/${experimentId}/rerun`, 'Rerun queued.')}
                  disabled={!!pendingAction}
                  className="glass-pill font-body text-sm font-medium text-text-primary cursor-pointer hover:bg-white/70 transition-colors disabled:opacity-50"
                >
                  {pendingAction === 'rerun' ? 'Queueing…' : 'Rerun'}
                </button>
              )}
              <button
                type="button"
                onClick={() => void runAction('sync', '/api/v1/admin/engineer/sync', 'Engineer sync requested.', { limit: 10 })}
                disabled={!!pendingAction}
                className="glass-pill font-body text-sm font-medium text-text-primary cursor-pointer hover:bg-white/70 transition-colors disabled:opacity-50"
              >
                {pendingAction === 'sync' ? 'Syncing…' : 'Sync'}
              </button>
              <Link
                to="/proposals/$proposalId"
                params={{ proposalId: exp.proposal_id }}
                className="glass-pill font-body text-sm font-medium text-text-primary hover:bg-white/70 transition-colors"
              >
                Proposal
              </Link>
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

function MetaLink({
  label,
  value,
  to,
  params,
}: {
  label: string;
  value: string;
  to: '/proposals/$proposalId' | '/threads/$threadId';
  params: { proposalId?: string; threadId?: string };
}) {
  return (
    <div className="flex items-center gap-1.5">
      <span className="font-body text-xs text-text-muted">{label}</span>
      <Link
        to={to}
        params={params}
        className="font-body text-xs text-text-secondary hover:text-text-primary underline-offset-2 hover:underline"
      >
        {value}
      </Link>
    </div>
  );
}

function compactThreadSlug(value: string): string {
  return value
    .replace(/-[a-f0-9]{8}$/i, '')
    .replace(/^thread:/i, '')
    .trim();
}

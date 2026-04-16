import { useNavigate, useSearch } from '@tanstack/react-router';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { fetchApi, postApi } from '@/lib/api-client';
import { LiveBadge } from '@/components/ui/live-badge';
import { formatDuration, formatRelativeTime, truncateId } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import { EmptyState } from '@/components/ui/empty-state';
import { StatusDot } from '@/components/ui/status-dot';
import type { CursorPage } from '@/types/common';
import type { JobStatus, WorkflowRunOperatorRecord } from '@/types/jobs';

interface PipelineAction {
  key: string;
  label: string;
  endpoint: string;
  body?: Record<string, unknown>;
}

interface JobSummary {
  total: number;
  running: number;
  failed: number;
  queued: number;
  succeeded: number;
  successRate: number;
}

const KIND_FILTERS = [
  { value: '', label: 'All Kinds' },
  { value: 'scout', label: 'scout' },
  { value: 'architect', label: 'architect' },
  { value: 'review', label: 'review' },
  { value: 'council', label: 'council' },
  { value: 'engineer', label: 'engineer' },
  { value: 'discovery', label: 'discovery' },
];

const STATUS_FILTERS = [
  { value: '', label: 'All' },
  { value: 'running', label: 'Running' },
  { value: 'failed', label: 'Failed' },
  { value: 'queued', label: 'Queued' },
];

const PIPELINE_ACTIONS: PipelineAction[] = [
  { key: 'ingest', label: 'Ingest', endpoint: '/api/v1/admin/discovery/sync', body: { async: true } },
  { key: 'scout', label: 'Scout', endpoint: '/api/v1/admin/scout/run', body: { async: true } },
  { key: 'architect', label: 'Architect', endpoint: '/api/v1/admin/architect/run', body: { async: true } },
  { key: 'review', label: 'Review', endpoint: '/api/v1/admin/review/run', body: { async: true } },
  { key: 'council', label: 'Council', endpoint: '/api/v1/admin/council/run', body: { async: true } },
  { key: 'dispatch', label: 'Dispatch', endpoint: '/api/v1/admin/engineer/dispatch' },
  { key: 'sync', label: 'Sync', endpoint: '/api/v1/admin/engineer/sync' },
  { key: 'chronicler', label: 'Chronicler', endpoint: '/api/v1/admin/chronicler/run' },
];

const SCOUT_KINDS = new Set(['scout', 'scout_source_scan', 'scout_corroborate', 'scout_hydrate', 'scout_merge']);
const ARCHITECT_KINDS = new Set(['architect', 'architect_thread_plan']);
const REVIEW_KINDS = new Set(['review']);
const COUNCIL_KINDS = new Set(['council', 'strategic_council']);
const ENGINEER_KINDS = new Set(['engineer_dispatch', 'engineer_sync', 'chronicler']);
const DISCOVERY_KINDS = new Set(['discovery_sync', 'web_discovery']);

function LiveDuration({ startedAt }: { startedAt: string }) {
  const [, setTick] = useState(0);

  useEffect(() => {
    const id = setInterval(() => setTick((tick) => tick + 1), 1000);
    return () => clearInterval(id);
  }, []);

  return <>{formatDuration(startedAt, null)}</>;
}

async function fetchJobSummary(): Promise<JobSummary> {
  const items = await fetchJobCatalog();
  let total = 0;
  let running = 0;
  let failed = 0;
  let queued = 0;
  let succeeded = 0;

  total = items.length;
  for (const item of items) {
    if (item.status === 'running') running += 1;
    if (item.status === 'failed') failed += 1;
    if (item.status === 'queued') queued += 1;
    if (item.status === 'succeeded') succeeded += 1;
  }

  return {
    total,
    running,
    failed,
    queued,
    succeeded,
    successRate: total > 0 ? (succeeded / total) * 100 : 0,
  };
}

async function fetchJobCatalog(): Promise<WorkflowRunOperatorRecord[]> {
  let cursor: string | undefined;
  const items: WorkflowRunOperatorRecord[] = [];

  for (let pageNumber = 0; pageNumber < 20; pageNumber += 1) {
    const page = await fetchApi<CursorPage<WorkflowRunOperatorRecord>>('/api/v1/jobs', {
      limit: 200,
      cursor,
    });

    items.push(...page.items);

    if (!page.next_cursor) {
      break;
    }

    cursor = page.next_cursor;
  }

  return items;
}

function matchesWorkflowFilter(job: WorkflowRunOperatorRecord, filter: string): boolean {
  if (!filter) return true;
  if (filter === 'scout') return SCOUT_KINDS.has(job.workflow_kind);
  if (filter === 'architect') return ARCHITECT_KINDS.has(job.workflow_kind);
  if (filter === 'review') return REVIEW_KINDS.has(job.workflow_kind);
  if (filter === 'council') return COUNCIL_KINDS.has(job.workflow_kind);
  if (filter === 'engineer') return ENGINEER_KINDS.has(job.workflow_kind);
  if (filter === 'discovery') return DISCOVERY_KINDS.has(job.workflow_kind);
  return job.workflow_kind === filter;
}

function matchesStatusFilter(job: WorkflowRunOperatorRecord, filter: string): boolean {
  if (!filter) return true;
  return job.status === filter;
}

function getTargetDisplay(job: WorkflowRunOperatorRecord): string {
  const label = job.target_label?.trim();
  if (label) {
    return compactTargetLabel(
      label
        .replace(/^Thread:\s*/i, '')
        .replace(/^Reproduce and extend:\s*/i, '')
        .replace(/^Reproduce and stress-test\s*/i, '')
        .replace(/^Experiment:\s*/i, ''),
    );
  }

  if (job.target_kind === 'system') {
    return 'control-plane';
  }

  if (job.target_id) {
    return `${job.target_kind}/${truncateId(job.target_id)}`;
  }

  return job.target_kind;
}

function getFailureDisplay(job: WorkflowRunOperatorRecord): string {
  if (job.failure_class) return job.failure_class;
  return '—';
}

function getOperatorActionDisplay(job: WorkflowRunOperatorRecord): string {
  if (job.recommended_operator_action) return job.recommended_operator_action;
  return '—';
}

function statusDotTone(status: JobStatus): string {
  if (status === 'failed') return 'text-coral';
  if (status === 'queued') return 'text-amber';
  return 'text-forest';
}

export function JobsPage() {
  const search = useSearch({ from: '/jobs' });
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const live = useLiveSubscription({
    topics: ['jobs', 'audit'],
    queryKeys: [['jobs'], ['audit']],
    fallbackIntervalMs: 15_000,
  });
  const [pendingAction, setPendingAction] = useState<string | null>(null);
  const [actionFeedback, setActionFeedback] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);

  const filters = {
    status: search.status ?? '',
    workflow_kind: search.workflow_kind ?? '',
  };

  const setFilter = useCallback(
    (key: 'status' | 'workflow_kind', value: string) => {
      navigate({
        to: '/jobs',
        search: {
          workflow_kind: key === 'workflow_kind' ? (value || undefined) : (filters.workflow_kind || undefined),
          status: key === 'status' ? (value || undefined) : (filters.status || undefined),
        },
        replace: true,
      });
    },
    [filters.status, filters.workflow_kind, navigate],
  );

  const clearFilters = useCallback(() => {
    navigate({ to: '/jobs', search: {}, replace: true });
  }, [navigate]);

  const { data: summary, isLoading: summaryLoading } = useQuery({
    queryKey: ['jobs', 'summary'],
    queryFn: fetchJobSummary,
    staleTime: 60_000,
  });

  const { data: recentJobsData, isLoading } = useQuery({
    queryKey: ['jobs', 'queue-snapshot'],
    queryFn: () =>
      fetchApi<CursorPage<WorkflowRunOperatorRecord>>('/api/v1/jobs', {
        limit: 120,
      }),
  });

  const allJobs = recentJobsData?.items ?? [];
  const items = useMemo(
    () => {
      const filtered = allJobs
        .filter((job) => matchesWorkflowFilter(job, filters.workflow_kind))
        .filter((job) => matchesStatusFilter(job, filters.status));

      if (filters.workflow_kind || filters.status) {
        return filtered.slice(0, 10);
      }

      return buildRepresentativeRows(filtered);
    },
    [allJobs, filters.status, filters.workflow_kind],
  );

  const triggerPipelineAction = useCallback(
    async (action: PipelineAction) => {
      setPendingAction(action.key);
      setActionError(null);
      setActionFeedback(null);

      try {
        await postApi<Record<string, unknown>>(action.endpoint, action.body);
        setActionFeedback(`${action.label} queued`);
        await Promise.all([
          queryClient.invalidateQueries({ queryKey: ['jobs'] }),
          queryClient.invalidateQueries({ queryKey: ['audit'] }),
        ]);
      } catch (error) {
        setActionError(error instanceof Error ? error.message : 'Action failed');
      } finally {
        setPendingAction(null);
      }
    },
    [queryClient],
  );

  return (
    <div className="pb-8">
      <div className="px-1 pt-8">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
          Workflow Execution
        </p>
        <div className="mt-2 flex items-end gap-8">
          <div className="flex items-end gap-3">
            <h1 className="font-editorial text-[56px] font-light leading-none text-text-primary">
              {summary?.total.toLocaleString() ?? '0'}
            </h1>
            <span className="mb-2 font-body text-sm text-text-secondary">total jobs</span>
            <span className="mb-2">
              <LiveBadge compact={!live.isLive} />
            </span>
          </div>

          <div className="flex items-end gap-8">
            <HeroMetric label="RUNNING" value={summary?.running ?? 0} tone="text-amber" />
            <HeroMetric label="FAILED" value={summary?.failed ?? 0} tone="text-coral" />
            <HeroMetric label="QUEUED" value={summary?.queued ?? 0} tone="text-text-primary" />
            <HeroMetric label="SUCCEEDED" value={summary?.succeeded ?? 0} tone="text-forest" />
          </div>

          <div className="ml-auto rounded-xl bg-white/50 px-4 py-2 backdrop-blur-lg">
            <div className="flex items-center gap-2">
              <span className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                Success Rate
              </span>
              <span className="font-editorial text-[16px] font-light text-forest">
                {summaryLoading ? '—' : `${(summary?.successRate ?? 0).toFixed(1)}%`}
              </span>
            </div>
          </div>
        </div>
      </div>

      <div className="flex items-center gap-2 px-1 pt-6">
        {KIND_FILTERS.map((option) => (
          <FilterChip
            key={option.value || 'all-kinds'}
            label={option.label}
            active={filters.workflow_kind === option.value}
            onClick={() => setFilter('workflow_kind', option.value)}
          />
        ))}
        <div className="mx-2 h-4 w-px bg-black/10" />
        {STATUS_FILTERS.map((option) => (
          <FilterChip
            key={option.value || 'all-status'}
            label={option.label}
            active={filters.status === option.value}
            onClick={() => setFilter('status', option.value)}
            tone={option.value}
          />
        ))}
      </div>

      <div className="px-1 pt-5">
        <div className="rounded-2xl border border-white/60 bg-white/42 px-6 py-5 backdrop-blur-xl">
          {isLoading ? (
            <div className="py-20 text-center">
              <p className="font-body text-sm text-text-muted">Loading jobs...</p>
            </div>
          ) : items.length === 0 ? (
            <EmptyState
              message="No jobs match the current queue view"
              actionLabel={filters.status || filters.workflow_kind ? 'Clear filters' : undefined}
              onAction={filters.status || filters.workflow_kind ? clearFilters : undefined}
            />
          ) : (
            <>
              <div className="grid grid-cols-[36px_120px_160px_110px_120px_70px_minmax(0,1fr)] items-center border-b border-black/6 pb-3">
                <div />
                <HeaderCell>KIND</HeaderCell>
                <HeaderCell>TARGET</HeaderCell>
                <HeaderCell>FAILURE CLASS</HeaderCell>
                <HeaderCell>OPERATOR ACTION</HeaderCell>
                <HeaderCell align="right">DURATION</HeaderCell>
                <HeaderCell align="right">TIME</HeaderCell>
              </div>

              {items.map((job) => (
                <div
                  key={job.id}
                  onClick={() => navigate({ to: '/jobs/$jobId', params: { jobId: job.id } })}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') {
                      navigate({ to: '/jobs/$jobId', params: { jobId: job.id } });
                    }
                  }}
                  tabIndex={0}
                  className="grid cursor-pointer grid-cols-[36px_120px_160px_110px_120px_70px_minmax(0,1fr)] items-center border-b border-black/3 py-3 transition-colors hover:bg-white/25 focus:bg-white/25 focus:outline-none"
                >
                  <div className="flex justify-center">
                    <StatusDot status={job.status} />
                  </div>
                  <span className="truncate font-body text-[13px] leading-4 text-text-primary">
                    {job.workflow_kind}
                  </span>
                  <span className="truncate font-body text-[12px] leading-4 text-text-secondary">
                    {getTargetDisplay(job)}
                  </span>
                  <span className={`truncate font-body text-[11px] leading-[14px] ${job.failure_class ? 'text-coral' : 'text-text-secondary'}`}>
                    {getFailureDisplay(job)}
                  </span>
                  <span className={`truncate font-body text-[11px] leading-[14px] ${job.recommended_operator_action ? 'text-amber' : 'text-text-secondary'}`}>
                    {getOperatorActionDisplay(job)}
                  </span>
                  <span className="text-right font-data text-[11px] leading-[14px] text-text-primary">
                    {job.status === 'running' && job.started_at ? <LiveDuration startedAt={job.started_at} /> : formatDuration(job.started_at, job.finished_at)}
                  </span>
                  <span className={`text-right font-body text-[11px] leading-[14px] ${statusDotTone(job.status) === 'text-forest' ? 'text-text-muted' : statusDotTone(job.status)}`}>
                    {formatRelativeTime(job.scheduled_for)}
                  </span>
                </div>
              ))}
            </>
          )}
        </div>
      </div>

      <div className="px-1 pb-8 pt-14">
        <p className="mb-3 font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
          Run Pipeline
        </p>
        {(actionFeedback || actionError) && (
          <p className={`mb-3 font-body text-xs ${actionError ? 'text-coral' : 'text-forest'}`}>
            {actionError ?? actionFeedback}
          </p>
        )}
        <div className="flex flex-wrap items-center gap-2">
          {PIPELINE_ACTIONS.map((action) => {
            const isPending = pendingAction === action.key;
            return (
              <button
                key={action.key}
                type="button"
                onClick={() => void triggerPipelineAction(action)}
                disabled={!!pendingAction}
                className="inline-flex items-center gap-2 rounded-full border border-white/70 bg-white/60 px-4 py-[7px] font-body text-[13px] text-text-primary backdrop-blur-lg transition-colors hover:bg-white/75 disabled:opacity-50"
              >
                <svg width="10" height="10" viewBox="0 0 10 10" fill="none" aria-hidden="true">
                  <path d="M2 1.5 8 5 2 8.5V1.5Z" fill="currentColor" opacity="0.7" />
                </svg>
                <span>{isPending ? `Running ${action.label}...` : action.label}</span>
              </button>
            );
          })}
        </div>
      </div>
    </div>
  );
}

function HeroMetric({ label, value, tone }: { label: string; value: number; tone: string }) {
  return (
    <div className="flex flex-col gap-1">
      <span className="font-body text-[11px] leading-3 text-text-secondary">
        {label}
      </span>
      <span className={`font-editorial text-[18px] font-light leading-none ${tone}`}>
        {value.toLocaleString()}
      </span>
    </div>
  );
}

function FilterChip({
  label,
  active,
  onClick,
  tone,
}: {
  label: string;
  active: boolean;
  onClick: () => void;
  tone?: string;
}) {
  let activeClass = 'bg-white/60 text-text-primary border-white/70';
  if (tone === 'running' && active) activeClass = 'bg-amber/8 text-text-primary border-white/70';
  if (tone === 'failed' && active) activeClass = 'bg-coral/8 text-text-primary border-white/70';
  if (tone === 'queued' && active) activeClass = 'bg-amber/8 text-text-primary border-white/70';

  return (
    <button
      type="button"
      onClick={onClick}
      className={`rounded-2xl border px-4 py-[7px] font-body text-[13px] transition-colors ${
        active
          ? activeClass
          : 'border-white/50 bg-white/35 text-text-primary hover:bg-white/55'
      }`}
    >
      {label}
    </button>
  );
}

function HeaderCell({
  children,
  align,
}: {
  children: React.ReactNode;
  align?: 'left' | 'right';
}) {
  return (
    <span className={`font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary ${align === 'right' ? 'text-right' : ''}`}>
      {children}
    </span>
  );
}

function compactTargetLabel(value: string): string {
  const normalized = value.replace(/\s+/g, ' ').trim();
  if (normalized.includes('/')) {
    const lowered = normalized.toLowerCase();
    return lowered.length > 24 ? `${lowered.slice(0, 21)}...` : lowered;
  }

  return normalized.length > 24 ? `${normalized.slice(0, 21)}...` : normalized;
}

function buildRepresentativeRows(items: WorkflowRunOperatorRecord[]): WorkflowRunOperatorRecord[] {
  const selected: WorkflowRunOperatorRecord[] = [];
  const seenKinds = new Set<string>();

  for (const status of ['failed', 'running', 'queued', 'succeeded'] as const) {
    for (const item of items) {
      if (item.status !== status || seenKinds.has(item.workflow_kind)) {
        continue;
      }
      selected.push(item);
      seenKinds.add(item.workflow_kind);
      if (selected.length === 10) {
        return selected;
      }
    }
  }

  for (const item of items) {
    if (selected.find((entry) => entry.id === item.id)) {
      continue;
    }
    selected.push(item);
    if (selected.length === 10) {
      break;
    }
  }

  return selected;
}

import { useNavigate, useSearch } from '@tanstack/react-router';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { useInfiniteQuery, useQueryClient } from '@tanstack/react-query';
import { fetchApi, postApi } from '@/lib/api-client';
import { queryKeys } from '@/lib/query-keys';
import { formatDuration, formatRelativeTime, truncateId } from '@/lib/format';
import { FilterPillGroup, FilterSelect } from '@/components/ui/filter-bar';
import { StatusDot } from '@/components/ui/status-dot';
import { CursorPagination } from '@/components/ui/cursor-pagination';
import { EmptyState } from '@/components/ui/empty-state';
import {
  STATUS_OPTIONS,
  WORKFLOW_KIND_OPTIONS,
  TARGET_KIND_OPTIONS,
  getWorkflowGroup,
  getWorkflowLabel,
  STATUS_BG,
} from './jobs-constants';
import type { WorkflowRunOperatorRecord, JobStatus, ListJobsParams } from '@/types/jobs';
import type { CursorPage } from '@/types/common';

interface PipelineAction {
  key: string;
  label: string;
  endpoint: string;
  body?: Record<string, unknown>;
}

const PIPELINE_ACTIONS: PipelineAction[] = [
  { key: 'discovery-sync', label: 'Discovery Sync', endpoint: '/api/v1/admin/discovery/sync', body: { async: true } },
  { key: 'scout', label: 'Scout', endpoint: '/api/v1/admin/scout/run', body: { async: true } },
  { key: 'architect', label: 'Architect', endpoint: '/api/v1/admin/architect/run', body: { async: true } },
  { key: 'review', label: 'Review', endpoint: '/api/v1/admin/review/run', body: { async: true } },
  { key: 'council', label: 'Council', endpoint: '/api/v1/admin/council/run', body: { async: true } },
  { key: 'engineer', label: 'Engineer', endpoint: '/api/v1/admin/engineer/dispatch' },
  { key: 'chronicler', label: 'Chronicler', endpoint: '/api/v1/admin/chronicler/run' },
];

function LiveDuration({ startedAt }: { startedAt: string }) {
  const [, setTick] = useState(0);
  useEffect(() => {
    const id = setInterval(() => setTick((t) => t + 1), 1000);
    return () => clearInterval(id);
  }, []);
  return <>{formatDuration(startedAt, null)}</>;
}

function formatTokenLabel(value: string | null | undefined): string {
  if (!value) return '—';
  return value
    .split('_')
    .filter(Boolean)
    .map((token) => (token.length <= 3 ? token.toUpperCase() : token.charAt(0).toUpperCase() + token.slice(1)))
    .join(' ');
}

function getTargetDisplay(job: WorkflowRunOperatorRecord): string {
  if (job.target_label?.trim()) return job.target_label;
  if (job.target_kind === 'system') return 'Control Plane';
  return formatTokenLabel(job.target_kind);
}

function getFailureDisplay(job: WorkflowRunOperatorRecord): string {
  if (job.failure_class) return formatTokenLabel(job.failure_class);
  if (job.status === 'failed') return 'Unclassified';
  return '—';
}

function getOperatorActionDisplay(job: WorkflowRunOperatorRecord): string {
  if (job.recommended_operator_action) return formatTokenLabel(job.recommended_operator_action);
  if (job.status === 'failed') return job.retryable ? 'Retry Candidate' : 'Needs Review';
  if (job.status === 'running') return 'Monitor';
  if (job.status === 'queued') return 'Awaiting Slot';
  return '—';
}

export function JobsPage() {
  const search = useSearch({ from: '/jobs' });
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [pendingAction, setPendingAction] = useState<string | null>(null);
  const [actionFeedback, setActionFeedback] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);

  const filters = {
    status: search.status ?? '',
    workflow_kind: search.workflow_kind ?? '',
    target_kind: search.target_kind ?? '',
  };

  const setFilter = useCallback(
    (key: string, value: string) => {
      navigate({
        to: '/jobs',
        search: {
          ...filters,
          [key]: value || undefined,
        },
        replace: true,
      });
    },
    [navigate, filters],
  );

  const clearFilters = useCallback(() => {
    navigate({ to: '/jobs', search: {}, replace: true });
  }, [navigate]);

  const hasActiveFilters = !!(filters.status || filters.workflow_kind || filters.target_kind);

  const apiFilters: Omit<ListJobsParams, 'cursor'> = {
    limit: 25,
    ...(filters.status && { status: filters.status as JobStatus }),
    ...(filters.workflow_kind && { workflow_kind: filters.workflow_kind as ListJobsParams['workflow_kind'] }),
    ...(filters.target_kind && { target_kind: filters.target_kind }),
  };

  const { data, fetchNextPage, hasNextPage, isFetchingNextPage, isLoading } =
    useInfiniteQuery({
      queryKey: queryKeys.jobs.list(apiFilters),
      queryFn: ({ pageParam }) =>
        fetchApi<CursorPage<WorkflowRunOperatorRecord>>('/api/v1/jobs', {
          ...apiFilters,
          cursor: pageParam || undefined,
        } as Record<string, string | number | boolean | undefined>),
      initialPageParam: '' as string,
      getNextPageParam: (lastPage) => lastPage.next_cursor ?? undefined,
    });

  const items = data?.pages.flatMap((page) => page.items) ?? [];
  const stats = useMemo(() => {
    const active = items.filter((item) => item.status === 'running' || item.status === 'queued').length;
    const failed = items.filter((item) => item.status === 'failed').length;
    const operatorAttention = items.filter(
      (item) => !!item.recommended_operator_action || item.status === 'failed',
    ).length;
    return {
      active,
      failed,
      operatorAttention,
    };
  }, [items]);

  const triggerPipelineAction = useCallback(
    async (action: PipelineAction) => {
      setPendingAction(action.key);
      setActionError(null);
      setActionFeedback(null);

      try {
        await postApi<Record<string, unknown>>(action.endpoint, action.body);
        setActionFeedback(`${action.label} queued`);
        await queryClient.invalidateQueries({ queryKey: queryKeys.jobs.all });
      } catch (error) {
        setActionError(error instanceof Error ? error.message : 'Action failed');
      } finally {
        setPendingAction(null);
      }
    },
    [queryClient],
  );

  return (
    <div>
      <div className="mb-8">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
          Workflow Queue
        </p>
        <div className="flex flex-wrap items-end gap-6">
          <div>
            <div className="flex items-baseline gap-3">
              <h1 className="font-editorial text-[56px] font-light leading-none text-text-primary">
                {items.length.toLocaleString()}
              </h1>
              <span className="font-body text-sm text-text-secondary">jobs in current window</span>
            </div>
            <p className="font-body text-sm text-text-secondary mt-2 max-w-[620px] leading-relaxed">
              Recent workflow runs across discovery, planning, review, and system maintenance.
            </p>
          </div>
          <MetricCard label="Active" value={stats.active} tone="amber" />
          <MetricCard label="Failures" value={stats.failed} tone="coral" />
          <MetricCard label="Needs Operator" value={stats.operatorAttention} tone="forest" />
        </div>
      </div>

      {/* Filter bar */}
      <div className="flex flex-wrap items-center gap-4 mb-6">
        <FilterPillGroup
          label="Status"
          options={STATUS_OPTIONS}
          value={filters.status}
          onChange={(v) => setFilter('status', v)}
        />
        <FilterSelect
          label="Kind"
          options={WORKFLOW_KIND_OPTIONS}
          value={filters.workflow_kind}
          onChange={(v) => setFilter('workflow_kind', v)}
        />
        <FilterSelect
          label="Target"
          options={TARGET_KIND_OPTIONS}
          value={filters.target_kind}
          onChange={(v) => setFilter('target_kind', v)}
        />
      </div>

      {/* Data table */}
      <div className="glass-panel p-1">
        {isLoading ? (
          <div className="py-16 text-center">
            <p className="font-body text-sm text-text-muted">Loading jobs...</p>
          </div>
        ) : items.length === 0 ? (
          <EmptyState
            message={hasActiveFilters ? 'No jobs match your filters' : 'No workflow jobs found'}
            actionLabel={hasActiveFilters ? 'Clear filters' : undefined}
            onAction={hasActiveFilters ? clearFilters : undefined}
          />
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-white/30">
                {['Status', 'Kind', 'Target', 'Failure', 'Operator Action', 'Duration', 'Time'].map(
                  (col) => (
                    <th
                      key={col}
                      className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary"
                    >
                      {col}
                    </th>
                  ),
                )}
              </tr>
            </thead>
            <tbody>
              {items.map((job) => (
                <tr
                  key={job.id}
                  onClick={() => navigate({ to: '/jobs/$jobId', params: { jobId: job.id } })}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') navigate({ to: '/jobs/$jobId', params: { jobId: job.id } });
                  }}
                  tabIndex={0}
                  className="border-b border-white/20 cursor-pointer hover:bg-white/30 transition-colors focus:outline-none focus:bg-white/25 group"
                >
                  <td className="px-4 py-3">
                    <div className="flex items-center gap-2">
                      <StatusDot status={job.status} />
                      <span className={`inline-block px-2 py-0.5 rounded-md font-data text-[11px] font-medium ${STATUS_BG[job.status]}`}>
                        {formatTokenLabel(job.status)}
                      </span>
                    </div>
                  </td>
                  <td className="px-4 py-3">
                    <div className="font-body text-sm text-text-primary">
                      {getWorkflowLabel(job.workflow_kind)}
                    </div>
                    <div className="font-body text-[11px] text-text-muted mt-1">
                      {getWorkflowGroup(job.workflow_kind)}
                    </div>
                  </td>
                  <td className="px-4 py-3">
                    <span className="font-body text-sm text-text-primary">
                      {getTargetDisplay(job)}
                    </span>
                    <div className="mt-1 flex items-center gap-2">
                      <span className="font-body text-[11px] text-text-muted">
                        {formatTokenLabel(job.target_kind)}
                      </span>
                      {job.target_id && (
                        <span className="font-data text-[11px] text-text-muted">
                          {truncateId(job.target_id)}
                        </span>
                      )}
                    </div>
                  </td>
                  <td className="px-4 py-3">
                    <div className={`font-body text-sm ${job.status === 'failed' ? 'text-coral' : 'text-text-secondary'}`}>
                      {getFailureDisplay(job)}
                    </div>
                    {job.failure_stage && (
                      <div className="font-body text-[11px] text-text-muted mt-1">
                        stage {formatTokenLabel(job.failure_stage)}
                      </div>
                    )}
                  </td>
                  <td className="px-4 py-3">
                    <div className="font-body text-sm text-text-primary">
                      {getOperatorActionDisplay(job)}
                    </div>
                    <div className="font-body text-[11px] text-text-muted mt-1 max-w-[240px] truncate">
                      {job.summary}
                    </div>
                  </td>
                  <td className="px-4 py-3 font-data text-xs text-text-secondary">
                    {job.status === 'running' && job.started_at ? (
                      <LiveDuration startedAt={job.started_at} />
                    ) : (
                      formatDuration(job.started_at, job.finished_at)
                    )}
                  </td>
                  <td className="px-4 py-3 text-right">
                    <div className="font-body text-xs text-text-secondary">
                      {formatRelativeTime(job.scheduled_for)}
                    </div>
                    <div className="font-body text-[11px] text-text-muted mt-1">
                      attempt {job.attempt}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      <CursorPagination
        hasNextPage={!!hasNextPage}
        isFetchingNextPage={isFetchingNextPage}
        onLoadMore={() => fetchNextPage()}
        itemCount={items.length}
        itemLabelSingular="job"
        itemLabelPlural="jobs"
      />

      <div className="glass-panel p-4 mt-6">
        <div className="flex flex-wrap items-center justify-between gap-4 mb-4">
          <div>
            <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-1">
              Run Pipeline
            </p>
            <p className="font-body text-sm text-text-secondary">
              Queue a fresh pass through the operator workflows without leaving the queue.
            </p>
          </div>
          {actionFeedback && (
            <span className="font-body text-xs text-forest">{actionFeedback}</span>
          )}
          {actionError && (
            <span className="font-body text-xs text-coral">{actionError}</span>
          )}
        </div>
        <div className="flex flex-wrap gap-2">
          {PIPELINE_ACTIONS.map((action) => {
            const isPending = pendingAction === action.key;
            return (
              <button
                key={action.key}
                onClick={() => triggerPipelineAction(action)}
                disabled={!!pendingAction}
                className="glass-pill font-body text-xs font-medium text-text-secondary hover:text-text-primary transition-colors cursor-pointer disabled:opacity-50"
              >
                {isPending ? `Running ${action.label}...` : action.label}
              </button>
            );
          })}
        </div>
      </div>
    </div>
  );
}

function MetricCard({
  label,
  value,
  tone,
}: {
  label: string;
  value: number;
  tone: 'amber' | 'coral' | 'forest';
}) {
  const toneClass =
    tone === 'amber'
      ? 'text-amber'
      : tone === 'coral'
        ? 'text-coral'
        : 'text-forest';

  return (
    <div className="glass-card px-5 py-4 min-w-[136px]">
      <p className={`font-editorial text-[28px] font-light leading-none ${toneClass}`}>
        {value.toLocaleString()}
      </p>
      <p className="font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-secondary mt-2">
        {label}
      </p>
    </div>
  );
}

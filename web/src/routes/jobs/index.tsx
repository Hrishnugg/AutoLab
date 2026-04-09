import { useNavigate, useSearch } from '@tanstack/react-router';
import { useCallback, useEffect, useState } from 'react';
import { useInfiniteQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { queryKeys } from '@/lib/query-keys';
import { formatDuration, formatRelativeTime, truncateId } from '@/lib/format';
import { PageHeader } from '@/components/ui/page-header';
import { FilterPillGroup, FilterSelect } from '@/components/ui/filter-bar';
import { StatusDot } from '@/components/ui/status-dot';
import { CursorPagination } from '@/components/ui/cursor-pagination';
import { EmptyState } from '@/components/ui/empty-state';
import {
  STATUS_OPTIONS,
  WORKFLOW_KIND_OPTIONS,
  TARGET_KIND_OPTIONS,
  getWorkflowLabel,
} from './jobs-constants';
import type { WorkflowRunOperatorRecord, JobStatus, ListJobsParams } from '@/types/jobs';
import type { CursorPage } from '@/types/common';

function LiveDuration({ startedAt }: { startedAt: string }) {
  const [, setTick] = useState(0);
  useEffect(() => {
    const id = setInterval(() => setTick((t) => t + 1), 1000);
    return () => clearInterval(id);
  }, []);
  return <>{formatDuration(startedAt, null)}</>;
}

export function JobsPage() {
  const search = useSearch({ from: '/jobs' });
  const navigate = useNavigate();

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

  return (
    <div>
      <PageHeader
        label="Workflow Queue"
        heroValue={items.length}
        heroSuffix="jobs loaded"
      />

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
                {['Status', 'Workflow', 'Target', 'Attempt', 'Scheduled', 'Duration', 'Summary'].map(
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
                    <StatusDot status={job.status} />
                  </td>
                  <td className="px-4 py-3 font-body text-sm text-text-primary">
                    {getWorkflowLabel(job.workflow_kind)}
                  </td>
                  <td className="px-4 py-3">
                    <span className="font-body text-sm text-text-primary">
                      {job.target_label || job.target_kind}
                    </span>
                    {job.target_id && (
                      <span className="ml-2 font-data text-[11px] text-text-muted">
                        {truncateId(job.target_id)}
                      </span>
                    )}
                  </td>
                  <td className="px-4 py-3 font-data text-xs text-text-secondary">
                    {job.attempt}
                  </td>
                  <td className="px-4 py-3 font-body text-xs text-text-muted">
                    {formatRelativeTime(job.scheduled_for)}
                  </td>
                  <td className="px-4 py-3 font-data text-xs text-text-secondary">
                    {job.status === 'running' && job.started_at ? (
                      <LiveDuration startedAt={job.started_at} />
                    ) : (
                      formatDuration(job.started_at, job.finished_at)
                    )}
                  </td>
                  <td className="px-4 py-3 font-body text-xs text-text-secondary max-w-[260px] truncate">
                    {job.summary}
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
      />
    </div>
  );
}

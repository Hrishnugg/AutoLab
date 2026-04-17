import { useNavigate, useSearch } from '@tanstack/react-router';
import { useCallback, useMemo } from 'react';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { LiveBadge } from '@/components/ui/live-badge';
import { formatRelativeTime, truncateId } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import { FilterPillGroup } from '@/components/ui/filter-bar';
import { StatusDot } from '@/components/ui/status-dot';
import { EmptyState } from '@/components/ui/empty-state';
import { STATUS_BG, STATUS_OPTIONS } from './experiments-constants';
import type { ExperimentListItem } from '@/types/experiments';
import type { JobStatus } from '@/types/jobs';

function formatStatusLabel(value: string): string {
  return value
    .split('_')
    .filter(Boolean)
    .map((token) => token.charAt(0).toUpperCase() + token.slice(1))
    .join(' ');
}

export function ExperimentsPage() {
  const search = useSearch({ from: '/experiments' });
  const navigate = useNavigate();
  useLiveSubscription({
    topics: ['experiments', 'jobs'],
    queryKeys: [['experiments']],
    fallbackIntervalMs: 15_000,
  });

  const filters = {
    status: search.status ?? '',
  };

  const setFilter = useCallback(
    (key: string, value: string) => {
      navigate({
        to: '/experiments',
        search: { ...filters, [key]: value || undefined },
        replace: true,
      });
    },
    [navigate, filters],
  );

  const clearFilters = useCallback(() => {
    navigate({ to: '/experiments', search: {}, replace: true });
  }, [navigate]);

  const hasActiveFilters = !!filters.status;

  const { data, isLoading } = useQuery({
    queryKey: ['experiments', 'list', filters],
    queryFn: () =>
      fetchApi<{ items: ExperimentListItem[] }>('/api/v1/experiments', {
        limit: 50,
        ...(filters.status && { status: filters.status }),
      }),
  });

  const items = data?.items ?? [];
  const stats = useMemo(() => {
    const providerCount = new Set(items.map((item) => item.provider_name).filter(Boolean)).size;
    const successful = items.filter((item) => item.latest_run_status === 'succeeded').length;
    const flagged = items.filter(
      (item) => item.latest_run_status === 'failed' || item.status === 'failed' || item.status === 'paused',
    ).length;
    return {
      providerCount,
      successful,
      flagged,
    };
  }, [items]);

  return (
    <div>
      <div className="mb-8">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
          Experiments
        </p>
        <div className="flex flex-wrap items-end gap-6">
          <div>
            <div className="flex flex-wrap items-center gap-3">
              <h1 className="font-editorial text-[56px] font-light leading-none text-text-primary">
                {items.length.toLocaleString()}
              </h1>
              <span className="font-body text-sm text-text-secondary">experiments tracked</span>
              <LiveBadge compact />
            </div>
            <p className="font-body text-sm text-text-secondary mt-2 max-w-[620px] leading-relaxed">
              Provider-backed experiment runs, reruns, and postmortem outcomes across the current lab portfolio.
            </p>
          </div>
          <MetricCard label="Providers" value={stats.providerCount} tone="forest" />
          <MetricCard label="Successful" value={stats.successful} tone="forest" />
          <MetricCard label="Flagged" value={stats.flagged} tone="coral" />
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-4 mb-6">
        <FilterPillGroup
          label="Status"
          options={STATUS_OPTIONS}
          value={filters.status}
          onChange={(v) => setFilter('status', v)}
        />
      </div>

      <div className="glass-panel p-1">
        {isLoading ? (
          <div className="py-16 text-center">
            <p className="font-body text-sm text-text-muted">Loading experiments...</p>
          </div>
        ) : items.length === 0 ? (
          <EmptyState
            message={hasActiveFilters ? 'No experiments match your filters' : 'No experiments found'}
            actionLabel={hasActiveFilters ? 'Clear filters' : undefined}
            onAction={hasActiveFilters ? clearFilters : undefined}
          />
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-white/30">
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[40px]">Status</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Name</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[120px]">Provider</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[100px]">Latest Run</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[90px]">Updated</th>
              </tr>
            </thead>
            <tbody>
              {items.map((exp) => (
                <tr
                  key={exp.id}
                  onClick={() => navigate({ to: '/experiments/$experimentId', params: { experimentId: exp.id } })}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') navigate({ to: '/experiments/$experimentId', params: { experimentId: exp.id } });
                  }}
                  tabIndex={0}
                  className="border-b border-white/20 cursor-pointer hover:bg-white/30 transition-colors focus:outline-none focus:bg-white/25"
                >
                  <td className="px-4 py-3">
                    <StatusDot status={(exp.status || 'queued') as JobStatus} />
                  </td>
                  <td className="px-4 py-3">
                    <span className="font-body text-sm text-text-primary">{exp.name}</span>
                    <span className="ml-2 font-data text-[11px] text-text-muted">{truncateId(exp.id)}</span>
                  </td>
                  <td className="px-4 py-3 font-body text-sm text-text-secondary">
                    {exp.provider_name}
                  </td>
                  <td className="px-4 py-3">
                    {exp.latest_run_status ? (
                      <span className={`inline-block px-2.5 py-0.5 rounded-md font-body text-[11px] font-medium ${STATUS_BG[exp.latest_run_status] ?? 'bg-white/40 text-text-secondary'}`}>
                        {formatStatusLabel(exp.latest_run_status)}
                      </span>
                    ) : (
                      <span className="font-body text-xs text-text-secondary">—</span>
                    )}
                  </td>
                  <td className="px-4 py-3 text-right font-body text-xs text-text-muted">
                    {formatRelativeTime(exp.updated_at)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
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
  tone: 'forest' | 'coral';
}) {
  return (
    <div className="glass-card px-5 py-4 min-w-[136px]">
      <p className={`font-editorial text-[28px] font-light leading-none ${tone === 'coral' ? 'text-coral' : 'text-forest'}`}>
        {value.toLocaleString()}
      </p>
      <p className="font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-secondary mt-2">
        {label}
      </p>
    </div>
  );
}

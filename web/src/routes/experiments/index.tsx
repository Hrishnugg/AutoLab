import { useNavigate, useSearch } from '@tanstack/react-router';
import { useCallback } from 'react';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { formatRelativeTime, truncateId } from '@/lib/format';
import { PageHeader } from '@/components/ui/page-header';
import { FilterPillGroup } from '@/components/ui/filter-bar';
import { StatusDot } from '@/components/ui/status-dot';
import { EmptyState } from '@/components/ui/empty-state';
import { STATUS_OPTIONS } from './experiments-constants';
import type { ExperimentListItem } from '@/types/experiments';
import type { JobStatus } from '@/types/jobs';

export function ExperimentsPage() {
  const search = useSearch({ from: '/experiments' });
  const navigate = useNavigate();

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

  return (
    <div>
      <PageHeader
        label="Experiments"
        heroValue={items.length}
        heroSuffix="experiments"
      />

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
                  <td className="px-4 py-3 font-body text-xs text-text-secondary">
                    {exp.latest_run_status || '—'}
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

import { useNavigate, useSearch } from '@tanstack/react-router';
import { useCallback } from 'react';
import { useInfiniteQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { formatRelativeTime } from '@/lib/format';
import { PageHeader } from '@/components/ui/page-header';
import { FilterPillGroup } from '@/components/ui/filter-bar';
import { CursorPagination } from '@/components/ui/cursor-pagination';
import { EmptyState } from '@/components/ui/empty-state';
import {
  ACTOR_KIND_OPTIONS,
  EVENT_TYPE_OPTIONS,
  getActorPillClass,
  getEventDetails,
} from './audit-constants';
import type { AuditEvent, ListAuditEventsParams } from '@/types/audit';
import type { CursorPage } from '@/types/common';

export function AuditPage() {
  const search = useSearch({ from: '/audit' });
  const navigate = useNavigate();

  const filters = {
    actor_kind: search.actor_kind ?? '',
    event_type: search.event_type ?? '',
  };

  const setFilter = useCallback(
    (key: string, value: string) => {
      navigate({
        to: '/audit',
        search: { ...filters, [key]: value || undefined },
        replace: true,
      });
    },
    [navigate, filters],
  );

  const clearFilters = useCallback(() => {
    navigate({ to: '/audit', search: {}, replace: true });
  }, [navigate]);

  const hasActiveFilters = !!(filters.actor_kind || filters.event_type);

  const apiFilters: Omit<ListAuditEventsParams, 'cursor'> = {
    limit: 25,
    ...(filters.actor_kind && { actor_kind: filters.actor_kind }),
    ...(filters.event_type && { event_type: filters.event_type }),
  };

  const { data, fetchNextPage, hasNextPage, isFetchingNextPage, isLoading } =
    useInfiniteQuery({
      queryKey: ['audit', 'list', apiFilters],
      queryFn: ({ pageParam }) =>
        fetchApi<CursorPage<AuditEvent>>('/api/v1/audit-events', {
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
        label="Audit"
        heroValue={items.length}
        heroSuffix="events recorded"
      />

      {/* Filter bar: actor pills | event pills */}
      <div className="flex flex-wrap items-center gap-4 mb-6">
        <FilterPillGroup
          label=""
          options={ACTOR_KIND_OPTIONS}
          value={filters.actor_kind}
          onChange={(v) => setFilter('actor_kind', v)}
        />
        <div className="w-px h-4 bg-text-muted/30 mx-1" />
        <FilterPillGroup
          label=""
          options={EVENT_TYPE_OPTIONS}
          value={filters.event_type}
          onChange={(v) => setFilter('event_type', v)}
        />
      </div>

      {/* Data table */}
      <div className="glass-panel p-1">
        {isLoading ? (
          <div className="py-16 text-center">
            <p className="font-body text-sm text-text-muted">Loading events...</p>
          </div>
        ) : items.length === 0 ? (
          <EmptyState
            message={hasActiveFilters ? 'No events match your filters' : 'No audit events recorded'}
            actionLabel={hasActiveFilters ? 'Clear filters' : undefined}
            onAction={hasActiveFilters ? clearFilters : undefined}
          />
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-white/30">
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Actor</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[180px]">Event</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[100px]">Target Kind</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Details</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[90px]">Time</th>
              </tr>
            </thead>
            <tbody>
              {items.map((event) => (
                <tr
                  key={event.id}
                  className="border-b border-white/20"
                >
                  <td className="px-4 py-3">
                    <span className={`inline-block px-2.5 py-0.5 rounded-md font-data text-[11px] font-medium ${getActorPillClass(event.actor_kind)}`}>
                      {event.actor_kind}
                    </span>
                  </td>
                  <td className="px-4 py-3 font-body text-sm font-medium text-text-primary">
                    {event.event_type}
                  </td>
                  <td className="px-4 py-3 font-body text-sm text-text-secondary">
                    {event.target_kind}
                  </td>
                  <td className="px-4 py-3 font-body text-sm text-text-secondary truncate max-w-[600px]">
                    {getEventDetails(event.payload)}
                  </td>
                  <td className="px-4 py-3 text-right font-body text-xs text-text-muted whitespace-nowrap">
                    {formatRelativeTime(event.created_at)}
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
        itemLabelSingular="event"
        itemLabelPlural="events"
      />
    </div>
  );
}

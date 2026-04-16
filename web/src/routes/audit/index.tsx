import { Link, useNavigate, useSearch } from '@tanstack/react-router';
import { useCallback } from 'react';
import { useInfiniteQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { LiveBadge } from '@/components/ui/live-badge';
import { formatRelativeTime } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import { CursorPagination } from '@/components/ui/cursor-pagination';
import {
  ACTOR_KIND_OPTIONS,
  EVENT_TYPE_OPTIONS,
  getActorPillClass,
  getEventDetails,
} from './audit-constants';
import type { AuditEvent, ListAuditEventsParams } from '@/types/audit';
import type { CursorPage } from '@/types/common';

const PRIMARY_EVENT_OPTIONS = EVENT_TYPE_OPTIONS.filter((option) =>
  ['', 'approve', 'resolve', 'override', 'cancel'].includes(option.value),
);

const EXTENDED_EVENT_OPTIONS = EVENT_TYPE_OPTIONS.filter((option) =>
  !PRIMARY_EVENT_OPTIONS.some((primary) => primary.value === option.value),
);

export function AuditPage() {
  const search = useSearch({ from: '/audit' });
  const navigate = useNavigate();
  useLiveSubscription({
    topics: ['audit'],
    queryKeys: [['audit']],
    fallbackIntervalMs: 15_000,
  });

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
      <div className="mb-8">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
          Audit
        </p>
        <div className="flex flex-wrap items-center gap-3">
          <h1 className="font-editorial tabular-nums text-[56px] font-light leading-none text-text-primary text-balance">
            {items.length.toLocaleString()}
          </h1>
          <span className="font-body text-sm text-text-secondary">events recorded</span>
          <LiveBadge compact />
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-4 mb-6">
        <InlinePillGroup options={ACTOR_KIND_OPTIONS} value={filters.actor_kind} onChange={(v) => setFilter('actor_kind', v)} />
        <div className="w-px h-4 bg-text-muted/30 mx-1" />
        <InlinePillGroup options={PRIMARY_EVENT_OPTIONS} value={PRIMARY_EVENT_OPTIONS.some((option) => option.value === filters.event_type) ? filters.event_type : ''} onChange={(v) => setFilter('event_type', v)} />
        <FilterSelectPill
          options={EXTENDED_EVENT_OPTIONS}
          value={EXTENDED_EVENT_OPTIONS.some((option) => option.value === filters.event_type) ? filters.event_type : ''}
          onChange={(value) => setFilter('event_type', value)}
          placeholder="more"
        />
      </div>

      <div className="glass-panel p-1">
        {isLoading ? (
          <div className="py-16 text-center">
            <p className="font-body text-sm text-text-muted">Loading events...</p>
          </div>
        ) : items.length > 0 ? (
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
        ) : null}

        {!isLoading && items.length === 0 && (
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
              <tr>
                <td colSpan={5} className="px-10 py-20 text-center">
                  <p className="font-body text-sm text-text-secondary">
                    {hasActiveFilters ? 'No events match your filters' : 'No audit events recorded'}
                  </p>
                  <p className="font-body text-[12px] text-text-muted text-pretty mt-2">
                    {hasActiveFilters
                      ? 'Try widening the actor or event scope.'
                      : 'Overrides, replans, reruns, approvals, and workflow transitions will appear here as the control plane becomes active.'}
                  </p>
                  {hasActiveFilters ? (
                    <button
                      type="button"
                      onClick={clearFilters}
                      className="glass-pill mt-4 font-body text-xs font-medium text-text-secondary hover:text-text-primary transition-colors"
                    >
                      Clear filters
                    </button>
                  ) : (
                    <Link
                      to="/jobs"
                      className="glass-pill mt-4 inline-flex font-body text-xs font-medium text-text-secondary hover:text-text-primary transition-colors"
                    >
                      Open jobs
                    </Link>
                  )}
                </td>
              </tr>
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

function InlinePillGroup({
  options,
  value,
  onChange,
}: {
  options: { value: string; label: string }[];
  value: string;
  onChange: (value: string) => void;
}) {
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          onClick={() => onChange(option.value)}
          className={`glass-pill min-h-[32px] font-body text-[13px] font-medium transition-colors ${
            value === option.value
              ? 'bg-white/70 text-text-primary shadow-sm'
              : 'text-text-secondary hover:bg-white/55 hover:text-text-primary'
          }`}
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}

function FilterSelectPill({
  options,
  value,
  onChange,
  placeholder,
}: {
  options: { value: string; label: string }[];
  value: string;
  onChange: (value: string) => void;
  placeholder: string;
}) {
  return (
    <label className="glass-pill flex min-h-[32px] items-center pr-3">
      <select
        value={value}
        onChange={(event) => onChange(event.target.value)}
        className="appearance-none bg-transparent pr-5 font-body text-[13px] font-medium text-text-secondary outline-none cursor-pointer"
        style={{
          backgroundImage:
            "url(\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='10' height='10' viewBox='0 0 24 24' fill='none' stroke='%236A6A6A' stroke-width='2'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E\")",
          backgroundRepeat: 'no-repeat',
          backgroundPosition: 'right center',
        }}
      >
        <option value="">{placeholder}</option>
        {options.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
    </label>
  );
}

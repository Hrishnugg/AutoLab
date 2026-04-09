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
  ARTIFACT_KIND_OPTIONS,
  OWNER_KIND_OPTIONS,
  getKindPillClass,
  formatBytes,
  getArtifactReference,
} from './artifacts-constants';
import type { ArtifactRecord, ListArtifactsParams } from '@/types/artifacts';
import type { CursorPage } from '@/types/common';

export function ArtifactsPage() {
  const search = useSearch({ from: '/artifacts' });
  const navigate = useNavigate();

  const filters = {
    artifact_kind: search.artifact_kind ?? '',
    owner_kind: search.owner_kind ?? '',
  };

  const setFilter = useCallback(
    (key: string, value: string) => {
      navigate({
        to: '/artifacts',
        search: { ...filters, [key]: value || undefined },
        replace: true,
      });
    },
    [navigate, filters],
  );

  const clearFilters = useCallback(() => {
    navigate({ to: '/artifacts', search: {}, replace: true });
  }, [navigate]);

  const hasActiveFilters = !!(filters.artifact_kind || filters.owner_kind);

  const apiFilters: Omit<ListArtifactsParams, 'cursor'> = {
    limit: 25,
    ...(filters.artifact_kind && { artifact_kind: filters.artifact_kind }),
    ...(filters.owner_kind && { owner_kind: filters.owner_kind }),
  };

  const { data, fetchNextPage, hasNextPage, isFetchingNextPage, isLoading } =
    useInfiniteQuery({
      queryKey: ['artifacts', 'list', apiFilters],
      queryFn: ({ pageParam }) =>
        fetchApi<CursorPage<ArtifactRecord>>('/api/v1/artifacts', {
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
        label="System Outputs"
        heroValue={items.length}
        heroSuffix="artifacts stored"
      />

      {/* Filter bar: kind pills | owner pills */}
      <div className="flex flex-wrap items-center gap-4 mb-6">
        <FilterPillGroup
          label=""
          options={ARTIFACT_KIND_OPTIONS}
          value={filters.artifact_kind}
          onChange={(v) => setFilter('artifact_kind', v)}
        />
        <div className="w-px h-4 bg-text-muted/30 mx-1" />
        <FilterPillGroup
          label=""
          options={OWNER_KIND_OPTIONS}
          value={filters.owner_kind}
          onChange={(v) => setFilter('owner_kind', v)}
        />
      </div>

      {/* Data table */}
      <div className="glass-panel p-1">
        {isLoading ? (
          <div className="py-16 text-center">
            <p className="font-body text-sm text-text-muted">Loading artifacts...</p>
          </div>
        ) : items.length === 0 ? (
          <EmptyState
            message={hasActiveFilters ? 'No artifacts match your filters' : 'No artifacts found'}
            actionLabel={hasActiveFilters ? 'Clear filters' : undefined}
            onAction={hasActiveFilters ? clearFilters : undefined}
          />
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-white/30">
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[120px]">Kind</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[120px]">Owner</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Reference</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[100px]">Content Type</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[70px]">Size</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Created</th>
              </tr>
            </thead>
            <tbody>
              {items.map((artifact) => (
                <tr
                  key={artifact.id}
                  onClick={() => navigate({ to: '/artifacts/$artifactId', params: { artifactId: artifact.id } })}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') navigate({ to: '/artifacts/$artifactId', params: { artifactId: artifact.id } });
                  }}
                  tabIndex={0}
                  className="border-b border-white/20 cursor-pointer hover:bg-white/30 transition-colors focus:outline-none focus:bg-white/25"
                >
                  <td className="px-4 py-3">
                    <span className={`inline-block px-2.5 py-0.5 rounded-md font-data text-[11px] font-medium ${getKindPillClass(artifact.artifact_kind)}`}>
                      {artifact.artifact_kind}
                    </span>
                  </td>
                  <td className="px-4 py-3 font-body text-sm text-text-secondary">
                    {artifact.owner_kind}
                  </td>
                  <td className="px-4 py-3 font-body text-sm text-text-primary">
                    {getArtifactReference(artifact.metadata, artifact.owner_kind, artifact.owner_id)}
                  </td>
                  <td className="px-4 py-3 font-data text-[11px] text-text-muted">
                    {artifact.content_type}
                  </td>
                  <td className="px-4 py-3 text-right font-data text-[11px] text-text-secondary">
                    {formatBytes(artifact.size_bytes)}
                  </td>
                  <td className="px-4 py-3 text-right font-body text-xs text-text-muted">
                    {formatRelativeTime(artifact.created_at)}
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
        itemLabelSingular="artifact"
        itemLabelPlural="artifacts"
      />
    </div>
  );
}

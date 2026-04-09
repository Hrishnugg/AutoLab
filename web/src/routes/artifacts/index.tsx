import { useNavigate, useSearch } from '@tanstack/react-router';
import { useCallback, useMemo } from 'react';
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
  const artifactSummary = useMemo(() => {
    const kindCounts = new Map<string, number>();
    const ownerCounts = new Map<string, number>();
    let previewableCount = 0;

    for (const artifact of items) {
      kindCounts.set(artifact.artifact_kind, (kindCounts.get(artifact.artifact_kind) ?? 0) + 1);
      ownerCounts.set(artifact.owner_kind, (ownerCounts.get(artifact.owner_kind) ?? 0) + 1);
      if (
        artifact.content_type.startsWith('text/')
        || artifact.content_type.includes('json')
        || artifact.content_type.includes('markdown')
      ) {
        previewableCount += 1;
      }
    }

    const topKind = [...kindCounts.entries()].sort((left, right) => right[1] - left[1])[0];
    const topOwner = [...ownerCounts.entries()].sort((left, right) => right[1] - left[1])[0];

    return {
      topKind: topKind ? `${formatEnumLabel(topKind[0])} · ${topKind[1]}` : '—',
      topOwner: topOwner ? `${formatEnumLabel(topOwner[0])} · ${topOwner[1]}` : '—',
      previewableCount,
      latestCreatedAt: items[0]?.created_at,
    };
  }, [items]);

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

      <div className="grid gap-4 mb-6 md:grid-cols-3">
        <SummaryCard
          label="Top Kind"
          value={artifactSummary.topKind}
          note="Most common payload in the current window"
        />
        <SummaryCard
          label="Primary Owner"
          value={artifactSummary.topOwner}
          note="Dominant entity class producing artifacts"
        />
        <SummaryCard
          label="Previewable"
          value={`${artifactSummary.previewableCount}`}
          note={artifactSummary.latestCreatedAt
            ? `latest write ${formatRelativeTime(artifactSummary.latestCreatedAt)}`
            : 'No artifact writes yet'}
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
                    <p className="leading-snug">{formatEnumLabel(artifact.owner_kind)}</p>
                    <p className="font-data text-[10px] text-text-muted mt-1">
                      {artifact.owner_id.slice(0, 8)}
                    </p>
                  </td>
                  <td className="px-4 py-3 font-body text-sm text-text-primary">
                    <p className="leading-snug">
                      {getArtifactReference(artifact.metadata, artifact.owner_kind, artifact.owner_id)}
                    </p>
                    <p className="font-body text-[11px] text-text-muted mt-1">
                      {getArtifactSecondaryLabel(artifact)}
                    </p>
                  </td>
                  <td className="px-4 py-3 font-data text-[11px] text-text-muted break-all">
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

function SummaryCard({ label, value, note }: { label: string; value: string; note: string }) {
  return (
    <div className="glass-card p-4">
      <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
        {label}
      </p>
      <p className="font-editorial text-[24px] font-light text-text-primary leading-none mb-1">
        {value}
      </p>
      <p className="font-body text-[11px] text-text-muted leading-relaxed">
        {note}
      </p>
    </div>
  );
}

function formatEnumLabel(value: string): string {
  return value
    .replace(/_/g, ' ')
    .replace(/\b\w/g, (char) => char.toUpperCase());
}

function getArtifactSecondaryLabel(artifact: ArtifactRecord): string {
  const metadata = artifact.metadata ?? {};
  const reason = typeof metadata.reason === 'string' ? metadata.reason.replace(/_/g, ' ') : null;
  const scope = typeof metadata.scope === 'string' ? metadata.scope : null;
  const scopeRef = metadata.scope_ref;

  if (scope && typeof scopeRef === 'object' && scopeRef) {
    const typedScopeRef = scopeRef as Record<string, unknown>;
    const threadId = typeof typedScopeRef.thread_id === 'string' ? typedScopeRef.thread_id.slice(0, 8) : null;
    const proposalId = typeof typedScopeRef.proposal_id === 'string' ? typedScopeRef.proposal_id.slice(0, 8) : null;
    const bits = [
      scope,
      threadId ? `thread ${threadId}` : null,
      proposalId ? `proposal ${proposalId}` : null,
    ].filter(Boolean);
    if (reason) bits.push(reason);
    return bits.join(' · ');
  }

  if (reason) return reason;
  return `${formatEnumLabel(artifact.owner_kind)} owner`;
}

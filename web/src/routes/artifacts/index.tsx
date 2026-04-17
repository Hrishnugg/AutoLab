import { useNavigate, useSearch } from '@tanstack/react-router';
import { useCallback, useMemo } from 'react';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { LiveBadge } from '@/components/ui/live-badge';
import { formatRelativeTime } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import { EmptyState } from '@/components/ui/empty-state';
import { formatBytes, getArtifactReference, getKindPillClass } from './artifacts-constants';
import type { ArtifactRecord, ListArtifactsParams } from '@/types/artifacts';
import type { CursorPage } from '@/types/common';

const KIND_FILTERS = [
  { value: '', label: 'All Kinds' },
  { value: 'report_md', label: 'report_md' },
  { value: 'metrics_json', label: 'metrics_json' },
  { value: 'source_pdf', label: 'source_pdf' },
  { value: 'checkpoint', label: 'checkpoint' },
  { value: 'stdout_log', label: 'stdout_log' },
];

const OWNER_FILTERS = [
  { value: '', label: 'All Owners' },
  { value: 'experiment_run', label: 'experiment_run' },
  { value: 'report', label: 'report' },
];

async function fetchArtifactCatalog(): Promise<ArtifactRecord[]> {
  let cursor: string | undefined;
  const items: ArtifactRecord[] = [];

  for (let pageNumber = 0; pageNumber < 10; pageNumber += 1) {
    const page = await fetchApi<CursorPage<ArtifactRecord>>('/api/v1/artifacts', {
      limit: 200,
      cursor,
    } satisfies ListArtifactsParams);

    items.push(...page.items);
    if (!page.next_cursor) {
      break;
    }
    cursor = page.next_cursor;
  }

  return items;
}

export function ArtifactsPage() {
  const search = useSearch({ from: '/artifacts' });
  const navigate = useNavigate();
  useLiveSubscription({
    topics: ['artifacts', 'jobs'],
    queryKeys: [['artifacts']],
    fallbackIntervalMs: 15_000,
  });

  const filters = {
    artifact_kind: search.artifact_kind ?? '',
    owner_kind: search.owner_kind ?? '',
  };

  const setFilter = useCallback(
    (key: 'artifact_kind' | 'owner_kind', value: string) => {
      navigate({
        to: '/artifacts',
        search: {
          artifact_kind: key === 'artifact_kind' ? (value || undefined) : (filters.artifact_kind || undefined),
          owner_kind: key === 'owner_kind' ? (value || undefined) : (filters.owner_kind || undefined),
        },
        replace: true,
      });
    },
    [filters.artifact_kind, filters.owner_kind, navigate],
  );

  const clearFilters = useCallback(() => {
    navigate({ to: '/artifacts', search: {}, replace: true });
  }, [navigate]);

  const { data: catalog, isLoading } = useQuery({
    queryKey: ['artifacts', 'catalog'],
    queryFn: fetchArtifactCatalog,
  });

  const allArtifacts = catalog ?? [];
  const filtered = useMemo(
    () =>
      allArtifacts
        .filter((artifact) => !filters.artifact_kind || artifact.artifact_kind === filters.artifact_kind)
        .filter((artifact) => !filters.owner_kind || artifact.owner_kind === filters.owner_kind),
    [allArtifacts, filters.artifact_kind, filters.owner_kind],
  );

  const items = useMemo(() => {
    if (filters.artifact_kind || filters.owner_kind) {
      return filtered.slice(0, 8);
    }
    return buildRepresentativeArtifacts(filtered);
  }, [filtered, filters.artifact_kind, filters.owner_kind]);

  return (
    <div className="pb-8">
      <div className="px-1 pt-8">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
          System Outputs
        </p>
        <div className="mt-2 flex flex-wrap items-center gap-3">
          <h1 className="font-editorial text-[56px] font-light leading-none text-text-primary">
            {allArtifacts.length.toLocaleString()}
          </h1>
          <span className="mb-2 font-body text-sm text-text-secondary">artifacts stored</span>
          <LiveBadge compact />
        </div>
      </div>

      <div className="flex items-center gap-2 px-1 pt-6">
        {KIND_FILTERS.map((option) => (
          <FilterChip
            key={option.value || 'all-kinds'}
            label={option.label}
            active={filters.artifact_kind === option.value}
            onClick={() => setFilter('artifact_kind', option.value)}
          />
        ))}
        <div className="mx-2 h-4 w-px bg-black/10" />
        {OWNER_FILTERS.map((option) => (
          <FilterChip
            key={option.value || 'all-owners'}
            label={option.label}
            active={filters.owner_kind === option.value}
            onClick={() => setFilter('owner_kind', option.value)}
          />
        ))}
      </div>

      <div className="px-1 pt-5">
        <div className="rounded-2xl border border-white/60 bg-white/42 px-6 py-5 backdrop-blur-xl">
          {isLoading ? (
            <div className="py-20 text-center">
              <p className="font-body text-sm text-text-muted">Loading artifacts...</p>
            </div>
          ) : items.length === 0 ? (
            <EmptyState
              message="No artifacts match the current view"
              actionLabel={filters.artifact_kind || filters.owner_kind ? 'Clear filters' : undefined}
              onAction={filters.artifact_kind || filters.owner_kind ? clearFilters : undefined}
            />
          ) : (
            <>
              <div className="grid grid-cols-[120px_120px_minmax(0,1fr)_100px_70px_80px] items-center border-b border-black/6 pb-3">
                <HeaderCell>KIND</HeaderCell>
                <HeaderCell>OWNER</HeaderCell>
                <HeaderCell>REFERENCE</HeaderCell>
                <HeaderCell>CONTENT TYPE</HeaderCell>
                <HeaderCell align="right">SIZE</HeaderCell>
                <HeaderCell align="right">CREATED</HeaderCell>
              </div>

              {items.map((artifact) => {
                const goToArtifact = () => navigate({ to: '/artifacts/$artifactId', params: { artifactId: artifact.id } });
                return (
                <div
                  key={artifact.id}
                  role="button"
                  aria-label={`Open ${artifact.artifact_kind} artifact`}
                  onClick={goToArtifact}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter' || event.key === ' ') {
                      event.preventDefault();
                      goToArtifact();
                    }
                  }}
                  tabIndex={0}
                  className="grid cursor-pointer grid-cols-[120px_120px_minmax(0,1fr)_100px_70px_80px] items-center border-b border-black/3 py-3 transition-colors hover:bg-white/25 focus:bg-white/25 focus:outline-none"
                >
                  <div>
                    <span className={`inline-flex rounded-full px-2.5 py-1 font-data text-[11px] leading-none ${getKindPillClass(artifact.artifact_kind)}`}>
                      {artifact.artifact_kind}
                    </span>
                  </div>
                  <span className="truncate font-body text-[13px] leading-4 text-text-secondary">
                    {artifact.owner_kind}
                  </span>
                  <span className="truncate font-body text-[13px] leading-4 text-text-primary">
                    {getArtifactReference(artifact.metadata, artifact.owner_kind, artifact.owner_id)}
                  </span>
                  <span className="break-words font-data text-[11px] leading-[14px] text-text-secondary">
                    {artifact.content_type}
                  </span>
                  <span className="text-right font-data text-[11px] leading-[14px] text-text-primary">
                    {formatBytes(artifact.size_bytes)}
                  </span>
                  <span className="text-right font-body text-[11px] leading-[14px] text-text-muted">
                    {formatRelativeTime(artifact.created_at)}
                  </span>
                </div>
                );
              })}
            </>
          )}
        </div>
      </div>
    </div>
  );
}

function FilterChip({
  label,
  active,
  onClick,
}: {
  label: string;
  active: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`rounded-2xl border px-4 py-[7px] font-body text-[13px] transition-colors ${
        active
          ? 'border-white/70 bg-white/60 text-text-primary'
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

function buildRepresentativeArtifacts(items: ArtifactRecord[]): ArtifactRecord[] {
  const preferredOrder = [
    'report_md',
    'metrics_json',
    'source_pdf',
    'stderr_log',
    'checkpoint',
    'run_summary',
    'manifest',
    'stdout_log',
  ];
  const selected: ArtifactRecord[] = [];
  const selectedIds = new Set<string>();

  for (const kind of preferredOrder) {
    const match = items.find((item) => item.artifact_kind === kind);
    if (match) {
      selected.push(match);
      selectedIds.add(match.id);
    }
  }

  for (const item of items) {
    if (selectedIds.has(item.id)) {
      continue;
    }
    selected.push(item);
    if (selected.length === 8) {
      break;
    }
  }

  return selected.slice(0, 8);
}

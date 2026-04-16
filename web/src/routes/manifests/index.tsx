import { Link, useNavigate, useSearch } from '@tanstack/react-router';
import { useCallback, useMemo } from 'react';
import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { LiveBadge } from '@/components/ui/live-badge';
import { formatRelativeTime } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import type { CursorPage } from '@/types/common';
import type { ManifestListItem, ManifestRecord } from '@/types/manifest';
import type { ControlPlaneOverview } from '@/types/overview';

type ManifestScopeFilter = 'all' | 'global' | 'thread' | 'proposal';

const LIST_LIMIT = 6;

export function ManifestExplorerPage() {
  const search = useSearch({ from: '/manifests' });
  const navigate = useNavigate();
  const selectedScope = normalizeScope(search.scope);
  useLiveSubscription({
    topics: ['manifests', 'jobs', 'control-plane'],
    queryKeys: [['manifests'], ['jobs'], ['control-plane', 'overview']],
    fallbackIntervalMs: 30_000,
  });

  const setScope = useCallback(
    (scope: ManifestScopeFilter) => {
      navigate({
        to: '/manifests',
        search: scope === 'all' ? {} : { scope },
        replace: true,
      });
    },
    [navigate],
  );

  const { data: overviewData } = useQuery({
    queryKey: ['control-plane', 'overview'],
    queryFn: () => fetchApi<{ overview: ControlPlaneOverview }>('/api/v1/control-plane/overview'),
  });

  const { data: currentData, isLoading: currentLoading } = useQuery({
    queryKey: ['manifests', 'current'],
    queryFn: () => fetchApi<{ manifest: ManifestRecord | null }>('/api/v1/manifests/current'),
  });

  const { data: refreshJobsData } = useQuery({
    queryKey: ['jobs', 'manifest-refresh', 'summary'],
    queryFn: () => fetchApi<CursorPage<{ status: string }>>('/api/v1/jobs', {
      workflow_kind: 'manifest_refresh',
      limit: 100,
    }),
  });

  const {
    data: threadData,
    fetchNextPage: fetchNextThreads,
    hasNextPage: hasNextThreads,
    isFetchingNextPage: isFetchingNextThreads,
    isLoading: isLoadingThreads,
  } = useInfiniteQuery({
    queryKey: ['manifests', 'thread', 'list'],
    queryFn: ({ pageParam }) =>
      fetchApi<CursorPage<ManifestListItem>>('/api/v1/manifests', {
        scope: 'thread',
        latest_only: true,
        limit: LIST_LIMIT,
        cursor: pageParam || undefined,
      } as Record<string, string | number | boolean | undefined>),
    initialPageParam: '' as string,
    getNextPageParam: (lastPage) => lastPage.next_cursor ?? undefined,
    enabled: selectedScope === 'all' || selectedScope === 'thread',
  });

  const {
    data: proposalData,
    fetchNextPage: fetchNextProposals,
    hasNextPage: hasNextProposals,
    isFetchingNextPage: isFetchingNextProposals,
    isLoading: isLoadingProposals,
  } = useInfiniteQuery({
    queryKey: ['manifests', 'proposal', 'list'],
    queryFn: ({ pageParam }) =>
      fetchApi<CursorPage<ManifestListItem>>('/api/v1/manifests', {
        scope: 'proposal',
        latest_only: true,
        limit: LIST_LIMIT,
        cursor: pageParam || undefined,
      } as Record<string, string | number | boolean | undefined>),
    initialPageParam: '' as string,
    getNextPageParam: (lastPage) => lastPage.next_cursor ?? undefined,
    enabled: selectedScope === 'all' || selectedScope === 'proposal',
  });

  const overview = overviewData?.overview;
  const currentManifest = currentData?.manifest ?? null;
  const threadItems = threadData?.pages.flatMap((page) => page.items) ?? [];
  const proposalItems = proposalData?.pages.flatMap((page) => page.items) ?? [];
  const pendingRefreshes = (refreshJobsData?.items ?? []).filter((job) => job.status !== 'succeeded').length;

  const proposalManifestCount = useMemo(() => {
    if (!overview) return proposalItems.length;
    return Math.max(
      overview.manifests.published_count
        - overview.manifests.published_global_count
        - overview.manifests.published_thread_count,
      0,
    );
  }, [overview, proposalItems.length]);

  const showGlobal = selectedScope === 'all' || selectedScope === 'global';
  const showThread = selectedScope === 'all' || selectedScope === 'thread';
  const showProposal = selectedScope === 'all' || selectedScope === 'proposal';

  return (
    <div className="pb-12">
      <div className="mb-8">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
          Working Memory Index
        </p>
        <div className="mb-4 flex flex-wrap items-center gap-3">
          <h1 className="font-editorial text-[42px] font-light leading-[1.06] tracking-[-0.02em] text-text-primary max-w-[1220px] text-balance">
            Working memory is scoped across the lab, not singular.
          </h1>
          <LiveBadge compact />
        </div>
        <p className="font-body text-sm text-text-secondary leading-relaxed max-w-[820px]">
          Open the current global manifest, jump into the latest memory snapshot for a thread,
          or inspect proposal-scoped context before review, council, or experiment work.
          This page is the chooser. The narrative reader comes after selection.
        </p>
      </div>

      <div className="flex flex-wrap gap-2 mb-6">
        {([
          ['all', 'All Scopes'],
          ['global', 'Global'],
          ['thread', 'Thread'],
          ['proposal', 'Proposal'],
        ] as const).map(([scope, label]) => (
          <button
            key={scope}
            onClick={() => setScope(scope)}
            className={`glass-pill font-body text-xs font-medium transition-all cursor-pointer ${
              selectedScope === scope
                ? 'text-coral bg-coral/10 border-b-2 border-coral'
                : 'text-text-secondary hover:text-text-primary'
            }`}
          >
            {label}
          </button>
        ))}
      </div>

      <div className="grid gap-4 mb-7 md:grid-cols-4">
        <SummaryCard label="Global" value={`${currentManifest ? 1 : 0}`} note="current canonical snapshot" />
        <SummaryCard label="Thread" value={`${overview?.manifests.published_thread_count ?? threadItems.length}`} note="active thread memory views" />
        <SummaryCard label="Proposal" value={`${proposalManifestCount}`} note="decision-scoped memory snapshots" />
        <SummaryCard label="Refresh" value={`${pendingRefreshes}`} note="pending manifest refresh jobs" accent />
      </div>

      {showGlobal && (
        <div className="glass-panel p-8 mb-6">
          {currentLoading ? (
            <p className="font-body text-sm text-text-muted">Loading current global manifest...</p>
          ) : currentManifest ? (
            <div className="flex gap-6 max-lg:flex-col">
              <div className="flex-1 min-w-0">
                <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-3">
                  Current Global Manifest
                </p>
                <h2 className="font-editorial text-[34px] font-light leading-[1.12] text-text-primary mb-4 max-w-[760px]">
                  {buildGlobalHeadline(currentManifest)}
                </h2>
                <p className="font-body text-sm text-text-secondary leading-relaxed max-w-[760px] mb-5">
                  This is the broadest context layer. Operators open it when they want the current
                  strategic state before reading thread or proposal memory in detail.
                </p>
                <div className="flex items-center gap-3 flex-wrap">
                  <span className="glass-pill font-body text-[10px] font-medium bg-forest/10 text-text-primary">
                    GLOBAL
                  </span>
                  <span className="font-data text-xs text-text-muted">Version {currentManifest.version}</span>
                  <span className="font-body text-xs text-text-muted">Published {formatRelativeTime(currentManifest.created_at)}</span>
                </div>
              </div>

              <div className="w-[320px] shrink-0 max-lg:w-full space-y-3">
                <div className="glass-card p-5">
                  <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-3">
                    Status Snapshot
                  </p>
                  <SnapshotRow label="Active threads" value={numberValue(currentManifest.payload?.status_snapshot?.active_thread_count)} />
                  <SnapshotRow label="Recent reports" value={numberValue(currentManifest.payload?.status_snapshot?.recent_report_count)} />
                  <SnapshotRow label="Discovery entries" value={numberValue(currentManifest.payload?.status_snapshot?.recent_discovery_count)} />
                </div>

                <Link
                  to="/manifests/$manifestId"
                  params={{ manifestId: currentManifest.id }}
                  className="glass-card p-4 flex items-center justify-between hover:bg-white/70 transition-colors"
                >
                  <div>
                    <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                      Open Latest
                    </p>
                    <p className="font-data text-xs text-text-muted mt-1">
                      manifest/global/v{currentManifest.version}
                    </p>
                  </div>
                  <span className="glass-pill font-body text-[11px] font-medium text-coral">Open</span>
                </Link>
              </div>
            </div>
          ) : (
            <p className="font-body text-sm text-text-muted">No global manifest has been published yet.</p>
          )}
        </div>
      )}

      <div className={`grid gap-5 ${showThread && showProposal ? 'lg:grid-cols-2' : 'grid-cols-1'}`}>
        {showThread && (
          <ManifestPanel
            label="Thread Manifests"
            title="Choose a thread to open its latest working memory."
            description="Use this when planning, backlog review, or portfolio governance depends on the current narrative state of a thread."
            tags={['active only', 'has open escalations', 'latest first']}
            items={threadItems}
            isLoading={isLoadingThreads}
            hasNextPage={!!hasNextThreads}
            isFetchingNextPage={isFetchingNextThreads}
            onLoadMore={() => fetchNextThreads()}
            emptyMessage="No thread manifests published yet."
            renderTitle={(item) => compactEntityName(item.thread_title || item.thread_slug || `thread/${shortId(item.thread_id)}`)}
            renderSubtitle={(item) => buildThreadSubtitle(item)}
          />
        )}

        {showProposal && (
          <ManifestPanel
            label="Proposal Manifests"
            title="Choose a proposal when review, council, or rerun decisions need scoped memory."
            description="Proposal manifests sit closer to decisions. They carry the proposal, source paper context, reviews, votes, findings, and latest experiment/report state."
            tags={['needs decision', 'approved', 'latest first']}
            items={proposalItems}
            isLoading={isLoadingProposals}
            hasNextPage={!!hasNextProposals}
            isFetchingNextPage={isFetchingNextProposals}
            onLoadMore={() => fetchNextProposals()}
            emptyMessage="No proposal manifests published yet."
            renderTitle={(item) => `PRO-${shortId(item.proposal_id)} · ${compactProposalTitle(item.proposal_title || 'untitled proposal')}`}
            renderSubtitle={(item) => buildProposalSubtitle(item)}
          />
        )}
      </div>
    </div>
  );
}

function ManifestPanel({
  label,
  title,
  description,
  tags,
  items,
  isLoading,
  hasNextPage,
  isFetchingNextPage,
  onLoadMore,
  emptyMessage,
  renderTitle,
  renderSubtitle,
}: {
  label: string;
  title: string;
  description: string;
  tags: string[];
  items: ManifestListItem[];
  isLoading: boolean;
  hasNextPage: boolean;
  isFetchingNextPage: boolean;
  onLoadMore: () => void;
  emptyMessage: string;
  renderTitle: (item: ManifestListItem) => string;
  renderSubtitle: (item: ManifestListItem) => string;
}) {
  const visibleItems = items.slice(0, 4);

  return (
    <div className="glass-panel p-6">
      <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-3">
        {label}
      </p>
      <h2 className="font-editorial text-[32px] font-light leading-tight text-text-primary mb-3 max-w-[560px]">
        {title}
      </h2>
      <p className="font-body text-sm text-text-secondary leading-relaxed max-w-[560px] mb-5">
        {description}
      </p>
      <div className="flex flex-wrap gap-2 mb-4">
        {tags.map((tag) => (
          <span key={tag} className="glass-pill font-body text-xs font-medium text-text-secondary">
            {tag}
          </span>
        ))}
      </div>

      {isLoading ? (
        <p className="font-body text-sm text-text-muted">Loading manifests...</p>
      ) : items.length === 0 ? (
        <p className="font-body text-sm text-text-muted">{emptyMessage}</p>
      ) : (
        <div className="space-y-3">
          {visibleItems.map((item, index) => (
            <Link
              key={item.id}
              to="/manifests/$manifestId"
              params={{ manifestId: item.id }}
              className="glass-card p-4 flex items-start justify-between gap-4 hover:bg-white/70 transition-colors"
            >
              <div className="min-w-0">
                <p className="font-body text-sm text-text-primary leading-snug truncate">
                  {renderTitle(item)}
                </p>
                <p className="font-body text-xs text-text-muted mt-1 truncate">
                  {renderSubtitle(item)}
                </p>
                {index === 0 && (
                  <p className="font-body text-xs text-text-muted mt-2">
                    {item.source_ref_count} linked record{item.source_ref_count === 1 ? '' : 's'}
                  </p>
                )}
              </div>
              <div className="shrink-0 text-right">
                <p className={`font-body text-xs ${index === 0 ? 'text-coral font-medium' : 'text-text-muted'}`}>
                  {index === 0 ? 'Open latest' : formatRelativeTime(item.created_at)}
                </p>
              </div>
            </Link>
          ))}
        </div>
      )}

      {hasNextPage && (
        <div className="mt-4">
          <button
            onClick={onLoadMore}
            disabled={isFetchingNextPage}
            className="glass-pill font-body text-xs font-medium text-text-secondary hover:text-text-primary transition-colors cursor-pointer disabled:opacity-50"
          >
            {isFetchingNextPage ? 'Loading…' : `Load more ${label.toLowerCase()}`}
          </button>
        </div>
      )}
    </div>
  );
}

function SummaryCard({
  label,
  value,
  note,
  accent = false,
}: {
  label: string;
  value: string;
  note: string;
  accent?: boolean;
}) {
  return (
    <div className="glass-panel p-5">
      <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-4">
        {label}
      </p>
      <div className="flex items-baseline gap-2">
        <span className={`font-editorial text-[36px] font-light leading-none ${accent ? 'text-coral' : 'text-text-primary'}`}>
          {value}
        </span>
        <span className="font-body text-sm text-text-secondary">{note}</span>
      </div>
    </div>
  );
}

function SnapshotRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between py-1.5">
      <span className="font-body text-sm text-text-secondary">{label}</span>
      <span className="font-data text-xs text-text-primary">{value}</span>
    </div>
  );
}

function normalizeScope(scope: unknown): ManifestScopeFilter {
  switch (scope) {
    case 'global':
    case 'thread':
    case 'proposal':
      return scope;
    default:
      return 'all';
  }
}

function shortId(value: string | null | undefined): string {
  if (!value) return 'unknown';
  return value.slice(0, 8);
}

function numberValue(value: unknown): string {
  return typeof value === 'number' ? `${value}` : '—';
}

function trimManifestSummary(summary: string): string {
  const sentences = summary.split(/(?<=[.!?])\s+/).filter(Boolean);
  const compact = sentences.slice(0, 2).join(' ');
  return compact.length > 280 ? `${compact.slice(0, 277)}...` : compact;
}

function buildGlobalHeadline(manifest: ManifestRecord): string {
  const stableHeadline = 'Portfolio memory for the whole lab, rebuilt from active threads, recent reports, and fresh discovery signals.';
  return manifest.summary ? stableHeadline : trimManifestSummary(manifest.summary);
}

function buildThreadSubtitle(item: ManifestListItem): string {
  const snapshot = item.status_snapshot ?? {};
  const parts = [
    pluralize(numberFromSnapshot(snapshot, 'proposal_count'), 'proposal'),
    escalationLabel(numberFromSnapshot(snapshot, 'active_escalation_count')),
    `version ${item.version}`,
  ].filter(Boolean);
  return parts.join(' · ');
}

function buildProposalSubtitle(item: ManifestListItem): string {
  const snapshot = item.status_snapshot ?? {};
  const status = stringFromSnapshot(snapshot, 'proposal_status') || item.status;
  const parts = [
    compactEntityName(item.thread_title || 'unlinked thread'),
    formatEnumLabel(status),
    `version ${item.version}`,
  ].filter(Boolean);
  return parts.join(' · ');
}

function compactEntityName(value: string): string {
  return value
    .replace(/^Thread:\s*/i, '')
    .replace(/-[a-f0-9]{8}$/i, '');
}

function compactProposalTitle(value: string): string {
  const compact = value.replace(/^Reproduce and extend:\s*/i, '');
  return compact.length > 34 ? `${compact.slice(0, 33).trimEnd()}…` : compact;
}

function numberFromSnapshot(snapshot: Record<string, unknown> | null | undefined, key: string): number | null {
  if (!snapshot) return null;
  const value = snapshot[key];
  return typeof value === 'number' ? value : null;
}

function stringFromSnapshot(snapshot: Record<string, unknown> | null | undefined, key: string): string {
  if (!snapshot) return '';
  const value = snapshot[key];
  return typeof value === 'string' ? value : '';
}

function escalationLabel(value: number | null): string {
  if (value === null) return '';
  if (value <= 0) return 'no escalations';
  return pluralize(value, 'active escalation');
}

function pluralize(value: number | null, label: string): string {
  if (value === null) return '';
  return `${value} ${label}${value === 1 ? '' : 's'}`;
}

function formatEnumLabel(value: string): string {
  return value
    .replace(/_/g, ' ')
    .replace(/\b\w/g, (char) => char.toUpperCase());
}

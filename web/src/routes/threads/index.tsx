import { Link, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import type { ManifestRecord } from '@/types/manifest';

interface ThreadDetailResponse {
  thread: {
    thread: {
      id: string;
      slug: string;
      title: string;
      goal: string;
      status: string;
      domain: string;
      priority: number;
      current_manifest_id?: string | null;
      metadata?: Record<string, unknown>;
    };
    allocation?: {
      portfolio_tier: string;
      queue_priority: number;
      dispatch_policy: string;
      target_budget_cents: number;
    } | null;
    latest_proposal?: { id: string; title: string; status: string; revision_number: number } | null;
    latest_experiment?: { id: string; name: string; status: string; cost_cents: number } | null;
    latest_report?: { id: string; title: string; summary: string; status: string; created_at: string } | null;
    active_program?: {
      plan?: {
        summary?: string;
        trigger_kind?: string;
      } | null;
    } | null;
    backlog_status_counts?: Record<string, number>;
    program_revision_count?: number;
    active_revision_request_count?: number;
  };
}

type ThreadRecord = ThreadDetailResponse['thread']['thread'];

const STATUS_BG: Record<string, string> = {
  active: 'bg-forest/80 text-white',
  paused: 'bg-coral/80 text-white',
  stalled: 'bg-coral/80 text-white',
  completed: 'bg-text-muted/60 text-white',
};

function asRecord(value: unknown): Record<string, unknown> | null {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return null;
  return value as Record<string, unknown>;
}

function readString(record: Record<string, unknown> | null, key: string): string | null {
  const value = record?.[key];
  return typeof value === 'string' && value.length > 0 ? value : null;
}

function formatThreadStatus(status: string): string {
  return status.charAt(0).toUpperCase() + status.slice(1);
}

function getMetadataValue(thread: ThreadRecord, key: string): string | null {
  const value = thread.metadata?.[key];
  return typeof value === 'string' && value.length > 0 ? value : null;
}

function getSeedReference(thread: ThreadRecord): string | null {
  const canonicalURL = getMetadataValue(thread, 'canonical_url');
  if (canonicalURL) {
    try {
      const parsed = new URL(canonicalURL);
      return parsed.hostname.includes('github.com')
        ? parsed.pathname.replace(/^\/+/, '')
        : canonicalURL;
    } catch {
      return canonicalURL;
    }
  }

  return getMetadataValue(thread, 'seed_research_item_id');
}

function compactTitle(value: string | null | undefined): string {
  if (!value) return 'Untitled';
  return value.replace(/^Thread:\s*/i, '').trim();
}

export function ThreadOverviewPage() {
  const { threadId } = useParams({ from: '/threads/$threadId' });

  const { data, isLoading, isError } = useQuery({
    queryKey: ['threads', 'detail', threadId],
    queryFn: () => fetchApi<ThreadDetailResponse>(`/api/v1/threads/${threadId}`),
  });

  const detail = data?.thread;

  const { data: manifestData } = useQuery({
    queryKey: ['thread-manifest', detail?.thread.current_manifest_id],
    queryFn: () =>
      fetchApi<{ manifest: ManifestRecord }>(`/api/v1/manifests/${detail?.thread.current_manifest_id}`),
    enabled: Boolean(detail?.thread.current_manifest_id),
  });

  if (isLoading) {
    return (
      <div className="py-24 text-center">
        <p className="font-body text-sm text-text-muted">Loading thread...</p>
      </div>
    );
  }

  if (isError || !detail) {
    return (
      <div className="py-24 text-center">
        <p className="font-body text-sm text-coral">Failed to load thread</p>
        <Link
          to="/entities"
          search={{ tab: 'threads' }}
          className="mt-2 inline-block font-body text-xs text-text-secondary underline"
        >
          Back to threads
        </Link>
      </div>
    );
  }

  const thread = detail.thread;
  const allocation = detail.allocation ?? null;
  const latestProposal = detail.latest_proposal ?? null;
  const latestExperiment = detail.latest_experiment ?? null;
  const latestReport = detail.latest_report ?? null;
  const activeProgram = detail.active_program?.plan ?? null;
  const backlogStatusCounts = detail.backlog_status_counts ?? {};
  const totalBacklog = Object.values(backlogStatusCounts).reduce((sum, count) => sum + count, 0);
  const readyBacklog = backlogStatusCounts.ready ?? 0;
  const seedReference = getSeedReference(thread);

  const manifestPayload = asRecord(manifestData?.manifest.payload as unknown);
  const manifestRecords = asRecord(manifestPayload?.records);
  const sourceItem = asRecord(manifestRecords?.source_research_item);
  const recentDiscoveries = Array.isArray(manifestRecords?.recent_discoveries)
    ? (manifestRecords?.recent_discoveries as unknown[]).map((item) => asRecord(item)).filter((item): item is Record<string, unknown> => !!item)
    : [];
  const sourceLabel = sourceItem
    ? `${readString(sourceItem, 'source') ?? 'source'} · ${compactTitle(readString(sourceItem, 'title'))}`
    : `${thread.domain} · seed`;

  const relatedCards = [
    activeProgram?.summary
      ? {
          title: 'Active program',
          subtitle: activeProgram.summary,
          tone: 'text-text-muted',
        }
      : null,
    totalBacklog > 0
      ? {
          title: 'Backlog pulse',
          subtitle: `${readyBacklog} ready · ${totalBacklog} tracked items`,
          tone: 'text-text-muted',
        }
      : recentDiscoveries[0]
        ? {
            title: compactTitle(readString(recentDiscoveries[0], 'title')),
            subtitle: readString(recentDiscoveries[0], 'body') ?? 'Recent discovery',
            tone: 'text-text-muted',
          }
        : null,
  ].filter(Boolean) as Array<{ title: string; subtitle: string; tone: string }>;

  const researchItemCount = seedReference ? 1 : 0;
  const proposalCount = latestProposal ? 1 : 0;
  const experimentCount = latestExperiment ? 1 : 0;
  const reportCount = latestReport ? 1 : 0;
  const ownerLabel = activeProgram?.trigger_kind ? activeProgram.trigger_kind : 'architect';

  return (
    <div className="pb-12">
      <div className="mb-8">
        <div className="mb-3 flex items-center gap-3 flex-wrap">
          <span
            className={`rounded-full px-4 py-1.5 font-body text-xs font-medium ${
              STATUS_BG[thread.status] ?? 'bg-white/50 text-text-secondary'
            }`}
          >
            {formatThreadStatus(thread.status)}
          </span>
          <span className="font-data text-xs text-text-muted">thread/{thread.slug}</span>
          <span className="font-body text-xs text-text-muted">
            priority {allocation?.queue_priority ?? thread.priority} · {thread.domain}
          </span>
        </div>

        <h1 className="mb-3 font-editorial text-[42px] font-light leading-tight text-text-primary">
          {compactTitle(thread.title)}
        </h1>

        {thread.goal && (
          <p className="max-w-[780px] font-body text-sm leading-relaxed text-text-secondary">
            {thread.goal}
          </p>
        )}
      </div>

      <div className="glass-panel mb-6 p-6">
        <h2 className="mb-5 font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
          Research Lineage
        </h2>
        <div className="grid gap-4 lg:grid-cols-[1.08fr_1.04fr_0.92fr_0.92fr_0.92fr]">
          <LineageColumn label="Seed">
            {seedReference ? (
              <LineageCard title={seedReference} subtitle={sourceLabel} dashed />
            ) : (
              <p className="py-2 font-body text-xs text-text-muted">Seed metadata unavailable</p>
            )}
          </LineageColumn>

          <LineageColumn label="Related">
            {relatedCards.length > 0 ? (
              relatedCards.map((card) => (
                <LineageCard key={card.title} title={card.title} subtitle={card.subtitle} subtitleColor={card.tone} />
              ))
            ) : (
              <p className="py-2 font-body text-xs text-text-muted">No related context yet</p>
            )}
          </LineageColumn>

          <LineageColumn label="Proposals">
            {latestProposal ? (
              <Link to="/proposals/$proposalId" params={{ proposalId: latestProposal.id }} className="block">
                <LineageCard
                  title={compactTitle(latestProposal.title)}
                  subtitle={`revision ${latestProposal.revision_number} · ${latestProposal.status}`}
                  subtitleColor={
                    latestProposal.status === 'approved'
                      ? 'text-forest'
                      : latestProposal.status === 'council_required'
                        ? 'text-coral'
                        : 'text-text-muted'
                  }
                />
              </Link>
            ) : (
              <p className="py-2 font-body text-xs text-text-muted">No proposal yet</p>
            )}
          </LineageColumn>

          <LineageColumn label="Experiments">
            {latestExperiment ? (
              <Link to="/experiments/$experimentId" params={{ experimentId: latestExperiment.id }} className="block">
                <LineageCard
                  title={latestExperiment.name}
                  subtitle={`${latestExperiment.status} · $${(latestExperiment.cost_cents / 100).toFixed(2)}`}
                  subtitleColor={
                    latestExperiment.status === 'running'
                      ? 'text-forest'
                      : latestExperiment.status === 'failed'
                        ? 'text-coral'
                        : 'text-text-muted'
                  }
                />
              </Link>
            ) : (
              <p className="py-2 font-body text-xs text-text-muted">No experiment yet</p>
            )}
          </LineageColumn>

          <LineageColumn label="Reports">
            {latestReport ? (
              <LineageCard
                title={latestReport.title}
                subtitle={`${latestReport.status} · ${latestReport.created_at}`}
                subtitleColor={latestReport.status === 'published' ? 'text-forest' : 'text-text-muted'}
              />
            ) : (
              <p className="py-2 font-body text-xs text-text-muted">No report yet</p>
            )}
          </LineageColumn>
        </div>
      </div>

      <div className="flex gap-5 max-lg:flex-col">
        <div className="glass-panel flex-1 min-w-0 p-6">
          <h2 className="mb-4 font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
            {latestReport ? 'Latest Report' : 'Program Summary'}
          </h2>
          {latestReport ? (
            <>
              <h3 className="mb-3 font-editorial text-[26px] font-light leading-snug text-text-primary">
                {latestReport.title}
              </h3>
              <p className="mb-4 font-body text-sm leading-relaxed text-text-secondary">
                {latestReport.summary}
              </p>
              <div className="flex items-center gap-3 flex-wrap">
                <span className="glass-pill bg-forest/10 font-body text-[10px] font-medium text-forest">
                  {latestReport.status}
                </span>
                <span className="font-body text-xs text-text-muted">
                  via chronicler
                </span>
              </div>
            </>
          ) : activeProgram?.summary ? (
            <>
              <p className="mb-4 font-body text-sm leading-relaxed text-text-secondary">
                {activeProgram.summary}
              </p>
              <div className="flex items-center gap-3 flex-wrap">
                {activeProgram.trigger_kind && (
                  <span className="glass-pill font-body text-[10px] font-medium text-text-secondary">
                    trigger · {activeProgram.trigger_kind}
                  </span>
                )}
              </div>
            </>
          ) : (
            <p className="py-4 font-body text-sm text-text-muted">
              No report or program summary available for this thread.
            </p>
          )}
        </div>

        <div className="glass-panel w-[340px] shrink-0 p-6 max-lg:w-full">
          <h2 className="mb-4 font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
            Thread Stats
          </h2>
          <div className="space-y-3">
            <StatRow label="Research items" value={researchItemCount} />
            <StatRow label="Proposals" value={proposalCount} />
            <StatRow label="Experiments" value={experimentCount} />
            <StatRow label="Reports" value={reportCount} />
            <StatRow
              label="Total cost"
              value={`$${((latestExperiment?.cost_cents ?? allocation?.target_budget_cents ?? 0) / 100).toFixed(2)}`}
            />
            <StatRow label="Owner" value={ownerLabel} />
          </div>
        </div>
      </div>
    </div>
  );
}

function LineageColumn({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="min-w-0">
      <p className="mb-2 font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-muted">
        {label}
      </p>
      <div className="space-y-2">{children}</div>
    </div>
  );
}

function LineageCard({
  title,
  subtitle,
  subtitleColor,
  dashed,
}: {
  title: string;
  subtitle: string;
  subtitleColor?: string;
  dashed?: boolean;
}) {
  return (
    <div
      className={`glass-card p-3 ${dashed ? 'border border-dashed border-black/12' : ''}`}
    >
      <p className="mb-1 font-body text-sm font-medium leading-snug text-text-primary">{title}</p>
      <p className={`font-body text-[11px] leading-relaxed ${subtitleColor ?? 'text-text-muted'}`}>
        {subtitle}
      </p>
    </div>
  );
}

function StatRow({ label, value }: { label: string; value: string | number }) {
  return (
    <div className="flex items-baseline justify-between gap-4">
      <span className="font-body text-sm text-text-secondary">{label}</span>
      <span className="font-body text-sm font-medium text-text-primary">{String(value)}</span>
    </div>
  );
}

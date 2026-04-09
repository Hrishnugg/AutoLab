import { Link, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { truncateId } from '@/lib/format';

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

export function ThreadOverviewPage() {
  const { threadId } = useParams({ from: '/threads/$threadId' });

  const { data, isLoading, isError } = useQuery({
    queryKey: ['threads', 'detail', threadId],
    queryFn: () => fetchApi<ThreadDetailResponse>(`/api/v1/threads/${threadId}`),
  });

  if (isLoading) {
    return <div className="py-24 text-center"><p className="font-body text-sm text-text-muted">Loading thread...</p></div>;
  }

  if (isError || !data) {
    return (
      <div className="py-24 text-center">
        <p className="font-body text-sm text-coral">Failed to load thread</p>
        <Link to="/entities" search={{ tab: 'threads' }} className="font-body text-xs text-text-secondary underline mt-2 inline-block">Back to threads</Link>
      </div>
    );
  }

  const detail = data.thread;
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

  return (
    <div className="pb-12">
      <div className="mb-8">
        <div className="flex items-center gap-3 mb-3 flex-wrap">
          <span className={`px-4 py-1.5 rounded-full font-body text-xs font-medium ${STATUS_BG[thread.status] ?? 'bg-white/50 text-text-secondary'}`}>
            {formatThreadStatus(thread.status)}
          </span>
          <span className="font-data text-xs text-text-muted">thread/{thread.slug}</span>
          <span className="font-body text-xs text-text-muted">priority {allocation?.queue_priority ?? thread.priority} · {thread.domain}</span>
          {thread.current_manifest_id && (
            <Link
              to="/manifests/$manifestId"
              params={{ manifestId: thread.current_manifest_id }}
              className="font-body text-xs text-coral hover:text-coral/80 transition-colors"
            >
              manifest {truncateId(thread.current_manifest_id)}
            </Link>
          )}
        </div>

        <h1 className="font-editorial text-[42px] font-light leading-tight text-text-primary mb-3">
          {thread.title}
        </h1>

        {thread.goal && (
          <p className="font-body text-sm text-text-secondary leading-relaxed max-w-[760px]">
            {thread.goal}
          </p>
        )}
      </div>

      <div className="glass-panel p-6 mb-6">
        <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-5">
          Research Lineage
        </h2>
        <div className="grid gap-4 lg:grid-cols-[1fr_1.15fr_1fr_1fr]">
          <LineageColumn label="Seed">
            {seedReference ? (
              <LineageCard title={seedReference} subtitle={thread.domain} />
            ) : (
              <p className="font-body text-xs text-text-muted py-2">Seed metadata unavailable</p>
            )}
          </LineageColumn>

          <LineageColumn label="Program">
            {activeProgram?.summary ? (
              <LineageCard
                title="Active program"
                subtitle={activeProgram.summary}
              />
            ) : (
              <p className="font-body text-xs text-text-muted py-2">No active program summary</p>
            )}
          </LineageColumn>

          <LineageColumn label="Proposals">
            {latestProposal ? (
              <Link to="/proposals/$proposalId" params={{ proposalId: latestProposal.id }} className="block">
                <LineageCard
                  title={latestProposal.title}
                  subtitle={`revision ${latestProposal.revision_number} · ${latestProposal.status}`}
                  subtitleColor={latestProposal.status === 'approved' ? 'text-forest' : latestProposal.status === 'council_required' ? 'text-coral' : undefined}
                />
              </Link>
            ) : (
              <p className="font-body text-xs text-text-muted py-2">None</p>
            )}
          </LineageColumn>

          <LineageColumn label="Experiments / Reports">
            {latestExperiment ? (
              <Link to="/experiments/$experimentId" params={{ experimentId: latestExperiment.id }} className="block">
                <LineageCard
                  title={latestExperiment.name}
                  subtitle={`${latestExperiment.status} · $${(latestExperiment.cost_cents / 100).toFixed(2)}`}
                  subtitleColor={latestExperiment.status === 'running' ? 'text-forest' : latestExperiment.status === 'failed' ? 'text-coral' : undefined}
                />
              </Link>
            ) : latestReport ? (
              <LineageCard
                title={latestReport.title}
                subtitle={`${latestReport.status} · ${latestReport.created_at}`}
              />
            ) : (
              <p className="font-body text-xs text-text-muted py-2">No experiment or report yet</p>
            )}
          </LineageColumn>
        </div>
      </div>

      <div className="flex gap-5 max-lg:flex-col">
        <div className="glass-panel p-6 flex-1 min-w-0">
          <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-4">
            {latestReport ? 'Latest Report' : 'Program Summary'}
          </h2>
          {latestReport ? (
            <>
              <h3 className="font-editorial text-xl font-light text-text-primary leading-snug mb-3">
                {latestReport.title}
              </h3>
              <p className="font-body text-sm text-text-secondary leading-relaxed mb-4">
                {latestReport.summary}
              </p>
              <div className="flex items-center gap-3 flex-wrap">
                <span className="glass-pill font-body text-[10px] font-medium bg-forest/10 text-forest">
                  {latestReport.status}
                </span>
              </div>
            </>
          ) : activeProgram?.summary ? (
            <>
              <p className="font-body text-sm text-text-secondary leading-relaxed mb-4">
                {activeProgram.summary}
              </p>
              {activeProgram.trigger_kind && (
                <span className="glass-pill font-body text-[10px] font-medium text-text-secondary">
                  trigger · {activeProgram.trigger_kind}
                </span>
              )}
            </>
          ) : (
            <p className="font-body text-sm text-text-muted py-4">No report or program summary available for this thread</p>
          )}
        </div>

        <div className="glass-panel p-6 w-[340px] shrink-0 max-lg:w-full">
          <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-4">
            Thread Stats
          </h2>
          <div className="space-y-3">
            <StatRow label="Backlog items" value={totalBacklog} />
            <StatRow label="Ready items" value={readyBacklog} />
            <StatRow label="Program revisions" value={detail.program_revision_count ?? 0} />
            <StatRow label="Revision requests" value={detail.active_revision_request_count ?? 0} />
            {allocation && (
              <>
                <StatRow label="Tier" value={allocation.portfolio_tier} />
                <StatRow label="Budget" value={`$${(allocation.target_budget_cents / 100).toFixed(2)}`} />
                <StatRow label="Dispatch" value={allocation.dispatch_policy} />
              </>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

function LineageColumn({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="min-w-0">
      <p className="font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-muted mb-2">{label}</p>
      <div className="space-y-2">{children}</div>
    </div>
  );
}

function LineageCard({ title, subtitle, subtitleColor }: { title: string; subtitle: string; subtitleColor?: string }) {
  return (
    <div className="glass-card p-3 border border-dashed border-white/40">
      <p className="font-body text-sm font-medium text-text-primary leading-snug mb-1">{title}</p>
      <p className={`font-body text-[11px] leading-relaxed ${subtitleColor ?? 'text-text-muted'}`}>{subtitle}</p>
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

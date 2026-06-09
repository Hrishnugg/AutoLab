import { useNavigate, useSearch } from '@tanstack/react-router';
import { useCallback, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { fetchApi, postApi } from '@/lib/api-client';
import { formatApiError, formatRelativeTime, truncateId } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import { StatusDot } from '@/components/ui/status-dot';
import { EmptyState } from '@/components/ui/empty-state';
import type { ThreadListItem, ProposalListItem, ReportListItem } from '@/types/entities';
import type { ExperimentListItem } from '@/types/experiments';
import type { JobStatus } from '@/types/jobs';

type EntityTab = 'threads' | 'proposals' | 'experiments' | 'reports';

const TABS: { value: EntityTab; label: string }[] = [
  { value: 'threads', label: 'Threads' },
  { value: 'proposals', label: 'Proposals' },
  { value: 'experiments', label: 'Experiments' },
  { value: 'reports', label: 'Reports' },
];

const TIER_COLORS: Record<string, string> = {
  moonshot: 'bg-amber/15 text-amber',
  core: 'bg-white/40 text-text-secondary',
  micro: 'bg-white/40 text-text-secondary',
};

const STATUS_PILL: Record<string, string> = {
  active: 'bg-forest/10 text-forest',
  paused: 'bg-coral/10 text-coral',
  stalled: 'bg-coral/10 text-coral',
  completed: 'bg-text-muted/10 text-text-muted',
  pending: 'bg-amber/10 text-amber',
  council_required: 'bg-amber/10 text-amber',
  approved: 'bg-forest/10 text-forest',
  rejected: 'bg-coral/10 text-coral',
  under_review: 'bg-amber/10 text-amber',
  published: 'bg-forest/10 text-forest',
  draft: 'bg-white/40 text-text-secondary',
};

const ENTITY_HUB_ROW_LIMIT = 7;

function formatCents(cents: number): string {
  return `$${(cents / 100).toFixed(2)}`;
}

function formatStatusLabel(value: string): string {
  return value
    .split('_')
    .filter(Boolean)
    .map((token) => token.charAt(0).toUpperCase() + token.slice(1))
    .join(' ');
}

export function EntityListsPage() {
  const search = useSearch({ from: '/entities' });
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [reportActionError, setReportActionError] = useState<string | null>(null);
  const tab = (search.tab as EntityTab) || 'threads';
  useLiveSubscription({
    topics: ['threads', 'proposals', 'experiments', 'reports'],
    queryKeys: [['threads'], ['proposals'], ['experiments'], ['reports']],
    throttleMs: 15_000,
    fallbackIntervalMs: 15_000,
  });

  const { data: threadsData, isLoading: threadsLoading } = useQuery({
    queryKey: ['threads', 'list'],
    queryFn: () => fetchApi<{ items: ThreadListItem[] }>('/api/v1/threads', { limit: 50 }),
  });
  const { data: proposalsData, isLoading: proposalsLoading } = useQuery({
    queryKey: ['proposals', 'list'],
    queryFn: () => fetchApi<{ items: ProposalListItem[] }>('/api/v1/proposals', { limit: 50 }),
  });
  const { data: experimentsData, isLoading: experimentsLoading } = useQuery({
    queryKey: ['experiments', 'list', {}],
    queryFn: () => fetchApi<{ items: ExperimentListItem[] }>('/api/v1/experiments', { limit: 50 }),
  });
  const { data: reportsData, isLoading: reportsLoading } = useQuery({
    queryKey: ['reports', 'list'],
    queryFn: () => fetchApi<{ items: ReportListItem[] }>('/api/v1/reports', { limit: 50 }),
  });

  const threads = threadsData?.items ?? [];
  const proposals = proposalsData?.items ?? [];
  const experiments = experimentsData?.items ?? [];
  const reports = reportsData?.items ?? [];

  const publishReportMutation = useMutation({
    mutationFn: (reportId: string) => postApi(`/api/v1/admin/reports/${reportId}/publish`),
    onMutate: () => {
      setReportActionError(null);
    },
    onSuccess: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['reports'] }),
        queryClient.invalidateQueries({ queryKey: ['threads'] }),
        queryClient.invalidateQueries({ queryKey: ['manifests'] }),
        queryClient.invalidateQueries({ queryKey: ['control-plane'] }),
        queryClient.invalidateQueries({ queryKey: ['audit'] }),
      ]);
    },
    onError: (error) => {
      setReportActionError(formatApiError(error, 'Publish report failed'));
    },
  });

  const setTab = useCallback(
    (t: EntityTab) => {
      navigate({ to: '/entities', search: { tab: t }, replace: true });
    },
    [navigate],
  );

  const summary = useMemo(
    () => ({
      activeThreads: threads.filter((item) => item.status === 'active').length,
      heldThreads: threads.filter((item) => item.allocation.dispatch_policy === 'hold').length,
      councilProposals: proposals.filter((item) => item.status === 'council_required').length,
      successfulExperiments: experiments.filter((item) => item.latest_run_status === 'succeeded').length,
      draftReports: reports.filter((item) => item.status === 'draft').length,
      publishedReports: reports.filter((item) => item.status === 'published').length,
      totalReports: reports.length,
    }),
    [threads, proposals, experiments, reports],
  );

  const proposalCountByThread = useMemo(() => {
    const counts = new Map<string, number>();
    proposals.forEach((proposal) => {
      counts.set(proposal.thread_id, (counts.get(proposal.thread_id) ?? 0) + 1);
    });
    return counts;
  }, [proposals]);

  const experimentCountByThread = useMemo(() => {
    const proposalToThread = new Map(proposals.map((proposal) => [proposal.id, proposal.thread_id]));
    const counts = new Map<string, number>();
    experiments.forEach((experiment) => {
      const threadId = proposalToThread.get(experiment.proposal_id);
      if (!threadId) return;
      counts.set(threadId, (counts.get(threadId) ?? 0) + 1);
    });
    return counts;
  }, [experiments, proposals]);

  return (
    <div>
      {/* Header */}
      <div className="mb-5">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
          Research Entities
        </p>
        <h1 className="font-editorial text-[44px] font-light leading-tight text-text-primary">
          Threads & Proposals
        </h1>
      </div>

      {/* Tab pills */}
      <div className="flex items-center gap-2 mb-4">
        {TABS.map((t) => (
          <button
            key={t.value}
            onClick={() => setTab(t.value)}
            className={`glass-pill min-h-[36px] font-body text-[15px] font-medium transition-all cursor-pointer ${
              tab === t.value ? 'bg-white/70 text-text-primary shadow-sm' : 'text-text-secondary hover:text-text-primary'
            }`}
          >
            {t.label}
          </button>
        ))}
      </div>

      <div className="grid grid-cols-4 gap-3 mb-5">
        <SummaryCard label="Active Threads" value={summary.activeThreads} tone="forest" detail={`${summary.heldThreads} held`} />
        <SummaryCard label="Council Queue" value={summary.councilProposals} tone="amber" detail="awaiting decision" />
        <SummaryCard label="Successful Runs" value={summary.successfulExperiments} tone="forest" detail="latest outcomes" />
        <SummaryCard label="Reports" value={summary.totalReports} tone="forest" detail={`${summary.publishedReports} published · ${summary.draftReports} draft`} />
      </div>

      {/* Tab content */}
      {tab === 'threads' && (
        <ThreadsTab
          items={threads}
          isLoading={threadsLoading}
          proposalCountByThread={proposalCountByThread}
          experimentCountByThread={experimentCountByThread}
        />
      )}
      {tab === 'proposals' && <ProposalsTab items={proposals} isLoading={proposalsLoading} />}
      {tab === 'experiments' && <ExperimentsTab items={experiments} isLoading={experimentsLoading} />}
      {tab === 'reports' && (
        <ReportsTab
          items={reports}
          isLoading={reportsLoading}
          actionError={reportActionError}
          publishPendingId={publishReportMutation.isPending ? publishReportMutation.variables : undefined}
          onPublishDraft={(reportId) => publishReportMutation.mutate(reportId)}
        />
      )}
    </div>
  );
}

/* ── Threads Tab ── */

function ThreadsTab({
  items,
  isLoading,
  proposalCountByThread,
  experimentCountByThread,
}: {
  items: ThreadListItem[];
  isLoading: boolean;
  proposalCountByThread: Map<string, number>;
  experimentCountByThread: Map<string, number>;
}) {
  const navigate = useNavigate();
  const visibleItems = items.slice(0, ENTITY_HUB_ROW_LIMIT);

  if (isLoading) return <Loading />;
  if (items.length === 0) return <div className="glass-panel p-1"><EmptyState message="No threads found" /></div>;

  return (
    <div className="glass-panel p-1">
      <table className="w-full">
        <thead>
          <tr className="border-b border-white/30">
            <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[200px]">Thread</th>
            <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[70px]">Status</th>
            <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Tier</th>
            <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[70px]">Dispatch</th>
            <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[50px]">Pri</th>
            <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Budget</th>
            <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[50px]">Props</th>
            <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[50px]">Exps</th>
            <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Updated</th>
          </tr>
        </thead>
        <tbody>
          {visibleItems.map((t) => (
            <tr
              key={t.id}
              onClick={() => navigate({ to: '/threads/$threadId', params: { threadId: t.id } })}
              onKeyDown={(e) => {
                if (e.key === 'Enter') navigate({ to: '/threads/$threadId', params: { threadId: t.id } });
              }}
              tabIndex={0}
              className="border-b border-white/20 hover:bg-white/30 transition-colors cursor-pointer focus:outline-none focus:bg-white/25"
            >
              <td className="px-4 py-3">
                <p className="font-body text-sm font-medium text-text-primary">{compactThreadSlug(t.slug)}</p>
                <p className="font-body text-xs text-text-muted truncate max-w-[220px]">{stripThreadPrefix(t.title)}</p>
              </td>
              <td className="px-4 py-3">
                <span className={`inline-block px-2.5 py-0.5 rounded-md font-body text-[11px] font-medium ${STATUS_PILL[t.status] ?? 'bg-white/40 text-text-secondary'}`}>
                  {formatStatusLabel(t.status).toLowerCase()}
                </span>
              </td>
              <td className="px-4 py-3">
                <span className={`inline-block px-2.5 py-0.5 rounded-md font-body text-[11px] font-medium ${TIER_COLORS[t.allocation.portfolio_tier] ?? 'bg-white/40 text-text-secondary'}`}>
                  {t.allocation.portfolio_tier}
                </span>
              </td>
              <td className={`px-4 py-3 font-body text-xs ${t.allocation.dispatch_policy === 'hold' ? 'text-coral font-medium' : 'text-text-secondary'}`}>
                {t.allocation.dispatch_policy}
              </td>
              <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">{t.allocation.queue_priority}</td>
              <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">{formatCents(t.allocation.target_budget_cents)}</td>
              <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">{proposalCountByThread.get(t.id) ?? 0}</td>
              <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">{experimentCountByThread.get(t.id) ?? 0}</td>
              <td className="px-4 py-3 text-right font-body text-xs text-text-muted">{formatRelativeTime(t.updated_at)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {items.length > visibleItems.length && (
        <div className="flex justify-end px-4 py-3">
          <p className="font-body text-xs text-text-muted">
            Showing {visibleItems.length} of {items.length} threads
          </p>
        </div>
      )}
    </div>
  );
}

/* ── Proposals Tab ── */

function ProposalsTab({
  items,
  isLoading,
}: {
  items: ProposalListItem[];
  isLoading: boolean;
}) {
  const navigate = useNavigate();
  const visibleItems = items.slice(0, ENTITY_HUB_ROW_LIMIT);

  if (isLoading) return <Loading />;
  if (items.length === 0) return <div className="glass-panel p-1"><EmptyState message="No proposals found" /></div>;

  return (
    <div className="glass-panel p-1">
      <table className="w-full">
        <thead>
          <tr className="border-b border-white/30">
            <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Title</th>
            <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Status</th>
            <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[70px]">Reviews</th>
            <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[90px]">Updated</th>
          </tr>
        </thead>
        <tbody>
          {visibleItems.map((p) => (
            <tr
              key={p.id}
              onClick={() => navigate({ to: '/proposals/$proposalId', params: { proposalId: p.id } })}
              onKeyDown={(e) => {
                if (e.key === 'Enter') navigate({ to: '/proposals/$proposalId', params: { proposalId: p.id } });
              }}
              tabIndex={0}
              className="border-b border-white/20 hover:bg-white/30 transition-colors cursor-pointer focus:outline-none focus:bg-white/25"
            >
              <td className="px-4 py-3">
                <p className="font-body text-sm text-text-primary">{p.title}</p>
                <p className="font-data text-[10px] text-text-muted">{truncateId(p.id)}</p>
              </td>
              <td className="px-4 py-3">
                <span className={`inline-block px-2.5 py-0.5 rounded-md font-body text-[11px] font-medium ${STATUS_PILL[p.status] ?? 'bg-white/40 text-text-secondary'}`}>
                  {formatStatusLabel(p.status).toLowerCase()}
                </span>
              </td>
              <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">{p.review_count}</td>
              <td className="px-4 py-3 text-right font-body text-xs text-text-muted">{formatRelativeTime(p.updated_at)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {items.length > visibleItems.length && (
        <div className="flex justify-end px-4 py-3">
          <p className="font-body text-xs text-text-muted">
            Showing {visibleItems.length} of {items.length} proposals
          </p>
        </div>
      )}
    </div>
  );
}

/* ── Experiments Tab ── */

function ExperimentsTab({
  items,
  isLoading,
}: {
  items: ExperimentListItem[];
  isLoading: boolean;
}) {
  const navigate = useNavigate();
  const visibleItems = items.slice(0, ENTITY_HUB_ROW_LIMIT);

  if (isLoading) return <Loading />;
  if (items.length === 0) return <div className="glass-panel p-1"><EmptyState message="No experiments found" /></div>;

  return (
    <div className="glass-panel p-1">
      <table className="w-full">
        <thead>
          <tr className="border-b border-white/30">
            <th className="px-4 py-3 w-[40px]" />
            <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Name</th>
            <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[100px]">Provider</th>
            <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[90px]">Latest Run</th>
            <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[90px]">Updated</th>
          </tr>
        </thead>
        <tbody>
          {visibleItems.map((exp) => (
            <tr
              key={exp.id}
              onClick={() => navigate({ to: '/experiments/$experimentId', params: { experimentId: exp.id } })}
              tabIndex={0}
              className="border-b border-white/20 cursor-pointer hover:bg-white/30 transition-colors focus:outline-none focus:bg-white/25"
            >
              <td className="px-4 py-3"><StatusDot status={(exp.status || 'queued') as JobStatus} /></td>
              <td className="px-4 py-3 font-body text-sm text-text-primary">{exp.name}</td>
              <td className="px-4 py-3 font-body text-xs text-text-secondary truncate max-w-[120px]" title={exp.provider_name}>{exp.provider_name}</td>
              <td className="px-4 py-3 font-body text-xs text-text-secondary">{exp.latest_run_status ? formatStatusLabel(exp.latest_run_status).toLowerCase() : '—'}</td>
              <td className="px-4 py-3 text-right font-body text-xs text-text-muted">{formatRelativeTime(exp.updated_at)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {items.length > visibleItems.length && (
        <div className="flex justify-end px-4 py-3">
          <p className="font-body text-xs text-text-muted">
            Showing {visibleItems.length} of {items.length} experiments
          </p>
        </div>
      )}
    </div>
  );
}

/* ── Reports Tab ── */

function ReportsTab({
  items,
  isLoading,
  actionError,
  publishPendingId,
  onPublishDraft,
}: {
  items: ReportListItem[];
  isLoading: boolean;
  actionError: string | null;
  publishPendingId?: string;
  onPublishDraft: (reportId: string) => void;
}) {
  const visibleItems = items.slice(0, ENTITY_HUB_ROW_LIMIT);

  if (isLoading) return <Loading />;
  if (items.length === 0) return <div className="glass-panel p-1"><EmptyState message="No reports found" /></div>;

  return (
    <div className="glass-panel p-1">
      {actionError && (
        <p className="px-4 py-3 font-body text-xs text-coral" role="alert">
          {actionError}
        </p>
      )}
      <table className="w-full">
        <thead>
          <tr className="border-b border-white/30">
            <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Title</th>
            <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Status</th>
            <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[110px]">Action</th>
            <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[90px]">Created</th>
          </tr>
        </thead>
        <tbody>
          {visibleItems.map((r) => {
            const isDraft = r.status === 'draft';
            const isPublishing = publishPendingId === r.id;
            return (
              <tr key={r.id} className="border-b border-white/20 hover:bg-white/30 transition-colors">
                <td className="px-4 py-3">
                  <p className="font-body text-sm text-text-primary">{r.title}</p>
                  <p className="font-body text-xs text-text-muted truncate max-w-[600px]">{r.summary}</p>
                </td>
                <td className="px-4 py-3">
                  <span className={`inline-block px-2.5 py-0.5 rounded-md font-body text-[11px] font-medium ${STATUS_PILL[r.status] ?? 'bg-white/40 text-text-secondary'}`}>
                    {formatStatusLabel(r.status).toLowerCase()}
                  </span>
                </td>
                <td className="px-4 py-3 text-right">
                  {isDraft ? (
                    <button
                      type="button"
                      disabled={Boolean(publishPendingId)}
                      onClick={() => onPublishDraft(r.id)}
                      className="rounded-md border border-forest/25 bg-forest/10 px-2.5 py-1 font-body text-[11px] font-medium text-forest transition-colors hover:bg-forest/15 disabled:cursor-not-allowed disabled:opacity-50"
                    >
                      {isPublishing ? 'Publishing...' : 'Publish'}
                    </button>
                  ) : (
                    <span className="font-body text-[11px] text-text-muted">Published</span>
                  )}
                </td>
                <td className="px-4 py-3 text-right font-body text-xs text-text-muted">{formatRelativeTime(r.created_at)}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
      {items.length > visibleItems.length && (
        <div className="flex justify-end px-4 py-3">
          <p className="font-body text-xs text-text-muted">
            Showing {visibleItems.length} of {items.length} reports
          </p>
        </div>
      )}
    </div>
  );
}

function Loading() {
  return (
    <div className="py-16 text-center">
      <p className="font-body text-sm text-text-muted">Loading...</p>
    </div>
  );
}

function SummaryCard({
  label,
  value,
  tone,
  detail,
}: {
  label: string;
  value: number;
  tone: 'forest' | 'amber';
  detail: string;
}) {
  const toneClass = tone === 'amber' ? 'text-amber' : 'text-forest';

  return (
    <div className="glass-card px-5 py-3.5">
      <p className={`font-editorial text-[26px] font-light leading-none ${toneClass}`}>
        {value.toLocaleString()}
      </p>
      <p className="font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-secondary mt-2">
        {label}
      </p>
      <p className="font-body text-[11px] text-text-muted mt-1">{detail}</p>
    </div>
  );
}

function stripThreadPrefix(value: string): string {
  return value.replace(/^Thread:\s*/i, '');
}

function compactThreadSlug(value: string): string {
  return value.replace(/-[a-f0-9]{8}$/i, '');
}

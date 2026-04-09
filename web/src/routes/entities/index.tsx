import { useNavigate, useSearch } from '@tanstack/react-router';
import { useCallback } from 'react';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { formatRelativeTime, truncateId } from '@/lib/format';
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
  approved: 'bg-forest/10 text-forest',
  rejected: 'bg-coral/10 text-coral',
  under_review: 'bg-amber/10 text-amber',
  published: 'bg-forest/10 text-forest',
  draft: 'bg-white/40 text-text-secondary',
};

function formatCents(cents: number): string {
  return `$${(cents / 100).toFixed(2)}`;
}

export function EntityListsPage() {
  const search = useSearch({ from: '/entities' });
  const navigate = useNavigate();
  const tab = (search.tab as EntityTab) || 'threads';

  const setTab = useCallback(
    (t: EntityTab) => {
      navigate({ to: '/entities', search: { tab: t }, replace: true });
    },
    [navigate],
  );

  return (
    <div>
      {/* Header */}
      <div className="mb-6">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
          Research Entities
        </p>
        <h1 className="font-editorial text-[44px] font-light leading-tight text-text-primary">
          Threads & Proposals
        </h1>
      </div>

      {/* Tab pills */}
      <div className="flex items-center gap-2 mb-6">
        {TABS.map((t) => (
          <button
            key={t.value}
            onClick={() => setTab(t.value)}
            className={`glass-pill font-body text-sm font-medium transition-all cursor-pointer ${
              tab === t.value ? 'bg-white/70 text-text-primary shadow-sm' : 'text-text-secondary hover:text-text-primary'
            }`}
          >
            {t.label}
          </button>
        ))}
      </div>

      {/* Tab content */}
      {tab === 'threads' && <ThreadsTab />}
      {tab === 'proposals' && <ProposalsTab />}
      {tab === 'experiments' && <ExperimentsTab />}
      {tab === 'reports' && <ReportsTab />}
    </div>
  );
}

/* ── Threads Tab ── */

function ThreadsTab() {
  const { data, isLoading } = useQuery({
    queryKey: ['threads', 'list'],
    queryFn: () => fetchApi<{ items: ThreadListItem[] }>('/api/v1/threads', { limit: 50 }),
  });
  const items = data?.items ?? [];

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
            <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[50px]">Max ∥</th>
            <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Updated</th>
          </tr>
        </thead>
        <tbody>
          {items.map((t) => (
            <tr key={t.id} className="border-b border-white/20 hover:bg-white/30 transition-colors">
              <td className="px-4 py-3">
                <p className="font-body text-sm font-medium text-text-primary">{t.slug}</p>
                <p className="font-body text-xs text-text-muted">{t.title}</p>
              </td>
              <td className="px-4 py-3">
                <span className={`inline-block px-2.5 py-0.5 rounded-md font-body text-[11px] font-medium ${STATUS_PILL[t.status] ?? 'bg-white/40 text-text-secondary'}`}>
                  {t.status}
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
              <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">{t.allocation.max_parallel_experiments}</td>
              <td className="px-4 py-3 text-right font-body text-xs text-text-muted">{formatRelativeTime(t.updated_at)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/* ── Proposals Tab ── */

function ProposalsTab() {
  const { data, isLoading } = useQuery({
    queryKey: ['proposals', 'list'],
    queryFn: () => fetchApi<{ items: ProposalListItem[] }>('/api/v1/proposals', { limit: 50 }),
  });
  const items = data?.items ?? [];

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
          {items.map((p) => (
            <tr key={p.id} className="border-b border-white/20 hover:bg-white/30 transition-colors">
              <td className="px-4 py-3">
                <p className="font-body text-sm text-text-primary">{p.title}</p>
                <p className="font-data text-[10px] text-text-muted">{truncateId(p.id)}</p>
              </td>
              <td className="px-4 py-3">
                <span className={`inline-block px-2.5 py-0.5 rounded-md font-body text-[11px] font-medium ${STATUS_PILL[p.status] ?? 'bg-white/40 text-text-secondary'}`}>
                  {p.status}
                </span>
              </td>
              <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">{p.review_count}</td>
              <td className="px-4 py-3 text-right font-body text-xs text-text-muted">{formatRelativeTime(p.updated_at)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/* ── Experiments Tab ── */

function ExperimentsTab() {
  const navigate = useNavigate();
  const { data, isLoading } = useQuery({
    queryKey: ['experiments', 'list', {}],
    queryFn: () => fetchApi<{ items: ExperimentListItem[] }>('/api/v1/experiments', { limit: 50 }),
  });
  const items = data?.items ?? [];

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
          {items.map((exp) => (
            <tr
              key={exp.id}
              onClick={() => navigate({ to: '/experiments/$experimentId', params: { experimentId: exp.id } })}
              tabIndex={0}
              className="border-b border-white/20 cursor-pointer hover:bg-white/30 transition-colors focus:outline-none focus:bg-white/25"
            >
              <td className="px-4 py-3"><StatusDot status={(exp.status || 'queued') as JobStatus} /></td>
              <td className="px-4 py-3 font-body text-sm text-text-primary">{exp.name}</td>
              <td className="px-4 py-3 font-body text-xs text-text-secondary">{exp.provider_name}</td>
              <td className="px-4 py-3 font-body text-xs text-text-secondary">{exp.latest_run_status || '—'}</td>
              <td className="px-4 py-3 text-right font-body text-xs text-text-muted">{formatRelativeTime(exp.updated_at)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/* ── Reports Tab ── */

function ReportsTab() {
  const { data, isLoading } = useQuery({
    queryKey: ['reports', 'list'],
    queryFn: () => fetchApi<{ items: ReportListItem[] }>('/api/v1/reports', { limit: 50 }),
  });
  const items = data?.items ?? [];

  if (isLoading) return <Loading />;
  if (items.length === 0) return <div className="glass-panel p-1"><EmptyState message="No reports found" /></div>;

  return (
    <div className="glass-panel p-1">
      <table className="w-full">
        <thead>
          <tr className="border-b border-white/30">
            <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Title</th>
            <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Status</th>
            <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[90px]">Created</th>
          </tr>
        </thead>
        <tbody>
          {items.map((r) => (
            <tr key={r.id} className="border-b border-white/20 hover:bg-white/30 transition-colors">
              <td className="px-4 py-3">
                <p className="font-body text-sm text-text-primary">{r.title}</p>
                <p className="font-body text-xs text-text-muted truncate max-w-[600px]">{r.summary}</p>
              </td>
              <td className="px-4 py-3">
                <span className={`inline-block px-2.5 py-0.5 rounded-md font-body text-[11px] font-medium ${STATUS_PILL[r.status] ?? 'bg-white/40 text-text-secondary'}`}>
                  {r.status}
                </span>
              </td>
              <td className="px-4 py-3 text-right font-body text-xs text-text-muted">{formatRelativeTime(r.created_at)}</td>
            </tr>
          ))}
        </tbody>
      </table>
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

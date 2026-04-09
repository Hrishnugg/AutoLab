import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { formatRelativeTime } from '@/lib/format';
import { EmptyState } from '@/components/ui/empty-state';
import type { ControlPlaneOverview } from '@/types/overview';
import type {
  PortfolioPolicy,
  StrategicCouncilSession,
  StrategicCouncilVote,
  ThreadAllocationRecord,
} from '@/types/council';

const TIER_COLORS: Record<string, string> = {
  moonshot: 'bg-amber/15 text-amber',
  core: 'bg-white/40 text-text-secondary',
  micro: 'bg-forest/10 text-forest',
};

function formatCents(cents: number): string {
  return `$${(cents / 100).toFixed(2)}`;
}

export function StrategicCouncilPage() {
  const { data: overviewData } = useQuery({
    queryKey: ['control-plane', 'overview'],
    queryFn: () => fetchApi<{ overview: ControlPlaneOverview }>('/api/v1/control-plane/overview'),
    refetchInterval: 30_000,
  });

  const { data: policyData } = useQuery({
    queryKey: ['allocations', 'policy'],
    queryFn: () => fetchApi<{ policy: PortfolioPolicy | null }>('/api/v1/allocations/policy'),
  });

  const { data: sessionsData } = useQuery({
    queryKey: ['strategic-council', 'sessions'],
    queryFn: () => fetchApi<{ items: StrategicCouncilSession[] }>('/api/v1/strategic-council/sessions', { limit: 5 }),
  });

  const { data: allocationsData, isLoading: allocLoading } = useQuery({
    queryKey: ['allocations', 'threads'],
    queryFn: () => fetchApi<{ items: ThreadAllocationRecord[] }>('/api/v1/allocations/threads', { limit: 50 }),
  });

  const policy = policyData?.policy;
  const overview = overviewData?.overview;
  const sessions = sessionsData?.items ?? [];
  const allocations = allocationsData?.items ?? [];
  const latestSession = sessions[0];

  // Fetch votes for latest session
  const { data: votesData } = useQuery({
    queryKey: ['strategic-council', 'votes', latestSession?.id],
    queryFn: () => fetchApi<{ items: StrategicCouncilVote[] }>('/api/v1/strategic-council/votes', { session_id: latestSession!.id }),
    enabled: !!latestSession,
  });
  const votes = votesData?.items ?? [];

  const pendingSessions = overview?.governance.pending_strategic_sessions
    ?? sessions.filter((s) => s.status === 'pending' || s.status === 'voting').length;
  const resolvedSessions = sessions.filter((s) => s.status === 'resolved').length;
  const blockedSessions = sessions.filter((s) => s.status.startsWith('blocked')).length;
  const humanGateSessions = overview?.governance.human_gate_strategic_sessions
    ?? sessions.filter((s) => countHumanGateActions(s.human_gate_actions) > 0).length;
  const totalBudgetCents = allocations.reduce((sum, allocation) => sum + allocation.target_budget_cents, 0);
  const missingProviders = latestSession ? extractMissingProviders(latestSession.summary) : [];

  return (
    <div className="pb-12">
      {/* ── Header ── */}
      <div className="mb-8">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
          Portfolio Governance
        </p>
        <h1 className="font-editorial text-[44px] font-light leading-tight text-text-primary mb-2">
          Strategic Council
        </h1>
        <p className="font-body text-sm text-text-secondary">
          Multi-axis portfolio reviews, thread allocation decisions, and resource policy governance.
        </p>
      </div>

      {/* ── Summary Cards ── */}
      <div className="grid grid-cols-3 gap-5 mb-8">
        {/* Allocation Policy */}
        <div className="glass-panel p-6">
          <SectionLabel>Allocation Policy</SectionLabel>
          {policy ? (
            <>
              <div className="flex items-baseline gap-4 mt-3 mb-2">
                <div>
                  <span className="font-editorial text-[28px] font-light text-amber">{policy.moonshot_target_pct}%</span>
                  <p className="font-body text-[11px] text-text-muted">moonshot</p>
                </div>
                <div>
                  <span className="font-editorial text-[28px] font-light text-text-primary">{policy.core_target_pct}%</span>
                  <p className="font-body text-[11px] text-text-muted">core</p>
                </div>
                <div>
                  <span className="font-editorial text-[28px] font-light text-text-secondary">{policy.micro_target_pct}%</span>
                  <p className="font-body text-[11px] text-text-muted">micro</p>
                </div>
              </div>
              <p className="font-body text-[11px] text-text-muted">min active moonshots: {policy.min_active_moonshots}</p>
            </>
          ) : (
            <p className="font-body text-sm text-text-muted mt-3">No policy configured</p>
          )}
        </div>

        {/* Active Sessions */}
        <div className="glass-panel p-6">
          <SectionLabel>Active Sessions</SectionLabel>
          <div className="flex items-baseline gap-2 mt-3 mb-2">
            <span className="font-editorial text-[28px] font-light text-text-primary">{pendingSessions}</span>
            <span className="font-body text-sm text-text-secondary">pending reviews</span>
          </div>
          <div className="flex items-center gap-3">
            <span className="font-body text-[11px] text-text-muted">resolved {resolvedSessions}</span>
            <span className="font-body text-[11px] text-text-muted">blocked {blockedSessions}</span>
          </div>
        </div>

        {/* Human Gates */}
        <div className="glass-panel p-6">
          <SectionLabel>Human Gates</SectionLabel>
          <div className="flex items-baseline gap-2 mt-3 mb-2">
            <span className="font-editorial text-[28px] font-light text-text-primary">{humanGateSessions}</span>
            <span className="font-body text-sm text-text-secondary">awaiting operator</span>
          </div>
          <p className="font-body text-[11px] text-text-muted leading-relaxed">
            {humanGateSessions > 0
              ? 'Human-gated strategic actions are waiting for a council decision.'
              : blockedSessions > 0
                ? 'Council voting is configuration-blocked, not human-blocked.'
                : 'No active human-gated strategic actions.'}
          </p>
        </div>
      </div>

      {/* ── Recent Sessions ── */}
      <SectionLabel>Recent Sessions</SectionLabel>
      <div className="mt-3 mb-8">
        {latestSession ? (
          <div className="glass-panel p-6">
            {/* Session header */}
            <div className="flex items-center justify-between mb-3">
              <div className="flex items-center gap-3">
                <h3 className="font-body text-[15px] font-medium text-text-primary">
                  {formatSessionKind(latestSession.session_kind)} — {formatScopeRef(latestSession.scope_kind, latestSession.scope_ref)}
                </h3>
                <span className={`glass-pill text-[10px] font-medium ${getSessionStatusClass(latestSession.status)}`}>
                  {formatStatus(latestSession.status)}
                </span>
              </div>
              <span className="font-body text-xs text-text-muted">
                {formatRelativeTime(latestSession.created_at)} · round {latestSession.current_round}
              </span>
            </div>

            {/* Summary */}
            {latestSession.summary && (
              <p className="font-body text-sm text-text-secondary leading-relaxed mb-4 max-w-[800px]">
                {latestSession.summary}
              </p>
            )}

            {/* Vote cards */}
            {votes.length > 0 && (
              <div className="grid grid-cols-4 gap-3">
                {votes.slice(0, 4).map((vote) => (
                  <div key={vote.id} className="glass-card p-4">
                    <div className="flex items-center gap-1.5 mb-2">
                      <span className="font-body text-xs font-medium text-text-primary">{vote.primary_axis.replace(/_/g, ' ')}</span>
                      <span className="font-data text-[10px] text-text-muted">{vote.model_name}</span>
                    </div>
                    <div className="flex items-baseline gap-2 mb-1">
                      <span className="font-editorial text-2xl font-light text-text-primary">
                        {vote.axis_scores ? Math.round(Object.values(vote.axis_scores)[0] ?? 0) : '—'}
                      </span>
                      <span className={`font-body text-xs font-medium ${vote.recommendation === 'approve' ? 'text-forest' : vote.recommendation === 'revise' ? 'text-coral' : 'text-amber'}`}>
                        {vote.recommendation}
                      </span>
                    </div>
                    <p className="font-body text-[10px] text-text-muted">
                      conf {vote.confidence.toFixed(2)} · {vote.hard_veto ? 'VETO' : 'no veto'}
                    </p>
                  </div>
                ))}
              </div>
            )}

            {votes.length === 0 && missingProviders.length > 0 && (
              <div className="grid gap-4 lg:grid-cols-[1.3fr,0.9fr]">
                <div className="glass-card p-4">
                  <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
                    Provider Readiness
                  </p>
                  <p className="font-body text-sm text-text-secondary leading-relaxed mb-3">
                    Strategic voting is blocked until the missing council providers are configured for this environment.
                  </p>
                  <div className="flex flex-wrap gap-2">
                    {missingProviders.map((provider) => (
                      <span key={provider} className="glass-pill text-[11px] font-medium text-coral">
                        {provider}
                      </span>
                    ))}
                  </div>
                </div>

                <div className="glass-card p-4">
                  <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
                    Operator Note
                  </p>
                  <p className="font-body text-sm text-text-secondary leading-relaxed">
                    Once providers are available, the council can resume multi-axis scoring and emit allocation changes or human-gated actions.
                  </p>
                </div>
              </div>
            )}
          </div>
        ) : (
          <div className="glass-panel p-6">
            <EmptyState message="No council sessions yet" />
          </div>
        )}
      </div>

      {/* ── Thread Allocations ── */}
      <div className="flex items-center justify-between gap-4 mt-3 mb-3">
        <SectionLabel>Thread Allocations</SectionLabel>
        <span className="font-body text-xs text-text-muted">
          {allocations.length} threads · {formatCents(totalBudgetCents)} total budget
        </span>
      </div>
      <div className="glass-panel p-1">
        {allocLoading ? (
          <div className="py-16 text-center">
            <p className="font-body text-sm text-text-muted">Loading allocations...</p>
          </div>
        ) : allocations.length === 0 ? (
          <EmptyState message="No thread allocations" />
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-white/30">
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[160px]">Thread</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Tier</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[50px]">Pri</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[70px]">Dispatch</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Budget</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[50px]">Max ∥</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Source</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Actions</th>
              </tr>
            </thead>
            <tbody>
              {allocations.map((alloc) => (
                <tr key={alloc.thread_id} className="border-b border-white/20 hover:bg-white/30 transition-colors">
                  <td className="px-4 py-3">
                    <p className="font-body text-sm text-text-primary leading-snug">
                      {alloc.thread_slug || formatThreadTitle(alloc.thread_title)}
                    </p>
                    <p className="font-body text-[11px] text-text-muted mt-1">
                      {formatThreadTitle(alloc.thread_title)} · {alloc.thread_id.slice(0, 8)}
                    </p>
                  </td>
                  <td className="px-4 py-3">
                    <span className={`inline-block px-2.5 py-0.5 rounded-md font-body text-[11px] font-medium ${TIER_COLORS[alloc.portfolio_tier] ?? 'bg-white/40 text-text-secondary'}`}>
                      {alloc.portfolio_tier}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">
                    {alloc.queue_priority}
                  </td>
                  <td className={`px-4 py-3 font-body text-xs ${alloc.dispatch_policy === 'hold' ? 'text-coral font-medium' : 'text-text-secondary'}`}>
                    {alloc.dispatch_policy}
                  </td>
                  <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">
                    {formatCents(alloc.target_budget_cents)}
                  </td>
                  <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">
                    {alloc.max_parallel_experiments}
                  </td>
                  <td className="px-4 py-3">
                    <span className={`inline-block px-2 py-0.5 rounded-md font-body text-[10px] font-medium ${alloc.source_kind === 'override' ? 'bg-coral/10 text-coral' : 'bg-forest/10 text-forest'}`}>
                      {alloc.source_kind}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-right">
                    {alloc.override_id ? (
                      <div className="flex items-center justify-end gap-2">
                        <button
                          type="button"
                          disabled
                          title="Allocation override editing is not wired in the current frontend pass."
                          className="glass-pill font-body text-[11px] font-medium text-text-secondary opacity-60 cursor-not-allowed py-1 px-3"
                        >
                          Edit
                        </button>
                        <button
                          type="button"
                          disabled
                          title="Allocation override clearing is not wired in the current frontend pass."
                          className="glass-pill font-body text-[11px] font-medium text-coral opacity-60 cursor-not-allowed py-1 px-3"
                        >
                          Clear
                        </button>
                      </div>
                    ) : (
                      <button
                        type="button"
                        disabled
                        title="Allocation override controls are not wired in the current frontend pass."
                        className="glass-pill font-body text-[11px] font-medium text-text-secondary opacity-60 cursor-not-allowed py-1 px-3"
                      >
                        Override
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}

function SectionLabel({ children }: { children: React.ReactNode }) {
  return (
    <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
      {children}
    </h2>
  );
}

function countHumanGateActions(actions: unknown): number {
  if (Array.isArray(actions)) return actions.length;
  if (actions && typeof actions === 'object') return Object.keys(actions as Record<string, unknown>).length;
  return 0;
}

function formatStatus(status: string): string {
  return status.replace(/_/g, ' ');
}

function formatSessionKind(kind: string): string {
  return kind.replace(/_/g, ' ').replace(/\b\w/g, (char) => char.toUpperCase());
}

function formatScopeRef(scopeKind: string, scopeRef?: string | null): string {
  if (!scopeRef) return scopeKind;
  return `${scopeKind} ${scopeRef.slice(0, 8)}`;
}

function getSessionStatusClass(status: string): string {
  if (status === 'resolved') return 'bg-forest/10 text-forest';
  if (status.startsWith('blocked')) return 'bg-coral/10 text-coral';
  return 'bg-amber/10 text-amber';
}

function extractMissingProviders(summary: string): string[] {
  const marker = 'missing strategic council providers:';
  const lower = summary.toLowerCase();
  const markerIndex = lower.indexOf(marker);
  if (markerIndex === -1) return [];
  return summary
    .slice(markerIndex + marker.length)
    .split(',')
    .map((provider) => provider.trim())
    .filter(Boolean);
}

function formatThreadTitle(title: string): string {
  return title.replace(/^Thread:\s*/i, '');
}

import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { formatRelativeTime } from '@/lib/format';
import { EmptyState } from '@/components/ui/empty-state';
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

  const pendingSessions = sessions.filter((s) => s.status === 'pending' || s.status === 'voting').length;
  const resolvedSessions = sessions.filter((s) => s.status === 'resolved').length;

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
            <span className="font-editorial text-[28px] font-light text-text-primary">{sessions.length}</span>
            <span className="font-body text-sm text-text-secondary">sessions this week</span>
          </div>
          <div className="flex items-center gap-3">
            <span className="font-body text-[11px] text-text-muted">resolved {resolvedSessions}</span>
            <span className="font-body text-[11px] text-text-muted">pending {pendingSessions}</span>
          </div>
        </div>

        {/* Human Gates */}
        <div className="glass-panel p-6">
          <SectionLabel>Human Gates</SectionLabel>
          {(() => {
            const gated = sessions.filter((s) => s.human_gate_actions && (s.human_gate_actions as unknown[]).length > 0);
            return (
              <>
                <div className="flex items-baseline gap-2 mt-3 mb-2">
                  <span className="font-editorial text-[28px] font-light text-text-primary">{gated.length}</span>
                  <span className="font-body text-sm text-text-secondary">awaiting operator</span>
                </div>
                {gated[0] && (
                  <p className="font-body text-[11px] text-text-muted">{gated[0].summary.slice(0, 60)}...</p>
                )}
              </>
            );
          })()}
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
                  {latestSession.session_kind.replace(/_/g, ' ')} — {latestSession.scope_ref ?? latestSession.scope_kind}
                </h3>
                <span className={`glass-pill text-[10px] font-medium ${latestSession.status === 'resolved' ? 'bg-forest/10 text-forest' : 'bg-amber/10 text-amber'}`}>
                  {latestSession.status}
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
          </div>
        ) : (
          <div className="glass-panel p-6">
            <EmptyState message="No council sessions yet" />
          </div>
        )}
      </div>

      {/* ── Thread Allocations ── */}
      <SectionLabel>Thread Allocations</SectionLabel>
      <div className="glass-panel p-1 mt-3">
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
                  <td className="px-4 py-3 font-body text-sm text-text-primary">
                    {alloc.thread_slug || alloc.thread_title}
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
                        <button className="glass-pill font-body text-[11px] font-medium text-text-secondary cursor-pointer hover:text-text-primary transition-colors py-1 px-3">
                          Edit
                        </button>
                        <button className="glass-pill font-body text-[11px] font-medium text-coral cursor-pointer hover:bg-coral/10 transition-colors py-1 px-3">
                          Clear
                        </button>
                      </div>
                    ) : (
                      <button className="glass-pill font-body text-[11px] font-medium text-text-secondary cursor-pointer hover:text-text-primary transition-colors py-1 px-3">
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

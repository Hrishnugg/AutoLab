import { useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { deleteApi, fetchApi, postApi, putApi } from '@/lib/api-client';
import { LiveBadge } from '@/components/ui/live-badge';
import { formatRelativeTime } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import { EmptyState } from '@/components/ui/empty-state';
import type { ControlPlaneOverview } from '@/types/overview';
import type { ThreadListItem } from '@/types/entities';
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

interface AllocationOverrideDraft {
  portfolio_tier: string;
  queue_priority: string;
  dispatch_policy: string;
  target_budget_dollars: string;
  max_parallel_experiments: string;
  rationale: string;
}

interface ThreadBadgeResponse {
  thread: {
    thread: {
      id: string;
      slug: string;
      title: string;
    };
  };
}

function formatCents(cents: number): string {
  return `$${(cents / 100).toFixed(2)}`;
}

export function StrategicCouncilPage() {
  const queryClient = useQueryClient();
  useLiveSubscription({
    topics: ['council', 'allocations', 'threads', 'jobs', 'audit', 'control-plane'],
    queryKeys: [
      ['control-plane', 'overview'],
      ['allocations'],
      ['strategic-council'],
      ['threads'],
      ['jobs'],
      ['audit'],
    ],
    fallbackIntervalMs: 30_000,
  });
  const [editorThreadId, setEditorThreadId] = useState<string | null>(null);
  const [draft, setDraft] = useState<AllocationOverrideDraft | null>(null);
  const [actionState, setActionState] = useState<string | null>(null);
  const [actionFeedback, setActionFeedback] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);

  const { data: overviewData } = useQuery({
    queryKey: ['control-plane', 'overview'],
    queryFn: () => fetchApi<{ overview: ControlPlaneOverview }>('/api/v1/control-plane/overview'),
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

  const { data: threadsData } = useQuery({
    queryKey: ['threads', 'list', 'council'],
    queryFn: () => fetchApi<{ items: ThreadListItem[] }>('/api/v1/threads', { limit: 25 }),
  });

  const policy = policyData?.policy;
  const overview = overviewData?.overview;
  const sessions = sessionsData?.items ?? [];
  const allocations = allocationsData?.items ?? [];
  const threads = threadsData?.items ?? [];
  const latestSession = sessions[0];
  const sessionsThisWeek = sessions.length;

  const { data: votesData } = useQuery({
    queryKey: ['strategic-council', 'votes', latestSession?.id],
    queryFn: () => fetchApi<{ items: StrategicCouncilVote[] }>('/api/v1/strategic-council/votes', { session_id: latestSession!.id }),
    enabled: !!latestSession,
  });
  const votes = votesData?.items ?? [];

  const { data: latestSessionThreadData } = useQuery({
    queryKey: ['threads', 'detail', latestSession?.scope_ref, 'council'],
    queryFn: () => fetchApi<ThreadBadgeResponse>(`/api/v1/threads/${latestSession!.scope_ref}`),
    enabled: latestSession?.scope_kind === 'thread' && !!latestSession.scope_ref,
  });

  const pendingSessions = overview?.governance.pending_strategic_sessions
    ?? sessions.filter((session) => session.status === 'pending' || session.status === 'voting').length;
  const resolvedSessions = sessions.filter((session) => session.status === 'resolved').length;
  const blockedSessions = sessions.filter((session) => session.status.startsWith('blocked')).length;
  const humanGateSessions = overview?.governance.human_gate_strategic_sessions
    ?? sessions.filter((session) => countHumanGateActions(session.human_gate_actions) > 0).length;
  const missingProviders = latestSession ? extractMissingProviders(latestSession.summary) : [];
  const latestSessionThreadSlug = latestSessionThreadData?.thread.thread.slug;
  const latestSessionScopeLabel = latestSessionThreadSlug
    ? compactSlug(latestSessionThreadSlug)
    : latestSession
      ? formatScopeRef(latestSession.scope_kind, latestSession.scope_ref)
      : '';
  const editingAllocation = useMemo(
    () => buildDisplayAllocations(allocations, threads).find((allocation) => allocation.thread_id === editorThreadId) ?? null,
    [allocations, threads, editorThreadId],
  );
  const displayAllocations = useMemo(() => buildDisplayAllocations(allocations, threads).slice(0, 5), [allocations, threads]);
  const totalBudgetCents = displayAllocations.reduce((sum, allocation) => sum + allocation.target_budget_cents, 0);

  const resetMessages = () => {
    setActionFeedback(null);
    setActionError(null);
  };

  const invalidateCouncilData = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ['allocations'] }),
      queryClient.invalidateQueries({ queryKey: ['control-plane', 'overview'] }),
      queryClient.invalidateQueries({ queryKey: ['strategic-council'] }),
      queryClient.invalidateQueries({ queryKey: ['jobs'] }),
      queryClient.invalidateQueries({ queryKey: ['threads'] }),
      queryClient.invalidateQueries({ queryKey: ['audit'] }),
    ]);
  };

  const closeEditor = () => {
    setEditorThreadId(null);
    setDraft(null);
  };

  const openEditor = (allocation: ThreadAllocationRecord) => {
    resetMessages();
    setEditorThreadId(allocation.thread_id);
    setDraft({
      portfolio_tier: allocation.portfolio_tier,
      queue_priority: String(allocation.queue_priority),
      dispatch_policy: allocation.dispatch_policy,
      target_budget_dollars: centsToDollarsInput(allocation.target_budget_cents),
      max_parallel_experiments: String(allocation.max_parallel_experiments),
      rationale: allocation.override_id ? 'Adjusting manual override' : 'Operator override',
    });
  };

  const handleSaveOverride = async () => {
    if (!editingAllocation || !draft) return;

    const queuePriority = Number.parseInt(draft.queue_priority, 10);
    const maxParallel = Number.parseInt(draft.max_parallel_experiments, 10);
    const targetBudgetCents = dollarsInputToCents(draft.target_budget_dollars);

    if (!Number.isFinite(queuePriority) || queuePriority < 0) {
      setActionError('Queue priority must be a non-negative integer.');
      return;
    }
    if (!Number.isFinite(maxParallel) || maxParallel <= 0) {
      setActionError('Max parallel must be at least 1.');
      return;
    }
    if (targetBudgetCents < 0) {
      setActionError('Budget must be zero or greater.');
      return;
    }

    setActionState(`save:${editingAllocation.thread_id}`);
    resetMessages();

    try {
      await putApi(`/api/v1/admin/allocations/threads/${editingAllocation.thread_id}/override`, {
        portfolio_tier: draft.portfolio_tier,
        queue_priority: queuePriority,
        dispatch_policy: draft.dispatch_policy,
        target_budget_cents: targetBudgetCents,
        max_parallel_experiments: maxParallel,
        rationale: draft.rationale.trim(),
        updated_by: 'operator-ui',
      });
      await invalidateCouncilData();
      setActionFeedback(`Override saved for ${formatThreadTitle(editingAllocation.thread_title)}.`);
      closeEditor();
    } catch (error) {
      setActionError(error instanceof Error ? error.message : 'Failed to save override');
    } finally {
      setActionState(null);
    }
  };

  const handleClearOverride = async (allocation: ThreadAllocationRecord) => {
    setActionState(`clear:${allocation.thread_id}`);
    resetMessages();

    try {
      await deleteApi(`/api/v1/admin/allocations/threads/${allocation.thread_id}/override`);
      await invalidateCouncilData();
      setActionFeedback(`Override cleared for ${formatThreadTitle(allocation.thread_title)}.`);
      if (editorThreadId === allocation.thread_id) {
        closeEditor();
      }
    } catch (error) {
      setActionError(error instanceof Error ? error.message : 'Failed to clear override');
    } finally {
      setActionState(null);
    }
  };

  const handleReplan = async (allocation: ThreadAllocationRecord) => {
    setActionState(`replan:${allocation.thread_id}`);
    resetMessages();

    try {
      await postApi(`/api/v1/admin/threads/${allocation.thread_id}/replan`);
      await invalidateCouncilData();
      setActionFeedback(`Replan queued for ${formatThreadTitle(allocation.thread_title)}.`);
    } catch (error) {
      setActionError(error instanceof Error ? error.message : 'Failed to queue replan');
    } finally {
      setActionState(null);
    }
  };

  return (
    <div className="pb-12">
      <div className="mb-8">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
          Portfolio Governance
        </p>
        <div className="mb-2 flex flex-wrap items-center gap-3">
          <h1 className="font-editorial text-[44px] font-light leading-tight text-text-primary">
            Strategic Council
          </h1>
          <LiveBadge compact />
        </div>
        <p className="font-body text-sm text-text-secondary">
          Multi-axis portfolio reviews, thread allocation decisions, and resource policy governance.
        </p>
      </div>

      <div className="grid grid-cols-3 gap-5 mb-8">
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

        <div className="glass-panel p-6">
          <SectionLabel>Active Sessions</SectionLabel>
          <div className="flex items-baseline gap-2 mt-3 mb-2">
            <span className="font-editorial text-[28px] font-light text-text-primary">{sessionsThisWeek}</span>
            <span className="font-body text-sm text-text-secondary">sessions this week</span>
          </div>
          <div className="flex items-center gap-3">
            <span className="font-body text-[11px] text-text-muted">resolved {resolvedSessions}</span>
            <span className="font-body text-[11px] text-text-muted">
              {blockedSessions > 0 ? `blocked ${blockedSessions}` : `pending ${pendingSessions}`}
            </span>
          </div>
        </div>

        <div className="glass-panel p-6">
          <SectionLabel>Human Gates</SectionLabel>
          <div className="flex items-baseline gap-2 mt-3 mb-2">
            <span className="font-editorial text-[28px] font-light text-text-primary">{humanGateSessions}</span>
            <span className="font-body text-sm text-text-secondary">awaiting operator</span>
          </div>
          <p className="font-body text-[11px] text-text-muted leading-relaxed line-clamp-2">
            {humanGateSessions > 0
              ? `${humanGateSessions} strategic action${humanGateSessions === 1 ? '' : 's'} still needs operator resolution.`
              : blockedSessions > 0
                ? 'Council voting is configuration-blocked, not human-blocked.'
                : 'No active human-gated strategic actions.'}
          </p>
        </div>
      </div>

      <SectionLabel>Recent Sessions</SectionLabel>
      <div className="mt-3 mb-8">
        {latestSession ? (
          <div className="glass-panel p-6">
            <div className="flex items-center justify-between mb-3">
              <div className="flex items-center gap-3">
                <h3 className="font-body text-[15px] font-medium text-text-primary">
                  {formatSessionKind(latestSession.session_kind)} — {latestSessionScopeLabel}
                </h3>
                <span className={`glass-pill text-[10px] font-medium ${getSessionStatusClass(latestSession.status)}`}>
                  {formatStatus(latestSession.status)}
                </span>
              </div>
              <span className="font-body text-xs text-text-muted">
                {formatRelativeTime(latestSession.created_at)} · round {latestSession.current_round}
              </span>
            </div>

            {latestSession.summary && missingProviders.length === 0 && (
              <p className="font-body text-sm text-text-secondary leading-relaxed mb-4 max-w-[800px]">
                {latestSession.summary}
              </p>
            )}

            {missingProviders.length > 0 && (
              <p className="font-body text-sm text-text-secondary leading-relaxed mb-4 max-w-[860px]">
                Strategic voting for {latestSessionScopeLabel || 'this thread'} is blocked until the required provider seats are available.
                Configure the missing providers, then the council can resume scoring and allocation decisions.
              </p>
            )}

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
              <div className="space-y-4">
                <div className="grid gap-3 md:grid-cols-5">
                  {missingProviders.map((provider) => (
                    <div key={provider} className="glass-card p-4 min-h-[92px]">
                      <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
                        Provider Seat
                      </p>
                      <p className="font-body text-sm font-medium text-coral mb-1">
                        {provider}
                      </p>
                      <p className="font-body text-[11px] text-text-muted">
                        missing
                      </p>
                    </div>
                  ))}
                </div>

                <div className="glass-card px-4 py-3">
                  <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
                    Provider Readiness
                  </p>
                  <p className="font-body text-sm text-text-secondary leading-relaxed">
                    Strategic voting is blocked until the missing provider seats are configured. Once available, the council can resume scoring and emit allocation changes or human-gated actions.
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

      <div className="flex items-center justify-between gap-4 mt-3 mb-3">
        <SectionLabel>Thread Allocations</SectionLabel>
        <span className="font-body text-xs text-text-muted">
          {displayAllocations.length} threads · {formatCents(totalBudgetCents)} total budget
        </span>
      </div>

      {(actionFeedback || actionError) && (
        <div className={`glass-panel px-4 py-3 mb-3 ${actionError ? 'border border-coral/20' : ''}`}>
          <p className={`font-body text-sm ${actionError ? 'text-coral' : 'text-text-secondary'}`}>
            {actionError ?? actionFeedback}
          </p>
        </div>
      )}

      <div className="glass-panel p-1">
        {allocLoading ? (
          <div className="py-16 text-center">
            <p className="font-body text-sm text-text-muted">Loading allocations...</p>
          </div>
        ) : displayAllocations.length === 0 ? (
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
              {displayAllocations.map((allocation) => (
                <tr key={allocation.thread_id} className="border-b border-white/20 hover:bg-white/30 transition-colors">
                  <td className="px-4 py-3">
                    <p
                      className="max-w-[180px] truncate font-body text-sm text-text-primary leading-snug"
                      title={allocation.thread_slug || formatThreadTitle(allocation.thread_title)}
                    >
                      {compactSlug(allocation.thread_slug || formatThreadTitle(allocation.thread_title))}
                    </p>
                  </td>
                  <td className="px-4 py-3">
                    <span className={`inline-block px-2.5 py-0.5 rounded-md font-body text-[11px] font-medium ${TIER_COLORS[allocation.portfolio_tier] ?? 'bg-white/40 text-text-secondary'}`}>
                      {allocation.portfolio_tier}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">
                    {allocation.queue_priority}
                  </td>
                  <td className={`px-4 py-3 font-body text-xs ${allocation.dispatch_policy === 'hold' ? 'text-amber font-medium' : 'text-text-secondary'}`}>
                    {allocation.dispatch_policy}
                  </td>
                  <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">
                    {formatCents(allocation.target_budget_cents)}
                  </td>
                  <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">
                    {allocation.max_parallel_experiments}
                  </td>
                  <td className="px-4 py-3">
                    <span className={`inline-block px-2 py-0.5 rounded-md font-body text-[10px] font-medium ${getSourceKindClass(allocation.source_kind)}`}>
                      {formatSourceKind(allocation.source_kind)}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-right">
                    <div className="flex items-center justify-end gap-2">
                      <button
                        type="button"
                        onClick={() => openEditor(allocation)}
                        disabled={!!actionState}
                        className="glass-pill font-body text-[11px] font-medium text-text-secondary cursor-pointer hover:text-text-primary transition-colors py-1 px-3 disabled:opacity-50"
                      >
                        {allocation.override_id ? 'Edit' : 'Override'}
                      </button>
                      {allocation.override_id && (
                        <button
                          type="button"
                          onClick={() => void handleClearOverride(allocation)}
                          disabled={!!actionState}
                          className="glass-pill font-body text-[11px] font-medium text-coral cursor-pointer hover:bg-coral/10 transition-colors py-1 px-3 disabled:opacity-50"
                        >
                          {actionState === `clear:${allocation.thread_id}` ? 'Clearing…' : 'Clear'}
                        </button>
                      )}
                      <button
                        type="button"
                        onClick={() => void handleReplan(allocation)}
                        disabled={!!actionState}
                        className="glass-pill font-body text-[11px] font-medium text-text-secondary cursor-pointer hover:text-text-primary transition-colors py-1 px-3 disabled:opacity-50"
                      >
                        {actionState === `replan:${allocation.thread_id}` ? 'Queued…' : 'Replan'}
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      {editingAllocation && draft && (
        <div className="glass-panel p-6 mt-4">
          <div className="flex items-center justify-between gap-4 mb-5">
            <div>
              <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
                {editingAllocation.override_id ? 'Edit Override' : 'Create Override'}
              </p>
              <h3 className="font-editorial text-[28px] font-light text-text-primary">
                {formatThreadTitle(editingAllocation.thread_title)}
              </h3>
              <p className="font-body text-sm text-text-secondary mt-2">
                Manual overrides take precedence over strategic allocations until cleared.
              </p>
            </div>
            <button
              type="button"
              onClick={closeEditor}
              className="glass-pill font-body text-xs font-medium text-text-secondary hover:text-text-primary transition-colors"
            >
              Close
            </button>
          </div>

          <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-5">
            <FormField label="Tier">
              <select
                value={draft.portfolio_tier}
                onChange={(event) => setDraft({ ...draft, portfolio_tier: event.target.value })}
                className="w-full rounded-2xl bg-white/55 px-4 py-3 font-body text-sm text-text-primary outline-none"
              >
                <option value="moonshot">Moonshot</option>
                <option value="core">Core</option>
                <option value="micro">Micro</option>
              </select>
            </FormField>

            <FormField label="Dispatch">
              <select
                value={draft.dispatch_policy}
                onChange={(event) => setDraft({ ...draft, dispatch_policy: event.target.value })}
                className="w-full rounded-2xl bg-white/55 px-4 py-3 font-body text-sm text-text-primary outline-none"
              >
                <option value="eligible">Eligible</option>
                <option value="hold">Hold</option>
              </select>
            </FormField>

            <FormField label="Priority">
              <input
                type="number"
                min="0"
                value={draft.queue_priority}
                onChange={(event) => setDraft({ ...draft, queue_priority: event.target.value })}
                className="w-full rounded-2xl bg-white/55 px-4 py-3 font-data text-sm text-text-primary outline-none"
              />
            </FormField>

            <FormField label="Budget ($)">
              <input
                type="number"
                min="0"
                step="0.01"
                value={draft.target_budget_dollars}
                onChange={(event) => setDraft({ ...draft, target_budget_dollars: event.target.value })}
                className="w-full rounded-2xl bg-white/55 px-4 py-3 font-data text-sm text-text-primary outline-none"
              />
            </FormField>

            <FormField label="Max Parallel">
              <input
                type="number"
                min="1"
                value={draft.max_parallel_experiments}
                onChange={(event) => setDraft({ ...draft, max_parallel_experiments: event.target.value })}
                className="w-full rounded-2xl bg-white/55 px-4 py-3 font-data text-sm text-text-primary outline-none"
              />
            </FormField>
          </div>

          <div className="mt-4">
            <FormField label="Rationale">
              <textarea
                value={draft.rationale}
                onChange={(event) => setDraft({ ...draft, rationale: event.target.value })}
                rows={3}
                className="w-full rounded-3xl bg-white/55 px-4 py-3 font-body text-sm text-text-primary outline-none resize-none"
                placeholder="Why this override is necessary"
              />
            </FormField>
          </div>

          <div className="flex items-center justify-between gap-4 mt-5">
            <p className="font-body text-xs text-text-muted">
              Current effective allocation: {formatSourceKind(editingAllocation.source_kind)} · {formatCents(editingAllocation.target_budget_cents)} · {editingAllocation.dispatch_policy}
            </p>
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={closeEditor}
                className="glass-pill font-body text-xs font-medium text-text-secondary hover:text-text-primary transition-colors"
              >
                Cancel
              </button>
              <button
                type="button"
                onClick={() => void handleSaveOverride()}
                disabled={actionState === `save:${editingAllocation.thread_id}`}
                className="glass-pill bg-coral text-white font-body text-xs font-medium hover:opacity-90 transition-colors disabled:opacity-50"
              >
                {actionState === `save:${editingAllocation.thread_id}` ? 'Saving…' : 'Save Override'}
              </button>
            </div>
          </div>
        </div>
      )}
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

function compactSlug(value: string): string {
  const normalized = value.replace(/^thread:\s*/i, '');
  const withoutHash = normalized.replace(/-[a-f0-9]{8}$/i, '');
  return withoutHash;
}

function buildDisplayAllocations(
  allocations: ThreadAllocationRecord[],
  threads: ThreadListItem[],
): ThreadAllocationRecord[] {
  const allocationMap = new Map(allocations.map((allocation) => [allocation.thread_id, allocation]));

  const merged = threads.map((thread) => {
    const existing = allocationMap.get(thread.id);
    if (existing) return existing;

    return {
      thread_id: thread.id,
      thread_slug: thread.slug,
      thread_title: thread.title,
      portfolio_tier: thread.allocation.portfolio_tier,
      queue_priority: thread.allocation.queue_priority,
      dispatch_policy: thread.allocation.dispatch_policy,
      target_budget_cents: thread.allocation.target_budget_cents,
      max_parallel_experiments: thread.allocation.max_parallel_experiments,
      source_kind: 'strategic',
      override_id: null,
      created_at: thread.updated_at,
      updated_at: thread.updated_at,
    } satisfies ThreadAllocationRecord;
  });

  return merged.sort((left, right) => {
    if (right.queue_priority !== left.queue_priority) {
      return right.queue_priority - left.queue_priority;
    }
    return right.updated_at.localeCompare(left.updated_at);
  });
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

function formatSourceKind(sourceKind: string): string {
  return sourceKind.replace(/_/g, ' ');
}

function getSourceKindClass(sourceKind: string): string {
  if (sourceKind === 'manual_override') return 'bg-coral/10 text-coral';
  return 'bg-forest/10 text-forest';
}

function centsToDollarsInput(cents: number): string {
  return (cents / 100).toFixed(2);
}

function dollarsInputToCents(value: string): number {
  const parsed = Number.parseFloat(value);
  if (!Number.isFinite(parsed)) {
    return -1;
  }
  return Math.round(parsed * 100);
}

function FormField({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="block">
      <span className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2 block">
        {label}
      </span>
      {children}
    </label>
  );
}

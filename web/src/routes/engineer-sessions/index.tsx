import { Link } from '@tanstack/react-router';
import { useMemo, useState } from 'react';
import { EmptyState } from '@/components/ui/empty-state';
import { FilterPillGroup } from '@/components/ui/filter-bar';
import { LiveBadge } from '@/components/ui/live-badge';
import type { EngineerSessionSummary } from '@/lib/schemas/engineer';
import { useEngineerSessionsList } from '@/lib/use-engineer-session';
import {
  formatBytes,
  formatCents,
  formatInteger,
  formatShortDate,
  labelize,
  statusPillClass,
  truncateMiddle,
} from './utils';

const STATUS_OPTIONS = [
  { value: '', label: 'All' },
  { value: 'running', label: 'Running' },
  { value: 'completed', label: 'Completed' },
  { value: 'blocked', label: 'Blocked' },
  { value: 'budget_exceeded', label: 'Budget' },
  { value: 'timeout', label: 'Timeout' },
  { value: 'killed', label: 'Killed' },
];

export function EngineerSessionsPage() {
  const [status, setStatus] = useState('');
  const sessionsQuery = useEngineerSessionsList({ status, limit: 50 });
  const sessions = useMemo(() => sessionsQuery.data?.sessions ?? [], [sessionsQuery.data?.sessions]);
  const stats = useMemo(() => buildStats(sessions), [sessions]);

  return (
    <div>
      <div className="mb-8">
        <p className="mb-2 font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
          Engineer Control
        </p>
        <div className="flex flex-wrap items-end justify-between gap-6">
          <div className="max-w-[740px]">
            <div className="flex flex-wrap items-center gap-3">
              <h1 className="font-editorial text-[56px] font-light leading-none text-text-primary">
                Engineer Sessions
              </h1>
              <LiveBadge compact />
            </div>
            <p className="mt-3 max-w-[660px] font-body text-sm leading-relaxed text-text-secondary">
              Track v2 authoring workspaces, Critic status, OpenCode activity, and terminal outcomes across approved proposals.
            </p>
          </div>
          <div className="flex flex-wrap gap-3">
            <MetricCard label="Active" value={stats.active} tone="forest" />
            <MetricCard label="Reviewed" value={stats.reviewed} tone="forest" />
            <MetricCard label="Flagged" value={stats.flagged} tone="coral" />
            <MetricCard label="Spend" value={formatCents(stats.costCents)} tone="neutral" />
          </div>
        </div>
      </div>

      <div className="mb-6 flex flex-wrap items-center gap-4">
        <FilterPillGroup
          label="Status"
          options={STATUS_OPTIONS}
          value={status}
          onChange={setStatus}
        />
      </div>

      <section className="glass-panel p-7">
        <div className="mb-5 flex items-center justify-between gap-3">
          <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.08em] text-text-secondary">
            Live Authoring Sessions
          </h2>
          <span className="font-data text-xs text-text-muted">newest first / limit 50</span>
        </div>

        {sessionsQuery.isLoading ? (
          <div className="py-16 text-center">
            <p className="font-body text-sm text-text-muted">Loading engineer sessions...</p>
          </div>
        ) : sessionsQuery.isError ? (
          <div className="py-16 text-center">
            <p className="font-body text-sm text-coral">Engineer sessions are unavailable.</p>
          </div>
        ) : sessions.length === 0 ? (
          <EmptyState
            message={status ? 'No engineer sessions match this status' : 'No engineer sessions recorded yet'}
            actionLabel={status ? 'Clear filter' : undefined}
            onAction={status ? () => setStatus('') : undefined}
          />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1120px]">
              <thead>
                <tr className="border-b border-black/10">
                  <HeaderCell className="w-[120px]">Status</HeaderCell>
                  <HeaderCell className="w-[290px]">Experiment</HeaderCell>
                  <HeaderCell className="w-[160px]">Latest Iter</HeaderCell>
                  <HeaderCell className="w-[170px]">Critic</HeaderCell>
                  <HeaderCell>Workspace</HeaderCell>
                  <HeaderCell className="w-[150px]">Cost / Tokens</HeaderCell>
                  <HeaderCell className="w-[110px] text-right">Updated</HeaderCell>
                </tr>
              </thead>
              <tbody>
                {sessions.map((session) => (
                  <SessionRow key={session.id} session={session} />
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}

function SessionRow({ session }: { session: EngineerSessionSummary }) {
  const latestIteration = session.latest_iteration_number == null
    ? 'not started'
    : `iter ${session.latest_iteration_number}`;
  const workspace = session.workspace_path || session.workspace_git_root || 'workspace not set';
  const tokenTotal = session.total_tokens_in + session.total_tokens_out;

  return (
    <tr className="border-b border-black/5 transition-colors last:border-b-0 hover:bg-white/25">
      <td className="px-3 py-4 align-middle">
        <StatusPill value={session.status} />
      </td>
      <td className="px-3 py-4 align-middle">
        <Link
          to="/engineer-sessions/$sessionId"
          params={{ sessionId: session.id }}
          className="font-body text-sm text-text-primary underline-offset-2 hover:text-forest hover:underline"
        >
          {session.experiment_name}
        </Link>
        <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1">
          <span className="font-data text-[11px] text-text-muted">EXP-{session.experiment_id.slice(0, 8)}</span>
          <Link
            to="/experiments/$experimentId"
            params={{ experimentId: session.experiment_id }}
            className="font-body text-[11px] text-forest hover:underline"
          >
            experiment
          </Link>
        </div>
      </td>
      <td className="px-3 py-4 align-middle">
        <div className="font-data text-sm text-text-primary">{latestIteration}</div>
        <div className="mt-1 font-body text-xs text-text-muted">{labelize(session.latest_iteration_status)}</div>
      </td>
      <td className="px-3 py-4 align-middle">
        {session.latest_critic_verdict ? (
          <StatusPill value={session.latest_critic_verdict} />
        ) : (
          <span className="font-body text-xs text-text-muted">pending</span>
        )}
      </td>
      <td className="max-w-[260px] px-3 py-4 align-middle">
        <div className="truncate font-data text-xs text-text-secondary" title={workspace}>
          {workspace}
        </div>
        <div className="mt-1 font-body text-[11px] text-text-muted">
          disk peak {formatBytes(session.disk_bytes_peak)}
        </div>
      </td>
      <td className="px-3 py-4 align-middle">
        <div className="font-data text-xs text-text-primary">{formatCents(session.total_cost_cents)}</div>
        <div className="mt-1 font-data text-[11px] text-text-muted">{formatInteger(tokenTotal)} tok</div>
      </td>
      <td className="px-3 py-4 text-right align-middle">
        <div className="font-body text-xs text-text-muted">{formatShortDate(session.updated_at)}</div>
        {session.opencode_session_id ? (
          <div className="mt-1 font-data text-[10px] text-text-muted">
            {truncateMiddle(session.opencode_session_id, 14)}
          </div>
        ) : null}
      </td>
    </tr>
  );
}

function HeaderCell({ children, className = '' }: { children: string; className?: string }) {
  return (
    <th className={`px-3 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary ${className}`}>
      {children}
    </th>
  );
}

function StatusPill({ value }: { value: string | null | undefined }) {
  return (
    <span className={`inline-flex rounded-full border px-3 py-1 font-body text-[11px] font-medium uppercase tracking-[0.06em] ${statusPillClass(value)}`}>
      {labelize(value)}
    </span>
  );
}

function MetricCard({ label, value, tone }: { label: string; value: string | number; tone: 'forest' | 'coral' | 'neutral' }) {
  const toneClass = tone === 'forest' ? 'text-forest' : tone === 'coral' ? 'text-coral' : 'text-text-primary';
  return (
    <div className="glass-panel min-w-[150px] px-5 py-4">
      <div className="font-body text-[10px] font-medium uppercase tracking-[0.08em] text-text-secondary">
        {label}
      </div>
      <div className={`mt-2 font-editorial text-[34px] font-light leading-none ${toneClass}`}>
        {value}
      </div>
    </div>
  );
}

function buildStats(sessions: EngineerSessionSummary[]) {
  return {
    active: sessions.filter((session) => session.status === 'running').length,
    reviewed: sessions.filter((session) => session.latest_critic_verdict === 'launch_full' || session.latest_critic_verdict === 'conclusive').length,
    flagged: sessions.filter((session) => ['blocked', 'budget_exceeded', 'timeout', 'killed'].includes(session.status)).length,
    costCents: sessions.reduce((sum, session) => sum + session.total_cost_cents, 0),
  };
}

import { useMemo, useState } from 'react';
import {
  useCriticReviews,
  useEngineerIterations,
  useEngineerSessionForExperiment,
  useEngineerToolCalls,
} from '@/lib/use-engineer-session';
import type {
  CriticIssue,
  CriticReview,
  EngineerIteration,
  EngineerSession,
  EngineerToolCall,
} from '@/lib/schemas/engineer';

export function EngineerSessionPanel({ experimentId }: { experimentId: string }) {
  const sessionQuery = useEngineerSessionForExperiment(experimentId);
  const session = sessionQuery.data?.session ?? null;
  const poll = session?.status === 'running';
  const iterationsQuery = useEngineerIterations(session?.id, poll);
  const iterations = useMemo(
    () => [...(iterationsQuery.data?.iterations ?? [])].sort((a, b) => a.iteration_number - b.iteration_number),
    [iterationsQuery.data?.iterations],
  );
  const [selectedIterationID, setSelectedIterationID] = useState<string | undefined>();
  const selectedIteration = useMemo(() => {
    if (selectedIterationID) {
      const selected = iterations.find((iteration) => iteration.id === selectedIterationID);
      if (selected) return selected;
    }
    return iterations.length > 0 ? iterations[iterations.length - 1] : undefined;
  }, [iterations, selectedIterationID]);
  const reviewsQuery = useCriticReviews(selectedIteration?.id, poll);
  const reviews = reviewsQuery.data?.reviews ?? [];
  const latestReview = reviews.length > 0 ? reviews[reviews.length - 1] : undefined;
  const toolCallsQuery = useEngineerToolCalls(selectedIteration?.id, 5, poll);
  const toolCalls = toolCallsQuery.data?.tool_calls ?? [];

  if (sessionQuery.isLoading) {
    return (
      <section className="glass-panel px-7 py-6">
        <PanelTitle>Engineer Session</PanelTitle>
        <p className="mt-3 font-body text-sm text-text-muted">Loading engineer session...</p>
      </section>
    );
  }

  if (sessionQuery.isError) {
    return (
      <section className="glass-panel px-7 py-6">
        <PanelTitle>Engineer Session</PanelTitle>
        <p className="mt-3 font-body text-sm text-coral">Engineer session data is unavailable.</p>
      </section>
    );
  }

  if (!session) {
    return (
      <section className="glass-panel px-7 py-6">
        <PanelTitle>Engineer Session</PanelTitle>
        <p className="mt-3 font-body text-sm text-text-muted">No Engineer v2 session has been recorded for this experiment.</p>
      </section>
    );
  }

  return (
    <section className="glass-panel px-7 py-6">
      <div className="flex items-center justify-between gap-3">
        <PanelTitle>Engineer Session</PanelTitle>
        <StatusPill status={session.status} />
      </div>

      <SessionSummary session={session} />

      <div className="mt-5">
        <div className="mb-2 flex items-center justify-between gap-3">
          <h3 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
            Iterations
          </h3>
          {iterationsQuery.isLoading ? <span className="font-body text-xs text-text-muted">loading</span> : null}
        </div>
        <IterationTimeline
          iterations={iterations}
          selectedIterationID={selectedIteration?.id}
          onSelect={setSelectedIterationID}
        />
      </div>

      <div className="mt-5 border-t border-white/30 pt-4">
        <CriticSummary review={latestReview} loading={reviewsQuery.isLoading && Boolean(selectedIteration)} />
      </div>

      <div className="mt-5 border-t border-white/30 pt-4">
        <ToolCallSummary calls={toolCalls} loading={toolCallsQuery.isLoading && Boolean(selectedIteration)} />
      </div>
    </section>
  );
}

function PanelTitle({ children }: { children: string }) {
  return (
    <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
      {children}
    </h2>
  );
}

function SessionSummary({ session }: { session: EngineerSession }) {
  return (
    <div className="mt-4 space-y-4">
      <div className="flex items-end justify-between gap-4">
        <div>
          <div className="font-editorial text-[34px] font-light leading-none text-text-primary">
            {formatCents(session.total_cost_cents)}
          </div>
          <div className="mt-1 font-body text-[11px] leading-[14px] text-text-subtle">authoring spend</div>
        </div>
        <div className="shrink-0 space-y-1 text-right font-data text-xs leading-4 text-text-primary">
          <div>{formatInteger(session.iteration_count)} iters</div>
          <div>{formatInteger(session.total_tokens_in + session.total_tokens_out)} tok</div>
        </div>
      </div>
      <div className="font-body text-xs text-text-secondary">
        <SummaryRow label="Disk peak" value={formatBytes(session.disk_bytes_peak)} />
        <CopyPath label="Workspace" value={session.workspace_path} />
        <CopyPath label="Git root" value={session.workspace_git_root} />
        <div className="flex items-start justify-between gap-3 border-b border-black/5 py-2">
          <span>OpenCode</span>
          <span className="max-w-[220px] break-words text-right font-data text-[11px] text-text-primary">
            {session.opencode_version}
            {session.opencode_session_id ? ` / ${truncateMiddle(session.opencode_session_id, 18)}` : ''}
          </span>
        </div>
        {session.terminal_reason ? (
          <div className="flex items-start justify-between gap-3 border-b border-black/5 py-2">
            <span>Terminal reason</span>
            <span className="max-w-[210px] break-words text-right text-text-primary">{session.terminal_reason}</span>
          </div>
        ) : null}
      </div>
    </div>
  );
}

function SummaryRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-3 border-b border-black/5 py-2">
      <span>{label}</span>
      <span className="text-right font-data text-[11px] text-text-primary">{value}</span>
    </div>
  );
}

function CopyPath({ label, value }: { label: string; value: string | null | undefined }) {
  if (!value) {
    return (
      <div className="flex items-start justify-between gap-3 border-b border-black/5 py-2">
        <span>{label}</span>
        <span className="text-text-muted">not set</span>
      </div>
    );
  }
  return (
    <div className="flex items-start justify-between gap-3 border-b border-black/5 py-2">
      <span>{label}</span>
      <button
        type="button"
        onClick={() => void navigator.clipboard?.writeText(value)}
        className="max-w-[230px] break-all text-right font-data text-[11px] text-text-primary underline-offset-2 hover:text-forest hover:underline"
      >
        {value}
      </button>
    </div>
  );
}

function IterationTimeline({
  iterations,
  selectedIterationID,
  onSelect,
}: {
  iterations: EngineerIteration[];
  selectedIterationID?: string;
  onSelect: (id: string) => void;
}) {
  if (iterations.length === 0) {
    return <p className="font-body text-sm text-text-muted">No iterations recorded yet.</p>;
  }

  return (
    <ol className="space-y-2">
      {iterations.map((iteration) => {
        const selected = iteration.id === selectedIterationID;
        return (
          <li key={iteration.id}>
            <button
              type="button"
              onClick={() => onSelect(iteration.id)}
              className={`w-full rounded-[8px] border px-3 py-3 text-left transition-colors ${
                selected
                  ? 'border-forest/40 bg-white/55'
                  : 'border-white/35 bg-white/20 hover:bg-white/45'
              }`}
            >
              <div className="flex items-center justify-between gap-3">
                <div className="flex items-center gap-2">
                  <span className="font-data text-sm font-semibold text-text-primary">#{iteration.iteration_number}</span>
                  <span className="font-body text-[11px] uppercase tracking-[0.06em] text-text-secondary">{iteration.mode}</span>
                </div>
                {iteration.critic_verdict ? <VerdictPill verdict={iteration.critic_verdict} /> : <StatusPill status={iteration.status} />}
              </div>
              <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 font-body text-xs text-text-muted">
                <span>{labelize(iteration.status)}</span>
                <span>{iteration.turn_count} turns</span>
                <span>{iteration.tool_call_count} tools</span>
                <span>{formatCents(iteration.cost_cents)}</span>
                {iteration.ready_git_sha ? <span className="font-data">{iteration.ready_git_sha.slice(0, 7)}</span> : null}
                {iteration.ready_git_tag ? <span className="font-data">{iteration.ready_git_tag}</span> : null}
              </div>
            </button>
          </li>
        );
      })}
    </ol>
  );
}

function CriticSummary({ review, loading }: { review?: CriticReview; loading: boolean }) {
  return (
    <div>
      <div className="flex items-center justify-between gap-3">
        <h3 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
          Latest Critic Verdict
        </h3>
        {loading ? <span className="font-body text-xs text-text-muted">loading</span> : null}
      </div>
      {!review ? (
        <p className="mt-2 font-body text-sm text-text-muted">No Critic review yet.</p>
      ) : (
        <div className="mt-3 space-y-2">
          <div className="flex items-center justify-between gap-3">
            <VerdictPill verdict={review.verdict} />
            <span className="font-data text-xs text-text-muted">{Math.round(review.confidence * 100)}% confidence</span>
          </div>
          <FeedbackText review={review} />
          <CriticIssues issues={review.flagged_issues} />
        </div>
      )}
    </div>
  );
}

function FeedbackText({ review }: { review: CriticReview }) {
  const summary = readString(review.feedback, 'summary') || readString(review.feedback, 'feedback') || readString(review.feedback, 'rationale');
  const nextSteps = readStringArray(review.feedback, 'next_steps')
    .concat(readStringArray(review.feedback, 'suggested_next_steps'))
    .slice(0, 3);
  return (
    <div className="space-y-2">
      {summary ? <p className="font-body text-sm leading-[1.5] text-text-primary">{summary}</p> : null}
      {nextSteps.length > 0 ? (
        <ul className="space-y-1 font-body text-xs text-text-muted">
          {nextSteps.map((step) => <li key={step}>Next: {step}</li>)}
        </ul>
      ) : null}
    </div>
  );
}

function CriticIssues({ issues }: { issues: CriticIssue[] }) {
  if (issues.length === 0) {
    return <p className="font-body text-xs text-text-muted">No flagged issues.</p>;
  }
  return (
    <ul className="space-y-1 font-body text-xs text-text-muted">
      {issues.slice(0, 3).map((issue, index) => (
        <li key={`${issue.message}-${index}`} className="break-words">
          {issue.severity ? `[${issue.severity}] ` : ''}
          {issue.file ? `${issue.file}${issue.line ? `:${issue.line}` : ''}: ` : ''}
          {issue.message}
        </li>
      ))}
    </ul>
  );
}

function ToolCallSummary({ calls, loading }: { calls: EngineerToolCall[]; loading: boolean }) {
  return (
    <div>
      <div className="flex items-center justify-between gap-3">
        <h3 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
          Latest Tool Calls
        </h3>
        {loading ? <span className="font-body text-xs text-text-muted">loading</span> : null}
      </div>
      {calls.length === 0 ? (
        <p className="mt-2 font-body text-sm text-text-muted">No tool calls recorded for this iteration.</p>
      ) : (
        <ul className="mt-3">
          {calls.map((call) => (
            <li key={call.id} className="border-b border-black/5 py-2">
              <div className="flex items-center justify-between gap-3">
                <span className="min-w-0 truncate font-data text-xs text-text-primary">{call.tool_name}</span>
                <StatusPill status={call.status} />
              </div>
              <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 font-body text-[11px] text-text-muted">
                <span>{labelize(call.tool_source)}</span>
                <span>{call.duration_ms}ms</span>
                <span>{formatBytes(call.output_bytes_total)}</span>
                {call.output_truncated && call.output_truncated.length < call.output_bytes_total ? <span>truncated</span> : null}
              </div>
              {call.error_message ? <p className="mt-1 break-words font-body text-xs text-coral">{call.error_message}</p> : null}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function StatusPill({ status }: { status: string }) {
  return (
    <span className="rounded-full border border-white/35 bg-white/35 px-2.5 py-1 font-body text-[11px] uppercase tracking-[0.06em] text-text-secondary">
      {labelize(status)}
    </span>
  );
}

function VerdictPill({ verdict }: { verdict: string }) {
  const className = verdict === 'launch_full' || verdict === 'conclusive'
    ? 'border-forest/35 bg-forest/15 text-text-primary'
    : verdict === 'revise'
      ? 'border-amber/40 bg-amber/20 text-text-primary'
      : 'border-coral/35 bg-coral/15 text-coral';
  return (
    <span className={`rounded-full border px-2.5 py-1 font-body text-[11px] uppercase tracking-[0.06em] ${className}`}>
      {labelize(verdict)}
    </span>
  );
}

function readString(record: Record<string, unknown>, key: string): string {
  const value = record[key];
  return typeof value === 'string' ? value : '';
}

function readStringArray(record: Record<string, unknown>, key: string): string[] {
  const value = record[key];
  if (!Array.isArray(value)) return [];
  return value.filter((item): item is string => typeof item === 'string' && item.trim().length > 0);
}

function labelize(value: string): string {
  return value.replace(/_/g, ' ');
}

function formatCents(cents: number): string {
  return `$${(cents / 100).toFixed(2)}`;
}

function formatInteger(value: number): string {
  return new Intl.NumberFormat('en-US').format(value);
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KiB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MiB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(1)} GiB`;
}

function truncateMiddle(value: string, maxLength: number): string {
  if (value.length <= maxLength) return value;
  const keep = Math.max(4, Math.floor((maxLength - 1) / 2));
  return `${value.slice(0, keep)}...${value.slice(-keep)}`;
}

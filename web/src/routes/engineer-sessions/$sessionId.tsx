import { Link, useParams } from '@tanstack/react-router';
import { useMemo, useState } from 'react';
import type {
  CriticIssue,
  CriticReview,
  EngineerIteration,
  EngineerSessionSummary,
  EngineerToolCall,
} from '@/lib/schemas/engineer';
import {
  useCriticReviews,
  useEngineerIterations,
  useEngineerSessionDetail,
  useEngineerToolCalls,
} from '@/lib/use-engineer-session';
import {
  formatBytes,
  formatCents,
  formatInteger,
  formatShortDate,
  labelize,
  readFeedbackSteps,
  readFeedbackSummary,
  statusPillClass,
  truncateMiddle,
} from './utils';

export function EngineerSessionDetailPage() {
  const { sessionId } = useParams({ from: '/engineer-sessions/$sessionId' });
  const sessionQuery = useEngineerSessionDetail(sessionId);
  const session = sessionQuery.data?.session;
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
  const toolCallsQuery = useEngineerToolCalls(selectedIteration?.id, 20, poll);
  const toolCalls = toolCallsQuery.data?.tool_calls ?? [];

  if (sessionQuery.isLoading) {
    return <PageShell message="Loading engineer session..." />;
  }

  if (sessionQuery.isError || !session) {
    return <PageShell message="Engineer session data is unavailable." tone="error" />;
  }

  return (
    <div>
      <Header session={session} />
      <SummaryMetrics session={session} />

      <div className="mt-7 grid gap-6 xl:grid-cols-[430px_minmax(0,1fr)]">
        <section className="glass-panel px-7 py-6">
          <div className="mb-4 flex items-center justify-between gap-3">
            <PanelTitle>Iteration Timeline</PanelTitle>
            <span className="font-data text-xs text-text-muted">
              {selectedIteration ? `selected ${selectedIteration.iteration_number}` : 'none'}
            </span>
          </div>
          {iterationsQuery.isLoading ? (
            <p className="font-body text-sm text-text-muted">Loading iterations...</p>
          ) : (
            <IterationTimeline
              iterations={iterations}
              selectedIterationID={selectedIteration?.id}
              onSelect={setSelectedIterationID}
            />
          )}
        </section>

        <div className="space-y-6">
          <CriticReviewPanel
            reviews={reviews}
            loading={reviewsQuery.isLoading && Boolean(selectedIteration)}
          />
          <ToolCallsPanel
            calls={toolCalls}
            loading={toolCallsQuery.isLoading && Boolean(selectedIteration)}
          />
        </div>
      </div>
    </div>
  );
}

function PageShell({ message, tone = 'muted' }: { message: string; tone?: 'muted' | 'error' }) {
  return (
    <div>
      <div className="mb-8">
        <p className="mb-2 font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
          Engineer Session
        </p>
        <h1 className="font-editorial text-[56px] font-light leading-none text-text-primary">
          Session Detail
        </h1>
      </div>
      <section className="glass-panel px-7 py-16 text-center">
        <p className={`font-body text-sm ${tone === 'error' ? 'text-coral' : 'text-text-muted'}`}>{message}</p>
      </section>
    </div>
  );
}

function Header({ session }: { session: EngineerSessionSummary }) {
  return (
    <div className="mb-8">
      <div className="mb-4 flex flex-wrap items-center gap-3">
        <StatusPill value={session.status} />
        <span className="font-data text-xs text-text-muted">
          ENG-{session.id.slice(0, 8)}
          {session.opencode_session_id ? ` / ${truncateMiddle(session.opencode_session_id, 20)}` : ''}
        </span>
      </div>
      <div className="flex flex-wrap items-end justify-between gap-6">
        <div className="max-w-[780px]">
          <h1 className="font-editorial text-[56px] font-light leading-[0.98] text-text-primary">
            {session.experiment_name}
          </h1>
          <p className="mt-3 font-body text-sm leading-relaxed text-text-secondary">
            Read-only drilldown for the active Engineer v2 workspace, selected iteration, Critic feedback, and tool activity.
          </p>
        </div>
        <div className="w-full max-w-[420px] space-y-2 font-body text-sm text-text-secondary">
          <HeaderLink label="Experiment" value={`EXP-${session.experiment_id.slice(0, 8)}`} to="/experiments/$experimentId" params={{ experimentId: session.experiment_id }} />
          <HeaderMeta label="Workspace" value={session.workspace_path || 'not set'} />
          <HeaderMeta label="Git root" value={session.workspace_git_root || 'not set'} />
        </div>
      </div>
    </div>
  );
}

function HeaderLink({
  label,
  value,
  to,
  params,
}: {
  label: string;
  value: string;
  to: '/experiments/$experimentId';
  params: { experimentId: string };
}) {
  return (
    <div className="flex items-center justify-between gap-4 border-b border-black/5 py-1.5">
      <span>{label}</span>
      <Link to={to} params={params} className="font-data text-xs text-forest hover:underline">
        {value}
      </Link>
    </div>
  );
}

function HeaderMeta({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-start justify-between gap-4 border-b border-black/5 py-1.5">
      <span>{label}</span>
      <span className="max-w-[290px] break-all text-right font-data text-xs text-text-primary">{value}</span>
    </div>
  );
}

function SummaryMetrics({ session }: { session: EngineerSessionSummary }) {
  const tokenTotal = session.total_tokens_in + session.total_tokens_out;
  return (
    <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
      <MetricCard label="Authoring Cost" value={formatCents(session.total_cost_cents)} detail={`${formatInteger(tokenTotal)} tokens`} />
      <MetricCard label="Iterations" value={session.iteration_count} detail={session.latest_iteration_number ? `iter-${session.latest_iteration_number}` : 'not started'} />
      <MetricCard label="Critic" value={session.latest_critic_verdict ? labelize(session.latest_critic_verdict) : 'pending'} detail={labelize(session.latest_iteration_status)} tone="forest" />
      <MetricCard label="Disk Peak" value={formatBytes(session.disk_bytes_peak)} detail={`updated ${formatShortDate(session.updated_at)}`} />
    </div>
  );
}

function MetricCard({ label, value, detail, tone = 'neutral' }: { label: string; value: string | number; detail: string; tone?: 'forest' | 'neutral' }) {
  return (
    <div className="glass-panel px-7 py-6">
      <div className="font-body text-[11px] font-medium uppercase tracking-[0.08em] text-text-secondary">
        {label}
      </div>
      <div className={`mt-3 font-editorial text-[42px] font-light leading-none ${tone === 'forest' ? 'text-forest' : 'text-text-primary'}`}>
        {value}
      </div>
      <div className="mt-3 font-data text-xs text-text-muted">{detail}</div>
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
    <ol className="space-y-3">
      {iterations.map((iteration) => {
        const selected = iteration.id === selectedIterationID;
        return (
          <li key={iteration.id}>
            <button
              type="button"
              onClick={() => onSelect(iteration.id)}
              className={`w-full rounded-[8px] border px-4 py-4 text-left transition-colors ${
                selected
                  ? 'border-forest/40 bg-white/60'
                  : 'border-white/35 bg-white/20 hover:bg-white/45'
              }`}
            >
              <div className="flex items-center gap-4">
                <span className={`flex h-11 w-11 shrink-0 items-center justify-center rounded-full border font-editorial text-[24px] font-light ${
                  selected ? 'border-forest/60 bg-forest/15 text-forest' : 'border-white/40 bg-white/35 text-text-muted'
                }`}>
                  {iteration.iteration_number}
                </span>
                <div className="min-w-0 flex-1">
                  <div className="flex items-center justify-between gap-3">
                    <span className="font-body text-sm text-text-primary">{labelize(iteration.mode)}</span>
                    {iteration.critic_verdict ? <StatusPill value={iteration.critic_verdict} /> : <StatusPill value={iteration.status} />}
                  </div>
                  <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 font-body text-xs text-text-muted">
                    <span>{labelize(iteration.status)}</span>
                    <span>{iteration.turn_count} turns</span>
                    <span>{iteration.tool_call_count} tools</span>
                    <span>{formatCents(iteration.cost_cents)}</span>
                    {iteration.ready_git_tag ? <span className="font-data text-forest">{iteration.ready_git_tag}</span> : null}
                  </div>
                </div>
              </div>
            </button>
          </li>
        );
      })}
    </ol>
  );
}

function CriticReviewPanel({ reviews, loading }: { reviews: CriticReview[]; loading: boolean }) {
  const latest = reviews.length > 0 ? reviews[reviews.length - 1] : undefined;
  return (
    <section className="glass-panel px-7 py-6">
      <div className="mb-4 flex items-center justify-between gap-3">
        <PanelTitle>Critic Review</PanelTitle>
        {latest ? <span className="font-data text-xs text-forest">{labelize(latest.verdict)} / {latest.confidence.toFixed(2)}</span> : null}
        {loading ? <span className="font-body text-xs text-text-muted">loading</span> : null}
      </div>

      {!latest ? (
        <p className="font-body text-sm text-text-muted">No Critic review for the selected iteration.</p>
      ) : (
        <div className="space-y-5">
          <p className="font-editorial text-[28px] font-light leading-[34px] text-text-primary">
            {readFeedbackSummary(latest) || 'Critic feedback was recorded without a text summary.'}
          </p>
          <div className="grid gap-5 md:grid-cols-[minmax(0,1fr)_280px]">
            <div>
              <h3 className="mb-2 font-body text-[11px] font-medium uppercase tracking-[0.08em] text-text-secondary">
                Next Steps
              </h3>
              <NextSteps review={latest} />
            </div>
            <div>
              <h3 className="mb-2 font-body text-[11px] font-medium uppercase tracking-[0.08em] text-text-secondary">
                Flagged Issues
              </h3>
              <CriticIssues issues={latest.flagged_issues} />
            </div>
          </div>
          {reviews.length > 1 ? (
            <div className="border-t border-black/5 pt-3 font-body text-xs text-text-muted">
              {reviews.length} reviews recorded for this iteration.
            </div>
          ) : null}
        </div>
      )}
    </section>
  );
}

function NextSteps({ review }: { review: CriticReview }) {
  const steps = readFeedbackSteps(review);
  if (steps.length === 0) {
    return <p className="font-body text-sm leading-relaxed text-text-muted">No next steps recorded.</p>;
  }
  return (
    <ul className="space-y-2 font-body text-sm leading-relaxed text-text-secondary">
      {steps.map((step) => <li key={step}>{step}</li>)}
    </ul>
  );
}

function CriticIssues({ issues }: { issues: CriticIssue[] }) {
  if (issues.length === 0) {
    return <p className="font-body text-sm text-text-muted">No flagged issues.</p>;
  }
  return (
    <ul className="space-y-2 font-data text-xs text-text-secondary">
      {issues.slice(0, 5).map((issue, index) => (
        <li key={`${issue.message}-${index}`} className="flex justify-between gap-4">
          <span className="min-w-0 break-words">
            {issue.file ? `${issue.file}${issue.line ? `:${issue.line}` : ''}: ` : ''}
            {issue.message}
          </span>
          <span className="shrink-0 text-text-muted">{issue.severity || issue.category || 'issue'}</span>
        </li>
      ))}
    </ul>
  );
}

function ToolCallsPanel({ calls, loading }: { calls: EngineerToolCall[]; loading: boolean }) {
  const [expandedID, setExpandedID] = useState<string | null>(null);
  return (
    <section className="glass-panel px-7 py-6">
      <div className="mb-4 flex items-center justify-between gap-3">
        <PanelTitle>Latest Tool Calls</PanelTitle>
        {loading ? <span className="font-body text-xs text-text-muted">loading</span> : <span className="font-data text-xs text-text-muted">limit 20</span>}
      </div>
      {calls.length === 0 ? (
        <p className="font-body text-sm text-text-muted">No tool calls recorded for the selected iteration.</p>
      ) : (
        <div className="overflow-x-auto">
          <div className="min-w-[820px]">
            <div className="grid grid-cols-[300px_150px_120px_120px_minmax(80px,1fr)] border-b border-black/10 pb-3 font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
              <div>Tool</div>
              <div>Source</div>
              <div>Status</div>
              <div>Duration</div>
              <div className="text-right">Bytes</div>
            </div>
            <ul>
              {calls.map((call) => (
                <ToolCallRow
                  key={call.id}
                  call={call}
                  expanded={expandedID === call.id}
                  onToggle={() => setExpandedID(expandedID === call.id ? null : call.id)}
                />
              ))}
            </ul>
          </div>
        </div>
      )}
    </section>
  );
}

function ToolCallRow({ call, expanded, onToggle }: { call: EngineerToolCall; expanded: boolean; onToggle: () => void }) {
  return (
    <li className="border-b border-black/5 last:border-b-0">
      <button
        type="button"
        onClick={onToggle}
        className="grid w-full grid-cols-[300px_150px_120px_120px_minmax(80px,1fr)] items-center py-3 text-left font-data text-xs text-text-primary hover:bg-white/20"
      >
        <span className="truncate pr-4">{call.tool_name}</span>
        <span className="text-forest">{labelize(call.tool_source)}</span>
        <span className={call.status === 'error' ? 'text-coral' : 'text-forest'}>{labelize(call.status)}</span>
        <span className="text-text-muted">{call.duration_ms}ms</span>
        <span className="text-right text-text-muted">
          {formatBytes(call.output_bytes_total)}
          {call.output_truncated && call.output_truncated.length < call.output_bytes_total ? ' / truncated' : ''}
        </span>
      </button>
      {expanded ? (
        <div className="space-y-3 pb-4 font-body text-xs text-text-secondary">
          {call.error_message ? <p className="text-coral">{call.error_message}</p> : null}
          <div>
            <div className="mb-1 font-body text-[10px] font-medium uppercase tracking-[0.08em] text-text-muted">Input</div>
            <pre className="max-h-[180px] overflow-auto rounded-[8px] border border-white/40 bg-white/35 p-3 font-data text-[11px] leading-5 text-text-primary">
              {JSON.stringify(call.input_json, null, 2)}
            </pre>
          </div>
          {call.output_truncated ? (
            <div>
              <div className="mb-1 font-body text-[10px] font-medium uppercase tracking-[0.08em] text-text-muted">Output excerpt</div>
              <pre className="max-h-[220px] overflow-auto rounded-[8px] border border-white/40 bg-white/35 p-3 font-data text-[11px] leading-5 text-text-primary">
                {call.output_truncated}
              </pre>
            </div>
          ) : null}
        </div>
      ) : null}
    </li>
  );
}

function PanelTitle({ children }: { children: string }) {
  return (
    <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.08em] text-text-secondary">
      {children}
    </h2>
  );
}

function StatusPill({ value }: { value: string | null | undefined }) {
  return (
    <span className={`inline-flex rounded-full border px-3 py-1 font-body text-[11px] font-medium uppercase tracking-[0.06em] ${statusPillClass(value)}`}>
      {labelize(value)}
    </span>
  );
}

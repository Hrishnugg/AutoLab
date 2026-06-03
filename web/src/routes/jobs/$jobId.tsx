import { Link, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { fetchApiParsed } from '@/lib/api-client';
import { queryKeys } from '@/lib/query-keys';
import { LiveBadge } from '@/components/ui/live-badge';
import { formatDuration, formatFailureClass, truncateId } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import { JobDetailSchema } from '@/lib/schemas/jobs';
import { getWorkflowLabel, STATUS_BG } from './jobs-constants';
import type { WorkflowRunOperatorRecord } from '@/types/jobs';

function formatTimestamp(ts: string | null | undefined): string {
  if (!ts) return '—';
  const d = new Date(ts);
  return d.toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false });
}

function formatDate(ts: string): string {
  const d = new Date(ts);
  const month = d.toLocaleString('en-US', { month: 'short' });
  const day = d.getDate();
  const time = d.toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit', hour12: false });
  return `${month} ${day} · ${time}`;
}

type StepStatus = 'done' | 'active' | 'failed' | 'pending';

type DerivedFailure = {
  summary: string;
  failureClass: string;
  failureStage: string;
  recommendedAction: string;
  operatorNote: string;
};

function humanizeToken(value: string): string {
  return value
    .replace(/_/g, ' ')
    .replace(/\b\w/g, (char) => char.toUpperCase());
}

function deriveFailure(job: WorkflowRunOperatorRecord): DerivedFailure {
  const raw = `${job.error ?? ''} ${job.summary ?? ''}`.toLowerCase();

  if (raw.includes('structured output')) {
    return {
      summary: 'Review failed before a valid structured response could be emitted.',
      failureClass: job.failure_class || 'response_contract',
      failureStage: job.failure_stage || 'structured_output',
      recommendedAction: job.recommended_operator_action || 'retry with response repair',
      operatorNote: 'The provider stopped before the structured review payload completed. Retry the run after enforcing stricter schema repair or a safer fallback parser.',
    };
  }

  if (raw.includes('pdf url')) {
    return {
      summary: 'Hydration failed because the source paper does not expose a PDF URL.',
      failureClass: job.failure_class || 'source_prerequisite',
      failureStage: job.failure_stage || 'input_hydration',
      recommendedAction: job.recommended_operator_action || 'add source pdf or skip hydrate',
      operatorNote: 'This failure happened before model work began. Either attach a valid PDF source or avoid scheduling paper hydration for this item.',
    };
  }

  if (raw.includes('manifest') && raw.includes('artifact')) {
    return {
      summary: 'Execution failed because the manifest artifact set was incomplete.',
      failureClass: job.failure_class || 'artifact_gap',
      failureStage: job.failure_stage || 'manifest_validation',
      recommendedAction: job.recommended_operator_action || 'refresh manifest artifacts',
      operatorNote: 'The failure occurred before the remote execution contract stabilized. Refresh the manifest artifact set, then rerun the job.',
    };
  }

  return {
    summary: job.summary || 'Workflow failed before the operator contract completed.',
    failureClass: job.failure_class || (job.status === 'failed' ? 'workflow_failure' : '—'),
    failureStage: job.failure_stage || (job.status === 'failed' ? 'execution' : '—'),
    recommendedAction: job.recommended_operator_action || (job.retryable ? 'retry workflow' : 'inspect error excerpt'),
    operatorNote: job.error || job.summary || 'Inspect the failure excerpt and retry only if the upstream prerequisites are intact.',
  };
}

function getWorkflowHeadline(job: WorkflowRunOperatorRecord): string {
  if (job.workflow_kind === 'review') return 'Proposal Review';
  if (job.workflow_kind === 'manifest_refresh') return 'Manifest Refresh';
  return getWorkflowLabel(job.workflow_kind);
}

function getWorkflowSummary(job: WorkflowRunOperatorRecord, failure: DerivedFailure): string {
  if (job.status === 'failed') return failure.summary;
  return job.summary || `${getWorkflowHeadline(job)} completed successfully.`;
}

function buildWorkflowSteps(job: WorkflowRunOperatorRecord, failure: DerivedFailure): { label: string; time: string | null; desc: string; status: StepStatus }[] {
  if (job.status === 'failed') {
    return [
      {
        label: 'queued',
        time: job.scheduled_for,
        desc: `awaiting ${getWorkflowLabel(job.workflow_kind).toLowerCase()} slot`,
        status: 'done',
      },
      {
        label: job.workflow_kind === 'review' ? 'response requested' : 'started',
        time: job.started_at ?? null,
        desc: job.workflow_kind === 'review' ? 'generating structured review' : 'execution in progress',
        status: job.started_at ? 'done' : 'pending',
      },
      {
        label: failure.failureStage === 'structured_output' ? 'output validation' : 'workflow check',
        time: job.finished_at ?? job.started_at ?? null,
        desc: failure.failureStage === 'structured_output' ? 'checking response contract' : humanizeToken(failure.failureStage),
        status: job.finished_at ? 'done' : 'pending',
      },
      {
        label: 'failed',
        time: job.finished_at ?? null,
        desc: formatFailureClass(failure.failureClass),
        status: 'failed',
      },
    ];
  }

  return [
    {
      label: 'queued',
      time: job.scheduled_for,
      desc: `awaiting ${getWorkflowLabel(job.workflow_kind).toLowerCase()} slot`,
      status: 'done',
    },
    {
      label: 'started',
      time: job.started_at ?? null,
      desc: 'execution in progress',
      status: job.started_at ? 'done' : 'pending',
    },
    {
      label: 'workflow check',
      time: job.finished_at ?? null,
      desc: 'assembling output contract',
      status: job.finished_at ? 'done' : 'pending',
    },
    {
      label: job.status,
      time: job.finished_at ?? null,
      desc: job.status === 'succeeded' ? 'completed successfully' : humanizeToken(job.status),
      status: job.status === 'running' ? 'active' : job.status === 'succeeded' ? 'done' : 'pending',
    },
  ];
}

export function JobDetailPage() {
  const { jobId } = useParams({ from: '/jobs/$jobId' });

  const { data, isLoading, isError } = useQuery({
    queryKey: queryKeys.jobs.detail(jobId),
    queryFn: async () => {
      return fetchApiParsed(`/api/v1/jobs/${jobId}`, undefined, JobDetailSchema);
    },
  });
  useLiveSubscription({
    topics: ['jobs', 'experiments', 'artifacts', 'llm', 'audit'],
    refs: [{ kind: 'job', id: jobId }],
    queryKeys: [queryKeys.jobs.detail(jobId), ['jobs']],
    fallbackIntervalMs: data?.job.status === 'queued' || data?.job.status === 'running' ? 5000 : false,
  });

  if (isLoading) {
    return (
      <div className="py-24 text-center">
        <p className="font-body text-sm text-text-muted">Loading job...</p>
      </div>
    );
  }

  if (isError || !data) {
    return (
      <div className="py-24 text-center">
        <p className="font-body text-sm text-coral">Failed to load job</p>
        <Link to="/jobs" className="font-body text-xs text-text-secondary underline mt-2 inline-block">
          Back to queue
        </Link>
      </div>
    );
  }

  const job = data.job;
  const failure = deriveFailure(job);
  const isFailed = job.status === 'failed';
  const hasInputPayload = !!job.input_payload && Object.keys(job.input_payload).length > 0;
  const hasOutputPayload = !!job.output_payload && Object.keys(job.output_payload).length > 0;

  return (
    <div className="pb-12">
      {/* ── Header ── */}
      <JobHeader job={job} failure={failure} />

      {/* ── Workflow State Panel ── */}
      <WorkflowStatePanel job={job} failure={failure} />

      {/* ── Diagnostics + Timing + Actions ── */}
      <div className="flex gap-5 mt-6">
        {/* Left column: Operator Diagnostics */}
        <div className="glass-panel p-6 flex-1 min-w-0">
          <SectionLabel>Operator Diagnostics</SectionLabel>
          <div className="mt-4 space-y-0">
            <DiagRow label="failure_class">
              <span className="font-body text-sm font-medium text-coral" title={failure.failureClass}>
                {formatFailureClass(failure.failureClass)}
              </span>
            </DiagRow>
            <DiagRow label="failure_stage">
              <span className="font-body text-sm text-text-primary font-medium">{failure.failureStage}</span>
            </DiagRow>
            <DiagRow label="retryable">
              <span className="font-body text-sm text-text-primary">{job.retryable ? 'yes' : 'no'}</span>
            </DiagRow>
            <DiagRow label="recommended_operator_action">
              <span className="font-body text-sm text-text-primary">{failure.recommendedAction}</span>
            </DiagRow>
            <DiagRow label="summary">
              <span className="font-body text-sm text-text-primary">{getWorkflowSummary(job, failure)}</span>
            </DiagRow>
          </div>

          {/* Linked Entities */}
          {(job.linked_llm_run_ids?.length || job.linked_experiment_ids?.length || job.linked_experiment_run_ids?.length || job.linked_discovery_task_id) && (
            <div className="glass-card p-4 mt-6">
              <SectionLabel>Linked Entities</SectionLabel>
              <div className="flex flex-wrap gap-2 mt-3">
                {job.linked_experiment_ids?.map((id) => (
                  <span key={id} className="glass-pill font-data text-[11px] text-text-secondary">
                    EXP {truncateId(id)}
                  </span>
                ))}
                {job.linked_llm_run_ids?.map((id) => (
                  <span key={id} className="glass-pill font-data text-[11px] text-text-secondary">
                    LLM {truncateId(id)}
                  </span>
                ))}
                {job.linked_experiment_run_ids?.map((id) => (
                  <span key={id} className="glass-pill font-data text-[11px] text-text-secondary">
                    RUN {truncateId(id)}
                  </span>
                ))}
                {job.linked_discovery_task_id && (
                  <span className="glass-pill font-data text-[11px] text-text-secondary">
                    TASK {truncateId(job.linked_discovery_task_id)}
                  </span>
                )}
              </div>
            </div>
          )}
        </div>

        {/* Right column: Timing + Actions */}
        <div className="w-[380px] shrink-0 flex flex-col gap-5">
          {/* Timing card */}
          <div className="glass-panel p-6">
            <SectionLabel>Timing</SectionLabel>
            <div className="mt-4 space-y-3">
              <TimingRow label="scheduled" value={formatTimestamp(job.scheduled_for)} />
              <TimingRow label="started" value={formatTimestamp(job.started_at)} />
              <TimingRow label="finished" value={formatTimestamp(job.finished_at)} />
              <TimingRow label="duration" value={formatDuration(job.started_at, job.finished_at)} />
            </div>
          </div>

          {/* Operator Actions card */}
          <div className="glass-panel p-6">
            <SectionLabel>Operator Actions</SectionLabel>
            <div className="flex flex-wrap gap-2 mt-4">
              <Link
                to="/jobs"
                className="glass-pill font-body text-sm font-medium text-text-primary hover:bg-white/70 transition-colors"
              >
                Queue
              </Link>
              {hasInputPayload && (
                <a href="#job-input-payload" className="glass-pill font-body text-sm font-medium text-text-primary hover:bg-white/70 transition-colors">
                  Input
                </a>
              )}
              {job.linked_experiment_ids?.length ? (
                <Link
                  to="/experiments/$experimentId"
                  params={{ experimentId: job.linked_experiment_ids[0] ?? '' }}
                  className="glass-pill font-body text-sm font-medium text-text-primary hover:bg-white/70 transition-colors"
                >
                  Experiment
                </Link>
              ) : null}
              {hasOutputPayload && (
                <a href="#job-output-payload" className="glass-pill font-body text-sm font-medium text-text-primary hover:bg-white/70 transition-colors">
                  Output
                </a>
              )}
              {(job.error || isFailed) && (
                <a href="#job-error-excerpt" className="glass-pill font-body text-sm font-medium text-coral border-coral/30 hover:bg-coral/10 transition-colors">
                  Failure
                </a>
              )}
            </div>
          </div>
        </div>
      </div>

      {/* ── Payloads ── */}
      {(hasInputPayload || hasOutputPayload) && (
        <div className="flex gap-5 mt-6">
          {hasInputPayload && (
            <div id="job-input-payload" className="glass-panel p-6 flex-1 min-w-0">
              <SectionLabel>Input Payload</SectionLabel>
              <pre className="mt-4 font-data text-[11px] text-text-secondary leading-relaxed whitespace-pre-wrap break-all">
                {JSON.stringify(job.input_payload, null, 2)}
              </pre>
            </div>
          )}
          {hasOutputPayload && (
            <div id="job-output-payload" className="glass-panel p-6 flex-1 min-w-0">
              <SectionLabel>Output / Provider Response</SectionLabel>
              <pre className="mt-4 font-data text-[11px] text-text-secondary leading-relaxed whitespace-pre-wrap break-all">
                {JSON.stringify(job.output_payload, null, 2)}
              </pre>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

/* ── Job Header ── */

function JobHeader({ job, failure }: { job: WorkflowRunOperatorRecord; failure: DerivedFailure }) {
  return (
    <div className="mb-8">
      {/* Top row */}
      <div className="flex items-center justify-between mb-4">
        <div className="flex items-center gap-3">
          <span className={`glass-pill text-xs font-medium ${STATUS_BG[job.status]}`}>
            {job.status.charAt(0).toUpperCase() + job.status.slice(1)}
          </span>
          <span className="font-data text-xs text-text-muted">
            JOB-{truncateId(job.id)}
          </span>
          <span className="font-body text-xs text-text-muted">
            workflow run &bull; {job.workflow_kind}
          </span>
        </div>
        <div className="flex items-center gap-2">
          {failure.recommendedAction && (
            <div className="glass-pill flex items-center gap-2">
              <span className="font-body text-[11px] text-text-muted">recommended operator action</span>
              <span className="font-body text-[11px] text-coral font-medium">{failure.recommendedAction}</span>
            </div>
          )}
          <LiveBadge compact />
        </div>
      </div>

      {/* Hero title */}
      <h1 className="font-editorial text-[48px] font-light leading-tight text-text-primary mb-3">
        {getWorkflowHeadline(job)}
      </h1>

      {/* Summary */}
      {getWorkflowSummary(job, failure) && (
        <p className="font-body text-sm text-text-secondary leading-relaxed max-w-[920px] mb-4">
          {getWorkflowSummary(job, failure)}
        </p>
      )}

      {/* Metadata row */}
      <div className="flex items-center gap-6 flex-wrap">
        <MetaPair label={job.target_kind === 'system' ? 'Scope' : 'Target'} value={job.target_kind === 'system' ? 'System' : job.target_label || truncateId(job.target_id ?? '')} bold />
        {job.target_kind && job.target_kind !== 'system' && (
          <MetaPair label={job.target_kind.charAt(0).toUpperCase() + job.target_kind.slice(1)} value={job.target_label || truncateId(job.target_id ?? '')} bold />
        )}
        <MetaPair label="Failure class" value={formatFailureClass(failure.failureClass)} coral />
        <MetaPair label="Scheduled" value={formatDate(job.scheduled_for)} />
      </div>
    </div>
  );
}

function MetaPair({ label, value, bold, coral }: { label: string; value: string; bold?: boolean; coral?: boolean }) {
  return (
    <div className="flex items-center gap-1.5">
      <span className="font-body text-xs text-text-muted">{label}</span>
      <span className={`font-body text-xs ${coral ? 'text-coral font-medium' : bold ? 'text-text-primary font-medium' : 'text-text-secondary'}`}>
        {value}
      </span>
    </div>
  );
}

/* ── Workflow State Panel ── */

function WorkflowStatePanel({ job, failure }: { job: WorkflowRunOperatorRecord; failure: DerivedFailure }) {
  const isFailed = job.status === 'failed';
  const steps = buildWorkflowSteps(job, failure);

  return (
    <div className="glass-panel p-6">
      <SectionLabel>Workflow State</SectionLabel>

      {/* Step progression */}
      <div className="flex items-start justify-between mt-6 mb-8 px-4">
        {steps.map((step, i) => (
          <div key={i} className="flex items-start flex-1">
            <div className="flex flex-col items-center text-center flex-1">
              {/* Numbered circle */}
              <div className={`
                w-10 h-10 rounded-full flex items-center justify-center font-editorial text-lg font-light mb-3
                ${step.status === 'failed' ? 'bg-coral/15 text-coral border border-coral/30' :
                  step.status === 'active' ? 'bg-amber/15 text-amber border border-amber/30' :
                  step.status === 'done' ? 'bg-forest/10 text-forest border border-forest/20' :
                  'bg-white/30 text-text-muted border border-white/40'}
              `}>
                {i + 1}
              </div>
              <span className={`font-body text-sm font-medium mb-1 ${step.status === 'failed' ? 'text-coral' : 'text-text-primary'}`}>
                {step.label}
              </span>
              {step.time && (
                <span className="font-body text-xs text-text-muted mb-0.5">
                  {formatDate(step.time)}
                </span>
              )}
              <span className="font-body text-xs text-text-muted">{step.desc}</span>
            </div>
            {/* Connector line */}
            {i < steps.length - 1 && (
              <div className="flex items-center pt-5 px-2 shrink-0">
                <div className={`w-24 h-px ${step.status === 'done' ? 'bg-forest/30' : 'border-t border-dashed border-text-muted/30'}`} />
              </div>
            )}
          </div>
        ))}
      </div>

      {/* Error excerpt + operator note (for failed jobs) */}
      {isFailed && (job.error || failure.operatorNote) && (
        <div className="flex gap-4">
          {job.error && (
            <div id="job-error-excerpt" className="glass-card p-5 flex-1 min-w-0">
              <SectionLabel>Error Excerpt</SectionLabel>
              <p className="font-data text-[12px] text-text-primary leading-relaxed mt-3">
                {job.error}
              </p>
            </div>
          )}
          {failure.operatorNote && (
            <div className="glass-card p-5 flex-1 min-w-0">
              <SectionLabel>Operator Note</SectionLabel>
              <p className="font-body text-sm text-text-primary leading-relaxed mt-3">
                {failure.operatorNote}
              </p>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

/* ── Shared pieces ── */

function SectionLabel({ children }: { children: React.ReactNode }) {
  return (
    <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
      {children}
    </h2>
  );
}

function DiagRow({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-4 py-3 border-b border-white/20 last:border-0">
      <dt className="font-body text-sm text-text-secondary shrink-0">{label}</dt>
      <dd className="text-right">{children}</dd>
    </div>
  );
}

function TimingRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-baseline justify-between gap-4">
      <span className="font-body text-sm text-text-secondary">{label}</span>
      <span className="font-data text-sm text-text-primary">{value}</span>
    </div>
  );
}

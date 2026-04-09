import { Link, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { queryKeys } from '@/lib/query-keys';
import { formatDuration, truncateId } from '@/lib/format';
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

export function JobDetailPage() {
  const { jobId } = useParams({ from: '/jobs/$jobId' });

  const { data, isLoading, isError } = useQuery({
    queryKey: queryKeys.jobs.detail(jobId),
    queryFn: () =>
      fetchApi<{ job: WorkflowRunOperatorRecord }>(`/api/v1/jobs/${jobId}`),
    refetchInterval: (query) => {
      const status = query.state.data?.job.status;
      return status === 'queued' || status === 'running' ? 5000 : false;
    },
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
  const isFailed = job.status === 'failed';

  return (
    <div className="pb-12">
      {/* ── Header ── */}
      <JobHeader job={job} />

      {/* ── Workflow State Panel ── */}
      <WorkflowStatePanel job={job} />

      {/* ── Diagnostics + Timing + Actions ── */}
      <div className="flex gap-5 mt-6">
        {/* Left column: Operator Diagnostics */}
        <div className="glass-panel p-6 flex-1 min-w-0">
          <SectionLabel>Operator Diagnostics</SectionLabel>
          <div className="mt-4 space-y-0">
            {job.failure_class && (
              <DiagRow label="failure_class">
                <span className="font-data text-sm text-coral">{job.failure_class}</span>
              </DiagRow>
            )}
            {job.failure_stage && (
              <DiagRow label="failure_stage">
                <span className="font-body text-sm text-text-primary font-medium">{job.failure_stage}</span>
              </DiagRow>
            )}
            <DiagRow label="retryable">
              <span className="font-body text-sm text-text-primary">{job.retryable ? 'yes' : 'no'}</span>
            </DiagRow>
            {job.recommended_operator_action && (
              <DiagRow label="recommended_operator_action">
                <span className="font-body text-sm text-text-primary">{job.recommended_operator_action}</span>
              </DiagRow>
            )}
            <DiagRow label="summary">
              <span className="font-body text-sm text-text-primary">{job.summary}</span>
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
              {job.retryable && (
                <button className="glass-pill font-body text-sm font-medium text-text-primary cursor-pointer hover:bg-white/70 transition-colors">
                  Retry
                </button>
              )}
              {job.linked_experiment_ids?.length ? (
                <button className="glass-pill font-body text-sm font-medium text-text-primary cursor-pointer hover:bg-white/70 transition-colors">
                  Open experiment
                </button>
              ) : null}
              {job.linked_llm_run_ids?.length ? (
                <button className="glass-pill font-body text-sm font-medium text-text-primary cursor-pointer hover:bg-white/70 transition-colors">
                  Open trace
                </button>
              ) : null}
              {isFailed && (
                <button className="glass-pill font-body text-sm font-medium text-coral border-coral/30 cursor-pointer hover:bg-coral/10 transition-colors">
                  View failure
                </button>
              )}
            </div>
          </div>
        </div>
      </div>

      {/* ── Payloads ── */}
      {((job.input_payload && Object.keys(job.input_payload).length > 0) ||
        (job.output_payload && Object.keys(job.output_payload).length > 0)) && (
        <div className="flex gap-5 mt-6">
          {job.input_payload && Object.keys(job.input_payload).length > 0 && (
            <div className="glass-panel p-6 flex-1 min-w-0">
              <SectionLabel>Input Payload</SectionLabel>
              <pre className="mt-4 font-data text-[11px] text-text-secondary leading-relaxed whitespace-pre-wrap break-all">
                {JSON.stringify(job.input_payload, null, 2)}
              </pre>
            </div>
          )}
          {job.output_payload && Object.keys(job.output_payload).length > 0 && (
            <div className="glass-panel p-6 flex-1 min-w-0">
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

function JobHeader({ job }: { job: WorkflowRunOperatorRecord }) {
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
        {job.recommended_operator_action && (
          <div className="glass-pill flex items-center gap-2">
            <span className="font-body text-[11px] text-text-muted">recommended operator action</span>
            <span className="font-body text-[11px] text-coral font-medium">{job.recommended_operator_action}</span>
          </div>
        )}
      </div>

      {/* Hero title */}
      <h1 className="font-editorial text-[48px] font-light leading-tight text-text-primary mb-3">
        {getWorkflowLabel(job.workflow_kind)}
      </h1>

      {/* Summary */}
      {job.summary && (
        <p className="font-body text-sm text-text-secondary leading-relaxed max-w-[920px] mb-4">
          {job.summary}
        </p>
      )}

      {/* Metadata row */}
      <div className="flex items-center gap-6 flex-wrap">
        {(job.target_label || job.target_id) && (
          <MetaPair label="Target" value={job.target_label || truncateId(job.target_id ?? '')} bold />
        )}
        {job.target_kind && job.target_kind !== 'system' && (
          <MetaPair label={job.target_kind.charAt(0).toUpperCase() + job.target_kind.slice(1)} value={job.target_label || truncateId(job.target_id ?? '')} bold />
        )}
        {job.failure_class && (
          <MetaPair label="Failure class" value={job.failure_class} coral />
        )}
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

function WorkflowStatePanel({ job }: { job: WorkflowRunOperatorRecord }) {
  const isFailed = job.status === 'failed';
  const isSucceeded = job.status === 'succeeded';
  const isRunning = job.status === 'running';

  // Derive steps from available data
  type StepStatus = 'done' | 'active' | 'failed' | 'pending';

  const finalStatus: StepStatus = isFailed ? 'failed' : (job.finished_at ? 'done' : (isRunning ? 'active' : 'pending'));

  const steps: { label: string; time: string | null; desc: string; status: StepStatus }[] = [
    {
      label: 'queued',
      time: job.scheduled_for,
      desc: 'awaiting dispatch',
      status: 'done',
    },
    {
      label: 'started',
      time: job.started_at ?? null,
      desc: 'execution in progress',
      status: job.started_at ? 'done' : 'pending',
    },
    {
      label: isFailed ? 'failed' : (isSucceeded ? 'succeeded' : isRunning ? 'running' : 'finished'),
      time: job.finished_at ?? null,
      desc: isFailed ? (job.failure_stage || 'execution failed') : (isSucceeded ? 'completed successfully' : isRunning ? 'in progress' : job.status),
      status: finalStatus,
    },
  ];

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
      {isFailed && (job.error || job.recommended_operator_action) && (
        <div className="flex gap-4">
          {job.error && (
            <div className="glass-card p-5 flex-1 min-w-0">
              <SectionLabel>Error Excerpt</SectionLabel>
              <p className="font-data text-[12px] text-text-primary leading-relaxed mt-3">
                {job.error}
              </p>
            </div>
          )}
          {job.recommended_operator_action && (
            <div className="glass-card p-5 flex-1 min-w-0">
              <SectionLabel>Operator Note</SectionLabel>
              <p className="font-body text-sm text-text-primary leading-relaxed mt-3">
                {job.recommended_operator_action}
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

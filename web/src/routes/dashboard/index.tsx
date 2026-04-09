import { useNavigate } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { formatRelativeTime } from '@/lib/format';
import { StatusDot } from '@/components/ui/status-dot';
import type { ControlPlaneOverview } from '@/types/overview';
import type { ExperimentListItem } from '@/types/experiments';
import type { JobStatus } from '@/types/jobs';

interface ReportItem {
  id: string;
  thread_id: string;
  title: string;
  summary: string;
  status: string;
  created_at: string;
}

export function PipelineDashboardPage() {
  const navigate = useNavigate();

  const { data: overviewData } = useQuery({
    queryKey: ['control-plane', 'overview'],
    queryFn: () => fetchApi<{ overview: ControlPlaneOverview }>('/api/v1/control-plane/overview'),
    refetchInterval: 30_000,
  });

  const { data: experimentsData } = useQuery({
    queryKey: ['experiments', 'list', { limit: 5 }],
    queryFn: () => fetchApi<{ items: ExperimentListItem[] }>('/api/v1/experiments', { limit: 5 }),
  });

  const { data: reportsData } = useQuery({
    queryKey: ['reports', 'list', { limit: 3 }],
    queryFn: () => fetchApi<{ items: ReportItem[] }>('/api/v1/reports', { limit: 3 }),
  });

  const overview = overviewData?.overview;
  const experiments = experimentsData?.items ?? [];
  const reports = reportsData?.items ?? [];
  const summaryCards = overview ? [
    {
      label: 'Council Queue',
      value: overview.inbox.council_required_proposals.toLocaleString(),
      note: `${overview.governance.pending_strategic_sessions} strategic reviews pending`,
      tone: 'text-coral',
    },
    {
      label: 'Failure Watch',
      value: (overview.failures.failed_workflow_runs + overview.failures.failed_experiment_runs).toLocaleString(),
      note: overview.discovery.failed_tasks > 0
        ? `${overview.discovery.failed_tasks} discovery tasks need recovery`
        : 'no fresh task failures',
      tone: overview.discovery.failed_tasks > 0 ? 'text-coral' : 'text-text-secondary',
    },
    {
      label: 'Run Cost',
      value: formatCents(overview.cost.total_run_cost_cents),
      note: overview.cost.last_7d_run_cost_cents > 0
        ? `${formatCents(overview.cost.last_7d_run_cost_cents)} in the last 7d`
        : 'no recent run spend recorded',
      tone: 'text-text-secondary',
    },
  ] : [];

  // Derive pipeline stage counts from overview
  const stages = overview ? [
    { label: 'Ingest', count: overview.discovery.active_direction_watches, note: `${overview.discovery.queued_tasks} queued tasks` },
    { label: 'Scout', count: overview.discovery.running_tasks, note: `${overview.discovery.failed_tasks} failed`, warn: overview.discovery.failed_tasks > 0 },
    { label: 'Architect', count: overview.inbox.under_review_proposals, note: `${overview.inbox.council_required_proposals} council-bound` },
    { label: 'Review', count: overview.inbox.council_required_proposals + overview.inbox.pending_council_escalations, note: overview.inbox.pending_council_escalations > 0 ? `${overview.inbox.pending_council_escalations} escalated` : 'no escalations', warn: overview.inbox.pending_council_escalations > 0 },
    { label: 'Engineer', count: overview.experiments.active_runs, note: overview.experiments.failed_runs_24h > 0 ? `${overview.experiments.failed_runs_24h} failed 24h` : 'no failed runs 24h', warn: overview.experiments.failed_runs_24h > 0 },
    { label: 'Chronicler', count: overview.manifests.published_count, note: `${overview.manifests.published_thread_count} thread / ${overview.manifests.published_global_count} global` },
  ] : [];

  return (
    <div className="pb-12">
      {/* ── Hero ── */}
      <div className="mb-8 flex flex-col gap-6 xl:flex-row xl:items-end xl:justify-between">
        <div className="max-w-[700px]">
          <span className="inline-block px-4 py-1.5 rounded-full bg-coral text-white font-body text-xs font-medium mb-4">
            Pipeline Control
          </span>
          <h1 className="font-editorial text-[48px] font-light leading-tight text-text-primary mb-3">
            Research Pipeline
          </h1>
          <p className="font-body text-sm text-text-secondary leading-relaxed max-w-[640px]">
            Automated discovery, triage, and experimentation across arXiv, GitHub, HuggingFace, and OpenAlex. Six autonomous stages from ingestion through published reports.
          </p>
        </div>

        {summaryCards.length > 0 && (
          <div className="grid gap-3 sm:grid-cols-3 xl:w-[640px]">
            {summaryCards.map((card) => (
              <div key={card.label} className="glass-card px-4 py-4">
                <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
                  {card.label}
                </p>
                <p className={`font-editorial text-[28px] font-light leading-none mb-1 ${card.tone}`}>
                  {card.value}
                </p>
                <p className="font-body text-[11px] text-text-muted leading-relaxed">
                  {card.note}
                </p>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* ── Pipeline Status Belt ── */}
      <div className="glass-panel p-6 mb-8">
        <div className="flex items-center justify-between mb-5">
          <SectionLabel>Pipeline Status</SectionLabel>
          {overview && (
            <span className="font-body text-xs text-text-muted">
              Last cycle: {formatRelativeTime(overview.generated_at)}
            </span>
          )}
        </div>

        {stages.length > 0 ? (
          <div className="flex items-start">
            {stages.map((stage, i) => (
              <div key={stage.label} className="flex items-start flex-1">
                <div className="glass-card p-4 flex-1">
                  <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-1">
                    {stage.label}
                  </p>
                  <p className="font-editorial text-[32px] font-light text-text-primary leading-none mb-1">
                    {stage.count}
                  </p>
                  <p className={`font-body text-[11px] ${stage.warn ? 'text-coral' : 'text-text-muted'}`}>
                    {stage.note}
                  </p>
                </div>
                {i < stages.length - 1 && (
                  <div className="flex items-center px-2 pt-8 shrink-0 text-text-muted">
                    <span className="font-body text-xs">→</span>
                  </div>
                )}
              </div>
            ))}
          </div>
        ) : (
          <p className="font-body text-sm text-text-muted py-4">Loading pipeline status...</p>
        )}
      </div>

      {/* ── Bottom: Active Experiments + Recent Reports ── */}
      <div className="flex gap-5">
        {/* Active Experiments */}
        <div className="glass-panel p-6 flex-1 min-w-0">
          <div className="flex items-center justify-between gap-4">
            <SectionLabel>Active Experiments</SectionLabel>
            <span className="font-body text-xs text-text-muted">
              {experiments.length} loaded
            </span>
          </div>
          {experiments.length === 0 ? (
            <p className="font-body text-sm text-text-muted py-4">No active experiments</p>
          ) : (
            <div className="mt-4 space-y-0">
              {experiments.map((exp) => (
                <div
                  key={exp.id}
                  onClick={() => navigate({ to: '/experiments/$experimentId', params: { experimentId: exp.id } })}
                  className="flex items-center gap-3 py-3 border-b border-white/20 last:border-0 cursor-pointer hover:bg-white/20 transition-colors -mx-2 px-2 rounded"
                >
                  <StatusDot status={(exp.status || 'queued') as JobStatus} />
                  <div className="min-w-0 flex-1">
                    <p className="font-body text-sm text-text-primary leading-snug">
                      {formatExperimentName(exp.name)}
                    </p>
                    <p className="font-body text-[11px] text-text-muted mt-1">
                      {exp.provider_name} · updated {formatRelativeTime(exp.updated_at)}
                    </p>
                  </div>
                  <span className={`glass-pill text-[10px] font-medium ${getRunStatusClass(exp.latest_run_status)}`}>
                    {exp.latest_run_status || 'queued'}
                  </span>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* Recent Reports */}
        <div className="glass-panel p-6 w-[400px] shrink-0">
          <div className="flex items-center justify-between gap-4">
            <SectionLabel>Recent Reports</SectionLabel>
            <span className="font-body text-xs text-text-muted">
              published
            </span>
          </div>
          {reports.length === 0 ? (
            <p className="font-body text-sm text-text-muted py-4">No reports published</p>
          ) : (
            <div className="mt-4 space-y-0">
              {reports.map((report) => (
                <div key={report.id} className="py-3 border-b border-white/20 last:border-0">
                  <h3 className="font-editorial text-[15px] font-light text-text-primary leading-snug mb-1">
                    {formatReportTitle(report.title)}
                  </h3>
                  <p className="font-body text-[12px] text-text-secondary leading-relaxed mb-1.5">
                    {getReportSnippet(report.summary)}
                  </p>
                  <p className="font-body text-[11px] text-text-muted">
                    {formatRelativeTime(report.created_at)}
                  </p>
                </div>
              ))}
            </div>
          )}
        </div>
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

function formatCents(cents: number): string {
  return `$${(cents / 100).toFixed(2)}`;
}

function formatExperimentName(name: string): string {
  return name.replace(/^Experiment:\s*/i, '');
}

function formatReportTitle(title: string): string {
  return title.replace(/^Report:\s*/i, '').replace(/^Experiment:\s*/i, '');
}

function getReportSnippet(summary: string): string {
  const sentence = summary.split('. ')[0]?.trim();
  return sentence ? `${sentence}.` : 'Published report ready for operator review.';
}

function getRunStatusClass(status?: string): string {
  if (status === 'failed') return 'bg-coral/10 text-coral';
  if (status === 'succeeded') return 'bg-forest/10 text-forest';
  if (status === 'running') return 'bg-amber/10 text-amber';
  return 'bg-white/40 text-text-secondary';
}

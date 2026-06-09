import { useNavigate } from '@tanstack/react-router';
import { useQueries, useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { LiveBadge } from '@/components/ui/live-badge';
import { formatRelativeTime } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import { StatusDot } from '@/components/ui/status-dot';
import type { ControlPlaneOverview } from '@/types/overview';
import type { ExperimentDetail, ExperimentListItem, ExperimentRun } from '@/types/experiments';
import type { JobStatus } from '@/types/jobs';

interface ReportItem {
  id: string;
  thread_id: string;
  title: string;
  summary: string;
  status: string;
  created_at: string;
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

export function PipelineDashboardPage() {
  const navigate = useNavigate();
  const live = useLiveSubscription({
    topics: [
      'control-plane',
      'experiments',
      'reports',
      'threads',
      'proposals',
      'council',
      'discovery',
      'jobs',
      'manifests',
    ],
    queryKeys: [
      ['control-plane', 'overview'],
      ['experiments'],
      ['reports'],
      ['threads', 'detail'],
    ],
    fallbackIntervalMs: 30_000,
  });

  const { data: overviewData } = useQuery({
    queryKey: ['control-plane', 'overview'],
    queryFn: () => fetchApi<{ overview: ControlPlaneOverview }>('/api/v1/control-plane/overview'),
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
  const reportThreadIds = Array.from(new Set(reports.map((report) => report.thread_id).filter(Boolean)));

  const experimentDetailQueries = useQueries({
    queries: experiments.map((experiment) => ({
      queryKey: ['experiments', 'detail', experiment.id, 'dashboard'],
      queryFn: () => fetchApi<{ experiment: ExperimentDetail }>(`/api/v1/experiments/${experiment.id}`),
      staleTime: 30_000,
    })),
  });

  const reportThreadQueries = useQueries({
    queries: reportThreadIds.map((threadId) => ({
      queryKey: ['threads', 'detail', threadId, 'dashboard'],
      queryFn: () => fetchApi<ThreadBadgeResponse>(`/api/v1/threads/${threadId}`),
      staleTime: 30_000,
    })),
  });

  const experimentCostById = new Map<string, number>();
  experiments.forEach((experiment, index) => {
    const detail = experimentDetailQueries[index]?.data?.experiment;
    if (detail) {
      experimentCostById.set(experiment.id, getLatestRunCost(detail.runs));
    }
  });

  const threadSlugById = new Map<string, string>();
  reportThreadIds.forEach((threadId, index) => {
    const slug = reportThreadQueries[index]?.data?.thread.thread.slug;
    if (slug) {
      threadSlugById.set(threadId, slug);
    }
  });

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

  const stages = overview ? [
    { label: 'Ingest', count: overview.discovery.active_direction_watches, note: `${overview.discovery.queued_tasks} queued tasks` },
    {
      label: 'Scout',
      count: overview.scout.research_items_total,
      note: formatScoutNote(overview.scout.research_items_total, overview.scout.research_items_triaged, overview.discovery.failed_tasks),
      warn: overview.discovery.failed_tasks > 0,
    },
    { label: 'Architect', count: overview.inbox.under_review_proposals, note: `${overview.inbox.council_required_proposals} council-bound` },
    {
      label: 'Review',
      count: overview.inbox.council_required_proposals + overview.inbox.pending_council_escalations,
      note: overview.inbox.pending_council_escalations > 0 ? `${overview.inbox.pending_council_escalations} escalated` : 'no escalations',
      warn: overview.inbox.pending_council_escalations > 0,
    },
    {
      label: 'Engineer',
      count: overview.experiments.active_runs,
      note: overview.experiments.failed_runs_24h > 0 ? `${overview.experiments.failed_runs_24h} failed 24h` : 'no failed runs 24h',
      warn: overview.experiments.failed_runs_24h > 0,
    },
    {
      label: 'Chronicler',
      count: overview.manifests.published_count,
      note: `${overview.manifests.published_thread_count} thread / ${overview.manifests.published_global_count} global`,
    },
  ] : [];

  return (
    <div className="relative pb-6">
      <DashboardDecorativeGeometry />

      <div className="relative z-10 mb-9 pt-4 flex flex-col gap-6 xl:flex-row xl:items-end xl:justify-between">
        <div className="max-w-[700px]">
          <div className="mb-4 flex items-center gap-3">
            <span className="inline-flex items-center rounded-full bg-coral/85 px-5 py-2 font-body text-xs font-medium tracking-[0.02em] text-white">
              Pipeline Control
            </span>
            <LiveBadge compact={!live.isLive} />
          </div>
          <h1 className="mb-3 font-editorial text-[48px] font-light leading-[1.08] text-text-primary">
            Research Pipeline
          </h1>
          <p className="max-w-[640px] font-body text-[15px] leading-[1.55] text-text-body">
            Automated discovery, triage, and experimentation across arXiv, GitHub, HuggingFace, and OpenAlex. Six autonomous stages from ingestion through reviewed reports.
          </p>
        </div>

        {summaryCards.length > 0 && (
          <div className="grid gap-3 sm:grid-cols-3 xl:w-[602px] xl:self-start">
            {summaryCards.map((card) => (
              <div key={card.label} className="rounded-2xl border border-white/60 bg-white/44 px-5 py-4 backdrop-blur-xl">
                <p className="mb-2 font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                  {card.label}
                </p>
                <p className={`mb-1 font-editorial text-[30px] font-light leading-none ${card.tone}`}>
                  {card.value}
                </p>
                <p
                  className="font-body text-[11px] leading-[15px] text-text-muted"
                  style={{
                    display: '-webkit-box',
                    WebkitBoxOrient: 'vertical',
                    WebkitLineClamp: 2,
                    overflow: 'hidden',
                  }}
                >
                  {card.note}
                </p>
              </div>
            ))}
          </div>
        )}
      </div>

      <div className="relative z-10 glass-panel mb-6 px-8 py-7">
        <div className="mb-6 flex items-center justify-between">
          <SectionLabel>Pipeline Status</SectionLabel>
          {overview && (
            <span className="font-body text-[11px] text-text-subtle">
              Last cycle: {formatRelativeTime(overview.generated_at)}
            </span>
          )}
        </div>

        {stages.length > 0 ? (
          <div className="flex items-start gap-3">
            {stages.map((stage, index) => (
              <div key={stage.label} className="flex flex-1 items-start gap-3">
                <div className="flex-1 rounded-xl border border-white/60 bg-white/50 px-4 py-4 backdrop-blur-lg">
                  <p className="mb-2 font-body text-[10px] font-medium uppercase tracking-[0.04em] text-text-subtle">
                    {stage.label}
                  </p>
                  <p className="mb-2 font-editorial text-[32px] font-normal leading-none text-text-primary">
                    {stage.count}
                  </p>
                  <p className={`truncate font-body text-[11px] leading-[14px] ${stage.warn ? 'text-coral' : 'text-text-secondary'}`}>
                    {stage.note}
                  </p>
                </div>
                {index < stages.length - 1 && (
                  <div className="shrink-0 pt-10 text-text-muted">
                    <svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true">
                      <path d="M4 8h8m0 0-2.5-2.5M12 8l-2.5 2.5" stroke="currentColor" strokeWidth="1.1" strokeLinecap="round" strokeLinejoin="round" />
                    </svg>
                  </div>
                )}
              </div>
            ))}
          </div>
        ) : (
          <p className="py-4 font-body text-sm text-text-muted">Loading pipeline status...</p>
        )}
      </div>

      <div className="relative z-10 flex gap-5">
        <div className="glass-panel min-w-0 flex-1 px-7 py-6">
          <div className="mb-4 flex items-center justify-between gap-4">
            <SectionLabel>Active Experiments</SectionLabel>
          </div>
          {experiments.length === 0 ? (
            <p className="py-4 font-body text-sm text-text-muted">No active experiments</p>
          ) : (
            <div className="space-y-0">
              {experiments.map((experiment) => {
                const goToExperiment = () =>
                  navigate({ to: '/experiments/$experimentId', params: { experimentId: experiment.id } });
                return (
                <div
                  key={experiment.id}
                  role="button"
                  tabIndex={0}
                  onClick={goToExperiment}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter' || event.key === ' ') {
                      event.preventDefault();
                      goToExperiment();
                    }
                  }}
                  aria-label={`Open experiment ${formatCompactExperimentName(experiment.name)}`}
                  className="group flex cursor-pointer items-center gap-4 border-b border-white/20 py-[10px] last:border-0 focus:outline-none focus:ring-2 focus:ring-forest/40"
                >
                  <StatusDot status={(experiment.status || 'queued') as JobStatus} />
                  <p className="min-w-0 flex-1 truncate font-body text-[13px] leading-4 text-text-primary transition-colors group-hover:text-text-secondary">
                    {formatCompactExperimentName(experiment.name)}
                  </p>
                  <span className="shrink-0 font-body text-[11px] leading-[14px] text-text-subtle">
                    {experiment.provider_name}
                  </span>
                  <span className={`shrink-0 font-body text-[11px] leading-[14px] ${getRunStatusTextClass(experiment.latest_run_status)}`}>
                    {(experiment.latest_run_status || 'queued').toLowerCase()}
                  </span>
                  <span className="shrink-0 font-data text-[11px] leading-[14px] text-text-body">
                    {formatDashboardCost(experimentCostById.get(experiment.id))}
                  </span>
                </div>
                );
              })}
            </div>
          )}
        </div>

        <div className="glass-panel w-[400px] shrink-0 px-7 py-6">
          <div className="mb-4 flex items-center justify-between gap-4">
            <SectionLabel>Recent Reports</SectionLabel>
          </div>
          {reports.length === 0 ? (
            <p className="py-4 font-body text-sm text-text-muted">No reports yet</p>
          ) : (
            <div className="space-y-0">
              {reports.map((report) => (
                <div key={report.id} className="border-b border-white/20 py-3 last:border-0">
                  <h3 className="mb-1 line-clamp-2 font-editorial text-[15px] font-light leading-[18px] text-text-primary">
                    {formatCompactReportTitle(report.title)}
                  </h3>
                  <div className="flex items-center gap-2 font-body text-[11px] leading-3 text-text-subtle">
                    <span className="max-w-[220px] truncate">{formatReportMetaTag(threadSlugById.get(report.thread_id), report.title)}</span>
                    <span className="text-text-faint">•</span>
                    <span className={report.status === 'published' ? 'text-forest' : 'text-text-muted'}>{report.status}</span>
                    <span className="text-text-faint">•</span>
                    <span className="shrink-0">{formatRelativeTime(report.created_at)}</span>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>

      <div className="relative z-10 overflow-hidden px-px pb-2 pt-8">
        <p className="whitespace-nowrap font-body text-[8px] font-light leading-[1.4] text-text-subtle">
          Legal disclaimer: All data presented through AutoLab research pipeline is for automated research purposes only. Research items are ingested from public sources (arXiv, GitHub, HuggingFace, OpenAlex) and processed through autonomous triage, review, and experimentation stages. Cost estimates are approximate. Experiment execution is subject to compute provider availability.
        </p>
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

function formatScoutNote(total: number, triaged: number, failed: number): string {
  if (total === 0) {
    return failed > 0 ? `${failed} failed` : 'no items ingested';
  }
  const pct = Math.round((triaged / total) * 100);
  return failed > 0 ? `${pct}% triaged · ${failed} failed` : `${pct}% triaged`;
}

function formatExperimentName(name: string): string {
  return name.replace(/^Experiment:\s*/i, '');
}

function formatCompactExperimentName(name: string): string {
  const cleaned = formatExperimentName(name);
  if (cleaned.length <= 28) return cleaned;

  const compact = compactSlug(cleaned);
  return compact || cleaned;
}

function formatReportTitle(title: string): string {
  return title.replace(/^Report:\s*/i, '').replace(/^Experiment:\s*/i, '');
}

function formatCompactReportTitle(title: string): string {
  return formatReportTitle(title).replace(/^Reproduce and (stress-test|extend):\s*/i, '');
}

function getReportTag(title: string): string {
  return compactSlug(formatReportTitle(title)) || 'published';
}

function formatReportMetaTag(threadSlug: string | undefined, title: string): string {
  if (threadSlug) {
    return compactSlug(threadSlug) || threadSlug;
  }
  return getReportTag(title);
}

function compactSlug(value: string): string {
  const tokens = value
    .toLowerCase()
    .replace(/[^a-z0-9\s-]/g, ' ')
    .split(/[\s-]+/)
    .filter(Boolean)
    .filter((token) => !STOP_WORDS.has(token));

  if (tokens.length === 0) return '';

  const selected: string[] = [];
  for (const token of tokens) {
    if (selected.length === 3) break;
    if (token.length <= 2 && !/[0-9]/.test(token)) continue;
    selected.push(token);
  }

  return selected.join('-');
}

function getLatestRunCost(runs: ExperimentRun[]): number {
  if (runs.length === 0) return 0;

  const latestRun = [...runs].sort((left, right) => {
    const leftTime = Date.parse(left.updated_at || left.created_at);
    const rightTime = Date.parse(right.updated_at || right.created_at);
    return rightTime - leftTime;
  })[0];

  return latestRun?.cost_cents ?? 0;
}

function formatDashboardCost(costCents?: number): string {
  if (costCents === undefined) return '—';
  return formatCents(costCents);
}

function getRunStatusTextClass(status?: string): string {
  if (status === 'failed') return 'text-coral';
  if (status === 'succeeded') return 'text-forest';
  if (status === 'running') return 'text-forest';
  return 'text-text-subtle';
}

function DashboardDecorativeGeometry() {
  return (
    <div className="pointer-events-none absolute inset-0 overflow-hidden" aria-hidden="true">
      <div className="absolute left-[255px] top-[62px] h-3 w-3 text-white/25">
        <svg width="12" height="12" viewBox="0 0 12 12" fill="none">
          <path d="M6 1v10M1 6h10" stroke="currentColor" strokeWidth="0.8" strokeLinecap="round" />
        </svg>
      </div>
      <div className="absolute right-[52px] top-[6px] flex h-[92px] w-[92px] items-center justify-center rounded-full border border-white/28 text-white/24">
        <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
          <path d="M4 4l10 10M14 4 4 14" stroke="currentColor" strokeWidth="1" strokeLinecap="round" />
        </svg>
      </div>
      <div className="absolute bottom-[84px] left-[8px] h-[102px] w-[102px] rounded-full border border-white/18" />
      <div className="absolute bottom-[110px] left-[68px] h-[58px] w-[58px] rounded-full border border-white/14" />
    </div>
  );
}

const STOP_WORDS = new Set([
  'a',
  'an',
  'and',
  'analysis',
  'architecture',
  'baseline',
  'extend',
  'for',
  'from',
  'incremental',
  'into',
  'laws',
  'network',
  'of',
  'on',
  'paper',
  'privacy',
  'reproduce',
  'reproduction',
  'report',
  'stress',
  'study',
  'task',
  'test',
  'the',
  'through',
  'to',
  'via',
  'with',
]);

import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { fetchApi, fetchApiParsed } from '@/lib/api-client';
import { formatRelativeTime } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import { EmptyState } from '@/components/ui/empty-state';
import { TasteDiagnosticsSchema } from '@/lib/schemas/taste';
import type { TasteDiagnostics, TasteThreadRollup } from '@/types/taste';

interface ComparisonRun {
  id: string;
  baseline_version_id: string;
  baseline_version_name: string;
  candidate_version_id: string;
  candidate_version_name: string;
  source: string;
  sample_limit: number;
  winner_version_id?: string | null;
  status: string;
  created_at: string;
}

interface OutcomeSignal {
  research_item_id: string;
  title: string;
  citation_count: number;
  influence_score: number;
  adoption_score: number;
  overall_outcome_score: number;
}

interface ComparisonRow {
  id: string;
  baseline: string;
  candidate: string;
  source: string;
  samples: number | null;
  winner: string | null;
  status: string;
  createdAt: string | null;
  placeholder?: boolean;
}

type Tab = 'comparisons' | 'outcomes' | 'rollups' | 'portfolio' | 'metrics';

const TABS: { value: Tab; label: string }[] = [
  { value: 'comparisons', label: 'Comparisons' },
  { value: 'outcomes', label: 'Outcomes' },
  { value: 'rollups', label: 'Thread Rollups' },
  { value: 'portfolio', label: 'Portfolio' },
  { value: 'metrics', label: 'Metrics' },
];

function asRecord(value: unknown): Record<string, unknown> | null {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return null;
  return value as Record<string, unknown>;
}

function readNumber(record: Record<string, unknown> | null, key: string): number | null {
  const value = record?.[key];
  return typeof value === 'number' ? value : null;
}

function readString(record: Record<string, unknown> | null, key: string): string | null {
  const value = record?.[key];
  return typeof value === 'string' ? value : null;
}

function readRecordArray(record: Record<string, unknown> | null, key: string): Record<string, unknown>[] {
  const value = record?.[key];
  if (!Array.isArray(value)) return [];
  return value
    .map((item) => asRecord(item))
    .filter((item): item is Record<string, unknown> => !!item);
}

function compactTitle(value: string | null | undefined): string {
  if (!value) return 'Untitled';
  return value.replace(/^Thread:\s*/i, '').trim();
}

function formatSignedDecimal(value: number | null | undefined): string {
  if (value == null || Number.isNaN(value)) return '—';
  return `${value > 0 ? '+' : ''}${value.toFixed(2)}`;
}

function formatCents(cents: number | null | undefined): string {
  if (cents == null || Number.isNaN(cents)) return '—';
  return `$${(cents / 100).toFixed(2)}`;
}

function ComparisonTable({
  rows,
}: {
  rows: ComparisonRow[];
}) {
  return (
    <div className="glass-panel border border-white/60 p-4">
      <table className="w-full table-fixed">
        <thead>
          <tr className="border-b border-black/8">
            <th className="w-8 pb-3 text-left" />
            <th className="px-2 pb-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
              Baseline
            </th>
            <th className="px-2 pb-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
              Candidate
            </th>
            <th className="w-28 px-2 pb-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
              Source
            </th>
            <th className="w-20 px-2 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
              Samples
            </th>
            <th className="w-28 px-2 pb-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
              Winner
            </th>
            <th className="w-20 px-2 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
              Date
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.id} className="border-b border-black/6 last:border-b-0">
              <td className="py-3">
                <span
                  className={`inline-block h-2 w-2 rounded-full ${
                    row.status === 'running'
                      ? 'bg-amber'
                      : row.winner === 'candidate'
                        ? 'bg-forest'
                        : row.winner === 'baseline'
                          ? 'bg-forest/80'
                          : 'bg-text-muted'
                  } ${row.placeholder ? 'opacity-30' : ''}`}
                />
              </td>
              <td className={`px-2 py-3 pr-3 font-data text-xs ${row.placeholder ? 'text-text-muted' : 'text-text-primary'}`}>
                <span className="block truncate">{row.baseline}</span>
              </td>
              <td className={`px-2 py-3 pr-3 font-data text-xs ${row.placeholder ? 'text-text-muted' : 'text-forest'}`}>
                <span className="block truncate">{row.candidate}</span>
              </td>
              <td className="px-2 py-3 font-body text-xs text-text-secondary">{row.source}</td>
              <td className="px-2 py-3 text-right font-data text-xs text-text-secondary">{row.samples ?? '—'}</td>
              <td className="px-2 py-3">
                {row.winner ? (
                  <span
                    className={`inline-flex rounded-md px-2 py-1 font-body text-[10px] font-medium ${
                      row.winner === 'candidate'
                        ? 'bg-forest/10 text-forest'
                        : row.winner === 'baseline'
                          ? 'bg-white/55 text-text-secondary'
                          : 'bg-amber/10 text-amber'
                    } ${row.placeholder ? 'opacity-30' : ''}`}
                  >
                    {row.winner}
                  </span>
                ) : (
                  <span className="font-body text-xs text-text-muted">—</span>
                )}
              </td>
              <td className="px-2 py-3 text-right font-body text-xs text-text-muted">
                {row.createdAt ? formatRelativeTime(row.createdAt) : '—'}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function OutcomesTable({ rows }: { rows: OutcomeSignal[] }) {
  const displayRows = rows.slice(0, 4);
  return (
    <div className="glass-panel border border-white/60 p-4">
      {displayRows.length === 0 ? (
        <EmptyState message="No outcome signals yet" />
      ) : (
        <table className="w-full table-fixed">
          <thead>
            <tr className="border-b border-black/8">
              <th className="pb-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                Item
              </th>
              <th className="w-14 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                Cite
              </th>
              <th className="w-14 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                Infl
              </th>
              <th className="w-14 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                Adopt
              </th>
              <th className="w-16 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                Overall
              </th>
            </tr>
          </thead>
          <tbody>
            {displayRows.map((row) => (
              <tr key={row.research_item_id} className="border-b border-black/6 last:border-b-0">
                <td className="py-3 pr-3 font-body text-sm text-text-primary">
                  <span className="block truncate">{row.title}</span>
                </td>
                <td className="py-3 text-right font-data text-xs text-text-secondary">{row.citation_count}</td>
                <td className="py-3 text-right font-data text-xs text-text-secondary">{row.influence_score.toFixed(2)}</td>
                <td className="py-3 text-right font-data text-xs text-text-secondary">{row.adoption_score.toFixed(2)}</td>
                <td
                  className={`py-3 text-right font-data text-xs ${
                    row.overall_outcome_score < 0.2 ? 'text-coral' : 'text-text-primary'
                  }`}
                >
                  {row.overall_outcome_score.toFixed(2)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
}

function RollupsTable({ rows }: { rows: TasteThreadRollup[] }) {
  const displayRows = rows.slice(0, 4);
  return (
    <div className="glass-panel border border-white/60 p-4">
      {displayRows.length === 0 ? (
        <EmptyState message="No thread rollups yet" />
      ) : (
        <table className="w-full table-fixed">
          <thead>
            <tr className="border-b border-black/8">
              <th className="pb-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                Thread
              </th>
              <th className="w-14 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                Qual
              </th>
              <th className="w-14 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                Calib
              </th>
              <th className="w-14 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                Momt
              </th>
              <th className="w-14 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                Evid
              </th>
            </tr>
          </thead>
          <tbody>
            {displayRows.map((row) => (
              <tr key={row.thread_id} className="border-b border-black/6 last:border-b-0">
                <td className="py-3 pr-3 font-body text-sm text-text-primary">
                  <span className="block truncate">{compactTitle(row.thread_title || row.thread_slug)}</span>
                </td>
                <td className={`py-3 text-right font-data text-xs ${row.quality_score < 0.45 ? 'text-coral' : 'text-forest'}`}>
                  {row.quality_score.toFixed(2)}
                </td>
                <td className="py-3 text-right font-data text-xs text-text-secondary">
                  {row.calibration_confidence.toFixed(2)}
                </td>
                <td
                  className={`py-3 text-right font-data text-xs ${
                    row.outcome_momentum < 0 ? 'text-coral' : row.outcome_momentum > 0 ? 'text-amber' : 'text-text-secondary'
                  }`}
                >
                  {formatSignedDecimal(row.outcome_momentum)}
                </td>
                <td className="py-3 text-right font-data text-xs text-text-secondary">
                  {row.evidence_breadth.toFixed(2)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
}

export function TasteDeepDivePage() {
  const [tab, setTab] = useState<Tab>('comparisons');
  useLiveSubscription({
    topics: ['taste', 'experiments', 'threads'],
    queryKeys: [['taste'], ['experiments'], ['threads']],
    throttleMs: 30_000,
    fallbackIntervalMs: false,
  });

  const { data: diagnosticsData } = useQuery({
    queryKey: ['taste', 'diagnostics'],
    queryFn: async () => {
      const parsed = await fetchApiParsed('/api/v1/taste/diagnostics', undefined, TasteDiagnosticsSchema);
      return parsed as unknown as TasteDiagnostics;
    },
  });

  const { data: comparisonsData } = useQuery({
    queryKey: ['taste', 'comparisons'],
    queryFn: () => fetchApi<{ items: ComparisonRun[] }>('/api/v1/taste/comparisons', { limit: 10 }),
  });

  const { data: outcomesData } = useQuery({
    queryKey: ['taste', 'outcomes'],
    queryFn: () => fetchApi<{ items: OutcomeSignal[] }>('/api/v1/taste/outcomes', { limit: 10 }),
  });

  const { data: rollupsData } = useQuery({
    queryKey: ['taste', 'threads'],
    queryFn: () => fetchApi<{ items: TasteThreadRollup[] }>('/api/v1/taste/threads', { limit: 10 }),
  });

  const { data: metricsData } = useQuery({
    queryKey: ['taste', 'metrics'],
    queryFn: () =>
      fetchApi<{
        items: Array<{
          id: string;
          metric_kind: string;
          version_name: string;
          window_label: string;
          created_at: string;
        }>;
      }>('/api/v1/taste/metrics'),
  });

  const portfolio = useMemo(() => {
    const payload = asRecord(diagnosticsData?.latest_metrics?.portfolio?.payload);
    return {
      averageQuality: readNumber(payload, 'average_quality_score'),
      humanGateCount: readNumber(payload, 'human_gate_thread_count'),
      topThreads: readRecordArray(payload, 'top_threads'),
    };
  }, [diagnosticsData]);

  const comparisonRows = useMemo(() => {
    const rows: ComparisonRow[] = (comparisonsData?.items ?? []).slice(0, 3).map((item) => {
      let winner: string | null = null;
      if (item.status === 'running') {
        winner = 'running';
      } else if (item.winner_version_id === item.candidate_version_id) {
        winner = 'candidate';
      } else if (item.winner_version_id === item.baseline_version_id) {
        winner = 'baseline';
      }

      return {
        id: item.id,
        baseline: item.baseline_version_name,
        candidate: item.candidate_version_name,
        source: item.source,
        samples: item.sample_limit,
        winner,
        status: item.status,
        createdAt: item.created_at,
      };
    });

    while (rows.length < 3) {
      rows.push({
        id: `placeholder-${rows.length}`,
        baseline: 'Awaiting baseline',
        candidate: 'Awaiting candidate',
        source: '—',
        samples: null,
        winner: null,
        status: 'idle',
        createdAt: null,
        placeholder: true,
      });
    }

    return rows;
  }, [comparisonsData]);

  const renderComparisonsOverview = () => (
    <div className="space-y-8">
      <section>
        <SectionLabel>Version Comparisons</SectionLabel>
        <div className="mt-4">
          <ComparisonTable rows={comparisonRows} />
        </div>
      </section>

      <section className="grid gap-5 lg:grid-cols-2">
        <div>
          <SectionLabel>Outcome Signals</SectionLabel>
          <div className="mt-4">
            <OutcomesTable rows={outcomesData?.items ?? []} />
          </div>
        </div>
        <div>
          <SectionLabel>Thread Rollups</SectionLabel>
          <div className="mt-4">
            <RollupsTable rows={rollupsData?.items ?? []} />
          </div>
        </div>
      </section>
    </div>
  );

  const renderPortfolio = () => (
    <section className="grid gap-5 lg:grid-cols-[0.82fr_1.18fr]">
      <div className="glass-panel border border-white/60 p-6">
        <div className="grid grid-cols-2 gap-4">
          <StatCard
            label="Average Quality"
            value={portfolio.averageQuality != null ? portfolio.averageQuality.toFixed(2) : '—'}
            detail="portfolio snapshot"
          />
          <StatCard
            label="Human Gates"
            value={portfolio.humanGateCount?.toFixed(0) ?? '—'}
            detail="allocation changes requiring review"
          />
        </div>
      </div>
      <div className="glass-panel border border-white/60 p-4">
        {portfolio.topThreads.length === 0 ? (
          <EmptyState message="No portfolio rollups yet" />
        ) : (
          <table className="w-full table-fixed">
            <thead>
              <tr className="border-b border-black/8">
                <th className="pb-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                  Thread
                </th>
                <th className="w-16 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                  Quality
                </th>
                <th className="w-20 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                  Budget
                </th>
                <th className="w-16 pb-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                  Tier
                </th>
              </tr>
            </thead>
            <tbody>
              {portfolio.topThreads.slice(0, 6).map((thread, index) => {
                const hint = asRecord(thread.allocation_hint);
                return (
                  <tr key={`${readString(thread, 'thread_slug') ?? 'thread'}-${index}`} className="border-b border-black/6 last:border-b-0">
                    <td className="py-3 pr-3 font-body text-sm text-text-primary">
                      <span className="block truncate">
                        {compactTitle(readString(thread, 'thread_title') ?? readString(thread, 'thread_slug'))}
                      </span>
                    </td>
                    <td className="py-3 text-right font-data text-xs text-text-secondary">
                      {(readNumber(thread, 'quality_score') ?? 0).toFixed(2)}
                    </td>
                    <td className="py-3 text-right font-data text-xs text-text-secondary">
                      {formatCents(readNumber(hint, 'recommended_target_budget_cents'))}
                    </td>
                    <td className="py-3 font-body text-xs text-text-secondary">
                      {readString(hint, 'suggested_portfolio_tier') ?? '—'}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </div>
    </section>
  );

  const renderMetrics = () => (
    <section>
      <SectionLabel>Metric Snapshots</SectionLabel>
      <div className="glass-panel border border-white/60 p-4 mt-4">
        {(metricsData?.items ?? []).length === 0 ? (
          <EmptyState message="No metric snapshots yet" />
        ) : (
          <table className="w-full table-fixed">
            <thead>
              <tr className="border-b border-black/8">
                <th className="pb-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                  Metric
                </th>
                <th className="w-24 pb-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                  Version
                </th>
                <th className="w-24 pb-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                  Window
                </th>
                <th className="w-20 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                  Date
                </th>
              </tr>
            </thead>
            <tbody>
              {(metricsData?.items ?? []).slice(0, 6).map((metric) => (
                <tr key={metric.id} className="border-b border-black/6 last:border-b-0">
                  <td className="py-3 pr-3 font-body text-sm text-text-primary">
                    <span className="block truncate">{metric.metric_kind}</span>
                  </td>
                  <td className="py-3 font-data text-xs text-text-secondary">{metric.version_name}</td>
                  <td className="py-3 font-body text-xs text-text-secondary">{metric.window_label}</td>
                  <td className="py-3 text-right font-body text-xs text-text-muted">
                    {formatRelativeTime(metric.created_at)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </section>
  );

  return (
    <div className="pb-12 space-y-8">
      <header className="space-y-4">
        <div>
          <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
            Taste Deep Dive
          </p>
          <h1 className="mt-2 font-editorial text-[44px] font-light leading-tight text-text-primary">
            Scoring Intelligence
          </h1>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {TABS.map((tabOption) => (
            <button
              key={tabOption.value}
              onClick={() => setTab(tabOption.value)}
              className={`glass-pill font-body text-sm font-medium transition-all cursor-pointer ${
                tab === tabOption.value
                  ? 'bg-white/70 text-text-primary shadow-sm'
                  : 'text-text-secondary hover:text-text-primary'
              }`}
            >
              {tabOption.label}
            </button>
          ))}
        </div>
      </header>

      {tab === 'comparisons' && renderComparisonsOverview()}
      {tab === 'outcomes' && (
        <section>
          <SectionLabel>Outcome Signals</SectionLabel>
          <div className="mt-4">
            <OutcomesTable rows={outcomesData?.items ?? []} />
          </div>
        </section>
      )}
      {tab === 'rollups' && (
        <section>
          <SectionLabel>Thread Rollups</SectionLabel>
          <div className="mt-4">
            <RollupsTable rows={rollupsData?.items ?? []} />
          </div>
        </section>
      )}
      {tab === 'portfolio' && renderPortfolio()}
      {tab === 'metrics' && renderMetrics()}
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

function StatCard({
  label,
  value,
  detail,
}: {
  label: string;
  value: string;
  detail: string;
}) {
  return (
    <div className="rounded-[12px] bg-white/50 px-5 py-4">
      <p className="font-editorial text-[28px] font-light leading-none text-text-primary">{value}</p>
      <p className="mt-2 font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-secondary">
        {label}
      </p>
      <p className="mt-1 font-body text-[11px] text-text-muted">{detail}</p>
    </div>
  );
}

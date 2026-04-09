import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { formatRelativeTime } from '@/lib/format';
import { EmptyState } from '@/components/ui/empty-state';
import type { TasteDiagnostics } from '@/types/taste';

interface ComparisonRun {
  id: string;
  baseline_version_id: string;
  baseline_version_name: string;
  candidate_version_id: string;
  candidate_version_name: string;
  source: string;
  sample_count: number;
  winner: string;
  status: string;
  created_at: string;
}

interface OutcomeSignal {
  id: string;
  research_item_id: string;
  title: string;
  citation_count: number;
  influence_score: number;
  adoption_score: number;
  overall_score: number;
}

interface ThreadRollup {
  thread_id: string;
  thread_slug: string;
  quality_score: number;
  calibration_score: number;
  momentum: number;
  evidence_count: number;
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

function readString(record: Record<string, unknown> | null, key: string): string | null {
  const value = record?.[key];
  return typeof value === 'string' ? value : null;
}

function readNumber(record: Record<string, unknown> | null, key: string): number | null {
  const value = record?.[key];
  return typeof value === 'number' ? value : null;
}

function readRecordArray(record: Record<string, unknown> | null, key: string): Record<string, unknown>[] {
  const value = record?.[key];
  if (!Array.isArray(value)) return [];
  return value
    .map((item) => asRecord(item))
    .filter((item): item is Record<string, unknown> => !!item);
}

function formatPercent(value: number | null | undefined, digits = 0): string {
  if (value == null || Number.isNaN(value)) return '—';
  const scaled = value <= 1 ? value * 100 : value;
  return `${scaled.toFixed(digits)}%`;
}

function formatSignedPercent(value: number | null | undefined, digits = 0): string {
  if (value == null || Number.isNaN(value)) return '—';
  const scaled = value <= 1 && value >= -1 ? value * 100 : value;
  const prefix = scaled > 0 ? '+' : '';
  return `${prefix}${scaled.toFixed(digits)}%`;
}

function formatCents(cents: number | null | undefined): string {
  if (cents == null || Number.isNaN(cents)) return '—';
  return `$${(cents / 100).toFixed(2)}`;
}

export function TasteDeepDivePage() {
  const [tab, setTab] = useState<Tab>('comparisons');
  const { data: diagnosticsData } = useQuery({
    queryKey: ['taste', 'diagnostics'],
    queryFn: () => fetchApi<TasteDiagnostics>('/api/v1/taste/diagnostics'),
  });

  const summary = (() => {
    const latestComparison = asRecord(diagnosticsData?.latest_comparison);
    const comparisonSummary = asRecord(latestComparison?.summary_metrics);
    const comparisonDelta = asRecord(comparisonSummary?.delta);
    const portfolioPayload = asRecord(diagnosticsData?.latest_metrics?.portfolio?.payload);
    return {
      versionName: diagnosticsData?.version_name ?? '—',
      baselineName: readString(latestComparison, 'baseline_version_name'),
      candidateName: readString(latestComparison, 'candidate_version_name'),
      scoreDelta: readNumber(comparisonDelta, 'score_delta'),
      avgQuality: readNumber(portfolioPayload, 'average_quality_score'),
      humanGateCount: readNumber(portfolioPayload, 'human_gate_thread_count'),
      topThreads: readRecordArray(portfolioPayload, 'top_threads'),
    };
  })();

  return (
    <div className="pb-12">
      {/* Header */}
      <div className="mb-6">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
          Taste Deep Dive
        </p>
        <h1 className="font-editorial text-[44px] font-light leading-tight text-text-primary mb-4">
          Scoring Intelligence
        </h1>
        <div className="flex items-center gap-2">
          {TABS.map((t) => (
            <button
              key={t.value}
              onClick={() => setTab(t.value)}
              className={`glass-pill font-body text-sm font-medium transition-all cursor-pointer ${
                tab === t.value ? 'bg-white/70 text-text-primary shadow-sm' : 'text-text-secondary hover:text-text-primary'
              }`}
            >
              {t.label}
            </button>
          ))}
        </div>
      </div>

      <div className="grid grid-cols-4 gap-4 mb-6">
        <StatCard label="Version" value={summary.versionName} detail="active taste profile" />
        <StatCard label="Comparison" value={summary.baselineName && summary.candidateName ? `${summary.baselineName} → ${summary.candidateName}` : '—'} detail="latest baseline vs candidate" />
        <StatCard label="Score Delta" value={formatSignedPercent(summary.scoreDelta)} detail="latest comparison shift" />
        <StatCard label="Human Gates" value={summary.humanGateCount?.toFixed(0) ?? '—'} detail="portfolio recommendations" />
      </div>

      {tab === 'comparisons' && <ComparisonsTab summary={summary} />}
      {tab === 'outcomes' && <OutcomesTab />}
      {tab === 'rollups' && <RollupsTab />}
      {tab === 'portfolio' && <PortfolioTab topThreads={summary.topThreads} avgQuality={summary.avgQuality} humanGateCount={summary.humanGateCount} />}
      {tab === 'metrics' && <MetricsTab />}
    </div>
  );
}

function ComparisonsTab({
  summary,
}: {
  summary: {
    baselineName: string | null;
    candidateName: string | null;
    scoreDelta: number | null;
  };
}) {
  const { data, isLoading } = useQuery({
    queryKey: ['taste', 'comparisons'],
    queryFn: () => fetchApi<{ items: ComparisonRun[] }>('/api/v1/taste/comparisons', { limit: 10 }),
  });
  const items = data?.items ?? [];

  return (
    <>
      <div className="glass-panel p-6 mb-5">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-3">
          Latest Evaluation Pair
        </p>
        <div className="flex items-baseline gap-3">
          <span className="font-editorial text-[28px] font-light text-text-primary">
            {summary.baselineName ?? '—'}
          </span>
          <span className="font-body text-sm text-text-muted">vs</span>
          <span className="font-editorial text-[28px] font-light text-forest">
            {summary.candidateName ?? '—'}
          </span>
          <span className="glass-pill font-body text-xs font-medium text-text-secondary">
            {formatSignedPercent(summary.scoreDelta)} score delta
          </span>
        </div>
      </div>
      <SectionLabel>Version Comparisons</SectionLabel>
      <div className="glass-panel p-1 mt-3">
        {isLoading ? <Loading /> : items.length === 0 ? <EmptyState message="No comparisons" /> : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-white/30">
                <th className="px-4 py-3 w-[30px]" />
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Baseline</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Candidate</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Source</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[70px]">Samples</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[90px]">Winner</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Date</th>
              </tr>
            </thead>
            <tbody>
              {items.map((c) => (
                <tr key={c.id} className="border-b border-white/20">
                  <td className="px-4 py-3">
                    <span className={`inline-block w-2 h-2 rounded-full ${c.status === 'succeeded' ? 'bg-forest' : c.status === 'running' ? 'bg-amber' : 'bg-text-muted'}`} />
                  </td>
                  <td className="px-4 py-3 font-data text-xs text-text-secondary">{c.baseline_version_name}</td>
                  <td className="px-4 py-3 font-data text-xs text-forest font-medium">{c.candidate_version_name}</td>
                  <td className="px-4 py-3 font-body text-xs text-text-secondary">{c.source}</td>
                  <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">{c.sample_count}</td>
                  <td className="px-4 py-3">
                    {c.winner ? (
                      <span className={`inline-block px-2 py-0.5 rounded-md font-body text-[10px] font-medium ${c.winner === 'candidate' ? 'bg-forest/10 text-forest' : c.winner === 'running' ? 'bg-amber/10 text-amber' : 'bg-white/40 text-text-secondary'}`}>
                        {c.winner}
                      </span>
                    ) : '—'}
                  </td>
                  <td className="px-4 py-3 text-right font-body text-xs text-text-muted">{formatRelativeTime(c.created_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </>
  );
}

function OutcomesTab() {
  const { data, isLoading } = useQuery({
    queryKey: ['taste', 'outcomes'],
    queryFn: () => fetchApi<{ items: OutcomeSignal[] }>('/api/v1/taste/outcomes', { limit: 10 }),
  });
  const items = data?.items ?? [];

  return (
    <div className="flex gap-5">
      <div className="flex-1 min-w-0">
        <SectionLabel>Outcome Signals</SectionLabel>
        <div className="glass-panel p-1 mt-3">
          {isLoading ? <Loading /> : items.length === 0 ? <EmptyState message="No outcome data" /> : (
            <table className="w-full">
              <thead>
                <tr className="border-b border-white/30">
                  <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Item</th>
                  <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[60px]">Cite</th>
                  <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[60px]">Infl</th>
                  <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[60px]">Adopt</th>
                  <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[70px]">Overall</th>
                </tr>
              </thead>
              <tbody>
                {items.map((o) => (
                  <tr key={o.id} className="border-b border-white/20">
                    <td className="px-4 py-3 font-body text-sm text-text-primary">{o.title || o.research_item_id.slice(0, 12)}</td>
                    <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">{o.citation_count}</td>
                    <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">{o.influence_score.toFixed(2)}</td>
                    <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">{o.adoption_score.toFixed(2)}</td>
                    <td className={`px-4 py-3 text-right font-data text-xs font-medium ${o.overall_score < 0.3 ? 'text-coral' : 'text-text-primary'}`}>{o.overall_score.toFixed(2)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </div>
    </div>
  );
}

function RollupsTab() {
  const { data, isLoading } = useQuery({
    queryKey: ['taste', 'threads'],
    queryFn: () => fetchApi<{ items: ThreadRollup[] }>('/api/v1/taste/threads', { limit: 20 }),
  });
  const items = data?.items ?? [];

  return (
    <>
      <SectionLabel>Thread Rollups</SectionLabel>
      <div className="glass-panel p-1 mt-3">
        {isLoading ? <Loading /> : items.length === 0 ? <EmptyState message="No thread rollups" /> : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-white/30">
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Thread</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[60px]">Qual</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[60px]">Calib</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[60px]">Momt</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[60px]">Evid</th>
              </tr>
            </thead>
            <tbody>
              {items.map((r) => (
                <tr key={r.thread_id} className="border-b border-white/20">
                  <td className="px-4 py-3 font-body text-sm text-text-primary">{r.thread_slug}</td>
                  <td className={`px-4 py-3 text-right font-data text-xs ${r.quality_score < 0.5 ? 'text-coral' : 'text-forest'}`}>{r.quality_score.toFixed(2)}</td>
                  <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">{r.calibration_score.toFixed(2)}</td>
                  <td className={`px-4 py-3 text-right font-data text-xs ${r.momentum < 0 ? 'text-coral' : 'text-forest'}`}>{r.momentum > 0 ? '+' : ''}{r.momentum.toFixed(2)}</td>
                  <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">{r.evidence_count.toFixed(2)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </>
  );
}

function PortfolioTab({
  topThreads,
  avgQuality,
  humanGateCount,
}: {
  topThreads: Record<string, unknown>[];
  avgQuality: number | null;
  humanGateCount: number | null;
}) {
  return (
    <>
      <SectionLabel>Portfolio View</SectionLabel>
      <div className="grid grid-cols-[0.85fr_1.15fr] gap-5 mt-3">
        <div className="glass-panel p-6">
          <div className="grid grid-cols-2 gap-4">
            <StatCard label="Average Quality" value={formatPercent(avgQuality)} detail="across ranked threads" />
            <StatCard label="Human Gates" value={humanGateCount?.toFixed(0) ?? '—'} detail="allocation changes requiring review" />
          </div>
        </div>
        <div className="glass-panel p-1">
          {topThreads.length === 0 ? (
            <EmptyState message="No portfolio data" />
          ) : (
            <table className="w-full">
              <thead>
                <tr className="border-b border-white/30">
                  <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Thread</th>
                  <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[70px]">Quality</th>
                  <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[90px]">Budget</th>
                  <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Tier</th>
                </tr>
              </thead>
              <tbody>
                {topThreads.slice(0, 8).map((thread, index) => {
                  const hint = asRecord(thread.allocation_hint);
                  return (
                    <tr key={`${readString(thread, 'thread_slug') ?? 'thread'}-${index}`} className="border-b border-white/20">
                      <td className="px-4 py-3 font-body text-sm text-text-primary">
                        {readString(thread, 'thread_title') ?? readString(thread, 'thread_slug') ?? 'Thread'}
                      </td>
                      <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">
                        {formatPercent(readNumber(thread, 'quality_score'))}
                      </td>
                      <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">
                        {formatCents(readNumber(hint, 'recommended_target_budget_cents'))}
                      </td>
                      <td className="px-4 py-3 font-body text-xs text-text-secondary">
                        {readString(hint, 'suggested_portfolio_tier') ?? '—'}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          )}
        </div>
      </div>
    </>
  );
}

function MetricsTab() {
  const { data, isLoading } = useQuery({
    queryKey: ['taste', 'metrics'],
    queryFn: () => fetchApi<{ items: { id: string; metric_kind: string; version_name: string; window_label: string; payload: Record<string, unknown>; created_at: string }[] }>('/api/v1/taste/metrics'),
  });
  const items = data?.items ?? [];

  return (
    <>
      <SectionLabel>Metric Snapshots</SectionLabel>
      <div className="glass-panel p-1 mt-3">
        {isLoading ? <Loading /> : items.length === 0 ? <EmptyState message="No metric snapshots" /> : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-white/30">
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Metric</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[120px]">Version</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[100px]">Window</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Date</th>
              </tr>
            </thead>
            <tbody>
              {items.map((m) => (
                <tr key={m.id} className="border-b border-white/20">
                  <td className="px-4 py-3 font-body text-sm text-text-primary">{m.metric_kind}</td>
                  <td className="px-4 py-3 font-data text-xs text-text-secondary">{m.version_name}</td>
                  <td className="px-4 py-3 font-body text-xs text-text-secondary">{m.window_label}</td>
                  <td className="px-4 py-3 text-right font-body text-xs text-text-muted">{formatRelativeTime(m.created_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </>
  );
}

function SectionLabel({ children }: { children: React.ReactNode }) {
  return <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">{children}</h2>;
}

function Loading() {
  return <div className="py-12 text-center"><p className="font-body text-sm text-text-muted">Loading...</p></div>;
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
    <div className="glass-card p-4">
      <p className="font-editorial text-[24px] font-light text-text-primary leading-none">{value}</p>
      <p className="font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-secondary mt-2">
        {label}
      </p>
      <p className="font-body text-[11px] text-text-muted mt-1">{detail}</p>
    </div>
  );
}

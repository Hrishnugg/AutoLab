import { useMemo } from 'react';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { formatRelativeTime } from '@/lib/format';
import { EmptyState } from '@/components/ui/empty-state';
import type {
  TasteDiagnostics,
  TasteBacktestRun,
  TasteConvergenceEvent,
  TasteInternalConsistencyEvent,
} from '@/types/taste';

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

export function TasteAnalyticsPage() {
  // Diagnostics (includes latest metrics)
  const { data: diagData } = useQuery({
    queryKey: ['taste', 'diagnostics'],
    queryFn: () => fetchApi<TasteDiagnostics>('/api/v1/taste/diagnostics'),
  });

  // Backtests
  const { data: backtestsData } = useQuery({
    queryKey: ['taste', 'backtests'],
    queryFn: () => fetchApi<{ items: TasteBacktestRun[] }>('/api/v1/taste/backtests', { limit: 10 }),
  });

  // Convergence
  const { data: convergenceData } = useQuery({
    queryKey: ['taste', 'convergence'],
    queryFn: () => fetchApi<{ items: TasteConvergenceEvent[] }>('/api/v1/taste/convergence', { limit: 50 }),
  });

  // Internal consistency
  const { data: consistencyData } = useQuery({
    queryKey: ['taste', 'consistency'],
    queryFn: () => fetchApi<{ items: TasteInternalConsistencyEvent[] }>('/api/v1/taste/internal-consistency', { limit: 20 }),
  });

  const backtests = backtestsData?.items ?? [];
  const convergence = convergenceData?.items ?? [];
  const consistency = consistencyData?.items ?? [];

  // Derive headline stats
  const latestBacktest = backtests.find((b) => b.status === 'succeeded');
  const hits = consistency.filter((c) => c.label === 'hit').length;
  const misses = consistency.filter((c) => c.label === 'miss').length;

  const snapshot = useMemo(() => {
    const latestComparison = asRecord(diagData?.latest_comparison);
    const comparisonSummary = asRecord(latestComparison?.summary_metrics);
    const comparisonDelta = asRecord(comparisonSummary?.delta);
    const backtestPayload = asRecord(diagData?.latest_metrics?.backtest?.payload);
    const convergencePayload = asRecord(diagData?.latest_metrics?.convergence?.payload);
    const portfolioPayload = asRecord(diagData?.latest_metrics?.portfolio?.payload);
    const topThreads = readRecordArray(portfolioPayload, 'top_threads');

    return {
      versionName: diagData?.version_name ?? '—',
      baselineName: readString(latestComparison, 'baseline_version_name'),
      candidateName: readString(latestComparison, 'candidate_version_name'),
      precisionTopDecile: readNumber(backtestPayload, 'precision_at_top_decile'),
      calibrationError: readNumber(backtestPayload, 'confidence_calibration_error'),
      averageQualityScore: readNumber(portfolioPayload, 'average_quality_score'),
      humanGateThreadCount: readNumber(portfolioPayload, 'human_gate_thread_count'),
      convergenceRate: readNumber(convergencePayload, 'convergence_rate'),
      convergenceCount: readNumber(convergencePayload, 'convergence_count'),
      scoreDelta: readNumber(comparisonDelta, 'score_delta'),
      confidenceDelta: readNumber(comparisonDelta, 'confidence_delta'),
      topThreads,
    };
  }, [diagData]);

  return (
    <div className="pb-12">
      <div className="mb-8">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
          Taste Calibration
        </p>
        <div className="flex flex-wrap items-end gap-6">
          <div>
            <h1 className="font-editorial text-[44px] font-light leading-tight text-text-primary">
              {snapshot.versionName}
            </h1>
            <p className="font-body text-sm text-text-secondary mt-3 max-w-[660px] leading-relaxed">
              Calibration, comparison deltas, and portfolio guidance for the active taste model version.
            </p>
          </div>
          <MetricCard label="Top-Decile Precision" value={formatPercent(snapshot.precisionTopDecile)} tone="forest" detail="from latest backtest" />
          <MetricCard label="Calibration Error" value={snapshot.calibrationError != null ? snapshot.calibrationError.toFixed(2) : '—'} tone="amber" detail="lower is better" />
          <MetricCard label="Human-Gate Threads" value={snapshot.humanGateThreadCount?.toFixed(0) ?? '—'} tone="coral" detail="portfolio recommendations" />
        </div>
      </div>

      <SectionLabel>Portfolio Snapshot</SectionLabel>
      <div className="grid grid-cols-[1.1fr_0.9fr] gap-5 mt-3 mb-8">
        <div className="glass-panel p-6">
          <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-3">
            Active Comparison
          </p>
          <div className="flex items-baseline gap-3 mb-3">
            <span className="font-editorial text-[30px] font-light text-text-primary">
              {snapshot.baselineName ?? '—'}
            </span>
            <span className="font-body text-sm text-text-muted">vs</span>
            <span className="font-editorial text-[30px] font-light text-forest">
              {snapshot.candidateName ?? '—'}
            </span>
          </div>
          <div className="grid grid-cols-3 gap-4">
            <SignalCard label="Score Delta" value={formatSignedPercent(snapshot.scoreDelta, 0)} />
            <SignalCard label="Confidence Delta" value={formatSignedPercent(snapshot.confidenceDelta, 0)} />
            <SignalCard label="Convergence Rate" value={formatPercent(snapshot.convergenceRate)} />
          </div>
        </div>

        <div className="glass-panel p-6">
          <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-3">
            Recommended Shifts
          </p>
          <div className="space-y-3">
            {snapshot.topThreads.slice(0, 3).map((thread, index) => {
              const allocationHint = asRecord(thread.allocation_hint);
              return (
                <div key={`${readString(thread, 'thread_slug') ?? 'thread'}-${index}`} className="glass-card p-4">
                  <p className="font-body text-sm text-text-primary leading-snug">
                    {readString(thread, 'thread_title') ?? readString(thread, 'thread_slug') ?? 'Thread'}
                  </p>
                  <div className="flex items-center gap-3 mt-2 text-[11px] text-text-muted font-body">
                    <span>quality {formatPercent(readNumber(thread, 'quality_score'))}</span>
                    <span>budget {formatCents(readNumber(allocationHint, 'recommended_target_budget_cents'))}</span>
                    <span>{readString(allocationHint, 'suggested_portfolio_tier') ?? '—'}</span>
                  </div>
                </div>
              );
            })}
            {snapshot.topThreads.length === 0 && <EmptyState message="No portfolio recommendations" />}
          </div>
        </div>
      </div>

      <div className="flex gap-5">
        <div className="flex-1 min-w-0">
          <SectionLabel>Backtest History</SectionLabel>
          <div className="glass-panel p-1 mt-3">
            {backtests.length === 0 ? (
              <EmptyState message="No backtests recorded" />
            ) : (
              <table className="w-full">
                <thead>
                  <tr className="border-b border-white/30">
                    <th className="px-4 py-3 w-[30px]" />
                    <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Version</th>
                    <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[50px]">N</th>
                    <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Hit Rate</th>
                    <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Date</th>
                  </tr>
                </thead>
                <tbody>
                  {backtests.map((bt) => {
                    const rate = bt.summary_metrics
                      ? (bt.summary_metrics as Record<string, number>).hit_rate
                      : null;
                    const isLow = rate != null && rate < 0.6;
                    return (
                      <tr key={bt.id} className="border-b border-white/20">
                        <td className="px-4 py-3">
                          <span className={`inline-block w-2 h-2 rounded-full ${bt.status === 'succeeded' ? (isLow ? 'bg-coral' : 'bg-forest') : 'bg-text-muted'}`} />
                        </td>
                        <td className="px-4 py-3 font-data text-xs text-text-primary">{bt.version_name}</td>
                        <td className="px-4 py-3 text-right font-data text-xs text-text-secondary">{bt.sample_limit}</td>
                        <td className={`px-4 py-3 text-right font-body text-sm font-medium ${isLow ? 'text-coral' : 'text-text-primary'}`}>
                          {rate != null ? `${Math.round(rate * 100)}%` : '—'}
                        </td>
                        <td className="px-4 py-3 text-right font-body text-xs text-text-muted">{formatRelativeTime(bt.created_at)}</td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            )}
          </div>
        </div>

        <div className="flex-1 min-w-0">
          <SectionLabel>Latest Calibration Read</SectionLabel>
          <div className="glass-panel p-6 mt-3">
            <div className="grid grid-cols-2 gap-4">
              <SignalCard label="Hits" value={String(hits)} />
              <SignalCard label="Misses" value={String(misses)} />
              <SignalCard label="Average Quality" value={formatPercent(snapshot.averageQualityScore)} />
              <SignalCard label="Converged Signals" value={snapshot.convergenceCount?.toFixed(0) ?? String(convergence.length)} />
            </div>
            <div className="border-t border-white/20 mt-5 pt-5">
              <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-3">
                Latest Comparison Outcome
              </p>
              <div className="flex items-baseline gap-3 mb-2">
                <span className="font-editorial text-[22px] font-light text-text-primary">
                  {snapshot.baselineName ?? '—'}
                </span>
                <span className="font-body text-xs text-text-muted">→</span>
                <span className="font-editorial text-[22px] font-light text-forest">
                  {snapshot.candidateName ?? '—'}
                </span>
              </div>
              <p className="font-body text-sm text-text-secondary leading-relaxed">
                {latestBacktest
                  ? `Latest backtest used ${latestBacktest.sample_limit} examples and is anchored to ${latestBacktest.version_name}.`
                  : 'No completed backtest run is available yet.'}
              </p>
            </div>
          </div>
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

function MetricCard({
  label,
  value,
  tone,
  detail,
}: {
  label: string;
  value: string;
  tone: 'forest' | 'amber' | 'coral';
  detail: string;
}) {
  const toneClass =
    tone === 'coral' ? 'text-coral' : tone === 'amber' ? 'text-amber' : 'text-forest';

  return (
    <div className="glass-card px-5 py-4 min-w-[160px]">
      <p className={`font-editorial text-[28px] font-light leading-none ${toneClass}`}>{value}</p>
      <p className="font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-secondary mt-2">
        {label}
      </p>
      <p className="font-body text-[11px] text-text-muted mt-1">{detail}</p>
    </div>
  );
}

function SignalCard({ label, value }: { label: string; value: string }) {
  return (
    <div className="glass-card p-4">
      <p className="font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
        {label}
      </p>
      <p className="font-editorial text-[22px] font-light text-text-primary leading-none">
        {value}
      </p>
    </div>
  );
}

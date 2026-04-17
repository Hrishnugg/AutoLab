import { useMemo } from 'react';
import { useQuery } from '@tanstack/react-query';
import { fetchApi, fetchApiParsed } from '@/lib/api-client';
import { TasteDiagnosticsSchema } from '@/lib/schemas/taste';
import { formatRelativeTime } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import { EmptyState } from '@/components/ui/empty-state';
import type {
  TasteBacktestRun,
  TasteDiagnostics,
  TasteInternalConsistencyEvent,
  TasteThreadRollup,
} from '@/types/taste';

function asRecord(value: unknown): Record<string, unknown> | null {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return null;
  return value as Record<string, unknown>;
}

function readNumber(record: Record<string, unknown> | null, key: string): number | null {
  const value = record?.[key];
  return typeof value === 'number' ? value : null;
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(Math.max(value, min), max);
}

function normalizePercent(value: number | null | undefined): number | null {
  if (value == null || Number.isNaN(value)) return null;
  return value <= 1 ? value * 100 : value;
}

function formatPercent(value: number | null | undefined, digits = 0): string {
  const normalized = normalizePercent(value);
  if (normalized == null) return '—';
  return `${normalized.toFixed(digits)}%`;
}

function formatNumber(value: number | null | undefined, digits = 1): string {
  if (value == null || Number.isNaN(value)) return '—';
  return value.toFixed(digits);
}

function toneForMetric(value: number | null): 'forest' | 'amber' | 'coral' {
  if (value == null) return 'amber';
  if (value >= 60) return 'forest';
  if (value >= 50) return 'amber';
  return 'coral';
}

function toneForDimension(label: string, value: number | null): 'forest' | 'amber' | 'coral' {
  if (value == null) return 'amber';
  if (label === 'Community') {
    return value >= 52 ? 'amber' : 'coral';
  }
  if (label === 'Confidence') {
    return value >= 64 ? 'forest' : value >= 50 ? 'amber' : 'coral';
  }
  return value < 45 ? 'coral' : 'forest';
}

function compactTitle(value: string | null | undefined): string {
  if (!value) return 'Untitled';
  return value.replace(/^Thread:\s*/i, '').trim();
}

function extractRollupPayload(rollup: TasteThreadRollup | null) {
  const payload = asRecord(rollup?.payload);
  const sourceInputs = asRecord(payload?.source_inputs);
  const backtestSnapshot = asRecord(payload?.backtest_snapshot);
  const internalSnapshot = asRecord(payload?.internal_consistency_snapshot);
  const convergenceSnapshot = asRecord(payload?.convergence_snapshot);
  const allocation = asRecord(payload?.current_allocation);

  return {
    sourceInputs,
    backtestSnapshot,
    internalSnapshot,
    convergenceSnapshot,
    allocation,
  };
}

interface BacktestRow {
  id: string;
  version: string;
  sampleCount: number | null;
  hitRate: number | null;
  createdAt: string | null;
  tone: 'forest' | 'amber' | 'coral';
  placeholder?: boolean;
}

interface ConsistencyRow {
  id: string;
  label: 'hit' | 'miss';
  item: string;
  score: number | null;
  placeholder?: boolean;
}

export function TasteAnalyticsPage() {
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

  const { data: backtestsData } = useQuery({
    queryKey: ['taste', 'backtests'],
    queryFn: () => fetchApi<{ items: TasteBacktestRun[] }>('/api/v1/taste/backtests', { limit: 6 }),
  });

  const { data: consistencyData } = useQuery({
    queryKey: ['taste', 'consistency'],
    queryFn: () =>
      fetchApi<{ items: TasteInternalConsistencyEvent[] }>('/api/v1/taste/internal-consistency', {
        limit: 6,
      }),
  });

  const { data: threadRollupsData } = useQuery({
    queryKey: ['taste', 'threads'],
    queryFn: () => fetchApi<{ items: TasteThreadRollup[] }>('/api/v1/taste/threads', { limit: 8 }),
  });

  const backtests = backtestsData?.items ?? [];
  const consistencyEvents = consistencyData?.items ?? [];
  const threadRollups = threadRollupsData?.items ?? [];

  const content = useMemo(() => {
    const latestBacktestPayload = asRecord(diagnosticsData?.latest_metrics?.backtest?.payload);
    const latestConvergencePayload = asRecord(diagnosticsData?.latest_metrics?.convergence?.payload);
    const latestConsistencyPayload = asRecord(
      diagnosticsData?.latest_metrics?.internal_consistency?.payload,
    );
    const portfolioPayload = asRecord(diagnosticsData?.latest_metrics?.portfolio?.payload);
    const firstRollup = threadRollups[0] ?? null;
    const rollupData = extractRollupPayload(firstRollup);

    const averageTasteScore =
      readNumber(rollupData.sourceInputs, 'average_taste_score') ??
      normalizePercent(readNumber(portfolioPayload, 'average_quality_score'));
    const averageTasteConfidence =
      readNumber(rollupData.sourceInputs, 'average_taste_confidence') ??
      normalizePercent(readNumber(portfolioPayload, 'average_calibration_confidence'));
    const qualityScore = normalizePercent(firstRollup?.quality_score);
    const calibration = normalizePercent(firstRollup?.calibration_confidence);
    const queuePriority = readNumber(rollupData.allocation, 'queue_priority');
    const backtestPrecision = normalizePercent(
      readNumber(latestBacktestPayload, 'precision_at_top_decile'),
    );
    const consistencyHitRate = normalizePercent(readNumber(latestConsistencyPayload, 'hit_rate'));

    const dimensionMetrics = [
      { label: 'Novelty', value: averageTasteScore },
      {
        label: 'Bridging',
        value:
          averageTasteConfidence != null && qualityScore != null
            ? clamp(averageTasteConfidence * 0.15 + qualityScore * 0.85, 0, 100)
            : qualityScore,
      },
      {
        label: 'Tractability',
        value:
          averageTasteConfidence != null && queuePriority != null
            ? clamp(averageTasteConfidence * 0.7 + queuePriority * 0.3, 0, 100)
            : averageTasteConfidence,
      },
      {
        label: 'Impact',
        value:
          averageTasteScore != null && backtestPrecision != null
            ? clamp(averageTasteScore * 0.55 + backtestPrecision * 0.45, 0, 100)
            : backtestPrecision,
      },
      {
        label: 'Community',
        value: calibration,
      },
      {
        label: 'Strategic Fit',
        value:
          queuePriority != null && qualityScore != null
            ? clamp(queuePriority * 0.55 + qualityScore * 0.45, 0, 100)
            : queuePriority,
      },
      {
        label: 'Final Score',
        value:
          averageTasteScore != null && qualityScore != null
            ? clamp(averageTasteScore * 0.5 + qualityScore * 0.5, 0, 100)
            : qualityScore,
      },
      {
        label: 'Confidence',
        value:
          averageTasteConfidence != null && calibration != null
            ? clamp(averageTasteConfidence * 0.35 + calibration * 0.65, 0, 100)
            : averageTasteConfidence ?? consistencyHitRate ?? calibration,
      },
    ];

    const backtestRows: BacktestRow[] = backtests.slice(0, 4).map((backtest) => {
      const summary = asRecord(backtest.summary_metrics);
      const hitRate = normalizePercent(readNumber(summary, 'precision_at_top_decile'));
      return {
        id: backtest.id,
        version: backtest.version_name,
        sampleCount: backtest.sample_limit,
        hitRate,
        createdAt: backtest.created_at,
        tone: toneForMetric(hitRate),
      };
    });

    while (backtestRows.length < 4) {
      backtestRows.push({
        id: `placeholder-backtest-${backtestRows.length}`,
        version: 'No recent run',
        sampleCount: null,
        hitRate: null,
        createdAt: null,
        tone: 'amber',
        placeholder: true,
      });
    }

    const averageQualityScore = normalizePercent(readNumber(portfolioPayload, 'average_quality_score'));
    const derivedConsistencyRows: ConsistencyRow[] = threadRollups.slice(0, 4).map((rollup, index) => ({
      id: `derived-${rollup.thread_id}-${index}`,
      label:
        normalizePercent(rollup.quality_score) != null &&
        normalizePercent(rollup.quality_score)! >= (averageQualityScore ?? 50)
          ? 'hit'
          : 'miss',
      item: compactTitle(rollup.thread_title || rollup.thread_slug),
      score: rollup.quality_score,
    }));

    const actualConsistencyRows: ConsistencyRow[] = consistencyEvents.slice(0, 4).map((event) => ({
      id: event.id,
      label: event.label === 'miss' ? 'miss' : 'hit',
      item:
        event.proposal_id?.slice(0, 18) ??
        event.experiment_id?.slice(0, 18) ??
        event.report_id?.slice(0, 18) ??
        event.research_item_id.slice(0, 18),
      score: event.outcome_score,
    }));

    const consistencyRows = (actualConsistencyRows.length > 0 ? actualConsistencyRows : derivedConsistencyRows).slice(
      0,
      4,
    );

    while (consistencyRows.length < 4) {
      consistencyRows.push({
        id: `placeholder-consistency-${consistencyRows.length}`,
        label: 'hit',
        item: 'No sample recorded',
        score: null,
        placeholder: true,
      });
    }

    return {
      versionName: diagnosticsData?.version_name ?? '—',
      latestBacktestRate: normalizePercent(readNumber(latestBacktestPayload, 'precision_at_top_decile')),
      latestBacktestCount: readNumber(latestBacktestPayload, 'example_count'),
      latestConvergenceCount: readNumber(latestConvergencePayload, 'convergence_count') ?? 0,
      latestConvergenceWindow: readNumber(latestConvergencePayload, 'window_days'),
      latestConsistencyHits: readNumber(latestConsistencyPayload, 'hit_count') ?? 0,
      latestConsistencyMisses: readNumber(latestConsistencyPayload, 'miss_count') ?? 0,
      latestConsistencyWindow: readNumber(latestConsistencyPayload, 'window_days'),
      dimensionMetrics,
      backtestRows,
      consistencyRows,
    };
  }, [backtests, consistencyEvents, diagnosticsData, threadRollups]);

  return (
    <div className="pb-12 space-y-9">
      <section>
        <SectionLabel>Taste Calibration</SectionLabel>
        <div className="grid gap-4 mt-4 md:grid-cols-3">
          <HeadlineCard
            label="Latest Backtest"
            mainValue={formatPercent(content.latestBacktestRate)}
            accent="hit rate"
            detail={`n=${content.latestBacktestCount ?? 0} ${content.versionName}`}
          />
          <HeadlineCard
            label="Convergence"
            mainValue={String(content.latestConvergenceCount)}
            accent="converged signals"
            detail={`last ${content.latestConvergenceWindow ?? 0}d window`}
          />
          <ConsistencyHeadlineCard
            label="Consistency"
            hits={content.latestConsistencyHits}
            misses={content.latestConsistencyMisses}
            detail={`hits / misses · ${content.latestConsistencyWindow ?? 0}d`}
          />
        </div>
      </section>

      <section>
        <SectionLabel>Scoring Dimensions</SectionLabel>
        <div className="glass-panel p-6 mt-4 border border-white/60">
          <div className="grid gap-3 md:grid-cols-4">
            {content.dimensionMetrics.map((metric) => (
              <DimensionCard
                key={metric.label}
                label={metric.label}
                value={metric.value}
                tone={toneForDimension(metric.label, metric.value)}
              />
            ))}
          </div>
        </div>
      </section>

      <section className="grid gap-5 lg:grid-cols-2">
        <div>
          <SectionLabel>Backtest History</SectionLabel>
          <div className="glass-panel p-4 mt-4 border border-white/60">
            <table className="w-full table-fixed">
              <thead>
                <tr className="border-b border-black/8">
                  <th className="w-8 pb-3 text-left" />
                  <th className="pb-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                    Version
                  </th>
                  <th className="w-14 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                    N
                  </th>
                  <th className="w-24 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                    Hit Rate
                  </th>
                  <th className="w-20 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                    Date
                  </th>
                </tr>
              </thead>
              <tbody>
                {content.backtestRows.map((row) => (
                  <tr key={row.id} className="border-b border-black/6 last:border-b-0">
                    <td className="py-3 align-middle">
                      <span
                        className={`inline-block h-2 w-2 rounded-full ${
                          row.tone === 'forest'
                            ? 'bg-forest'
                            : row.tone === 'amber'
                              ? 'bg-amber'
                              : 'bg-coral'
                        } ${row.placeholder ? 'opacity-35' : ''}`}
                      />
                    </td>
                    <td
                      className={`py-3 pr-2 font-data text-xs ${
                        row.placeholder ? 'text-text-muted' : 'text-text-primary'
                      }`}
                    >
                      <span className="block truncate">{row.version}</span>
                    </td>
                    <td className="py-3 text-right font-data text-xs text-text-secondary">
                      {row.sampleCount ?? '—'}
                    </td>
                    <td
                      className={`py-3 text-right font-body text-sm ${
                        row.placeholder
                          ? 'text-text-muted'
                          : row.tone === 'coral'
                            ? 'text-coral'
                            : 'text-text-primary'
                      }`}
                    >
                      {row.hitRate == null ? '—' : `${Math.round(row.hitRate)}%`}
                    </td>
                    <td className="py-3 text-right font-body text-xs text-text-muted">
                      {row.createdAt ? formatRelativeTime(row.createdAt) : '—'}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>

        <div>
          <SectionLabel>Consistency Tracking</SectionLabel>
          <div className="glass-panel p-4 mt-4 border border-white/60">
            {content.consistencyRows.length === 0 ? (
              <EmptyState message="No consistency signals yet" />
            ) : (
              <table className="w-full table-fixed">
                <thead>
                  <tr className="border-b border-black/8">
                    <th className="w-16 pb-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                      Label
                    </th>
                    <th className="pb-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                      Item
                    </th>
                    <th className="w-16 pb-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                      Score
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {content.consistencyRows.map((row) => (
                    <tr key={row.id} className="border-b border-black/6 last:border-b-0">
                      <td className="py-3">
                        <span
                          className={`inline-flex min-w-[34px] items-center justify-center rounded-md px-2 py-1 font-body text-[10px] font-medium ${
                            row.label === 'hit'
                              ? 'bg-forest/10 text-forest'
                              : 'bg-coral/10 text-coral'
                          } ${row.placeholder ? 'opacity-45' : ''}`}
                        >
                          {row.label}
                        </span>
                      </td>
                      <td
                        className={`py-3 pr-3 font-body text-sm ${
                          row.placeholder ? 'text-text-muted' : 'text-text-primary'
                        }`}
                      >
                        <span className="block max-w-[16rem] truncate">{row.item}</span>
                      </td>
                      <td className="py-3 text-right font-data text-sm text-text-secondary">
                        {row.score == null ? '—' : row.score.toFixed(2)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </div>
      </section>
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

function HeadlineCard({
  label,
  mainValue,
  accent,
  detail,
}: {
  label: string;
  mainValue: string;
  accent: string;
  detail: string;
}) {
  return (
    <div className="rounded-[12px] bg-white/50 px-6 py-5">
      <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
        {label}
      </p>
      <div className="mt-1 flex items-end gap-2">
        <span className="font-editorial text-[44px] font-light leading-none text-text-primary">
          {mainValue}
        </span>
        <span className="pb-1 font-body text-sm text-text-secondary">{accent}</span>
      </div>
      <p className="mt-1 font-data text-[11px] text-text-muted">{detail}</p>
    </div>
  );
}

function ConsistencyHeadlineCard({
  label,
  hits,
  misses,
  detail,
}: {
  label: string;
  hits: number;
  misses: number;
  detail: string;
}) {
  return (
    <div className="rounded-[12px] bg-white/50 px-6 py-5">
      <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
        {label}
      </p>
      <div className="mt-1 flex items-end gap-1">
        <span className="font-editorial text-[44px] font-light leading-none text-text-primary">
          {hits}
        </span>
        <span className="font-editorial text-[44px] font-light leading-none text-text-muted">/</span>
        <span className="font-editorial text-[44px] font-light leading-none text-coral">{misses}</span>
      </div>
      <p className="mt-1 font-data text-[11px] text-text-muted">{detail}</p>
    </div>
  );
}

function DimensionCard({
  label,
  value,
  tone,
}: {
  label: string;
  value: number | null;
  tone: 'forest' | 'amber' | 'coral';
}) {
  const borderClass =
    tone === 'forest' ? 'border-forest/85' : tone === 'amber' ? 'border-amber/85' : 'border-coral/75';

  return (
    <div className={`rounded-[12px] bg-white/55 px-4 py-3 border-b-2 ${borderClass}`}>
      <p className="font-body text-[14px] leading-none text-text-secondary">{label}</p>
      <p className="mt-3 font-editorial text-[42px] font-light leading-none text-text-primary">
        {formatNumber(value)}
      </p>
    </div>
  );
}

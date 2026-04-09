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

const DIMENSIONS = [
  'novelty', 'bridging', 'tractability', 'impact',
  'community', 'strategic_fit', 'final_score', 'confidence',
];

const DIMENSION_LABELS: Record<string, string> = {
  novelty: 'Novelty',
  bridging: 'Bridging',
  tractability: 'Tractability',
  impact: 'Impact',
  community: 'Community',
  strategic_fit: 'Strategic Fit',
  final_score: 'Final Score',
  confidence: 'Confidence',
};

const DIMENSION_COLORS: Record<string, string> = {
  novelty: 'border-forest',
  bridging: 'border-amber',
  tractability: 'border-forest',
  impact: 'border-forest',
  community: 'border-amber',
  strategic_fit: 'border-forest',
  final_score: 'border-text-primary',
  confidence: 'border-amber',
};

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
  const hitRate = latestBacktest?.summary_metrics
    ? (latestBacktest.summary_metrics as Record<string, number>).hit_rate
    : null;

  const convergedCount = convergence.length;
  const hits = consistency.filter((c) => c.label === 'hit').length;
  const misses = consistency.filter((c) => c.label === 'miss').length;

  // Extract dimension scores from diagnostics metrics
  const dimensionScores = useMemo(() => {
    if (!diagData?.latest_metrics) return {};
    const scores: Record<string, number> = {};
    for (const [kind, snapshot] of Object.entries(diagData.latest_metrics)) {
      const payload = snapshot.payload as Record<string, number> | undefined;
      if (payload?.mean !== undefined) {
        scores[kind] = Math.round(payload.mean * 100) / 100;
      } else if (payload?.value !== undefined) {
        scores[kind] = Math.round(payload.value * 100) / 100;
      }
    }
    return scores;
  }, [diagData]);

  return (
    <div className="pb-12">
      {/* ── Headline Metrics ── */}
      <div className="mb-8">
        <SectionLabel>Taste Calibration</SectionLabel>
        <div className="grid grid-cols-3 gap-5 mt-3">
          {/* Latest Backtest */}
          <div className="glass-panel p-6">
            <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
              Latest Backtest
            </p>
            <div className="flex items-baseline gap-2 mb-1">
              <span className="font-editorial text-[44px] font-light text-text-primary leading-none">
                {hitRate != null ? `${Math.round(hitRate * 100)}%` : '—'}
              </span>
              <span className="font-body text-base text-text-secondary">hit rate</span>
            </div>
            <p className="font-body text-[11px] text-text-muted">
              {latestBacktest ? `n=${latestBacktest.sample_limit} ${latestBacktest.version_name}` : 'no backtests'}
            </p>
          </div>

          {/* Convergence */}
          <div className="glass-panel p-6">
            <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
              Convergence
            </p>
            <div className="flex items-baseline gap-2 mb-1">
              <span className="font-editorial text-[44px] font-light text-text-primary leading-none">
                {convergedCount}
              </span>
              <span className="font-body text-base text-text-secondary">converged signals</span>
            </div>
            <p className="font-body text-[11px] text-text-muted">
              {convergence[0] ? `last ${convergence[0].lag_days}d window` : ''}
            </p>
          </div>

          {/* Consistency */}
          <div className="glass-panel p-6">
            <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
              Consistency
            </p>
            <div className="flex items-baseline gap-1 mb-1">
              <span className="font-editorial text-[44px] font-light text-forest leading-none">{hits}</span>
              <span className="font-editorial text-[28px] font-light text-text-muted leading-none">/</span>
              <span className="font-editorial text-[44px] font-light text-coral leading-none">{misses}</span>
            </div>
            <p className="font-body text-[11px] text-text-muted">hits / misses · 180d</p>
          </div>
        </div>
      </div>

      {/* ── Scoring Dimensions ── */}
      <SectionLabel>Scoring Dimensions</SectionLabel>
      <div className="glass-panel p-6 mt-3 mb-8">
        <div className="grid grid-cols-4 gap-4">
          {DIMENSIONS.map((dim) => (
            <div key={dim} className={`glass-card p-4 border-b-2 ${DIMENSION_COLORS[dim] ?? 'border-text-muted'}`}>
              <p className="font-body text-xs text-text-secondary mb-1">{DIMENSION_LABELS[dim] ?? dim}</p>
              <p className="font-editorial text-[22px] font-light text-text-primary">
                {dimensionScores[dim] ?? '—'}
              </p>
            </div>
          ))}
        </div>
      </div>

      {/* ── Backtest History + Consistency Tracking ── */}
      <div className="flex gap-5">
        {/* Backtest History */}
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

        {/* Consistency Tracking */}
        <div className="flex-1 min-w-0">
          <SectionLabel>Consistency Tracking</SectionLabel>
          <div className="glass-panel p-1 mt-3">
            {consistency.length === 0 ? (
              <EmptyState message="No consistency events" />
            ) : (
              <table className="w-full">
                <thead>
                  <tr className="border-b border-white/30">
                    <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[60px]">Label</th>
                    <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Item</th>
                    <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[60px]">Score</th>
                  </tr>
                </thead>
                <tbody>
                  {consistency.map((c) => (
                    <tr key={c.id} className="border-b border-white/20">
                      <td className="px-4 py-3">
                        <span className={`inline-block px-2 py-0.5 rounded-md font-body text-[10px] font-medium ${c.label === 'hit' ? 'bg-forest/10 text-forest' : 'bg-coral/10 text-coral'}`}>
                          {c.label}
                        </span>
                      </td>
                      <td className="px-4 py-3 font-body text-sm text-text-primary">
                        {c.research_item_id.slice(0, 12)}...
                      </td>
                      <td className="px-4 py-3 text-right font-data text-xs text-text-primary">
                        {c.outcome_score.toFixed(2)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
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

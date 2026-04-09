import { useNavigate, useSearch } from '@tanstack/react-router';
import { useCallback, useMemo } from 'react';
import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { formatRelativeTime } from '@/lib/format';
import { FilterPillGroup } from '@/components/ui/filter-bar';
import { StatusDot } from '@/components/ui/status-dot';
import { CursorPagination } from '@/components/ui/cursor-pagination';
import { EmptyState } from '@/components/ui/empty-state';
import type { LLMRunRecord, PromptVersionRecord } from '@/types/llm';
import type { CursorPage } from '@/types/common';
import type { JobStatus } from '@/types/jobs';

const ROLE_OPTIONS = [
  { value: '', label: 'All Roles' },
  { value: 'scout', label: 'Scout' },
  { value: 'architect', label: 'Architect' },
  { value: 'reviewer', label: 'Reviewer' },
  { value: 'chronicler', label: 'Chronicler' },
  { value: 'manifest', label: 'Manifest' },
];

const STATUS_OPTIONS = [
  { value: '', label: 'All' },
  { value: 'succeeded', label: 'Succeeded' },
  { value: 'failed', label: 'Failed' },
];

const ROLE_DOT_COLORS: Record<string, string> = {
  scout: 'bg-forest',
  architect: 'bg-forest',
  reviewer: 'bg-coral',
  chronicler: 'bg-forest',
  manifest: 'bg-amber',
};

function formatTokens(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`;
  return String(n);
}

function formatLatency(ms: number): string {
  if (ms <= 0) return '—';
  if (ms < 1000) return `${ms}ms`;
  return `${(ms / 1000).toFixed(1)}s`;
}

export function LLMObservabilityPage() {
  const search = useSearch({ from: '/llm' });
  const navigate = useNavigate();

  const filters = {
    prompt_role: search.prompt_role ?? '',
    status: search.status ?? '',
  };

  const setFilter = useCallback(
    (key: string, value: string) => {
      navigate({
        to: '/llm',
        search: { ...filters, [key]: value || undefined },
        replace: true,
      });
    },
    [navigate, filters],
  );

  const apiFilters = {
    limit: 25,
    ...(filters.prompt_role && { prompt_role: filters.prompt_role }),
    ...(filters.status && { status: filters.status }),
  };

  // LLM Runs (cursor-paginated)
  const { data: runsData, fetchNextPage, hasNextPage, isFetchingNextPage, isLoading } =
    useInfiniteQuery({
      queryKey: ['llm-runs', 'list', apiFilters],
      queryFn: ({ pageParam }) =>
        fetchApi<CursorPage<LLMRunRecord>>('/api/v1/llm-runs', {
          ...apiFilters,
          cursor: pageParam || undefined,
        } as Record<string, string | number | boolean | undefined>),
      initialPageParam: '' as string,
      getNextPageParam: (lastPage) => lastPage.next_cursor ?? undefined,
    });

  const runs = runsData?.pages.flatMap((page) => page.items) ?? [];

  // Prompt Versions (separate fetch, used for the role cards)
  const { data: promptData } = useQuery({
    queryKey: ['prompt-versions', 'list'],
    queryFn: () => fetchApi<CursorPage<PromptVersionRecord>>('/api/v1/prompt-versions', { limit: 50 }),
  });

  const promptVersions = promptData?.items ?? [];

  // Aggregate stats from loaded runs
  const stats = useMemo(() => {
    const totalRuns = runs.length;
    const totalIn = runs.reduce((s, r) => s + r.input_tokens, 0);
    const totalOut = runs.reduce((s, r) => s + r.output_tokens, 0);
    const succeeded = runs.filter((r) => r.status === 'succeeded').length;
    const successRate = totalRuns > 0 ? ((succeeded / totalRuns) * 100).toFixed(1) : '0';
    return { totalRuns, totalIn, totalOut, successRate };
  }, [runs]);

  // Group prompt versions by role for the role cards
  const roleCards = useMemo(() => {
    const roles = ['scout', 'architect', 'reviewer', 'chronicler', 'manifest'];
    return roles.map((role) => {
      const versions = promptVersions.filter((pv) => pv.role === role);
      const active = versions.find((pv) => pv.status === 'active') ?? versions[0];
      const roleRuns = runs.filter((r) => r.prompt_role === role);
      const avgLatency = roleRuns.length > 0
        ? roleRuns.reduce((s, r) => s + r.latency_ms, 0) / roleRuns.length
        : 0;
      return {
        role,
        version: active?.version ?? '—',
        count: roleRuns.length,
        avgLatency,
      };
    });
  }, [promptVersions, runs]);

  return (
    <div>
      {/* ── Overview Strip ── */}
      <div className="flex items-end gap-8 mb-6">
        <div>
          <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
            LLM Observability
          </p>
          <div className="flex items-baseline gap-2">
            <span className="font-editorial text-[56px] font-light leading-none text-text-primary">
              {stats.totalRuns.toLocaleString()}
            </span>
            <span className="font-body text-base text-text-secondary">runs</span>
          </div>
        </div>
        <div>
          <span className="font-editorial text-[28px] font-light text-text-primary">{formatTokens(stats.totalIn)}</span>
          <p className="font-body text-xs text-text-muted">input tokens</p>
        </div>
        <div>
          <span className="font-editorial text-[28px] font-light text-text-primary">{formatTokens(stats.totalOut)}</span>
          <p className="font-body text-xs text-text-muted">output tokens</p>
        </div>
        <div className="glass-card px-5 py-3 ml-4">
          <span className="font-editorial text-[24px] font-light text-text-primary">{stats.successRate}%</span>
          <p className="font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-secondary">Success Rate</p>
        </div>
      </div>

      {/* ── Filter Row ── */}
      <div className="flex flex-wrap items-center justify-between gap-4 mb-6">
        <div className="flex items-center gap-4">
          <FilterPillGroup label="" options={ROLE_OPTIONS} value={filters.prompt_role} onChange={(v) => setFilter('prompt_role', v)} />
          <div className="w-px h-4 bg-text-muted/30 mx-1" />
          <FilterPillGroup label="" options={STATUS_OPTIONS} value={filters.status} onChange={(v) => setFilter('status', v)} />
        </div>
      </div>

      {/* ── Prompt Version Cards ── */}
      <div className="grid grid-cols-5 gap-4 mb-6">
        {roleCards.map((card) => (
          <div key={card.role} className="glass-card p-4">
            <div className="flex items-center gap-1.5 mb-2">
              <span className={`inline-block w-1.5 h-1.5 rounded-full ${ROLE_DOT_COLORS[card.role] ?? 'bg-text-muted'}`} />
              <span className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                {card.role}
              </span>
              <span className="font-data text-[10px] text-text-muted">{card.version}</span>
            </div>
            <p className="font-editorial text-[24px] font-light text-text-primary leading-none mb-1">
              {card.count}
            </p>
            <p className="font-body text-[11px] text-text-muted">
              {formatLatency(card.avgLatency)} avg
            </p>
          </div>
        ))}
      </div>

      {/* ── Run Log Table ── */}
      <div className="glass-panel p-1">
        {isLoading ? (
          <div className="py-16 text-center">
            <p className="font-body text-sm text-text-muted">Loading runs...</p>
          </div>
        ) : runs.length === 0 ? (
          <EmptyState message="No LLM runs found" />
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-white/30">
                <th className="px-4 py-3 w-[40px]" />
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[90px]">Role</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[140px]">Model</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[90px]">In</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[90px]">Out</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Latency</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Time</th>
              </tr>
            </thead>
            <tbody>
              {runs.map((run) => (
                <tr key={run.id} className="border-b border-white/20 hover:bg-white/30 transition-colors">
                  <td className="px-4 py-3">
                    <StatusDot status={(run.status === 'succeeded' ? 'succeeded' : run.status === 'failed' ? 'failed' : 'running') as JobStatus} />
                  </td>
                  <td className="px-4 py-3 font-body text-sm text-text-primary capitalize">
                    {run.prompt_role || '—'}
                  </td>
                  <td className="px-4 py-3 font-data text-[11px] text-text-secondary">
                    {run.model_name}
                  </td>
                  <td className="px-4 py-3 text-right font-data text-[11px] text-text-secondary">
                    {run.input_tokens.toLocaleString()}
                  </td>
                  <td className="px-4 py-3 text-right font-data text-[11px] text-text-secondary">
                    {run.output_tokens > 0 ? run.output_tokens.toLocaleString() : '—'}
                  </td>
                  <td className={`px-4 py-3 text-right font-data text-[11px] ${run.status === 'failed' ? 'text-coral' : 'text-text-secondary'}`}>
                    {run.status === 'failed' && run.latency_ms <= 0 ? 'timeout' : formatLatency(run.latency_ms)}
                  </td>
                  <td className="px-4 py-3 text-right font-body text-xs text-text-muted">
                    {formatRelativeTime(run.created_at)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      <CursorPagination
        hasNextPage={!!hasNextPage}
        isFetchingNextPage={isFetchingNextPage}
        onLoadMore={() => fetchNextPage()}
        itemCount={runs.length}
        itemLabelSingular="run"
        itemLabelPlural="runs"
      />
    </div>
  );
}

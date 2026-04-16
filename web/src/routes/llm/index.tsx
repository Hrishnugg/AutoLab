import { useNavigate, useSearch } from '@tanstack/react-router';
import { useCallback, useMemo, useState } from 'react';
import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { formatRelativeTime } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import { StatusDot } from '@/components/ui/status-dot';
import { CursorPagination } from '@/components/ui/cursor-pagination';
import { EmptyState } from '@/components/ui/empty-state';
import type { LLMRunRecord, PromptVersionRecord } from '@/types/llm';
import type { CursorPage } from '@/types/common';
import type { JobStatus } from '@/types/jobs';

const CANONICAL_ROLE_CARDS = ['scout', 'architect', 'reviewer', 'chronicler', 'manifest'] as const;

const STATUS_OPTIONS = [
  { value: '', label: 'All' },
  { value: 'succeeded', label: 'Succeeded' },
  { value: 'failed', label: 'Failed' },
];

const TIME_WINDOW_OPTIONS = [
  { value: '24h', label: '24h' },
  { value: '7d', label: '7d' },
  { value: '30d', label: '30d' },
  { value: 'all', label: 'All' },
] as const;

const ROLE_DOT_COLORS: Record<string, string> = {
  scout: 'bg-forest',
  architect: 'bg-forest',
  reviewer: 'bg-coral',
  chronicler: 'bg-forest',
  manifest: 'bg-amber',
  strategic_council: 'bg-coral',
};

type PromptVersionApiRecord = PromptVersionRecord & {
  ID?: string;
  Name?: string;
  Role?: string;
  Version?: string;
  Status?: string;
  Template?: string;
  OutputSchemaJSON?: Record<string, unknown>;
  CreatedAt?: string;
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
  const [timeWindow, setTimeWindow] = useState<(typeof TIME_WINDOW_OPTIONS)[number]['value']>('all');
  useLiveSubscription({
    topics: ['llm', 'prompt-versions', 'jobs'],
    queryKeys: [['llm-runs'], ['prompt-versions'], ['jobs']],
    throttleMs: 15_000,
    fallbackIntervalMs: 15_000,
  });

  const filters = {
    prompt_role: search.prompt_role ?? '',
    model_provider: search.model_provider ?? '',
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
    ...(filters.model_provider && { model_provider: filters.model_provider }),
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
  const scopedRuns = useMemo(() => filterRunsByWindow(runs, timeWindow), [runs, timeWindow]);

  // Prompt Versions (separate fetch, used for the role cards)
  const { data: promptData } = useQuery({
    queryKey: ['prompt-versions', 'list'],
    queryFn: () => fetchApi<CursorPage<PromptVersionApiRecord>>('/api/v1/prompt-versions', { limit: 50 }),
  });

  const promptVersions = useMemo(
    () => (promptData?.items ?? [])
      .map((item) => normalizePromptVersion(item))
      .filter((item): item is PromptVersionRecord => item !== null),
    [promptData?.items],
  );

  // Aggregate stats from loaded runs
  const stats = useMemo(() => {
    const totalRuns = scopedRuns.length;
    const totalIn = scopedRuns.reduce((s, r) => s + r.input_tokens, 0);
    const totalOut = scopedRuns.reduce((s, r) => s + r.output_tokens, 0);
    const succeeded = scopedRuns.filter((r) => r.status === 'succeeded').length;
    const successRate = totalRuns > 0 ? ((succeeded / totalRuns) * 100).toFixed(1) : '0';
    return { totalRuns, totalIn, totalOut, successRate, hasTokenVolume: totalIn > 0 || totalOut > 0 };
  }, [scopedRuns, promptVersions]);

  const roleOptions = useMemo(() => {
    const availableRoles = new Set(
      [...runs.map((run) => run.prompt_role), ...promptVersions.map((prompt) => prompt.role)]
        .filter((role): role is string => !!role),
    );
    const orderedRoles = [
      ...CANONICAL_ROLE_CARDS.filter((role) => availableRoles.has(role)),
      ...[...availableRoles].filter((role) => !CANONICAL_ROLE_CARDS.includes(role as (typeof CANONICAL_ROLE_CARDS)[number])).sort(),
    ];
    return [{ value: '', label: 'All Roles' }, ...orderedRoles.map((role) => ({
      value: role,
      label: formatRoleLabel(role),
    }))];
  }, [promptVersions, runs]);

  const providerOptions = useMemo(() => {
    const providers = [...new Set(runs.map((run) => run.model_provider).filter(Boolean))].sort();
    return [{ value: '', label: 'All Models' }, ...providers.map((provider) => ({
      value: provider,
      label: provider,
    }))];
  }, [runs]);

  // Group prompt versions by role for the role cards
  const roleCards = useMemo(() => {
    return CANONICAL_ROLE_CARDS.map((role) => {
      const versions = promptVersions.filter((pv) => pv.role === role);
      const active = pickDisplayPromptVersion(versions);
      const roleRuns = scopedRuns.filter((r) => r.prompt_role === role);
      const activePromptCount = versions.filter((version) => version.status === 'active').length;
      const avgLatency = roleRuns.length > 0
        ? roleRuns.reduce((s, r) => s + r.latency_ms, 0) / roleRuns.length
        : 0;
      return {
        role,
        version: active?.version ?? '—',
        count: roleRuns.length,
        activePromptCount,
        avgLatency,
      };
    });
  }, [promptVersions, scopedRuns]);

  const coverageStats = useMemo(() => {
    const activePromptVersions = promptVersions.filter((version) => version.status === 'active');
    const catalogRoles = new Set(promptVersions.map((version) => version.role).filter(Boolean));
    const observedRoles = new Set(scopedRuns.map((run) => run.prompt_role).filter(Boolean));
    return {
      activePromptVersions: activePromptVersions.length,
      catalogRoles: catalogRoles.size,
      observedRoles: observedRoles.size,
    };
  }, [promptVersions, scopedRuns]);

  const middleMetrics = stats.hasTokenVolume
    ? [
        { value: formatTokens(stats.totalIn), label: 'input tokens' },
        { value: formatTokens(stats.totalOut), label: 'output tokens' },
      ]
    : [
        { value: coverageStats.activePromptVersions.toLocaleString(), label: 'active prompts' },
        { value: coverageStats.catalogRoles.toLocaleString(), label: 'roles in catalog' },
      ];

  const tableRuns = scopedRuns.slice(0, 7);

  return (
    <div>
      {/* ── Overview Strip ── */}
      <div className="flex flex-wrap items-end gap-x-10 gap-y-5 mb-7">
        <div>
          <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
            LLM Observability
          </p>
          <div className="flex items-baseline gap-2">
            <span className="font-editorial tabular-nums text-[56px] font-light leading-none text-text-primary">
              {stats.totalRuns.toLocaleString()}
            </span>
            <span className="font-body text-base text-text-secondary">runs</span>
          </div>
        </div>
        {middleMetrics.map((metric) => (
          <div key={metric.label}>
            <span className="font-editorial tabular-nums text-[28px] font-light text-text-primary">{metric.value}</span>
            <p className="font-body text-xs text-text-muted">{metric.label}</p>
          </div>
        ))}
        <div className="glass-card px-5 py-3 ml-4">
          <span className="font-editorial tabular-nums text-[24px] font-light text-text-primary">{stats.successRate}%</span>
          <p className="font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-secondary">Success Rate</p>
        </div>
      </div>

      {/* ── Filter Row ── */}
      <div className="flex flex-wrap items-center justify-between gap-4 mb-6">
        <div className="flex flex-wrap items-center gap-3">
          <FilterSelectPill
            options={roleOptions}
            value={filters.prompt_role}
            onChange={(v) => setFilter('prompt_role', v)}
          />
          <FilterSelectPill
            options={providerOptions}
            value={filters.model_provider}
            onChange={(v) => setFilter('model_provider', v)}
          />
          <div className="mx-1 h-4 w-px bg-text-muted/30" />
          <InlinePillGroup options={STATUS_OPTIONS} value={filters.status} onChange={(v) => setFilter('status', v)} />
        </div>
        <InlinePillGroup options={TIME_WINDOW_OPTIONS} value={timeWindow} onChange={setTimeWindow} />
      </div>

      {/* ── Prompt Version Cards ── */}
      <div className="grid grid-cols-5 gap-4 mb-6">
        {roleCards.map((card) => (
          <div key={card.role} className="glass-card min-h-[88px] p-4">
            <div className="flex items-center gap-1.5 mb-2">
              <span className={`inline-block w-1.5 h-1.5 rounded-full ${ROLE_DOT_COLORS[card.role] ?? 'bg-text-muted'}`} />
              <span className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                {formatRoleLabel(card.role)}
              </span>
              {card.version !== '—' ? (
                <span className="font-data text-[10px] text-text-muted">{card.version}</span>
              ) : null}
            </div>
            <p className="font-editorial text-[24px] font-light text-text-primary leading-none mb-1">
              {card.count > 0 ? card.count : card.activePromptCount}
            </p>
            <p className="font-body text-[11px] text-text-muted">
              {describeRoleCardLine(card.count, card.avgLatency, card.activePromptCount)}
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
        ) : tableRuns.length === 0 ? (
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
              {tableRuns.map((run) => (
                <tr key={run.id} className="border-b border-white/20 hover:bg-white/30 transition-colors">
                  <td className="px-4 py-3">
                    <StatusDot status={(run.status === 'succeeded' ? 'succeeded' : run.status === 'failed' ? 'failed' : 'running') as JobStatus} />
                  </td>
                  <td className="px-4 py-3 font-body text-sm text-text-primary">
                    {titleCaseRole(run.prompt_role || 'unknown')}
                  </td>
                  <td className="px-4 py-3 font-data text-[11px] text-text-secondary max-w-[140px]">
                    <span className="block truncate" title={run.model_name}>
                      {run.model_name}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-right font-data text-[11px] text-text-secondary">
                    {run.input_tokens > 0 ? run.input_tokens.toLocaleString() : '—'}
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
        itemCount={scopedRuns.length}
        itemLabelSingular="run"
        itemLabelPlural="runs"
      />
    </div>
  );
}

function normalizePromptVersion(record: PromptVersionApiRecord): PromptVersionRecord | null {
  const id = record.id ?? record.ID;
  const name = record.name ?? record.Name;
  const role = record.role ?? record.Role;
  const version = record.version ?? record.Version;
  const status = record.status ?? record.Status;
  const template = record.template ?? record.Template ?? '';
  const createdAt = record.created_at ?? record.CreatedAt ?? '';

  if (!name && !role && !version && !status) {
    return null;
  }

  return {
    id: id ?? `${role ?? 'prompt'}-${version ?? 'unknown'}`,
    name: name ?? 'unknown-prompt',
    role: role ?? 'unknown',
    version: version ?? '—',
    status: status ?? 'unknown',
    template,
    output_schema: record.output_schema ?? record.OutputSchemaJSON,
    created_at: createdAt,
  };
}

function pickDisplayPromptVersion(versions: PromptVersionRecord[]): PromptVersionRecord | undefined {
  if (versions.length === 0) return undefined;

  const active = versions.filter((version) => version.status === 'active');
  const source = active.length > 0 ? active : versions;

  return [...source].sort((left, right) => {
    const versionCompare = comparePromptVersions(right.version, left.version);
    if (versionCompare !== 0) return versionCompare;
    return new Date(right.created_at).getTime() - new Date(left.created_at).getTime();
  })[0];
}

function comparePromptVersions(left: string, right: string): number {
  const leftParts = left.replace(/^v/i, '').split('.').map((part) => Number.parseInt(part, 10));
  const rightParts = right.replace(/^v/i, '').split('.').map((part) => Number.parseInt(part, 10));
  const size = Math.max(leftParts.length, rightParts.length);

  for (let index = 0; index < size; index += 1) {
    const leftValue = Number.isFinite(leftParts[index]) ? leftParts[index] : 0;
    const rightValue = Number.isFinite(rightParts[index]) ? rightParts[index] : 0;
    if (leftValue !== rightValue) return leftValue - rightValue;
  }

  return 0;
}

function formatRoleLabel(role: string): string {
  return role.replace(/_/g, ' ').toUpperCase();
}

function titleCaseRole(role: string): string {
  return role
    .replace(/_/g, ' ')
    .replace(/\b\w/g, (match) => match.toUpperCase());
}

function filterRunsByWindow(
  runs: LLMRunRecord[],
  window: (typeof TIME_WINDOW_OPTIONS)[number]['value'],
): LLMRunRecord[] {
  if (window === 'all') return runs;

  const now = Date.now();
  const maxAgeMs = window === '24h'
    ? 24 * 60 * 60 * 1000
    : window === '7d'
      ? 7 * 24 * 60 * 60 * 1000
      : 30 * 24 * 60 * 60 * 1000;

  return runs.filter((run) => {
    const createdAt = new Date(run.created_at).getTime();
    return Number.isFinite(createdAt) && now - createdAt <= maxAgeMs;
  });
}

function describeRoleCardLine(count: number, latencyMs: number, activePromptCount: number): string {
  if (count === 0 && activePromptCount > 0) {
    return `${activePromptCount} prompt${activePromptCount === 1 ? '' : 's'} ready`;
  }
  if (count === 0) return 'no recent trace';
  if (latencyMs <= 0) return 'recent events only';
  return `${formatLatency(latencyMs)} avg`;
}

function FilterSelectPill({
  options,
  value,
  onChange,
}: {
  options: { value: string; label: string }[];
  value: string;
  onChange: (value: string) => void;
}) {
  return (
    <label className="glass-pill flex items-center pr-3">
      <select
        value={value}
        onChange={(event) => onChange(event.target.value)}
        className="appearance-none bg-transparent pr-5 font-body text-xs font-medium text-text-secondary outline-none cursor-pointer"
        style={{
          backgroundImage:
            "url(\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='10' height='10' viewBox='0 0 24 24' fill='none' stroke='%236A6A6A' stroke-width='2'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E\")",
          backgroundRepeat: 'no-repeat',
          backgroundPosition: 'right center',
        }}
      >
        {options.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
    </label>
  );
}

function InlinePillGroup<T extends string>({
  options,
  value,
  onChange,
}: {
  options: readonly { value: T; label: string }[];
  value: T;
  onChange: (value: T) => void;
}) {
  return (
    <div className="flex flex-wrap items-center gap-1">
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          onClick={() => onChange(option.value)}
          className={`glass-pill font-body text-xs font-medium transition-colors ${
            value === option.value
              ? 'bg-white/70 text-text-primary shadow-sm'
              : 'text-text-secondary hover:bg-white/55 hover:text-text-primary'
          }`}
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}

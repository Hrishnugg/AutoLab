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

const ROLE_ORDER = ['scout', 'architect', 'reviewer', 'chronicler', 'manifest'];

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
    const totalRuns = runs.length;
    const totalIn = runs.reduce((s, r) => s + r.input_tokens, 0);
    const totalOut = runs.reduce((s, r) => s + r.output_tokens, 0);
    const succeeded = runs.filter((r) => r.status === 'succeeded').length;
    const successRate = totalRuns > 0 ? ((succeeded / totalRuns) * 100).toFixed(1) : '0';
    const activePrompts = promptVersions.filter((prompt) => prompt.status === 'active').length;
    return { totalRuns, totalIn, totalOut, successRate, activePrompts };
  }, [runs, promptVersions]);

  const roleOptions = useMemo(() => {
    const availableRoles = new Set(
      [...runs.map((run) => run.prompt_role), ...promptVersions.map((prompt) => prompt.role)]
        .filter((role): role is string => !!role),
    );
    const orderedRoles = [
      ...ROLE_ORDER.filter((role) => availableRoles.has(role)),
      ...[...availableRoles].filter((role) => !ROLE_ORDER.includes(role)).sort(),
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
    const roles = roleOptions.slice(1).map((option) => option.value).slice(0, 5);
    return roles.map((role) => {
      const versions = promptVersions.filter((pv) => pv.role === role);
      const active = versions.find((pv) => pv.status === 'active') ?? versions[0];
      const roleRuns = runs.filter((r) => r.prompt_role === role);
      const avgLatency = roleRuns.length > 0
        ? roleRuns.reduce((s, r) => s + r.latency_ms, 0) / roleRuns.length
        : 0;
      const providers = [...new Set(roleRuns.map((run) => run.model_provider).filter(Boolean))];
      return {
        role,
        version: active?.version ?? '—',
        promptName: active?.name ?? 'No active prompt catalog',
        count: roleRuns.length,
        avgLatency,
        providerLabel: providers.length > 0 ? providers.join(' · ') : 'catalog only',
      };
    });
  }, [promptVersions, roleOptions, runs]);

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
        <div>
          <span className="font-editorial text-[28px] font-light text-text-primary">{stats.activePrompts}</span>
          <p className="font-body text-xs text-text-muted">active prompts</p>
        </div>
      </div>

      {/* ── Filter Row ── */}
      <div className="flex flex-wrap items-center justify-between gap-4 mb-6">
        <div className="flex items-center gap-4">
          <FilterPillGroup label="" options={roleOptions} value={filters.prompt_role} onChange={(v) => setFilter('prompt_role', v)} />
          <div className="w-px h-4 bg-text-muted/30 mx-1" />
          <FilterPillGroup label="" options={providerOptions} value={filters.model_provider} onChange={(v) => setFilter('model_provider', v)} />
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
                {formatRoleLabel(card.role)}
              </span>
              <span className="font-data text-[10px] text-text-muted">{card.version}</span>
            </div>
            <p className="font-editorial text-[24px] font-light text-text-primary leading-none mb-1">
              {card.count}
            </p>
            <p className="font-body text-[11px] text-text-muted">
              {card.promptName}
            </p>
            <p className="font-body text-[11px] text-text-muted mt-1">
              {describeRoleCardMeta(card.providerLabel, card.avgLatency, card.count)}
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
                    <p>{formatRoleLabel(run.prompt_role || 'unknown')}</p>
                    <p className="font-data text-[10px] text-text-muted mt-1">
                      {run.workflow_kind || 'general trace'}
                    </p>
                  </td>
                  <td className="px-4 py-3 font-data text-[11px] text-text-secondary">
                    <p>{run.model_name}</p>
                    <p className="font-body text-[10px] text-text-muted mt-1">
                      {run.model_provider}
                    </p>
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
        itemCount={runs.length}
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

function formatRoleLabel(role: string): string {
  return role.replace(/_/g, ' ');
}

function describeRoleCardMeta(providerLabel: string, latencyMs: number, count: number): string {
  if (count === 0) return providerLabel;
  if (latencyMs <= 0) return `${providerLabel} · event-only traces`;
  return `${providerLabel} · ${formatLatency(latencyMs)} avg`;
}

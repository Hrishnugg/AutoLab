import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { ApiError, fetchApi } from '@/lib/api-client';
import { LiveBadge } from '@/components/ui/live-badge';
import { formatRelativeTime } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import { EmptyState } from '@/components/ui/empty-state';

interface DirectionWatch {
  direction_key: string;
  status: string;
  direction_summary?: string;
  topic_shard: string;
  strongest_score?: number;
  strongest_confidence?: number;
  strongest_recommendation?: string;
  predicted_horizon_days?: number;
  merged_count: number;
  metadata?: {
    title?: string;
    source?: string;
    recommendation?: string;
  };
}

interface ScoutFinding {
  id: string;
  research_item_id: string;
  scout_key: string;
  scout_label: string;
  recommendation: string;
  relevance_score: number;
  novelty_score: number;
  confidence: number;
  rationale: string;
  created_at: string;
}

interface DiscoveryEntry {
  id: string;
  source_workflow: string;
  entry_type: string;
  title?: string;
  body?: string;
  created_at: string;
}

interface DiscoveryTask {
  id: string;
  task_kind: string;
  source: string;
  topic_shard?: string;
  direction_key: string;
  query: string;
  status: string;
  created_at: string;
}

interface DiscoveryTaskResponse {
  items: DiscoveryTask[];
  unavailable?: boolean;
}

const REC_COLORS: Record<string, string> = {
  propose: 'bg-forest/10 text-forest',
  hydrate: 'bg-amber/10 text-amber',
  watch: 'bg-white/40 text-text-secondary',
  archive: 'bg-text-muted/10 text-text-muted',
};

const ENTRY_COLORS: Record<string, string> = {
  result: 'bg-forest/10 text-forest',
  warning: 'bg-amber/10 text-amber',
  insight: 'bg-white/40 text-text-secondary',
  dead_end: 'bg-coral/10 text-coral',
  optimization: 'bg-white/40 text-text-secondary',
};

const TASK_STATUS_DOT: Record<string, string> = {
  succeeded: 'bg-forest',
  running: 'bg-amber',
  queued: 'bg-amber',
  failed: 'bg-coral',
};

const DIRECTION_STATUS_OPTIONS = [
  { value: 'all', label: 'All' },
  { value: 'active', label: 'Active' },
  { value: 'paused', label: 'Paused' },
] as const;

function titleCaseToken(token: string): string {
  if (!token) return '';
  if (token.length <= 3) return token.toUpperCase();
  return token.charAt(0).toUpperCase() + token.slice(1);
}

function formatTopicShard(value: string): string {
  return value
    .split('_')
    .filter(Boolean)
    .map(titleCaseToken)
    .join(' ');
}

function formatDirectionLabel(directionKey: string): string {
  const [, rawTerms = directionKey] = directionKey.split('__');
  const terms = rawTerms
    .split('_')
    .filter(Boolean)
    .filter((term) => !COMMON_DIRECTION_TOKENS.has(term));
  const preview = terms.slice(0, 4).map(titleCaseToken).join(' · ');
  return preview || formatTopicShard(directionKey);
}

function getDirectionDescription(direction: DirectionWatch): string {
  const summary = direction.direction_summary?.split(': ').at(1)?.trim();
  if (summary) {
    return summary;
  }
  const sourceLabel = direction.metadata?.source ? direction.metadata.source.toUpperCase() : 'the scout stream';
  const rec = direction.strongest_recommendation ? ` Strongest recommendation ${direction.strongest_recommendation}.` : '';
  return `Lead signal from ${sourceLabel} for the ${formatTopicShard(direction.topic_shard).toLowerCase()} frontier.${rec}`;
}

function normalizePercent(value: number | null | undefined): number {
  if (!value || Number.isNaN(value)) return 0;
  const scaled = value <= 1 ? value * 100 : value;
  return Math.max(0, Math.min(100, Math.round(scaled)));
}

export function DiscoveryCommandCenterPage() {
  const [directionStatus, setDirectionStatus] = useState<(typeof DIRECTION_STATUS_OPTIONS)[number]['value']>('all');
  useLiveSubscription({
    topics: ['discovery', 'research', 'jobs'],
    queryKeys: [['discovery'], ['scout'], ['jobs']],
    fallbackIntervalMs: 15_000,
  });

  const { data: directionsData } = useQuery({
    queryKey: ['discovery', 'directions'],
    queryFn: () => fetchApi<{ items: DirectionWatch[] }>('/api/v1/discovery/directions', { limit: 30 }),
  });

  const { data: findingsData } = useQuery({
    queryKey: ['scout', 'findings'],
    queryFn: () => fetchApi<{ items: ScoutFinding[] }>('/api/v1/scout/findings', { limit: 30 }),
  });

  const { data: streamData } = useQuery({
    queryKey: ['discovery', 'stream'],
    queryFn: () => fetchApi<{ items: DiscoveryEntry[] }>('/api/v1/discovery', { limit: 30 }),
  });

  const { data: tasksData } = useQuery({
    queryKey: ['discovery', 'tasks'],
    queryFn: async () => {
      try {
        return await fetchApi<DiscoveryTaskResponse>('/api/v1/discovery/tasks', { limit: 30 });
      } catch (error) {
        if (error instanceof ApiError && error.status === 501) {
          return { items: [], unavailable: true };
        }
        throw error;
      }
    },
    retry: false,
  });

  const directions = useMemo(() => {
    const items = directionsData?.items ?? [];
    return items
      .filter((direction) => directionStatus === 'all'
        ? true
        : directionStatus === 'active'
          ? direction.status === 'active'
          : direction.status !== 'active')
      .slice(0, 3);
  }, [directionStatus, directionsData?.items]);
  const findings = useMemo(() => selectDiscoveryFindings(findingsData?.items ?? []), [findingsData?.items]);
  const stream = useMemo(() => selectDiscoveryStream(streamData?.items ?? []), [streamData?.items]);
  const tasks = useMemo(() => selectDiscoveryTasks(tasksData?.items ?? []), [tasksData?.items]);
  const tasksUnavailable = Boolean(tasksData?.unavailable);

  return (
    <div className="pb-12">
      {/* ── Header ── */}
      <div className="mb-8">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">Discovery</p>
        <div className="mb-2 flex flex-wrap items-center gap-3">
          <h1 className="font-editorial text-[56px] font-light leading-[0.92] text-text-primary">Research Frontier</h1>
          <LiveBadge compact />
        </div>
        <p className="font-body text-sm text-text-secondary leading-relaxed max-w-[640px]">
          Multi-source discovery across arXiv, OpenAlex, GitHub, HuggingFace, and web search. Direction watches, scout evaluations, and evidence streams.
        </p>
      </div>

      {/* ── Direction Watches ── */}
      <div className="mb-8">
        <div className="flex items-center justify-between mb-3">
          <SectionLabel>Direction Watches</SectionLabel>
          <InlinePillGroup options={DIRECTION_STATUS_OPTIONS} value={directionStatus} onChange={setDirectionStatus} />
        </div>
        {directions.length === 0 ? (
          <div className="glass-panel p-1"><EmptyState message="No direction watches" /></div>
        ) : (
          <div className="grid gap-4 xl:grid-cols-3">
            {directions.map((d) => (
              <div key={d.direction_key} className="glass-card p-5">
                <div className="flex items-center justify-between mb-2">
                  <span className="font-body text-[15px] font-medium leading-snug text-text-primary pr-4 line-clamp-2">
                    {getDirectionHeading(d)}
                  </span>
                  <span className={`glass-pill text-[10px] font-medium py-0.5 px-2.5 ${d.status === 'active' ? 'bg-forest/10 text-forest' : d.status === 'cooling_off' ? 'bg-amber/10 text-amber' : 'bg-white/40 text-text-secondary'}`}>
                    {d.status.replace('_', ' ')}
                  </span>
                </div>
                <p className="font-body text-xs text-text-secondary leading-relaxed mb-3 line-clamp-3">
                  {getDirectionDescription(d)}
                </p>
                <div className="flex flex-wrap items-center gap-x-3 gap-y-1 font-body text-[10px] text-text-muted">
                  <span>{formatTopicShard(d.topic_shard)}</span>
                  {d.strongest_score != null && <span>score {(d.strongest_score / 100).toFixed(2)}</span>}
                  {d.predicted_horizon_days != null && <span>horizon {d.predicted_horizon_days}d</span>}
                  <span>merged {d.merged_count}</span>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* ── Scout Findings + Discovery Stream ── */}
      <div className="flex gap-5 mb-8">
        {/* Scout Findings */}
        <div className="flex-1 min-w-0">
          <SectionLabel>Scout Findings</SectionLabel>
          <div className="glass-panel p-1 mt-3">
            {findings.length === 0 ? (
              <EmptyState message="No scout findings" />
            ) : (
              <table className="w-full">
                <thead>
                  <tr className="border-b border-white/30">
                    <th className="px-3 py-2 text-left font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[50px]">Rec</th>
                    <th className="px-3 py-2 text-left font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-secondary">Title</th>
                    <th className="px-3 py-2 text-right font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[40px]">Rel</th>
                    <th className="px-3 py-2 text-right font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[40px]">Nov</th>
                    <th className="px-3 py-2 text-right font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[50px]">Conf</th>
                  </tr>
                </thead>
                <tbody>
                  {findings.map((f) => (
                    <tr key={f.id} className="border-b border-white/20">
                      <td className="px-3 py-2.5">
                        <span className={`inline-block w-[32px] whitespace-pre-line rounded px-1.5 py-0.5 text-left text-[9px] font-medium leading-[10px] ${REC_COLORS[f.recommendation] ?? 'bg-white/40 text-text-secondary'}`}>
                          {formatRecommendationLabel(f.recommendation)}
                        </span>
                      </td>
                      <td className="px-3 py-2.5 font-body text-sm text-text-primary max-w-[620px]">
                        <span className="block truncate" title={extractFindingTitle(f)}>
                          {extractFindingTitle(f)}
                        </span>
                      </td>
                      <td className="px-3 py-2.5 text-right font-data text-xs text-text-secondary">{Math.round(f.relevance_score)}</td>
                      <td className="px-3 py-2.5 text-right font-data text-xs text-text-secondary">{Math.round(f.novelty_score)}</td>
                      <td className="px-3 py-2.5 text-right font-data text-xs text-forest">{normalizePercent(f.confidence)}%</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </div>

        {/* Discovery Stream */}
        <div className="w-[380px] shrink-0">
          <SectionLabel>Discovery Stream</SectionLabel>
          <div className="glass-panel p-4 mt-3 space-y-0">
            {stream.length === 0 ? (
              <EmptyState message="No discovery events" />
            ) : (
              stream.map((entry) => (
                <div key={entry.id} className="py-3 border-b border-white/20 last:border-0">
                  <div className="flex items-center gap-2 mb-1.5">
                    <span className={`inline-block px-1.5 py-0.5 rounded text-[9px] font-medium ${ENTRY_COLORS[entry.entry_type] ?? 'bg-white/40 text-text-secondary'}`}>
                      {entry.entry_type}
                    </span>
                    <span className="font-body text-[10px] text-text-muted">{formatWorkflowLabel(entry.source_workflow)} · {formatRelativeTime(entry.created_at)}</span>
                  </div>
                  <p className="font-body text-xs text-text-primary leading-relaxed line-clamp-2">
                    {formatDiscoveryEntrySummary(entry)}
                  </p>
                </div>
              ))
            )}
          </div>
        </div>
      </div>

      {/* ── Discovery Tasks ── */}
      <div className="flex items-center justify-between gap-4 mt-3">
        <SectionLabel>Discovery Tasks</SectionLabel>
        {tasksUnavailable && (
          <span className="font-body text-xs text-text-muted">
            task feed unavailable in this backend mode
          </span>
        )}
      </div>
      <div className="glass-panel p-1 mt-3">
        {tasks.length === 0 ? (
          <EmptyState message={tasksUnavailable ? 'Discovery task feed is not enabled in this environment' : 'No discovery tasks'} />
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-white/30">
                <th className="px-4 py-3 w-[30px]" />
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[120px]">Kind</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[130px]">Source</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[160px]">Direction</th>
                <th className="px-4 py-3 text-left font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Query</th>
                <th className="px-4 py-3 text-right font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary w-[80px]">Time</th>
              </tr>
            </thead>
            <tbody>
              {tasks.map((t) => (
                <tr key={t.id} className="border-b border-white/20">
                  <td className="px-4 py-3">
                    <span className={`inline-block w-2 h-2 rounded-full ${TASK_STATUS_DOT[t.status] ?? 'bg-text-muted'}`} />
                  </td>
                  <td className="px-4 py-3 font-data text-xs text-text-primary">{t.task_kind}</td>
                  <td className="px-4 py-3 font-body text-xs text-text-secondary">
                    {formatTaskSource(t)}
                  </td>
                  <td className="px-4 py-3 font-body text-xs text-text-secondary max-w-[200px] truncate">
                    {t.direction_key ? formatDirectionLabel(t.direction_key) : '—'}
                  </td>
                  <td className="px-4 py-3 font-body text-xs text-text-secondary max-w-[360px] truncate">
                    {t.query || '—'}
                  </td>
                  <td className="px-4 py-3 text-right font-body text-xs text-text-muted">{formatRelativeTime(t.created_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}

function SectionLabel({ children }: { children: React.ReactNode }) {
  return <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">{children}</h2>;
}

const COMMON_DIRECTION_TOKENS = new Set([
  'ai',
  'artificial',
  'big',
  'broadcasting',
  'channel',
  'computer',
  'construct',
  'cs',
  'data',
  'general',
  'information',
  'intelligence',
  'leverage',
  'library',
  'ml',
  'operationalization',
  'partnership',
  'ro',
  'science',
  'state',
  'statistic',
]);

function getDirectionHeading(direction: DirectionWatch): string {
  return direction.metadata?.title?.trim() || formatDirectionLabel(direction.direction_key);
}

function formatRecommendationLabel(recommendation: string): string {
  if (recommendation === 'propose') return 'prop\nose';
  if (recommendation === 'hydrate') return 'hydr\nate';
  if (recommendation === 'archive') return 'arch\nive';
  return recommendation;
}

function extractFindingTitle(finding: ScoutFinding): string {
  const match = finding.rationale.match(/"([^"]+)"/);
  return match?.[1] ?? finding.scout_label;
}

function formatWorkflowLabel(workflow: string): string {
  return workflow.replace(/_/g, ' ');
}

function formatDiscoveryEntrySummary(entry: DiscoveryEntry): string {
  if (entry.title && entry.body) return `${entry.title}. ${entry.body}`;
  return entry.title || entry.body || 'No summary available';
}

function formatTaskSource(task: DiscoveryTask): string {
  const source = task.source || 'mesh';
  return task.topic_shard ? `${source} · ${task.topic_shard}` : source;
}

function selectDiscoveryFindings(findings: ScoutFinding[]): ScoutFinding[] {
  const grouped = new Map<string, ScoutFinding>();

  findings.forEach((finding) => {
    const existing = grouped.get(finding.research_item_id);
    if (!existing) {
      grouped.set(finding.research_item_id, finding);
      return;
    }
    if (existing.scout_key !== 'merged__all' && finding.scout_key === 'merged__all') {
      grouped.set(finding.research_item_id, finding);
    }
  });

  return [...grouped.values()].slice(0, 5);
}

function selectDiscoveryStream(entries: DiscoveryEntry[]): DiscoveryEntry[] {
  const seen = new Set<string>();
  const results: DiscoveryEntry[] = [];

  entries.forEach((entry) => {
    const key = normalizeDiscoveryEntryKey(entry);
    if (seen.has(key)) return;
    seen.add(key);
    results.push(entry);
  });

  return results.slice(0, 5);
}

function normalizeDiscoveryEntryKey(entry: DiscoveryEntry): string {
  const summary = [entry.title, entry.body]
    .filter(Boolean)
    .join(' ')
    .toLowerCase()
    .replace(/\s+/g, ' ')
    .trim();

  if (entry.source_workflow === 'council' && entry.entry_type === 'warning' && summary.includes('blocked')) {
    return 'council|warning|blocked-configuration';
  }

  return [entry.source_workflow, entry.entry_type, summary].join('|');
}

function selectDiscoveryTasks(tasks: DiscoveryTask[]): DiscoveryTask[] {
  return [...tasks]
    .sort((a, b) => {
      const scoreA = Number(Boolean(a.query)) + Number(Boolean(a.direction_key)) + Number(Boolean(a.source));
      const scoreB = Number(Boolean(b.query)) + Number(Boolean(b.direction_key)) + Number(Boolean(b.source));
      return scoreB - scoreA;
    })
    .slice(0, 5);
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

import { useQuery } from '@tanstack/react-query';
import { ApiError, fetchApi } from '@/lib/api-client';
import { formatRelativeTime } from '@/lib/format';
import { EmptyState } from '@/components/ui/empty-state';

interface DirectionWatch {
  direction_key: string;
  status: string;
  description: string;
  topic_shard: string;
  score: number;
  horizon_days: number;
  merged_count: number;
}

interface ScoutFinding {
  id: string;
  title: string;
  source: string;
  topic_shard: string;
  recommendation: string;
  relevance_score: number;
  novelty_score: number;
  confidence: number;
}

interface DiscoveryEntry {
  id: string;
  source_workflow: string;
  entry_type: string;
  summary: string;
  created_at: string;
}

interface DiscoveryTask {
  id: string;
  task_kind: string;
  source: string;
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
  const terms = rawTerms.split('_').filter(Boolean);
  const preview = terms.slice(0, 4).map(titleCaseToken).join(' · ');
  return preview || formatTopicShard(directionKey);
}

function getDirectionDescription(direction: DirectionWatch): string {
  if (direction.description?.trim()) {
    return direction.description;
  }
  const shard = formatTopicShard(direction.topic_shard).toLowerCase();
  const signalCopy = direction.merged_count > 1 ? `${direction.merged_count} merged signals` : 'an emerging signal';
  return `${signalCopy} grouped under the ${shard} frontier watch while the scout stream keeps collecting evidence.`;
}

function normalizePercent(value: number | null | undefined): number {
  if (!value || Number.isNaN(value)) return 0;
  const scaled = value <= 1 ? value * 100 : value;
  return Math.max(0, Math.min(100, Math.round(scaled)));
}

export function DiscoveryCommandCenterPage() {
  const { data: directionsData } = useQuery({
    queryKey: ['discovery', 'directions'],
    queryFn: () => fetchApi<{ items: DirectionWatch[] }>('/api/v1/discovery/directions', { limit: 10 }),
  });

  const { data: findingsData } = useQuery({
    queryKey: ['scout', 'findings'],
    queryFn: () => fetchApi<{ items: ScoutFinding[] }>('/api/v1/scout/findings', { limit: 10 }),
  });

  const { data: streamData } = useQuery({
    queryKey: ['discovery', 'stream'],
    queryFn: () => fetchApi<{ items: DiscoveryEntry[] }>('/api/v1/discovery', { limit: 10 }),
  });

  const { data: tasksData } = useQuery({
    queryKey: ['discovery', 'tasks'],
    queryFn: async () => {
      try {
        return await fetchApi<DiscoveryTaskResponse>('/api/v1/discovery/tasks', { limit: 10 });
      } catch (error) {
        if (error instanceof ApiError && error.status === 501) {
          return { items: [], unavailable: true };
        }
        throw error;
      }
    },
    retry: false,
  });

  const directions = directionsData?.items ?? [];
  const findings = findingsData?.items ?? [];
  const stream = streamData?.items ?? [];
  const tasks = tasksData?.items ?? [];
  const tasksUnavailable = Boolean(tasksData?.unavailable);

  return (
    <div className="pb-12">
      {/* ── Header ── */}
      <div className="mb-8">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">Discovery</p>
        <h1 className="font-editorial text-[44px] font-light leading-tight text-text-primary mb-2">Research Frontier</h1>
        <p className="font-body text-sm text-text-secondary leading-relaxed max-w-[640px]">
          Multi-source discovery across arXiv, OpenAlex, GitHub, HuggingFace, and web search. Direction watches, scout evaluations, and evidence streams.
        </p>
      </div>

      {/* ── Direction Watches ── */}
      <div className="mb-8">
        <div className="flex items-center justify-between mb-3">
          <SectionLabel>Direction Watches</SectionLabel>
        </div>
        {directions.length === 0 ? (
          <div className="glass-panel p-1"><EmptyState message="No direction watches" /></div>
        ) : (
          <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
            {directions.slice(0, 6).map((d) => (
              <div key={d.direction_key} className="glass-card p-5">
                <div className="flex items-center justify-between mb-2">
                  <span className="font-body text-sm font-medium text-text-primary pr-4 line-clamp-2">
                    {formatDirectionLabel(d.direction_key)}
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
                  {d.score != null && <span>score {d.score.toFixed(2)}</span>}
                  {d.horizon_days != null && <span>horizon {d.horizon_days}d</span>}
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
                        <span className={`inline-block px-1.5 py-0.5 rounded text-[9px] font-medium ${REC_COLORS[f.recommendation] ?? 'bg-white/40 text-text-secondary'}`}>
                          {f.recommendation}
                        </span>
                      </td>
                      <td className="px-3 py-2.5 font-body text-sm text-text-primary">{f.title}</td>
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
                    <span className="font-body text-[10px] text-text-muted">{entry.source_workflow} · {formatRelativeTime(entry.created_at)}</span>
                  </div>
                  <p className="font-body text-xs text-text-primary leading-relaxed">{entry.summary}</p>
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
                  <td className="px-4 py-3 font-body text-xs text-text-secondary">{t.source}</td>
                  <td className="px-4 py-3 font-body text-xs text-text-secondary max-w-[200px] truncate">
                    {formatDirectionLabel(t.direction_key)}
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

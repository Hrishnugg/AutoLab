import { useNavigate, useSearch } from '@tanstack/react-router';
import { useCallback } from 'react';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { LiveBadge } from '@/components/ui/live-badge';
import { EmptyState } from '@/components/ui/empty-state';
import { useLiveSubscription } from '@/lib/live-updates';
import { formatSourceLabel, getRecPillClass, getSourcePillClass } from './research-constants';
import type { ResearchItem } from '@/types/research';

const SOURCE_FILTERS = [
  { value: '', label: 'All' },
  { value: 'arxiv', label: 'arXiv' },
  { value: 'github', label: 'GitHub' },
  { value: 'huggingface', label: 'HF' },
];

const REC_FILTERS = [
  { value: 'propose', label: 'propose' },
  { value: 'hydrate', label: 'hydrate' },
];

function formatDate(ts: string | null): string {
  if (!ts) return '';
  const date = new Date(ts);
  return date.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' });
}

function formatDomainLabel(domain: string | null | undefined): string {
  if (!domain) return 'general research';
  return domain.replace(/_/g, '/');
}

function normalizePercent(value: number | null | undefined): number {
  if (!value || Number.isNaN(value)) return 0;
  const scaled = value <= 1 ? value * 100 : value;
  return Math.max(0, Math.min(100, Math.round(scaled)));
}

export function ResearchPage() {
  const search = useSearch({ from: '/research' });
  const navigate = useNavigate();
  useLiveSubscription({
    topics: ['research', 'artifacts', 'jobs', 'discovery'],
    queryKeys: [['research'], ['artifacts']],
    fallbackIntervalMs: 30_000,
  });

  const filters = {
    source: search.source ?? '',
    status: search.status ?? '',
  };

  const setFilter = useCallback(
    (key: 'source' | 'status', value: string) => {
      navigate({
        to: '/research',
        search: {
          source: key === 'source' ? (value || undefined) : (filters.source || undefined),
          status: key === 'status' ? (value || undefined) : (filters.status || undefined),
        },
        replace: true,
      });
    },
    [filters.source, filters.status, navigate],
  );

  const clearFilters = useCallback(() => {
    navigate({ to: '/research', search: {}, replace: true });
  }, [navigate]);

  const hasActiveFilters = !!(filters.source || filters.status);

  const { data, isLoading } = useQuery({
    queryKey: ['research', 'list', filters],
    queryFn: () =>
      fetchApi<{ items: ResearchItem[] }>('/api/v1/research-items', {
        limit: 50,
        ...(filters.source && { source: filters.source }),
        ...(filters.status && { status: filters.status }),
      }),
  });

  const items = data?.items ?? [];

  return (
    <div className="pb-8">
      <div className="flex items-center justify-between gap-6 px-1 pt-6">
        <div className="flex items-center gap-3">
          <span className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
            Source
          </span>
          <div className="flex items-center gap-2">
            {SOURCE_FILTERS.map((option) => (
              <FilterChip
                key={option.value || 'all-source'}
                label={option.label}
                active={filters.source === option.value}
                onClick={() => setFilter('source', option.value)}
              />
            ))}
          </div>
          <div className="mx-2 h-4 w-px bg-black/10" />
          <span className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
            REC
          </span>
          <div className="flex items-center gap-2">
            {REC_FILTERS.map((option) => (
              <FilterChip
                key={option.value}
                label={option.label}
                active={filters.status === option.value}
                onClick={() => setFilter('status', option.value)}
                soft
              />
            ))}
          </div>
        </div>

        <div className="flex items-center gap-3">
          <div className="flex w-[220px] items-center gap-2 rounded-2xl border border-white/60 bg-white/45 px-4 py-[7px] backdrop-blur-lg">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className="shrink-0 text-text-muted">
              <circle cx="11" cy="11" r="8" />
              <line x1="21" y1="21" x2="16.65" y2="16.65" />
            </svg>
            <span className="font-body text-sm text-text-muted">Search papers...</span>
          </div>
          <LiveBadge compact />
        </div>
      </div>

      {isLoading ? (
        <div className="py-16 text-center">
          <p className="font-body text-sm text-text-muted">Loading research items...</p>
        </div>
      ) : items.length === 0 ? (
        <div className="px-1 pt-8">
          <EmptyState
            message={hasActiveFilters ? 'No items match your filters' : 'No research items found'}
            actionLabel={hasActiveFilters ? 'Clear filters' : undefined}
            onAction={hasActiveFilters ? clearFilters : undefined}
          />
        </div>
      ) : (
        <div className="px-1 pt-6">
          {items.map((item) => (
            <ResearchItemCard key={item.id} item={item} />
          ))}
        </div>
      )}
    </div>
  );
}

function ResearchItemCard({ item }: { item: ResearchItem }) {
  // Prefer scout-computed axes when available; fall back to taste score.
  const relevance = normalizePercent(item.scout_relevance || item.taste_score);
  const novelty = normalizePercent(item.scout_novelty);
  const urgency = normalizePercent(item.scout_urgency);
  const confidence = normalizePercent(item.scout_confidence || item.taste_confidence);

  return (
    <div className="flex gap-8 border-b border-black/6 py-5 last:border-b-0">
      <div className="min-w-0 flex-1">
        <h2 className="mb-3 max-w-[980px] font-editorial text-[18px] font-normal leading-[1.32] text-text-primary line-clamp-2">
          {item.title}
        </h2>
        <div className="mb-3 flex flex-wrap items-center gap-2 text-[12px] leading-4">
          <span className={`inline-flex rounded-full px-2.5 py-1 font-data text-[11px] leading-none ${getSourcePillClass(item.source)}`}>
            {formatSourceLabel(item.source)}
          </span>
          <span className="font-body text-text-secondary">
            {formatDate(item.published_at ?? item.created_at)}
          </span>
          {item.domain && (
            <span className="font-body text-text-muted">{item.domain}</span>
          )}
          {item.scout_recommendation && (
            <span className={`inline-flex rounded-full px-2.5 py-1 font-body text-[11px] font-medium leading-none ${getRecPillClass(item.scout_recommendation)}`}>
              {item.scout_recommendation}
            </span>
          )}
        </div>
        <p className="max-w-[1000px] font-body text-[12px] leading-[1.5] text-text-secondary">
          {buildResearchSummary(item)}
        </p>
      </div>

      <div className="w-[200px] shrink-0 rounded-xl bg-white/35 px-[14px] py-[14px]">
        <p className="mb-2 font-body text-[9px] font-medium uppercase tracking-[0.04em] text-text-subtle">
          Scout Scores
        </p>
        <div className="space-y-1.5">
          <ScoreRow label="relevance" value={relevance} />
          <ScoreRow label="novelty" value={novelty} />
          <ScoreRow label="urgency" value={urgency} />
          <ScoreRow label="confidence" value={`${confidence}%`} />
        </div>
      </div>
    </div>
  );
}

function FilterChip({
  label,
  active,
  onClick,
  soft,
}: {
  label: string;
  active: boolean;
  onClick: () => void;
  soft?: boolean;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`rounded-2xl px-[14px] py-[7px] font-body text-[13px] transition-colors ${
        active
          ? 'border border-white/70 bg-white/60 text-text-primary'
          : `${soft ? 'bg-white/18' : 'bg-white/35'} border border-transparent text-text-secondary hover:bg-white/55 hover:text-text-primary`
      }`}
    >
      {label}
    </button>
  );
}

function ScoreRow({ label, value }: { label: string; value: string | number }) {
  return (
    <div className="flex items-baseline justify-between gap-2">
      <span className="font-body text-[11px] text-text-secondary">{label}</span>
      <span className="font-body text-[12px] font-medium text-text-primary">{String(value)}</span>
    </div>
  );
}

function buildResearchSummary(item: ResearchItem): string {
  const domain = formatDomainLabel(item.domain);
  const capture = item.has_pdf_artifact ? 'PDF archived' : 'PDF not yet archived';
  const textState = item.has_full_text ? 'full text captured' : 'full text pending';
  const recommendation = item.scout_recommendation ? `scout lane set to ${item.scout_recommendation}` : 'awaiting scout recommendation';
  return `${formatSourceLabel(item.source)} ${item.kind} in ${domain}. ${capture}, ${textState}, ${recommendation}.`;
}

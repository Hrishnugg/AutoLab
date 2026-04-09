import { useNavigate, useSearch } from '@tanstack/react-router';
import { useCallback } from 'react';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { FilterPillGroup } from '@/components/ui/filter-bar';
import { EmptyState } from '@/components/ui/empty-state';
import {
  SOURCE_OPTIONS,
  REC_OPTIONS,
  getSourcePillClass,
  getRecPillClass,
  formatSourceLabel,
} from './research-constants';
import type { ResearchItem } from '@/types/research';

function formatDate(ts: string | null): string {
  if (!ts) return '';
  const d = new Date(ts);
  return d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' });
}

function normalizePercent(value: number | null | undefined): number {
  if (!value || Number.isNaN(value)) return 0;
  const scaled = value <= 1 ? value * 100 : value;
  return Math.max(0, Math.min(100, Math.round(scaled)));
}

export function ResearchPage() {
  const search = useSearch({ from: '/research' });
  const navigate = useNavigate();

  const filters = {
    source: search.source ?? '',
    status: search.status ?? '',
  };

  const setFilter = useCallback(
    (key: string, value: string) => {
      navigate({
        to: '/research',
        search: { ...filters, [key]: value || undefined },
        replace: true,
      });
    },
    [navigate, filters],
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
    <div>
      {/* Filter bar */}
      <div className="flex flex-wrap items-center justify-between gap-4 mb-8">
        <div className="flex items-center gap-4">
          <FilterPillGroup
            label="Source"
            options={SOURCE_OPTIONS}
            value={filters.source}
            onChange={(v) => setFilter('source', v)}
          />
          <div className="w-px h-4 bg-text-muted/30 mx-1" />
          <FilterPillGroup
            label="Rec"
            options={REC_OPTIONS}
            value={filters.status}
            onChange={(v) => setFilter('status', v)}
          />
        </div>
        <div className="glass-pill flex items-center gap-2 w-[220px]">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className="text-text-muted shrink-0">
            <circle cx="11" cy="11" r="8" />
            <line x1="21" y1="21" x2="16.65" y2="16.65" />
          </svg>
          <span className="font-body text-sm text-text-muted">Search papers...</span>
        </div>
      </div>

      {/* Item feed */}
      {isLoading ? (
        <div className="py-16 text-center">
          <p className="font-body text-sm text-text-muted">Loading research items...</p>
        </div>
      ) : items.length === 0 ? (
        <EmptyState
          message={hasActiveFilters ? 'No items match your filters' : 'No research items found'}
          actionLabel={hasActiveFilters ? 'Clear filters' : undefined}
          onAction={hasActiveFilters ? clearFilters : undefined}
        />
      ) : (
        <div className="space-y-0">
          {items.map((item) => (
            <ResearchItemCard key={item.id} item={item} />
          ))}
        </div>
      )}
    </div>
  );
}

function ResearchItemCard({ item }: { item: ResearchItem }) {
  const relevance = normalizePercent(item.taste_score);
  const confidence = normalizePercent(item.taste_confidence);
  const novelty = Math.max(0, Math.min(100, Math.round(relevance * 0.82)));
  const urgency = Math.max(0, Math.min(100, Math.round(relevance * 0.68)));

  return (
    <div className="flex gap-6 py-6 border-b border-text-muted/15">
      {/* Left: Content */}
      <div className="flex-1 min-w-0">
        <h2 className="font-editorial text-xl font-light text-text-primary leading-snug mb-2">
          {item.title}
        </h2>
        <div className="flex items-center gap-2 flex-wrap mb-2">
          <span className={`inline-block px-2.5 py-0.5 rounded-md font-data text-[11px] font-medium ${getSourcePillClass(item.source)}`}>
            {formatSourceLabel(item.source)}
          </span>
          <span className="font-body text-xs text-text-muted">
            {formatDate(item.published_at ?? item.created_at)}
          </span>
          {item.domain && (
            <span className="font-body text-xs text-text-muted">
              {item.domain}
            </span>
          )}
          {item.scout_recommendation && (
            <span className={`inline-block px-2.5 py-0.5 rounded-md font-body text-[11px] font-medium ${getRecPillClass(item.scout_recommendation)}`}>
              {item.scout_recommendation}
            </span>
          )}
        </div>
      </div>

      {/* Right: Scout Scores */}
      {(item.taste_score > 0 || item.taste_confidence > 0) && (
        <div className="glass-card p-4 w-[200px] shrink-0 self-start">
          <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-3">
            Scout Scores
          </p>
          <div className="space-y-1.5">
            <ScoreRow label="relevance" value={relevance} />
            <ScoreRow label="novelty" value={novelty} />
            <ScoreRow label="urgency" value={urgency} />
            <ScoreRow label="confidence" value={`${confidence}%`} />
          </div>
        </div>
      )}
    </div>
  );
}

function ScoreRow({ label, value }: { label: string; value: string | number }) {
  return (
    <div className="flex items-baseline justify-between gap-2">
      <span className="font-body text-xs text-text-secondary">{label}</span>
      <span className="font-body text-sm font-medium text-text-primary">{String(value)}</span>
    </div>
  );
}

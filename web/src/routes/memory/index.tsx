import { useNavigate, useSearch } from '@tanstack/react-router';
import { useState, useCallback } from 'react';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { useLiveSubscription } from '@/lib/live-updates';
import type { SearchResult, MemorySearchHit, ReportSearchHit } from '@/types/memory';

const SUGGESTED_QUERIES = [
  'attention routing mechanisms',
  'manifest refresh failures',
  'mixture-of-experts scaling laws',
];

export function MemorySearchPage() {
  const search = useSearch({ from: '/memory' });
  const navigate = useNavigate();
  const queryParam = search.q ?? '';
  useLiveSubscription({
    topics: ['memory', 'research', 'artifacts', 'manifests'],
    queryKeys: [['memory'], ['research'], ['artifacts'], ['manifests']],
    enabled: Boolean(queryParam),
    throttleMs: 15_000,
    fallbackIntervalMs: false,
  });

  const [inputValue, setInputValue] = useState(queryParam);

  const doSearch = useCallback(() => {
    const trimmed = inputValue.trim();
    if (!trimmed) return;
    navigate({ to: '/memory', search: { q: trimmed }, replace: true });
  }, [inputValue, navigate]);

  const { data, isLoading, isError } = useQuery({
    queryKey: ['memory', 'search', queryParam],
    queryFn: () => fetchApi<SearchResult>('/api/v1/memory/search', { q: queryParam }),
    enabled: !!queryParam,
  });

  const chunks = data?.chunks ?? [];
  const reports = data?.reports ?? [];
  const displayChunks = chunks.slice(0, 3);
  const displayReports = reports.slice(0, 2);

  return (
    <div>
      {/* Hero */}
      <div className="mb-6">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
          Deep Memory
        </p>
        <h1 className="font-editorial text-[44px] font-light leading-tight text-text-primary">
          Search the archive
        </h1>
      </div>

      {/* Search bar */}
      <div className="glass-panel flex items-center gap-3 px-5 py-3 mb-6">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className="text-text-muted shrink-0">
          <circle cx="11" cy="11" r="8" />
          <line x1="21" y1="21" x2="16.65" y2="16.65" />
        </svg>
        <input
          type="text"
          value={inputValue}
          onChange={(e) => setInputValue(e.target.value)}
          onKeyDown={(e) => { if (e.key === 'Enter') doSearch(); }}
          placeholder="attention routing mechanisms"
          className="flex-1 bg-transparent font-body text-base text-text-primary placeholder:text-text-muted outline-none"
        />
        <button
          onClick={doSearch}
          className="px-5 py-2 rounded-full bg-coral text-white font-body text-sm font-medium cursor-pointer hover:bg-coral/90 transition-colors"
        >
          Search
        </button>
      </div>

      {/* Results */}
      {queryParam && !isLoading && !isError && data && (
        <>
          {/* Results summary + tab toggle */}
          <div className="flex items-center justify-between mb-6">
            <div className="flex items-center gap-2 font-body text-sm text-text-secondary">
              <span className="font-medium text-text-primary">{chunks.length}</span>
              <span>chunks</span>
              <span className="text-text-muted mx-1">&middot;</span>
              <span className="font-medium text-text-primary">{reports.length}</span>
              <span>reports</span>
            </div>
            <div className="flex items-center gap-1">
              <TabPill label="Chunks" active onClick={() => scrollToSection('memory-chunks')} />
              <TabPill label="Reports" active={reports.length > 0} onClick={() => scrollToSection('memory-reports')} />
            </div>
          </div>

          <div id="memory-chunks" className="space-y-4">
            {displayChunks.length === 0 ? (
              <p className="font-body text-sm text-text-muted py-8 text-center">No matching chunks</p>
            ) : (
              displayChunks.map((chunk, i) => <ChunkCard key={`${chunk.research_item_id}-${chunk.chunk_index}-${i}`} chunk={chunk} />)
            )}
          </div>

          <div id="memory-reports" className="mt-8">
            <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-4">
              Matching Reports
            </p>
            {displayReports.length === 0 ? (
              <div className="glass-card p-5">
                <p className="font-body text-sm text-text-muted">
                  No report-level matches for this query yet.
                </p>
              </div>
            ) : (
              <div className="space-y-4">
                {displayReports.map((report, i) => <ReportCard key={`${report.report_id}-${i}`} report={report} />)}
              </div>
            )}
          </div>
        </>
      )}

      {isLoading && (
        <div className="py-16 text-center">
          <p className="font-body text-sm text-text-muted">Searching...</p>
        </div>
      )}

      {isError && (
        <div className="py-16 text-center">
          <p className="font-body text-sm text-coral">Search failed</p>
        </div>
      )}

      {!queryParam && (
        <div className="glass-panel p-6">
          <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-3">
            Suggested Queries
          </p>
          <div className="flex flex-wrap gap-2 mb-4">
            {SUGGESTED_QUERIES.map((suggestion) => (
              <button
                key={suggestion}
                onClick={() => {
                  setInputValue(suggestion);
                  navigate({ to: '/memory', search: { q: suggestion }, replace: true });
                }}
                className="glass-pill font-body text-xs font-medium text-text-secondary hover:text-text-primary transition-colors cursor-pointer"
              >
                {suggestion}
              </button>
            ))}
          </div>
          <p className="font-body text-sm text-text-muted">
            Search across embedded research chunks and published reports. Results will split into chunk matches and report-level summaries.
          </p>
        </div>
      )}
    </div>
  );
}

function scrollToSection(id: string) {
  document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
}

function TabPill({ label, active, onClick }: { label: string; active: boolean; onClick: () => void }) {
  return (
    <button
      onClick={onClick}
      className={`glass-pill font-body text-xs font-medium transition-all cursor-pointer ${
        active ? 'bg-white/70 text-text-primary shadow-sm' : 'text-text-secondary hover:text-text-primary'
      }`}
    >
      {label}
    </button>
  );
}

function ChunkCard({ chunk }: { chunk: MemorySearchHit }) {
  return (
    <div className="glass-card p-6">
      {/* Title + score */}
      <div className="flex items-start justify-between gap-4 mb-2">
        <h3 className="font-body text-[16px] font-medium text-text-primary leading-snug max-w-[920px]">
          {chunk.research_title}
        </h3>
        <span className="shrink-0 inline-flex items-center justify-center w-[48px] h-[26px] rounded-full bg-forest/10 text-forest font-data text-xs font-medium">
          {chunk.score.toFixed(2)}
        </span>
      </div>

      {/* Metadata */}
      <div className="flex items-center gap-2 mb-3">
        <span className="inline-block px-2 py-0.5 rounded-md bg-white/40 font-data text-[10px] font-medium text-text-secondary uppercase">
          {chunk.content_type}
        </span>
        <span className="font-body text-[11px] text-text-muted">
          Chunk {chunk.chunk_index}
        </span>
      </div>

      {/* Body */}
      <p className="font-body text-[15px] text-text-secondary leading-[1.55] mb-3 line-clamp-3">
        {chunk.content}
      </p>

      {/* Item ID */}
      <p className="font-data text-[10px] text-text-muted">
        {truncateReference(`ri-${chunk.research_item_id}`)}
      </p>
    </div>
  );
}

function ReportCard({ report }: { report: ReportSearchHit }) {
  return (
    <div className="glass-card p-5">
      {/* Title + match bar */}
      <div className="flex items-center justify-between gap-4 mb-2">
        <h3 className="font-editorial text-[16px] font-light text-text-primary">
          {report.title}
        </h3>
        <div className="flex items-center gap-2 shrink-0">
          <div className="w-[80px] h-[6px] rounded-full bg-white/40 overflow-hidden">
            <div
              className="h-full rounded-full bg-forest"
              style={{ width: `${Math.round(report.match_strength * 100)}%` }}
            />
          </div>
          <span className="font-data text-xs text-text-secondary">{report.match_strength.toFixed(2)}</span>
        </div>
      </div>

      {/* Summary */}
      <p className="font-body text-sm text-text-secondary leading-relaxed mb-2 line-clamp-2">
        {report.summary}
      </p>

      {/* Thread ref */}
      <p className="font-data text-[10px] text-text-muted">
        thread/{report.thread_id}
      </p>
    </div>
  );
}

function truncateReference(value: string, length = 28): string {
  return value.length > length ? `${value.slice(0, length)}…` : value;
}

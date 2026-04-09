import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { formatRelativeTime } from '@/lib/format';
import type { ManifestRecord } from '@/types/manifest';

type Scope = 'global' | 'thread' | 'proposal';

export function ManifestViewerPage() {
  const [scope] = useState<Scope>('global');

  const { data, isLoading, isError } = useQuery({
    queryKey: ['manifest', 'current', scope],
    queryFn: () => fetchApi<{ manifest: ManifestRecord | null }>('/api/v1/manifests/current'),
  });

  const manifest = data?.manifest;
  const payload = manifest?.payload;

  // Extract first sentence for hero title
  const heroTitle = manifest?.summary
    ? manifest.summary.split(/(?<=\.)\s/)[0]
    : 'Working Memory';

  return (
    <div className="pb-12">
      {/* ── Header ── */}
      <div className="mb-8">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
          Working Memory
        </p>

        {isLoading ? (
          <div className="py-16 text-center">
            <p className="font-body text-sm text-text-muted">Loading manifest...</p>
          </div>
        ) : isError || !manifest ? (
          <div className="py-16 text-center">
            <p className="font-body text-sm text-text-muted">No manifest available</p>
          </div>
        ) : (
          <>
            <h1 className="font-editorial text-[40px] font-light leading-snug text-text-primary mb-4 max-w-[1100px]">
              {heroTitle}
            </h1>

            {/* Metadata row */}
            <div className="flex items-center gap-3 mb-3">
              <span className="glass-pill font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-primary">
                {manifest.scope}
              </span>
              <span className="font-data text-xs text-text-muted">Version {manifest.version}</span>
              <span className="font-body text-xs text-text-muted">Published {formatRelativeTime(manifest.created_at)}</span>
              <span className="glass-pill font-body text-[10px] font-medium bg-forest/10 text-forest">
                {manifest.status}
              </span>
            </div>

            {/* Scope toggle */}
            <div className="flex items-center gap-1 mb-8">
              {(['global', 'thread', 'proposal'] as const).map((s) => (
                <button
                  key={s}
                  className={`glass-pill font-body text-xs font-medium transition-all cursor-pointer capitalize ${
                    scope === s ? 'bg-white/70 text-text-primary shadow-sm' : 'text-text-secondary hover:text-text-primary'
                  }`}
                >
                  {s.charAt(0).toUpperCase() + s.slice(1)}
                </button>
              ))}
            </div>

            {/* ── Summary Panel ── */}
            {payload?.summary && (
              <div className="glass-panel p-8 mb-8">
                <p className="font-editorial text-lg font-light leading-[1.7] text-text-primary max-w-[820px]">
                  {payload.summary}
                </p>
              </div>
            )}

            {/* ── Structured Intelligence ── */}
            <div className="flex gap-8 mb-8">
              {/* Left column: Key Facts + Recent Learnings */}
              <div className="flex-1 min-w-0 space-y-8">
                {payload?.key_facts && payload.key_facts.length > 0 && (
                  <div>
                    <SectionLabel>Key Facts</SectionLabel>
                    <div className="mt-3 space-y-2.5">
                      {payload.key_facts.map((fact, i) => (
                        <div key={i} className="flex gap-3">
                          <span className="font-editorial text-sm font-light text-forest shrink-0 w-4 text-right">{i + 1}</span>
                          <p className="font-body text-sm text-text-primary leading-relaxed">{fact}</p>
                        </div>
                      ))}
                    </div>
                  </div>
                )}

                {payload?.recent_learnings && payload.recent_learnings.length > 0 && (
                  <div>
                    <SectionLabel>Recent Learnings</SectionLabel>
                    <div className="mt-3 space-y-2.5">
                      {payload.recent_learnings.map((learning, i) => (
                        <div key={i} className="flex gap-3">
                          <span className="font-body text-sm text-text-muted shrink-0">→</span>
                          <p className="font-body text-sm text-text-primary leading-relaxed">{learning}</p>
                        </div>
                      ))}
                    </div>
                  </div>
                )}
              </div>

              {/* Right column: Risks + Open Questions */}
              <div className="flex-1 min-w-0 space-y-8">
                {payload?.risks && payload.risks.length > 0 && (
                  <div>
                    <SectionLabel>Risks</SectionLabel>
                    <div className="mt-3 space-y-3">
                      {payload.risks.map((risk, i) => (
                        <div key={i} className="glass-card p-4 border-l-3 border-coral">
                          <p className="font-body text-sm text-text-primary leading-relaxed">{risk}</p>
                        </div>
                      ))}
                    </div>
                  </div>
                )}

                {payload?.open_questions && payload.open_questions.length > 0 && (
                  <div>
                    <SectionLabel>Open Questions</SectionLabel>
                    <div className="mt-3 space-y-2.5">
                      {payload.open_questions.map((question, i) => (
                        <div key={i} className="flex gap-3">
                          <span className="font-editorial text-sm text-coral shrink-0">?</span>
                          <p className="font-body text-sm text-text-primary leading-relaxed italic">{question}</p>
                        </div>
                      ))}
                    </div>
                  </div>
                )}
              </div>
            </div>

            {/* ── Next Actions ── */}
            {payload?.next_actions && payload.next_actions.length > 0 && (
              <div>
                <SectionLabel>Next Actions</SectionLabel>
                <div className="grid grid-cols-3 gap-4 mt-3">
                  {payload.next_actions.map((action, i) => (
                    <div key={i} className="glass-card p-5">
                      <p className="font-body text-sm text-text-primary leading-relaxed">{action}</p>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </>
        )}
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

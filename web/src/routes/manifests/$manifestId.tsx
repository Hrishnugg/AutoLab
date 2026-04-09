import { Link, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { formatRelativeTime } from '@/lib/format';
import type { ManifestRecord } from '@/types/manifest';

export function ManifestDetailPage() {
  const { manifestId } = useParams({ from: '/manifests/$manifestId' });

  const { data, isLoading, isError } = useQuery({
    queryKey: ['manifests', 'detail', manifestId],
    queryFn: () => fetchApi<{ manifest: ManifestRecord }>(`/api/v1/manifests/${manifestId}`),
  });

  const manifest = data?.manifest;
  const payload = manifest?.payload;
  const heroTitle = manifest?.summary
    ? manifest.summary.split(/(?<=\.)\s/)[0]
    : 'Working Memory';

  if (isLoading) {
    return (
      <div className="py-24 text-center">
        <p className="font-body text-sm text-text-muted">Loading manifest...</p>
      </div>
    );
  }

  if (isError || !manifest) {
    return (
      <div className="py-24 text-center">
        <p className="font-body text-sm text-coral">Failed to load manifest</p>
        <Link to="/manifests" className="font-body text-xs text-text-secondary underline mt-2 inline-block">
          Back to manifests
        </Link>
      </div>
    );
  }

  return (
    <div className="pb-12">
      <div className="mb-8">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
          Working Memory
        </p>

        <h1 className="font-editorial text-[40px] font-light leading-snug text-text-primary mb-4 max-w-[1100px]">
          {heroTitle}
        </h1>

        <div className="flex items-center gap-3 mb-3 flex-wrap">
          <span className="glass-pill font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-primary">
            {manifest.scope}
          </span>
          <span className="font-data text-xs text-text-muted">Version {manifest.version}</span>
          <span className="font-body text-xs text-text-muted">Published {formatRelativeTime(manifest.created_at)}</span>
          <span className="glass-pill font-body text-[10px] font-medium bg-forest/10 text-forest">
            {manifest.status}
          </span>
          {manifest.thread_id && (
            <span className="font-data text-xs text-text-muted">thread {manifest.thread_id.slice(0, 8)}</span>
          )}
          {manifest.proposal_id && (
            <span className="font-data text-xs text-text-muted">proposal {manifest.proposal_id.slice(0, 8)}</span>
          )}
        </div>

        <div className="flex items-center gap-3">
          <Link
            to="/manifests"
            className="glass-pill font-body text-xs font-medium text-text-secondary hover:text-text-primary transition-colors"
          >
            Back to explorer
          </Link>
        </div>

        {payload?.summary && (
          <div className="glass-panel p-8 mt-8 mb-8">
            <p className="font-editorial text-lg font-light leading-[1.7] text-text-primary max-w-[820px]">
              {payload.summary}
            </p>
          </div>
        )}

        <div className="flex gap-8 mb-8 max-lg:flex-col">
          <div className="flex-1 min-w-0 space-y-8">
            {payload?.key_facts && payload.key_facts.length > 0 && (
              <div>
                <SectionLabel>Key Facts</SectionLabel>
                <div className="mt-3 space-y-2.5">
                  {payload.key_facts.map((fact, index) => (
                    <div key={index} className="flex gap-3">
                      <span className="font-editorial text-sm font-light text-forest shrink-0 w-4 text-right">
                        {index + 1}
                      </span>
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
                  {payload.recent_learnings.map((learning, index) => (
                    <div key={index} className="flex gap-3">
                      <span className="font-body text-sm text-text-muted shrink-0">→</span>
                      <p className="font-body text-sm text-text-primary leading-relaxed">{learning}</p>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </div>

          <div className="flex-1 min-w-0 space-y-8">
            {payload?.risks && payload.risks.length > 0 && (
              <div>
                <SectionLabel>Risks</SectionLabel>
                <div className="mt-3 space-y-3">
                  {payload.risks.map((risk, index) => (
                    <div key={index} className="glass-card p-4 border-l-3 border-coral">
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
                  {payload.open_questions.map((question, index) => (
                    <div key={index} className="flex gap-3">
                      <span className="font-editorial text-sm text-coral shrink-0">?</span>
                      <p className="font-body text-sm text-text-primary leading-relaxed italic">{question}</p>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </div>
        </div>

        {payload?.next_actions && payload.next_actions.length > 0 && (
          <div>
            <SectionLabel>Next Actions</SectionLabel>
            <div className="grid grid-cols-3 gap-4 mt-3 max-lg:grid-cols-1">
              {payload.next_actions.map((action, index) => (
                <div key={index} className="glass-card p-5">
                  <p className="font-body text-sm text-text-primary leading-relaxed">{action}</p>
                </div>
              ))}
            </div>
          </div>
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

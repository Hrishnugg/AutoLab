import { Link, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { fetchApiParsed } from '@/lib/api-client';
import { LiveBadge } from '@/components/ui/live-badge';
import { formatRelativeTime, truncateId } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import { ArtifactDetailSchema } from '@/lib/schemas/artifacts';
import { getKindPillClass, formatBytes } from './artifacts-constants';
import type { ArtifactRecord } from '@/types/artifacts';

function isPreviewableContentType(contentType: string): boolean {
  return (
    contentType.startsWith('text/') ||
    contentType.includes('json') ||
    contentType.includes('markdown') ||
    contentType.includes('xml') ||
    contentType.includes('yaml')
  );
}

export function ArtifactDetailPage() {
  const { artifactId } = useParams({ from: '/artifacts/$artifactId' });
  useLiveSubscription({
    topics: ['artifacts'],
    refs: [{ kind: 'artifact', id: artifactId }],
    queryKeys: [['artifacts'], ['artifacts', 'detail', artifactId], ['artifacts', 'preview', artifactId]],
    fallbackIntervalMs: 15_000,
  });

  const { data, isLoading, isError } = useQuery({
    queryKey: ['artifacts', 'detail', artifactId],
    queryFn: async () => {
      const parsed = await fetchApiParsed(`/api/v1/artifacts/${artifactId}`, undefined, ArtifactDetailSchema);
      return parsed as unknown as { artifact: ArtifactRecord };
    },
  });

  const artifact = data?.artifact;
  const canPreview = artifact ? isPreviewableContentType(artifact.content_type) : false;

  const {
    data: preview,
    isLoading: isPreviewLoading,
    isError: isPreviewError,
  } = useQuery({
    queryKey: ['artifacts', 'preview', artifactId],
    queryFn: async () => {
      const response = await fetch(`/api/v1/artifacts/${artifactId}/content`);
      if (!response.ok) {
        throw new Error('Failed to fetch artifact preview');
      }
      return response.text();
    },
    enabled: canPreview,
  });

  if (isLoading) {
    return (
      <div className="py-24 text-center">
        <p className="font-body text-sm text-text-muted">Loading artifact...</p>
      </div>
    );
  }

  if (isError || !data) {
    return (
      <div className="py-24 text-center">
        <p className="font-body text-sm text-coral">Failed to load artifact</p>
        <Link to="/artifacts" className="font-body text-xs text-text-secondary underline mt-2 inline-block">
          Back to browser
        </Link>
      </div>
    );
  }

  if (!artifact) {
    return null;
  }

  const a = artifact;

  return (
    <div className="pb-12">
      {/* Breadcrumb */}
      <div className="flex items-center gap-2 mb-6">
        <Link to="/artifacts" className="font-body text-xs text-text-secondary hover:text-text-primary transition-colors">
          System Outputs
        </Link>
        <span className="font-body text-xs text-text-muted">/</span>
        <span className={`inline-block px-2.5 py-0.5 rounded-md font-data text-[11px] font-medium ${getKindPillClass(a.artifact_kind)}`}>
          {a.artifact_kind}
        </span>
        <span className="font-data text-[10px] text-text-muted">{truncateId(a.id)}</span>
        <LiveBadge compact />
      </div>

      {/* Header */}
      <h1 className="font-editorial text-[40px] font-light leading-tight text-text-primary mb-3">
        {a.artifact_kind}
      </h1>
      <p className="font-body text-sm text-text-secondary mb-8">
        Owned by <span className="font-medium text-text-primary">{a.owner_kind}</span>
        <span className="font-data text-[11px] text-text-muted ml-2">{truncateId(a.owner_id)}</span>
      </p>

      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
        {/* Metadata */}
        <div className="glass-panel p-6 lg:col-span-2">
          <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-4">
            Details
          </h2>
          <dl className="space-y-3">
            <DetailRow label="Content Type" value={a.content_type} />
            <DetailRow label="Size" value={formatBytes(a.size_bytes)} />
            <DetailRow label="Checksum" value={a.checksum} mono />
            <DetailRow label="Owner Kind" value={a.owner_kind} />
            <DetailRow label="Owner ID" value={a.owner_id} mono />
            <DetailRow label="Created" value={formatRelativeTime(a.created_at)} />
          </dl>

          {/* Download link */}
          <div className="mt-6">
            <a
              href={`/api/v1/artifacts/${a.id}/content`}
              target="_blank"
              rel="noopener noreferrer"
              className="glass-pill inline-flex items-center gap-2 font-body text-sm font-medium text-text-primary hover:bg-white/70 transition-colors"
            >
              Download content
            </a>
          </div>
        </div>

        {/* Quick info */}
        <div className="glass-panel p-6">
          <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-4">
            File Info
          </h2>
          <div className="space-y-4">
            <div>
              <p className="font-body text-[11px] text-text-muted uppercase tracking-[0.06em] mb-1">Kind</p>
              <span className={`inline-block px-2.5 py-0.5 rounded-md font-data text-[11px] font-medium ${getKindPillClass(a.artifact_kind)}`}>
                {a.artifact_kind}
              </span>
            </div>
            <div>
              <p className="font-body text-[11px] text-text-muted uppercase tracking-[0.06em] mb-1">Size</p>
              <p className="font-editorial text-2xl font-light text-text-primary">{formatBytes(a.size_bytes)}</p>
            </div>
            <div>
              <p className="font-body text-[11px] text-text-muted uppercase tracking-[0.06em] mb-1">Type</p>
              <p className="font-data text-xs text-text-secondary">{a.content_type}</p>
            </div>
          </div>
        </div>
      </div>

      {/* Metadata JSON */}
      {a.metadata && Object.keys(a.metadata).length > 0 && (
        <details className="glass-panel mt-6">
          <summary className="p-6 cursor-pointer font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary hover:text-text-primary transition-colors">
            Metadata
          </summary>
          <pre className="px-6 pb-6 font-data text-[11px] text-text-secondary leading-relaxed whitespace-pre-wrap break-all">
            {JSON.stringify(a.metadata, null, 2)}
          </pre>
        </details>
      )}

      {canPreview && (
        <div className="glass-panel mt-6 p-6">
          <div className="flex items-center justify-between gap-4 mb-4">
            <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
              Content Preview
            </h2>
            <span className="font-body text-[11px] text-text-muted">text preview</span>
          </div>

          {isPreviewLoading ? (
            <p className="font-body text-sm text-text-muted">Loading preview...</p>
          ) : isPreviewError ? (
            <p className="font-body text-sm text-coral">Preview unavailable</p>
          ) : (
            <pre className="max-h-[480px] overflow-auto rounded-[24px] bg-white/35 px-5 py-4 font-data text-[11px] text-text-secondary leading-relaxed whitespace-pre-wrap break-words">
              {preview}
            </pre>
          )}
        </div>
      )}
    </div>
  );
}

function DetailRow({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div className="flex items-baseline justify-between gap-4 py-2 border-b border-white/20 last:border-0">
      <dt className="font-body text-xs text-text-muted shrink-0">{label}</dt>
      <dd className={`text-right text-sm text-text-primary ${mono ? 'font-data text-xs' : 'font-body'}`}>
        {value}
      </dd>
    </div>
  );
}

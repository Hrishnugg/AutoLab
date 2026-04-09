import { Link, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { fetchApi } from '@/lib/api-client';
import { truncateId } from '@/lib/format';
import type { ProposalDetail, ProposalReview, CouncilEscalation } from '@/types/proposals';

const STATUS_BG: Record<string, string> = {
  approved: 'bg-forest text-white',
  council_required: 'bg-coral text-white',
  under_review: 'bg-amber/80 text-white',
  rejected: 'bg-coral text-white',
  draft: 'bg-white/50 text-text-secondary',
};

const REC_COLORS: Record<string, string> = {
  approve: 'bg-forest/10 text-forest',
  reject: 'bg-coral/10 text-coral',
  revise: 'bg-white/40 text-text-secondary',
};

function toTitleCase(value: string): string {
  return value
    .replace(/_/g, ' ')
    .replace(/\b\w/g, (char) => char.toUpperCase());
}

export function ProposalReviewPage() {
  const { proposalId } = useParams({ from: '/proposals/$proposalId' });

  const { data, isLoading, isError } = useQuery({
    queryKey: ['proposals', 'detail', proposalId],
    queryFn: () => fetchApi<{ proposal: ProposalDetail }>(`/api/v1/proposals/${proposalId}`),
  });

  const { data: reviewsData } = useQuery({
    queryKey: ['proposal-reviews', proposalId],
    queryFn: () => fetchApi<{ items: ProposalReview[] }>('/api/v1/proposal-reviews', { proposal_id: proposalId }),
    enabled: !!proposalId,
  });

  const { data: escalationsData } = useQuery({
    queryKey: ['council-escalations', proposalId],
    queryFn: () => fetchApi<{ items: CouncilEscalation[] }>('/api/v1/council/escalations', { proposal_id: proposalId }),
    enabled: !!proposalId,
  });

  if (isLoading) {
    return <div className="py-24 text-center"><p className="font-body text-sm text-text-muted">Loading proposal...</p></div>;
  }

  if (isError || !data) {
    return (
      <div className="py-24 text-center">
        <p className="font-body text-sm text-coral">Failed to load proposal</p>
        <Link to="/entities" search={{ tab: 'proposals' }} className="font-body text-xs text-text-secondary underline mt-2 inline-block">Back to proposals</Link>
      </div>
    );
  }

  // The API returns { proposal: ProposalDetail } where ProposalDetail contains { proposal: {...} }
  const detail = data.proposal as unknown as ProposalDetail;
  const proposal = detail.proposal;
  const reviews = Array.from(
    new Map(
      (reviewsData?.items ?? [])
        .filter((review) => review.proposal_id === proposalId)
        .sort((a, b) => b.created_at.localeCompare(a.created_at))
        .map((review) => [review.primary_axis, review]),
    ).values(),
  );
  const escalation = (escalationsData?.items ?? []).find((item) => item.proposal_id === proposalId);

  const computeEstimate = (proposal.compute_estimate ?? {}) as {
    tier?: string;
    expected_runtime?: string;
  };
  const riskAssessment = (proposal.risk_assessment ?? {}) as {
    confidence?: number;
  };
  const computeSummary = [computeEstimate.tier, computeEstimate.expected_runtime].filter(Boolean).join(' · ');
  const reviewConfidence = typeof riskAssessment.confidence === 'number' ? `${riskAssessment.confidence}%` : null;

  return (
    <div className="pb-12">
      {/* ── Header ── */}
      <div className="mb-8">
        <div className="flex items-center gap-3 mb-3">
          <span className={`px-4 py-1.5 rounded-full font-body text-xs font-medium ${STATUS_BG[proposal.status] ?? 'bg-white/50 text-text-secondary'}`}>
            {toTitleCase(proposal.status)}
          </span>
          <span className="font-data text-xs text-text-muted">PRO-{truncateId(proposal.id)}</span>
          <span className="font-body text-xs text-text-muted">revision {proposal.revision_number}</span>
        </div>

        <h1 className="font-editorial text-[42px] font-light leading-tight text-text-primary mb-3">
          {proposal.title}
        </h1>

        {proposal.hypothesis && (
          <p className="font-body text-sm text-text-secondary leading-relaxed max-w-[720px] mb-4">
            {proposal.hypothesis}
          </p>
        )}

        <div className="flex items-center gap-6 flex-wrap">
          <MetaPair label="Thread" value={truncateId(proposal.thread_id)} />
          {proposal.source_research_item_id && (
            <MetaPair label="Source" value={truncateId(proposal.source_research_item_id)} />
          )}
          {computeSummary && (
            <MetaPair label="Compute" value={computeSummary} />
          )}
          {reviewConfidence && (
            <MetaPair label="Review confidence" value={reviewConfidence} />
          )}
          {detail.current_manifest_id && (
            <div className="flex items-center gap-1.5">
              <span className="font-body text-xs text-text-muted">Manifest</span>
              <Link
                to="/manifests/$manifestId"
                params={{ manifestId: detail.current_manifest_id }}
                className="font-body text-xs font-medium text-coral hover:text-coral/80 transition-colors"
              >
                {truncateId(detail.current_manifest_id)}
              </Link>
            </div>
          )}
        </div>
      </div>

      {/* ── Council Review ── */}
      {reviews.length > 0 && (
        <div className="glass-panel p-6 mb-6">
          <h2 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-5">
            Council Review
          </h2>
          <div className="grid grid-cols-3 gap-5">
            {reviews.map((review) => (
              <div key={review.id} className="glass-card p-5">
                <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-3">
                  {review.primary_axis.replace(/_/g, ' ')}
                </p>
                <div className="flex items-baseline gap-3 mb-3">
                  <span className="font-editorial text-[36px] font-light text-text-primary leading-none">
                    —
                  </span>
                  <span className={`inline-block px-2.5 py-0.5 rounded-md font-body text-[11px] font-medium ${REC_COLORS[review.recommendation] ?? 'bg-white/40 text-text-secondary'}`}>
                    {review.recommendation}
                  </span>
                </div>
                <p className="font-body text-[11px] text-text-muted">
                  {review.model_name}
                </p>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* ── Escalation Block ── */}
      {escalation && (
        <div className="glass-panel p-6 mb-6 border-l-4 border-coral">
          <div className="flex items-center gap-3 mb-3">
            <span className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-coral">
              Escalation Required
            </span>
            <span className="font-body text-xs text-text-muted">route: {escalation.route}</span>
          </div>
          {escalation.reasons && (escalation.reasons as string[]).length > 0 && (
            <div className="flex flex-wrap gap-2 mb-3">
              {(escalation.reasons as string[]).map((reason, i) => (
                <span key={i} className="inline-block px-2.5 py-0.5 rounded-md bg-coral/10 text-coral font-body text-[11px] font-medium">
                  {reason}
                </span>
              ))}
            </div>
          )}
          {escalation.summary && (
            <p className="font-body text-sm text-text-secondary leading-relaxed">
              {escalation.summary}
            </p>
          )}
        </div>
      )}

      {/* ── Action Buttons ── */}
      <div className="flex items-center justify-end gap-3">
        <button className="glass-pill font-body text-sm font-medium text-coral border-coral/30 cursor-pointer hover:bg-coral/10 transition-colors px-6 py-2">
          Reject
        </button>
        <button className="glass-pill font-body text-sm font-medium text-text-primary cursor-pointer hover:bg-white/70 transition-colors px-6 py-2">
          Request Revision
        </button>
        <button className="px-6 py-2 rounded-full bg-forest text-white font-body text-sm font-medium cursor-pointer hover:bg-forest/90 transition-colors">
          Approve
        </button>
      </div>
    </div>
  );
}

function MetaPair({ label, value, coral }: { label: string; value: string; coral?: boolean }) {
  return (
    <div className="flex items-center gap-1.5">
      <span className="font-body text-xs text-text-muted">{label}</span>
      <span className={`font-body text-xs font-medium ${coral ? 'text-coral' : 'text-text-primary'}`}>{value}</span>
    </div>
  );
}

import { Link, useParams } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { fetchApi, fetchApiParsed, postApi } from '@/lib/api-client';
import { formatApiError, truncateId } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import { ProposalDetailEnvelopeSchema } from '@/lib/schemas/proposals';
import type { ManifestRecord } from '@/types/manifest';
import type { CouncilEscalation, ProposalDetail, ProposalReview } from '@/types/proposals';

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
  revise: 'bg-white/50 text-text-secondary',
};

function asRecord(value: unknown): Record<string, unknown> | null {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return null;
  return value as Record<string, unknown>;
}

function readString(record: Record<string, unknown> | null, key: string): string | null {
  const value = record?.[key];
  return typeof value === 'string' ? value : null;
}

function readNumber(record: Record<string, unknown> | null, key: string): number | null {
  const value = record?.[key];
  return typeof value === 'number' ? value : null;
}

function toTitleCase(value: string): string {
  return value
    .replace(/_/g, ' ')
    .replace(/\b\w/g, (char) => char.toUpperCase());
}

function compactTitle(value: string | null | undefined): string {
  if (!value) return 'Untitled';
  return value
    .replace(/^Thread:\s*/i, '')
    .replace(/^Reproduce and extend:\s*/i, '')
    .trim();
}

function compactSlug(value: string | null | undefined): string {
  if (!value) return '—';
  return value.replace(/-[a-f0-9]{8,}$/i, '').trim();
}

function formatSourceLabel(record: Record<string, unknown> | null, fallback: string): string {
  if (!record) return fallback;
  const source = readString(record, 'source');
  const title = compactTitle(readString(record, 'title'));
  if (source && title) return `${source}:${title}`;
  return title || fallback;
}

function riskTone(confidence: number | null) {
  if (confidence == null) return { label: 'Moderate', className: 'text-text-secondary' };
  if (confidence >= 70) return { label: `High (${confidence}%)`, className: 'text-coral' };
  if (confidence >= 55) return { label: `Guarded (${confidence}%)`, className: 'text-amber' };
  return { label: `Low (${confidence}%)`, className: 'text-forest' };
}

interface ReviewCard {
  axis: string;
  reviewerRole: string;
  recommendation: string;
  modelLabel: string;
  createdAt: string;
}

function buildReviewCards(reviews: ProposalReview[]): ReviewCard[] {
  const reviewByAxis = new Map(reviews.map((review) => [review.primary_axis, review]));
  const axisOrder = ['feasibility', 'novelty', 'strategic_fit'];

  return axisOrder
    .map((axis) => {
      const review = reviewByAxis.get(axis);
      if (!review) return null;

      return {
        axis,
        reviewerRole: review.reviewer_role,
        recommendation: review.recommendation,
        modelLabel: `${review.model_provider || 'model'} · ${review.model_name}`,
        createdAt: review.created_at,
      };
    })
    .filter((item): item is ReviewCard => Boolean(item));
}

export function ProposalReviewPage() {
  const { proposalId } = useParams({ from: '/proposals/$proposalId' });
  const queryClient = useQueryClient();
  const [actionError, setActionError] = useState<string | null>(null);
  useLiveSubscription({
    topics: ['proposals', 'council', 'manifests', 'audit'],
    refs: [{ kind: 'proposal', id: proposalId }],
    queryKeys: [
      ['proposals'],
      ['proposals', 'detail', proposalId],
      ['proposal-reviews'],
      ['council-escalations'],
      ['proposal-manifest'],
      ['manifests'],
      ['audit'],
    ],
    throttleMs: 15_000,
    fallbackIntervalMs: 15_000,
  });

  const { data, isLoading, isError } = useQuery({
    queryKey: ['proposals', 'detail', proposalId],
    queryFn: async () => {
      return fetchApiParsed(
        `/api/v1/proposals/${proposalId}`,
        undefined,
        ProposalDetailEnvelopeSchema,
      );
    },
  });

  const { data: reviewsData } = useQuery({
    queryKey: ['proposal-reviews', proposalId],
    queryFn: () => fetchApi<{ items: ProposalReview[] }>('/api/v1/proposal-reviews', { proposal_id: proposalId, limit: 12 }),
    enabled: !!proposalId,
  });

  const { data: escalationsData } = useQuery({
    queryKey: ['council-escalations', proposalId],
    queryFn: () => fetchApi<{ items: CouncilEscalation[] }>('/api/v1/council/escalations', { proposal_id: proposalId }),
    enabled: !!proposalId,
  });

  const detail = data?.proposal as ProposalDetail | undefined;
  const escalation = (escalationsData?.items ?? []).find((item) => item.proposal_id === proposalId);
  const activeEscalation = escalation?.status === 'resolved' ? undefined : escalation;

  const governanceMutation = useMutation({
    mutationFn: async (decision: 'approve' | 'reject' | 'revise') => {
      if (decision === 'approve') {
        return postApi(`/api/v1/admin/proposals/${proposalId}/approve`);
      }
      if (!activeEscalation) {
        throw new Error('No active council escalation is available for this decision.');
      }
      return postApi(`/api/v1/admin/council/escalations/${activeEscalation.id}/resolve`, {
        decision,
        resolved_by: 'human',
      });
    },
    onMutate: () => {
      setActionError(null);
    },
    onSuccess: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['proposals'] }),
        queryClient.invalidateQueries({ queryKey: ['proposals', 'detail', proposalId] }),
        queryClient.invalidateQueries({ queryKey: ['proposal-reviews', proposalId] }),
        queryClient.invalidateQueries({ queryKey: ['council-escalations', proposalId] }),
        queryClient.invalidateQueries({ queryKey: ['audit'] }),
      ]);
    },
    onError: (error) => {
      setActionError(formatApiError(error, 'Governance action failed'));
    },
  });

  const { data: manifestData } = useQuery({
    queryKey: ['proposal-manifest', detail?.current_manifest_id],
    queryFn: () => fetchApi<{ manifest: ManifestRecord }>(`/api/v1/manifests/${detail?.current_manifest_id}`),
    enabled: Boolean(detail?.current_manifest_id),
  });

  if (isLoading) {
    return (
      <div className="py-24 text-center">
        <p className="font-body text-sm text-text-muted">Loading proposal...</p>
      </div>
    );
  }

  if (isError || !detail) {
    return (
      <div className="py-24 text-center">
        <p className="font-body text-sm text-coral">Failed to load proposal</p>
        <Link
          to="/entities"
          search={{ tab: 'proposals' }}
          className="mt-2 inline-block font-body text-xs text-text-secondary underline"
        >
          Back to proposals
        </Link>
      </div>
    );
  }

  const proposal = detail.proposal;
  const reviews = Array.from(
    new Map(
      (reviewsData?.items ?? [])
        .filter((review) => review.proposal_id === proposalId)
        .sort((a, b) => b.created_at.localeCompare(a.created_at))
        .map((review) => [review.primary_axis, review]),
    ).values(),
  );

  const computeEstimate = asRecord(proposal.compute_estimate);
  const riskAssessment = asRecord(proposal.risk_assessment);
  const riskConfidence = readNumber(riskAssessment, 'confidence');
  const risk = riskTone(riskConfidence);
  const computeSummary = [readString(computeEstimate, 'tier'), readString(computeEstimate, 'expected_runtime')]
    .filter(Boolean)
    .join(' · ');

  const manifestPayload = asRecord(manifestData?.manifest.payload as unknown);
  const manifestRecords = asRecord(manifestPayload?.records);
  const threadRecord = asRecord(manifestRecords?.thread);
  const sourceRecord = asRecord(manifestRecords?.source_research_item);
  const hasHydratedSource = Boolean(sourceRecord?.has_full_text) || Boolean(sourceRecord?.has_pdf_artifact);
  const sourceLabel = formatSourceLabel(sourceRecord, truncateId(proposal.source_research_item_id ?? ''));
  const threadLabel = compactSlug(readString(threadRecord, 'slug') ?? proposal.thread_id);
  const reviewCards = buildReviewCards(reviews);

  const approveCount = reviews.filter((review) => review.recommendation === 'approve').length;
  const reviseCount = reviews.filter((review) => review.recommendation === 'revise').length;
  const rejectCount = reviews.filter((review) => review.recommendation === 'reject').length;
  const escalationTags = Array.from(
    new Set(
      [
        ...(escalation?.reasons ?? []),
        escalation?.status === 'blocked_configuration' ? 'blocked_config' : '',
        riskConfidence != null && riskConfidence >= 70 ? 'high_risk' : '',
        !hasHydratedSource ? 'missing_artifact' : '',
      ].filter(Boolean),
    ),
  );
  const terminalStatus = ['approved', 'rejected', 'scheduled', 'superseded', 'cancelled'].includes(proposal.status);
  const actionPending = governanceMutation.isPending;
  const canApprove = !terminalStatus && !actionPending;
  const canResolveEscalation = Boolean(activeEscalation) && !terminalStatus && !actionPending;

  return (
    <div className="pb-12">
      <div className="mb-8">
        <div className="mb-4 flex items-center gap-3">
          <span
            className={`rounded-full px-4 py-1.5 font-body text-xs font-medium ${
              STATUS_BG[proposal.status] ?? 'bg-white/50 text-text-secondary'
            }`}
          >
            {toTitleCase(proposal.status)}
          </span>
          <span className="font-data text-xs text-text-muted">PRO-{truncateId(proposal.id)}</span>
        </div>

        <h1 className="mb-3 max-w-[980px] font-editorial text-[42px] font-light leading-tight text-text-primary">
          {compactTitle(proposal.title)}
        </h1>

        {proposal.hypothesis && (
          <p className="mb-5 max-w-[860px] font-body text-sm leading-relaxed text-text-secondary">
            Hypothesis: {proposal.hypothesis}
          </p>
        )}

        <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
          <MetaPair label="Thread" value={threadLabel} truncate />
          <MetaPair label="Source" value={sourceLabel} truncate />
          {computeSummary && <MetaPair label="Compute" value={computeSummary} />}
          <MetaPair label="Risk" value={risk.label} coral={risk.className === 'text-coral'} amber={risk.className === 'text-amber'} />
        </div>
      </div>

      {reviewCards.length > 0 && (
        <div className="glass-panel mb-6 p-6">
          <h2 className="mb-5 font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
            Reviewer Signals
          </h2>
          <div className="grid grid-cols-3 gap-4">
            {reviewCards.map((review) => (
              <div key={review.axis} className="glass-card flex min-h-[176px] flex-col p-5">
                <p className="mb-3 font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                  {toTitleCase(review.axis)}
                </p>
                <div className="mb-4 flex items-center gap-3">
                  <span
                    className={`inline-flex rounded-md px-2.5 py-1 font-body text-[11px] font-medium ${
                      REC_COLORS[review.recommendation] ?? 'bg-white/50 text-text-secondary'
                    }`}
                  >
                    {review.recommendation}
                  </span>
                </div>
                <p className="font-body text-sm leading-relaxed text-text-primary">
                  {toTitleCase(review.reviewerRole)}
                </p>
                <p className="mt-auto pt-4 font-body text-[11px] text-text-muted">
                  {review.modelLabel} · {new Date(review.createdAt).toLocaleString()}
                </p>
              </div>
            ))}
          </div>
        </div>
      )}

      {escalation && (
        <div className="glass-panel mb-6 border border-coral/25 p-6">
          <div className="mb-3 flex items-center gap-3">
            <span className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-coral">
              Escalation Required
            </span>
            <span className="font-body text-xs text-text-muted">route: {escalation.route}</span>
          </div>

          {escalationTags.length > 0 && (
            <div className="mb-4 flex flex-wrap gap-2">
              {escalationTags.map((tag) => (
                <span
                  key={tag}
                  className="inline-flex rounded-md bg-coral/10 px-2.5 py-1 font-body text-[11px] font-medium text-coral"
                >
                  {tag}
                </span>
              ))}
            </div>
          )}

          <p className="font-body text-sm leading-relaxed text-text-secondary">
            Reviewers currently split {approveCount} approve, {reviseCount} revise, and {rejectCount} reject.{' '}
            {escalation.summary}
          </p>
        </div>
      )}

      {actionError && (
        <p className="mb-3 text-right font-body text-xs text-coral" role="alert">
          {actionError}
        </p>
      )}
      <div className="flex items-center justify-end gap-3">
        <button
          className="glass-pill cursor-pointer border-coral/30 px-6 py-2 font-body text-sm font-medium text-coral transition-colors hover:bg-coral/10 disabled:cursor-not-allowed disabled:opacity-45 disabled:hover:bg-transparent"
          disabled={!canResolveEscalation}
          title={activeEscalation ? 'Reject proposal' : 'Reject requires an active council escalation'}
          onClick={() => governanceMutation.mutate('reject')}
        >
          Reject
        </button>
        <button
          className="glass-pill cursor-pointer px-6 py-2 font-body text-sm font-medium text-text-primary transition-colors hover:bg-white/70 disabled:cursor-not-allowed disabled:opacity-45 disabled:hover:bg-transparent"
          disabled={!canResolveEscalation}
          title={activeEscalation ? 'Request revision' : 'Revision requires an active council escalation'}
          onClick={() => governanceMutation.mutate('revise')}
        >
          Request Revision
        </button>
        <button
          className="rounded-full bg-forest px-6 py-2 font-body text-sm font-medium text-white transition-colors hover:bg-forest/90 disabled:cursor-not-allowed disabled:opacity-45 disabled:hover:bg-forest"
          disabled={!canApprove}
          onClick={() => governanceMutation.mutate('approve')}
        >
          {actionPending ? 'Working...' : 'Approve'}
        </button>
      </div>
    </div>
  );
}

function MetaPair({
  label,
  value,
  coral,
  amber,
  truncate,
}: {
  label: string;
  value: string;
  coral?: boolean;
  amber?: boolean;
  truncate?: boolean;
}) {
  const valueClass = coral ? 'text-coral' : amber ? 'text-amber' : 'text-text-primary';
  return (
    <div className="flex items-center gap-1.5">
      <span className="font-body text-xs text-text-muted">{label}</span>
      <span className={`font-body text-xs font-medium ${truncate ? 'max-w-[240px] truncate' : ''} ${valueClass}`}>
        {value}
      </span>
    </div>
  );
}

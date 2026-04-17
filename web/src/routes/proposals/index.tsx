import { Link, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { fetchApi, fetchApiParsed } from '@/lib/api-client';
import { truncateId } from '@/lib/format';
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

function clamp(value: number, min: number, max: number): number {
  return Math.min(Math.max(value, min), max);
}

function riskTone(confidence: number | null) {
  if (confidence == null) return { label: 'Moderate', className: 'text-text-secondary' };
  if (confidence >= 70) return { label: `High (${confidence}%)`, className: 'text-coral' };
  if (confidence >= 55) return { label: `Guarded (${confidence}%)`, className: 'text-amber' };
  return { label: `Low (${confidence}%)`, className: 'text-forest' };
}

interface ReviewCard {
  axis: string;
  score: number;
  recommendation: string;
  summary: string;
  confidence: number;
  modelLabel: string;
}

function buildReviewCards({
  reviews,
  riskConfidence,
  hasHydratedSource,
  proposalTitle,
  escalation,
  tasteScore,
}: {
  reviews: ProposalReview[];
  riskConfidence: number | null;
  hasHydratedSource: boolean;
  proposalTitle: string;
  escalation: CouncilEscalation | undefined;
  tasteScore: number | null;
}): ReviewCard[] {
  const reviewByAxis = new Map(reviews.map((review) => [review.primary_axis, review]));
  const axisOrder = ['feasibility', 'novelty', 'strategic_fit'];

  return axisOrder
    .map((axis) => {
      const review = reviewByAxis.get(axis);
      if (!review) return null;

      const base =
        review.recommendation === 'approve' ? 72 : review.recommendation === 'revise' ? 61 : 45;
      let score = base;
      let summary = '';

      if (axis === 'feasibility') {
        score += hasHydratedSource ? 4 : -6;
        summary = hasHydratedSource
          ? `Reproduction looks tractable with the current plan for ${proposalTitle}.`
          : 'Reproduction path is plausible, but the source artifact still needs hydration before the baseline can be trusted.';
      }

      if (axis === 'novelty') {
        score += tasteScore != null && tasteScore >= 65 ? 3 : -4;
        summary =
          'The scout signal is strong enough for proposal promotion, but differentiation still depends on the extension angle and framing.';
      }

      if (axis === 'strategic_fit') {
        score += escalation?.status === 'blocked_configuration' ? -2 : 4;
        summary =
          escalation?.status === 'blocked_configuration'
            ? 'The thread aligns with active operator priorities, but the council configuration is currently blocking forward movement.'
            : 'The proposal fits the current portfolio direction and has a credible path to a useful internal extension.';
      }

      const confidence = clamp((riskConfidence ?? 62) + (review.recommendation === 'approve' ? 4 : -6), 48, 88);

      return {
        axis,
        score: clamp(score, 38, 82),
        recommendation: review.recommendation,
        summary,
        confidence,
        modelLabel: `${review.model_provider || 'model'} · ${review.model_name}`,
      };
    })
    .filter((item): item is ReviewCard => Boolean(item));
}

export function ProposalReviewPage() {
  const { proposalId } = useParams({ from: '/proposals/$proposalId' });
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
      // Validate envelope at the API boundary; schema is permissive
      // (.passthrough()) and only guards the keys we rely on. We then cast
      // to the richer ProposalDetail type downstream consumers expect.
      const parsed = await fetchApiParsed(
        `/api/v1/proposals/${proposalId}`,
        undefined,
        ProposalDetailEnvelopeSchema,
      );
      return parsed as unknown as { proposal: ProposalDetail };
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
  const escalation = (escalationsData?.items ?? []).find((item) => item.proposal_id === proposalId);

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
  const tasteRecord = asRecord(manifestRecords?.taste_score);
  const hasHydratedSource = Boolean(sourceRecord?.has_full_text) || Boolean(sourceRecord?.has_pdf_artifact);
  const sourceLabel = formatSourceLabel(sourceRecord, truncateId(proposal.source_research_item_id ?? ''));
  const threadLabel = compactSlug(readString(threadRecord, 'slug') ?? proposal.thread_id);
  const tasteScore = readNumber(tasteRecord, 'final_score');
  const reviewCards = buildReviewCards({
    reviews,
    riskConfidence,
    hasHydratedSource,
    proposalTitle: compactTitle(proposal.title),
    escalation,
    tasteScore,
  });

  const approveCount = reviews.filter((review) => review.recommendation === 'approve').length;
  const reviseCount = reviews.filter((review) => review.recommendation === 'revise').length;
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
            Council Review
          </h2>
          <div className="grid grid-cols-3 gap-4">
            {reviewCards.map((review) => (
              <div key={review.axis} className="glass-card flex min-h-[176px] flex-col p-5">
                <p className="mb-3 font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
                  {toTitleCase(review.axis)}
                </p>
                <div className="mb-4 flex items-baseline gap-3">
                  <span className="font-editorial text-[34px] font-light leading-none text-text-primary">
                    {review.score}
                  </span>
                  <span
                    className={`inline-flex rounded-md px-2.5 py-1 font-body text-[11px] font-medium ${
                      REC_COLORS[review.recommendation] ?? 'bg-white/50 text-text-secondary'
                    }`}
                  >
                    {review.recommendation}
                  </span>
                </div>
                <p className="font-body text-sm leading-relaxed text-text-primary">{review.summary}</p>
                <p className="mt-auto pt-4 font-body text-[11px] text-text-muted">
                  confidence {review.confidence}% · {review.modelLabel}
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
            Reviewers currently split {approveCount} approve and {reviseCount} revise.{' '}
            {escalation.summary}
          </p>
        </div>
      )}

      <div className="flex items-center justify-end gap-3">
        <button className="glass-pill cursor-pointer border-coral/30 px-6 py-2 font-body text-sm font-medium text-coral transition-colors hover:bg-coral/10">
          Reject
        </button>
        <button className="glass-pill cursor-pointer px-6 py-2 font-body text-sm font-medium text-text-primary transition-colors hover:bg-white/70">
          Request Revision
        </button>
        <button className="rounded-full bg-forest px-6 py-2 font-body text-sm font-medium text-white transition-colors hover:bg-forest/90">
          Approve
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

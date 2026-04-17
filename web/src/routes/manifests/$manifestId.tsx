import { Link, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { fetchApiParsed } from '@/lib/api-client';
import { LiveBadge } from '@/components/ui/live-badge';
import { formatRelativeTime } from '@/lib/format';
import { useLiveSubscription } from '@/lib/live-updates';
import { ManifestDetailSchema } from '@/lib/schemas/manifests';
import type { ManifestRecord } from '@/types/manifest';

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

function readStringArray(record: Record<string, unknown> | null, key: string): string[] {
  const value = record?.[key];
  if (!Array.isArray(value)) return [];
  return value.filter((item): item is string => typeof item === 'string');
}

function readRecordArray(record: Record<string, unknown> | null, key: string): Record<string, unknown>[] {
  const value = record?.[key];
  if (!Array.isArray(value)) return [];
  return value
    .map((item) => asRecord(item))
    .filter((item): item is Record<string, unknown> => !!item);
}

function compactTitle(value: string | null | undefined): string {
  if (!value) return 'Untitled';
  return value
    .replace(/^Thread:\s*/i, '')
    .replace(/^Reproduce and extend:\s*/i, '')
    .trim();
}

function titleCaseScope(scope: string): string {
  return scope.charAt(0).toUpperCase() + scope.slice(1);
}

function uniqueLines(lines: string[]): string[] {
  return Array.from(new Set(lines.map((line) => line.trim()).filter(Boolean)));
}

interface DerivedAction {
  text: string;
  tag: string;
}

function deriveManifestView(manifest: ManifestRecord) {
  const payload = asRecord(manifest.payload as unknown);
  const records = asRecord(payload?.records);
  const proposal = asRecord(records?.proposal);
  const thread = asRecord(records?.thread);
  const sourceItem = asRecord(records?.source_research_item);
  const tasteScore = asRecord(records?.taste_score);
  const proposalRisk = asRecord(proposal?.risk_assessment);
  const computeEstimate = asRecord(proposal?.compute_estimate);
  const statusSnapshot = asRecord(payload?.status_snapshot);
  const scopeRef = asRecord(payload?.scope_ref);

  const proposalSummary = readString(proposal, 'summary');
  const proposalTitle = readString(proposal, 'title');
  const proposalStatus = readString(proposal, 'status');
  const proposalHypothesis = readString(proposal, 'hypothesis');
  const threadGoal = readString(thread, 'goal');
  const threadTitle = compactTitle(readString(thread, 'title') ?? readString(thread, 'slug'));
  const sourceSummary = readString(sourceItem, 'summary');
  const sourceTitle = readString(sourceItem, 'title');
  const escalation = readRecordArray(records, 'council_escalations')[0] ?? null;
  const escalationSummary = readString(escalation, 'summary');
  const discoveryEntry = readRecordArray(records, 'recent_discoveries')[0] ?? null;
  const discoveryTitle = readString(discoveryEntry, 'title');
  const discoveryBody = readString(discoveryEntry, 'body');
  const reviews = readRecordArray(records, 'proposal_reviews');
  const scoutFindings = readRecordArray(records, 'scout_findings');
  const firstScout = scoutFindings[0] ?? null;

  const reviewCount = readNumber(statusSnapshot, 'review_count') ?? reviews.length;
  const approveCount = reviews.filter((review) => readString(review, 'recommendation') === 'approve').length;
  const reviseCount = reviews.filter((review) => readString(review, 'recommendation') === 'revise').length;
  const hasFullText = Boolean(statusSnapshot?.has_full_text);
  const hasPdfArtifact = Boolean(statusSnapshot?.has_pdf_artifact);
  const tasteValue = readNumber(tasteScore, 'final_score');
  const tasteConfidence = readNumber(tasteScore, 'confidence');
  const computeTier = readString(computeEstimate, 'tier');
  const expectedRuntime = readString(computeEstimate, 'expected_runtime');

  const heroTitle =
    sourceTitle && proposalSummary
      ? `Investigate "${sourceTitle}" as a proposal-worthy thread and recover the primary claim for one credible in-house extension.`
      : proposalSummary ??
        proposalHypothesis ??
        threadGoal ??
        sourceSummary ??
        manifest.summary;

  const narrativeParts = [
    proposalSummary,
    threadGoal ? `The active thread goal is to ${threadGoal.replace(/\.$/, '')}.` : null,
    reviewCount > 0
      ? `${reviewCount} reviewer${reviewCount === 1 ? '' : 's'} have weighed in, with ${approveCount} approve and ${reviseCount} revise recommendations.`
      : null,
    escalationSummary ? `Current blocking issue: ${escalationSummary}.` : null,
    !hasFullText || !hasPdfArtifact
      ? 'The source artifact is still not fully hydrated, so some implementation details remain implicit.'
      : null,
  ];

  const summaryPanel = uniqueLines(narrativeParts.filter((line): line is string => Boolean(line))).join(' ');

  const keyFacts = uniqueLines([
    proposalTitle ? `Proposal: ${proposalTitle}` : '',
    threadTitle ? `Thread: ${threadTitle}` : '',
    sourceTitle ? `Source: ${sourceTitle}` : '',
    proposalStatus ? `Proposal status: ${proposalStatus.replace(/_/g, ' ')}` : '',
    tasteValue != null && tasteConfidence != null
      ? `Taste score ${tasteValue.toFixed(1)} at ${tasteConfidence.toFixed(0)} confidence`
      : '',
    computeTier && expectedRuntime ? `Compute estimate: ${computeTier} tier, ${expectedRuntime}` : '',
  ]).slice(0, 4);

  const risks = uniqueLines([
    ...readStringArray(proposalRisk, 'risks'),
    ...readStringArray(payload, 'risks'),
    escalationSummary ?? '',
  ]).slice(0, 4);

  const recentLearnings = uniqueLines([
    firstScout && tasteValue != null && tasteConfidence != null
      ? `${compactTitle(readString(firstScout, 'scout_label'))} recommends propose at ${tasteValue.toFixed(1)} / ${tasteConfidence.toFixed(0)} confidence.`
      : '',
    reviewCount > 0
      ? `Review split currently stands at ${approveCount} approve and ${reviseCount} revise.`
      : '',
    discoveryTitle && discoveryBody ? `${discoveryTitle}: ${discoveryBody}` : '',
    ...readStringArray(payload, 'recent_learnings'),
  ]).slice(0, 4);

  const openQuestions = uniqueLines([
    ...readStringArray(payload, 'open_questions'),
    !hasFullText ? 'What implementation details remain unresolved until the source PDF and full text are hydrated?' : '',
    escalationSummary ? 'How should the blocked council configuration be resolved so the proposal can move forward?' : '',
    proposalHypothesis ? `What is the smallest experiment that can directly validate: ${proposalHypothesis}` : '',
  ]).slice(0, 4);

  const nextActions: DerivedAction[] = [];
  if (escalationSummary) {
    nextActions.push({
      text: `Resolve the council blocker on ${compactTitle(proposalTitle ?? 'this proposal')}.`,
      tag: `proposal/${(manifest.proposal_id ?? readString(scopeRef, 'proposal_id') ?? '—').slice(0, 8)}`,
    });
  }
  if (!hasFullText || !hasPdfArtifact) {
    nextActions.push({
      text: 'Hydrate the source artifact and complete paper-analysis inputs before reproduction planning.',
      tag: `source/${(readString(sourceItem, 'id') ?? '—').slice(0, 8)}`,
    });
  }
  nextActions.push({
    text:
      proposalTitle != null
        ? `Advance the next execution phase for ${compactTitle(proposalTitle)} once the blocking inputs are ready.`
        : 'Refresh this manifest after the next related workflow event.',
    tag: threadTitle ? `thread/${compactTitle(threadTitle).slice(0, 14)}` : 'manifest',
  });

  const uniqueActions = nextActions.slice(0, 3);

  return {
    heroTitle,
    summaryPanel,
    keyFacts,
    risks,
    recentLearnings,
    openQuestions,
    nextActions: uniqueActions,
    scopeLabel: titleCaseScope(manifest.scope),
  };
}

export function ManifestDetailPage() {
  const { manifestId } = useParams({ from: '/manifests/$manifestId' });
  useLiveSubscription({
    topics: ['manifests'],
    refs: [{ kind: 'manifest', id: manifestId }],
    queryKeys: [['manifests'], ['manifests', 'detail', manifestId]],
    fallbackIntervalMs: 30_000,
  });

  const { data, isLoading, isError } = useQuery({
    queryKey: ['manifests', 'detail', manifestId],
    queryFn: async () => {
      const parsed = await fetchApiParsed(`/api/v1/manifests/${manifestId}`, undefined, ManifestDetailSchema);
      return parsed as unknown as { manifest: ManifestRecord };
    },
  });

  const manifest = data?.manifest;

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
        <Link
          to="/manifests"
          className="mt-2 inline-block font-body text-xs text-text-secondary underline"
        >
          Back to manifests
        </Link>
      </div>
    );
  }

  const content = deriveManifestView(manifest);

  return (
    <div className="pb-12 space-y-10">
      <header className="space-y-5">
        <div>
          <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">
            Working Memory
          </p>
          <h1 className="mt-3 max-w-[1280px] font-editorial text-[40px] font-light leading-[1.18] text-text-primary">
            {content.heroTitle}
          </h1>
        </div>

        <div className="flex flex-wrap items-center gap-3 text-sm">
          <span className="glass-pill font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-primary">
            {content.scopeLabel}
          </span>
          <span className="font-data text-xs text-text-muted">Version {manifest.version}</span>
          <span className="font-body text-xs text-text-muted">
            Published {formatRelativeTime(manifest.created_at)}
          </span>
          <span className="glass-pill bg-forest/10 font-body text-[10px] font-medium text-forest">
            {manifest.status}
          </span>
          <LiveBadge compact />
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-3">
            {(['global', 'thread', 'proposal'] as const).map((scope) => (
              <Link
                key={scope}
                to="/manifests"
                search={{ scope }}
                className={`glass-pill font-body text-xs font-medium transition-colors ${
                  manifest.scope === scope
                    ? 'bg-white/75 text-coral'
                    : 'text-text-secondary hover:text-text-primary'
                }`}
              >
                {titleCaseScope(scope)}
              </Link>
            ))}
          </div>
          <Link
            to="/manifests"
            className="font-body text-xs text-text-secondary underline underline-offset-2 hover:text-text-primary"
          >
            Back to explorer
          </Link>
        </div>
      </header>

      <section>
        <div className="glass-panel border border-white/60 p-8">
          <p className="max-w-[860px] font-editorial text-[18px] font-light leading-[1.82] text-text-primary">
            {content.summaryPanel}
          </p>
        </div>
      </section>

      <section className="grid gap-8 lg:grid-cols-[0.95fr_1.05fr]">
        <div className="space-y-8">
          <div>
            <SectionLabel>Key Facts</SectionLabel>
            <div className="mt-4 space-y-3">
              {content.keyFacts.map((fact, index) => (
                <div key={fact} className="flex items-start gap-3">
                  <span className="inline-flex h-5 w-5 items-center justify-center rounded-full bg-white/50 font-data text-[11px] text-text-muted">
                    {index + 1}
                  </span>
                  <p className="font-body text-sm leading-[1.65] text-text-primary">{fact}</p>
                </div>
              ))}
            </div>
          </div>

          <div>
            <SectionLabel>Recent Learnings</SectionLabel>
            <div className="mt-4 space-y-3">
              {content.recentLearnings.map((learning) => (
                <div key={learning} className="flex items-start gap-3">
                  <span className="font-body text-sm text-text-muted">→</span>
                  <p className="font-body text-sm leading-[1.65] text-text-primary">{learning}</p>
                </div>
              ))}
            </div>
          </div>
        </div>

        <div className="space-y-8">
          <div>
            <SectionLabel>Risks</SectionLabel>
            <div className="mt-4 space-y-3">
              {content.risks.map((risk) => (
                <div key={risk} className="glass-card border-l-[3px] border-coral px-5 py-4">
                  <p className="font-body text-sm leading-[1.65] text-text-primary">{risk}</p>
                </div>
              ))}
            </div>
          </div>

          <div>
            <SectionLabel>Open Questions</SectionLabel>
            <div className="mt-4 space-y-3">
              {content.openQuestions.map((question) => (
                <div key={question} className="flex items-start gap-3">
                  <span className="font-editorial text-sm text-coral">?</span>
                  <p className="font-body text-sm italic leading-[1.7] text-text-primary">{question}</p>
                </div>
              ))}
            </div>
          </div>
        </div>
      </section>

      <section>
        <SectionLabel>Next Actions</SectionLabel>
        <div className="mt-4 grid gap-4 lg:grid-cols-3">
          {content.nextActions.map((action) => (
            <div key={action.text} className="glass-card flex min-h-[104px] flex-col justify-between p-5">
              <p className="font-body text-sm leading-relaxed text-text-primary">{action.text}</p>
              <span className="mt-4 inline-flex rounded-full bg-white/55 px-3 py-1 font-data text-[10px] text-text-muted">
                {action.tag}
              </span>
            </div>
          ))}
        </div>
      </section>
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

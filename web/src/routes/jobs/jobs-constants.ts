import type { WorkflowKind, JobStatus } from '@/types/jobs';

interface WorkflowKindMeta {
  label: string;
  group: string;
}

export const WORKFLOW_KIND_META: Record<WorkflowKind, WorkflowKindMeta> = {
  // Discovery
  scout: { label: 'Scout', group: 'Discovery' },
  scout_source_scan: { label: 'Source Scan', group: 'Discovery' },
  scout_corroborate: { label: 'Corroborate', group: 'Discovery' },
  scout_hydrate: { label: 'Hydrate', group: 'Discovery' },
  scout_merge: { label: 'Merge', group: 'Discovery' },
  discovery_sync: { label: 'Discovery Sync', group: 'Discovery' },
  web_discovery: { label: 'Web Discovery', group: 'Discovery' },
  // Planning
  architect: { label: 'Architect', group: 'Planning' },
  architect_thread_plan: { label: 'Thread Plan', group: 'Planning' },
  // Review
  review: { label: 'Review', group: 'Review' },
  // Governance
  council: { label: 'Council', group: 'Governance' },
  strategic_council: { label: 'Strategic Council', group: 'Governance' },
  // Execution
  engineer_dispatch: { label: 'Dispatch', group: 'Execution' },
  engineer_sync: { label: 'Sync', group: 'Execution' },
  chronicler: { label: 'Chronicler', group: 'Execution' },
  // Manifest
  manifest_refresh: { label: 'Manifest Refresh', group: 'Manifest' },
  // Taste
  taste_backtest: { label: 'Backtest', group: 'Taste' },
  taste_compare: { label: 'Compare', group: 'Taste' },
  taste_convergence: { label: 'Convergence', group: 'Taste' },
  taste_internal_consistency: { label: 'Consistency', group: 'Taste' },
  taste_outcome_backfill: { label: 'Outcome Backfill', group: 'Taste' },
  taste_rollup_refresh: { label: 'Rollup Refresh', group: 'Taste' },
};

export function getWorkflowLabel(kind: WorkflowKind): string {
  return WORKFLOW_KIND_META[kind]?.label ?? kind;
}

export function getWorkflowGroup(kind: WorkflowKind): string {
  return WORKFLOW_KIND_META[kind]?.group ?? 'Other';
}

export const STATUS_OPTIONS: { value: string; label: string }[] = [
  { value: '', label: 'All' },
  { value: 'queued', label: 'Queued' },
  { value: 'running', label: 'Running' },
  { value: 'succeeded', label: 'Succeeded' },
  { value: 'failed', label: 'Failed' },
  { value: 'cancelled', label: 'Cancelled' },
];

export const WORKFLOW_KIND_OPTIONS: { value: string; label: string }[] = [
  { value: '', label: 'All Kinds' },
  ...Object.entries(WORKFLOW_KIND_META).map(([value, meta]) => ({
    value,
    label: `${meta.group} / ${meta.label}`,
  })),
];

export const TARGET_KIND_OPTIONS: { value: string; label: string }[] = [
  { value: '', label: 'All Targets' },
  { value: 'system', label: 'System' },
  { value: 'thread', label: 'Thread' },
  { value: 'proposal', label: 'Proposal' },
  { value: 'experiment', label: 'Experiment' },
  { value: 'discovery_task', label: 'Discovery Task' },
];

export const STATUS_COLOR: Record<JobStatus, string> = {
  succeeded: 'text-forest',
  running: 'text-amber',
  queued: 'text-amber',
  failed: 'text-coral',
  cancelled: 'text-text-muted',
};

export const STATUS_BG: Record<JobStatus, string> = {
  succeeded: 'bg-forest/10 text-forest',
  running: 'bg-amber/10 text-amber',
  queued: 'bg-amber/10 text-amber',
  failed: 'bg-coral/10 text-coral',
  cancelled: 'bg-text-muted/10 text-text-muted',
};

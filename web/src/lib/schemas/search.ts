import { z } from 'zod';

// Router search-param schemas. Each route's validateSearch uses one of these
// to coerce/drop invalid values at the URL boundary instead of passing
// unsanitized strings down the component tree.
//
// Convention: every value is optional. Empty strings become `undefined`
// (treated as "no filter"); unknown keys are dropped via `.strict()` on the
// outer envelope — do NOT add `.passthrough()` here, we want URL hygiene.

// Common enums. Keep in sync with server-side allowlists.
const WorkflowKindValues = [
  'scout',
  'architect',
  'review',
  'council',
  'engineer',
  'discovery',
] as const;

const JobStatusValues = [
  'queued',
  'running',
  'succeeded',
  'failed',
  'cancelled',
] as const;

const SourceValues = ['arxiv', 'github', 'huggingface'] as const;

const ActorKindValues = ['human', 'workflow', 'system', 'provider'] as const;

const ArtifactKindValues = [
  'checkpoint',
  'eval_log',
  'figure',
  'report_md',
  'report_json',
  'manifest',
  'source_pdf',
  'workspace_manifest',
  'run_summary',
  'metrics_json',
  'stdout_log',
  'stderr_log',
  'patch_bundle',
] as const;

const ArtifactOwnerKindValues = [
  'experiment_run',
  'proposal',
  'report',
  'manifest',
  'research_item',
] as const;

const ManifestScopeValues = ['all', 'global', 'thread', 'proposal'] as const;

const EntitiesTabValues = ['threads', 'proposals', 'experiments', 'reports'] as const;

// `optionalString` drops empty strings so `?status=` and `?status` both mean
// "no filter" without leaking an empty-string value into the component.
const optionalString = z
  .string()
  .transform((value) => value.trim())
  .optional()
  .transform((value) => (value === '' ? undefined : value));

function optionalEnum<T extends readonly [string, ...string[]]>(values: T) {
  return z
    .string()
    .optional()
    .transform((value) => {
      if (value == null || value === '') return undefined;
      return (values as readonly string[]).includes(value) ? (value as T[number]) : undefined;
    });
}

export const JobsSearchSchema = z.object({
  status: optionalEnum(JobStatusValues),
  workflow_kind: optionalEnum(WorkflowKindValues),
  target_kind: optionalString,
});

export const ArtifactsSearchSchema = z.object({
  artifact_kind: optionalEnum(ArtifactKindValues),
  owner_kind: optionalEnum(ArtifactOwnerKindValues),
});

export const AuditSearchSchema = z.object({
  actor_kind: optionalEnum(ActorKindValues),
  event_type: optionalString,
});

export const ResearchSearchSchema = z.object({
  source: optionalEnum(SourceValues),
  status: optionalString,
});

export const ExperimentsSearchSchema = z.object({
  status: optionalEnum(JobStatusValues),
});

export const MemorySearchParamsSchema = z.object({
  q: optionalString,
});

export const LLMSearchSchema = z.object({
  prompt_role: optionalString,
  model_provider: optionalString,
  status: optionalEnum(['succeeded', 'failed'] as const),
});

export const ManifestsSearchSchema = z.object({
  scope: optionalEnum(ManifestScopeValues),
});

export const EntitiesSearchSchema = z.object({
  tab: optionalEnum(EntitiesTabValues),
});

// Helper: parse and coerce. z.parse throws on invalid shape; since every
// field is optional + transformed, parse cannot throw for well-formed URL
// query strings, but we still catch to be defensive.
export function parseSearch<S extends z.ZodTypeAny>(
  schema: S,
  raw: Record<string, unknown>,
): z.infer<S> {
  const result = schema.safeParse(raw);
  if (!result.success) {
    // Invalid search params fall back to an empty object; routes default
    // individual fields to undefined. This is preferred over throwing on
    // the URL boundary — operators copy-paste URLs.
    return schema.parse({});
  }
  return result.data;
}

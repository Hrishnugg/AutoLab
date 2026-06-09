import { z } from 'zod';

const ProposalRecordSchema = z.object({
  id: z.string(),
  thread_id: z.string(),
  source_research_item_id: z.string().nullable().optional(),
  title: z.string(),
  summary: z.string(),
  hypothesis: z.string(),
  status: z.string(),
  revision_number: z.number(),
  revision_reason: z.string(),
  execution_plan: z.record(z.string(), z.unknown()).optional(),
  evaluation_plan: z.record(z.string(), z.unknown()).optional(),
  compute_estimate: z.record(z.string(), z.unknown()).optional(),
  risk_assessment: z.record(z.string(), z.unknown()).optional(),
  created_at: z.string(),
  updated_at: z.string(),
}).passthrough();

const ExperimentRefSchema = z.object({
  id: z.string().optional(),
  ID: z.string().optional(),
  name: z.string().optional(),
  Name: z.string().optional(),
  status: z.string().optional(),
  Status: z.string().optional(),
}).passthrough().transform((value) => ({
  ...value,
  id: value.id ?? value.ID ?? '',
  name: value.name ?? value.Name ?? '',
  status: value.status ?? value.Status ?? '',
}));

const LatestReportSchema = z.object({
  id: z.string(),
  title: z.string(),
  summary: z.string(),
}).passthrough();

export const ProposalDetailSchema = z.object({
  proposal: ProposalRecordSchema,
  current_manifest_id: z.string().nullable().optional(),
  experiments: z.array(ExperimentRefSchema),
  latest_report: LatestReportSchema.nullable().optional(),
}).passthrough();

export const ProposalDetailEnvelopeSchema = z.object({
  proposal: ProposalDetailSchema,
});

export const ProposalReviewSchema = z.object({
  id: z.string(),
  proposal_id: z.string(),
  reviewer_role: z.string(),
  model_provider: z.string(),
  model_name: z.string(),
  primary_axis: z.string(),
  recommendation: z.string(),
  created_at: z.string(),
}).passthrough();

export const CouncilEscalationSchema = z.object({
  id: z.string(),
  proposal_id: z.string(),
  route: z.string(),
  status: z.string(),
  reasons: z.array(z.string()).optional(),
  summary: z.string(),
  current_round: z.number(),
  final_recommendation: z.string(),
  resolved_by: z.string(),
  created_at: z.string(),
  updated_at: z.string(),
}).passthrough();

export type ProposalDetail = z.infer<typeof ProposalDetailSchema>;
export type ProposalDetailEnvelope = z.infer<typeof ProposalDetailEnvelopeSchema>;
export type ProposalReview = z.infer<typeof ProposalReviewSchema>;
export type CouncilEscalation = z.infer<typeof CouncilEscalationSchema>;

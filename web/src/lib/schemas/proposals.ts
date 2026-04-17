import { z } from 'zod';

// The proposal detail endpoint wraps everything under two `proposal` levels:
// the outer envelope key and the inner record. Keep the schema permissive
// (.passthrough()) so extra fields from the server round-trip; only guard
// the handful of keys the page actually reads.

const ProposalRecordSchema = z.object({
  id: z.string(),
  thread_id: z.string(),
  source_research_item_id: z.string().nullable().optional(),
  title: z.string(),
  summary: z.string().optional(),
  hypothesis: z.string().optional(),
  status: z.string(),
  revision_number: z.number(),
  revision_reason: z.string().optional(),
  execution_plan: z.record(z.string(), z.unknown()).optional(),
  evaluation_plan: z.record(z.string(), z.unknown()).optional(),
  compute_estimate: z.record(z.string(), z.unknown()).optional(),
  risk_assessment: z.record(z.string(), z.unknown()).optional(),
  created_at: z.string(),
  updated_at: z.string(),
}).passthrough();

export const ProposalDetailSchema = z.object({
  proposal: ProposalRecordSchema,
  current_manifest_id: z.string().nullable().optional(),
  experiments: z.array(z.record(z.string(), z.unknown())).optional(),
  latest_report: z.record(z.string(), z.unknown()).nullable().optional(),
}).passthrough();

export const ProposalDetailEnvelopeSchema = z.object({
  proposal: ProposalDetailSchema,
});

export type ProposalDetailParsed = z.infer<typeof ProposalDetailSchema>;

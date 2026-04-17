import { z } from 'zod';

const SourceItemSchema = z.object({
  source: z.string().optional(),
  title: z.string().optional(),
  id: z.string().optional(),
}).passthrough();

const HypothesisSchema = z.object({
  statement: z.string().optional(),
  baseline_claim: z.string().optional(),
  extension_claim: z.string().optional(),
}).passthrough();

const RiskSchema = z.object({
  confidence: z.number().optional(),
  summary: z.string().optional(),
  mitigations: z.array(z.string()).optional(),
}).passthrough();

export const ProposalDetailSchema = z.object({
  id: z.string(),
  title: z.string(),
  status: z.string(),
  thread_id: z.string().nullable().optional(),
  current_manifest_id: z.string().nullable().optional(),
  created_at: z.string(),
  updated_at: z.string().optional(),
  payload: z.object({
    hypothesis: HypothesisSchema.optional(),
    risk: RiskSchema.optional(),
    source_item: SourceItemSchema.optional(),
    taste_score: z.number().optional(),
  }).passthrough().optional(),
}).passthrough();

export const ProposalDetailEnvelopeSchema = z.object({
  proposal: ProposalDetailSchema,
});

export type ProposalDetailParsed = z.infer<typeof ProposalDetailSchema>;

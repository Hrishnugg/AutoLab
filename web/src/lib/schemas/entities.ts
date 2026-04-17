import { z } from 'zod';

export const ThreadListItemSchema = z.object({
  id: z.string(),
  slug: z.string(),
  title: z.string(),
  status: z.string(),
  current_manifest_id: z.string().nullable().optional(),
  priority: z.number(),
  allocation: z.object({
    portfolio_tier: z.string(),
    queue_priority: z.number(),
    dispatch_policy: z.string(),
    target_budget_cents: z.number(),
    max_parallel_experiments: z.number(),
  }),
  updated_at: z.string(),
});

export const ProposalListItemSchema = z.object({
  id: z.string(),
  thread_id: z.string(),
  source_research_item_id: z.string(),
  title: z.string(),
  status: z.string(),
  approved_by: z.string(),
  current_manifest_id: z.string().nullable().optional(),
  review_count: z.number(),
  created_at: z.string(),
  updated_at: z.string(),
});

export const ReportListItemSchema = z.object({
  id: z.string(),
  thread_id: z.string(),
  proposal_id: z.string().nullable().optional(),
  experiment_id: z.string().nullable().optional(),
  title: z.string(),
  summary: z.string(),
  status: z.string(),
  created_at: z.string(),
});

export type ThreadListItem = z.infer<typeof ThreadListItemSchema>;
export type ProposalListItem = z.infer<typeof ProposalListItemSchema>;
export type ReportListItem = z.infer<typeof ReportListItemSchema>;

import { z } from 'zod';

const AllocationSchema = z.object({
  portfolio_tier: z.string(),
  queue_priority: z.number(),
  dispatch_policy: z.string(),
  target_budget_cents: z.number(),
}).passthrough();

const ThreadSchema = z.object({
  id: z.string(),
  slug: z.string(),
  title: z.string(),
  goal: z.string(),
  status: z.string(),
  domain: z.string(),
  priority: z.number(),
  current_manifest_id: z.string().nullable().optional(),
  metadata: z.record(z.string(), z.unknown()).optional(),
}).passthrough();

export const ThreadDetailSchema = z.object({
  thread: z.object({
    thread: ThreadSchema,
    allocation: AllocationSchema.nullable().optional(),
    latest_proposal: z.object({
      id: z.string(),
      title: z.string(),
      status: z.string(),
      revision_number: z.number(),
    }).passthrough().nullable().optional(),
    latest_experiment: z.record(z.string(), z.unknown()).nullable().optional(),
    latest_report: z.object({
      id: z.string(),
      title: z.string(),
      summary: z.string(),
      status: z.string(),
      created_at: z.string(),
    }).passthrough().nullable().optional(),
    active_program: z.record(z.string(), z.unknown()).nullable().optional(),
    backlog_status_counts: z.record(z.string(), z.number()).optional(),
    program_revision_count: z.number().optional(),
    active_revision_request_count: z.number().optional(),
  }).passthrough(),
});

export type ThreadDetailParsed = z.infer<typeof ThreadDetailSchema>;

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
    latest_experiment: z.object({
      id: z.string().optional(),
      name: z.string().optional(),
      status: z.string().optional(),
      cost_cents: z.number().optional(),
      experiment: z.object({
        ID: z.string().optional(),
        Name: z.string().optional(),
        Status: z.string().optional(),
      }).passthrough().optional(),
      runs: z.array(z.object({
        cost_cents: z.number().optional(),
        CostCents: z.number().optional(),
      }).passthrough()).optional(),
    }).passthrough().nullable().optional(),
    latest_report: z.object({
      id: z.string(),
      title: z.string(),
      summary: z.string(),
      status: z.string(),
      created_at: z.string(),
    }).passthrough().nullable().optional(),
    active_program: z.object({
      plan: z.object({
        summary: z.string().optional(),
        trigger_kind: z.string().optional(),
      }).passthrough().nullable().optional(),
    }).passthrough().nullable().optional(),
    backlog_status_counts: z.record(z.string(), z.number()).optional(),
    program_revision_count: z.number().optional(),
    active_revision_request_count: z.number().optional(),
  }).passthrough(),
});

export type ThreadDetailResponse = z.infer<typeof ThreadDetailSchema>;
export type ThreadRecord = ThreadDetailResponse['thread']['thread'];

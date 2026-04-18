import { z } from 'zod';

export const ManifestSourceRefSchema = z.object({
  kind: z.string(),
  title: z.string(),
  id: z.string(),
  status: z.string().optional(),
}).passthrough();

export const ManifestPayloadSchema = z.object({
  scope: z.string(),
  scope_ref: z.record(z.string(), z.string()).optional(),
  linked_entities: z.record(z.string(), z.unknown()).optional(),
  status_snapshot: z.record(z.string(), z.unknown()).optional(),
  source_refs: z.array(ManifestSourceRefSchema).optional(),
  summary: z.string(),
  key_facts: z.array(z.string()),
  risks: z.array(z.string()),
  open_questions: z.array(z.string()),
  recent_learnings: z.array(z.string()),
  next_actions: z.array(z.string()),
}).passthrough();

export const ManifestRecordSchema = z.object({
  id: z.string(),
  scope: z.string(),
  thread_id: z.string().nullable().optional(),
  proposal_id: z.string().nullable().optional(),
  version: z.number(),
  status: z.string(),
  summary: z.string(),
  storage_uri: z.string(),
  payload: ManifestPayloadSchema,
  created_at: z.string(),
}).passthrough();

export const ManifestListItemSchema = z.object({
  id: z.string(),
  scope: z.string(),
  thread_id: z.string().nullable().optional(),
  proposal_id: z.string().nullable().optional(),
  version: z.number(),
  status: z.string(),
  summary: z.string(),
  created_at: z.string(),
  thread_title: z.string().nullable().optional(),
  thread_slug: z.string().nullable().optional(),
  proposal_title: z.string().nullable().optional(),
  source_ref_count: z.number(),
  status_snapshot: z.record(z.string(), z.unknown()).nullable().optional(),
}).passthrough();

export const ManifestDetailSchema = z.object({
  manifest: ManifestRecordSchema,
});

export type ManifestSourceRef = z.infer<typeof ManifestSourceRefSchema>;
export type ManifestPayload = z.infer<typeof ManifestPayloadSchema>;
export type ManifestRecord = z.infer<typeof ManifestRecordSchema>;
export type ManifestListItem = z.infer<typeof ManifestListItemSchema>;
export type ManifestDetail = z.infer<typeof ManifestDetailSchema>;

export interface ListManifestsParams {
  limit?: number;
  cursor?: string;
  scope?: string;
  thread_id?: string;
  proposal_id?: string;
  latest_only?: boolean;
}

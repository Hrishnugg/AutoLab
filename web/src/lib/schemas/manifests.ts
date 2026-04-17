import { z } from 'zod';

const ManifestRecordSchema = z.object({
  id: z.string(),
  thread_id: z.string().nullable().optional(),
  proposal_id: z.string().nullable().optional(),
  scope: z.string(),
  version: z.number().optional(),
  status: z.string(),
  summary: z.string().optional(),
  storage_uri: z.string().optional(),
  source_refs: z.array(z.unknown()).optional(),
  payload: z.record(z.string(), z.unknown()).optional(),
  metadata: z.record(z.string(), z.unknown()).optional(),
  created_at: z.string().optional(),
}).passthrough();

export const ManifestDetailSchema = z.object({
  manifest: ManifestRecordSchema,
}).passthrough();

export type ManifestDetailParsed = z.infer<typeof ManifestDetailSchema>;

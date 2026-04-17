import { z } from 'zod';

const ArtifactRecordSchema = z.object({
  id: z.string(),
  artifact_kind: z.string(),
  owner_kind: z.string(),
  owner_id: z.string().optional(),
  storage_uri: z.string().optional(),
  content_type: z.string().optional(),
  checksum: z.string().optional(),
  size_bytes: z.number().optional(),
  metadata: z.record(z.string(), z.unknown()).optional(),
  created_at: z.string().optional(),
}).passthrough();

export const ArtifactDetailSchema = z.object({
  artifact: ArtifactRecordSchema,
}).passthrough();

export type ArtifactDetailParsed = z.infer<typeof ArtifactDetailSchema>;

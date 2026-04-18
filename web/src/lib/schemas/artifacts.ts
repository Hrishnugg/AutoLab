import { z } from 'zod';

export const ArtifactRecordSchema = z.object({
  id: z.string(),
  owner_kind: z.string(),
  owner_id: z.string(),
  artifact_kind: z.string(),
  content_type: z.string(),
  checksum: z.string(),
  size_bytes: z.number(),
  metadata: z.record(z.string(), z.unknown()).optional(),
  created_at: z.string(),
}).passthrough();

export const ArtifactDetailSchema = z.object({
  artifact: ArtifactRecordSchema,
});

export type ArtifactRecord = z.infer<typeof ArtifactRecordSchema>;
export type ArtifactDetail = z.infer<typeof ArtifactDetailSchema>;

export interface ListArtifactsParams {
  limit?: number;
  cursor?: string;
  owner_kind?: string;
  owner_id?: string;
  artifact_kind?: string;
}

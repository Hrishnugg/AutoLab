export interface ArtifactRecord {
  id: string;
  owner_kind: string;
  owner_id: string;
  artifact_kind: string;
  content_type: string;
  checksum: string;
  size_bytes: number;
  metadata?: Record<string, unknown>;
  created_at: string;
}

export interface ListArtifactsParams {
  limit?: number;
  cursor?: string;
  owner_kind?: string;
  owner_id?: string;
  artifact_kind?: string;
}

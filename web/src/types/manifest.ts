export interface ManifestPayload {
  scope: string;
  scope_ref?: Record<string, string>;
  linked_entities?: Record<string, unknown>;
  status_snapshot?: Record<string, unknown>;
  source_refs?: { kind: string; title: string; id: string; status?: string }[];
  summary: string;
  key_facts: string[];
  risks: string[];
  open_questions: string[];
  recent_learnings: string[];
  next_actions: string[];
}

export interface ManifestRecord {
  id: string;
  scope: string;
  thread_id?: string | null;
  proposal_id?: string | null;
  version: number;
  status: string;
  summary: string;
  storage_uri: string;
  payload: ManifestPayload;
  created_at: string;
}

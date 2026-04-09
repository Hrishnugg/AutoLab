export interface AuditEvent {
  id: string;
  actor_kind: string;
  actor_ref: string;
  event_type: string;
  target_kind: string;
  target_id?: string | null;
  payload?: Record<string, unknown>;
  created_at: string;
}

export interface ListAuditEventsParams {
  limit?: number;
  cursor?: string;
  actor_kind?: string;
  event_type?: string;
  target_kind?: string;
  target_id?: string;
}

import { z } from 'zod';

export const AuditEventSchema = z.object({
  id: z.string(),
  actor_kind: z.string(),
  actor_ref: z.string(),
  event_type: z.string(),
  target_kind: z.string(),
  target_id: z.string().nullable().optional(),
  payload: z.record(z.string(), z.unknown()).optional(),
  created_at: z.string(),
});

export type AuditEvent = z.infer<typeof AuditEventSchema>;

export interface ListAuditEventsParams {
  limit?: number;
  cursor?: string;
  actor_kind?: string;
  event_type?: string;
  target_kind?: string;
  target_id?: string;
}

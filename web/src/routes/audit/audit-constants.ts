export const ACTOR_KIND_OPTIONS = [
  { value: '', label: 'All Actors' },
  { value: 'human', label: 'human' },
  { value: 'workflow', label: 'workflow' },
  { value: 'system', label: 'system' },
  { value: 'provider', label: 'provider' },
];

export const EVENT_TYPE_OPTIONS = [
  { value: '', label: 'All Events' },
  { value: 'approve', label: 'approve' },
  { value: 'resolve', label: 'resolve' },
  { value: 'override', label: 'override' },
  { value: 'cancel', label: 'cancel' },
  { value: 'rerun', label: 'rerun' },
  { value: 'replan', label: 'replan' },
  { value: 'status_change', label: 'status_change' },
  { value: 'policy', label: 'policy' },
];

const ACTOR_PILL_COLORS: Record<string, string> = {
  human: 'bg-forest/15 text-forest',
  workflow: 'bg-white/40 text-text-secondary',
  system: 'bg-amber/15 text-amber',
  provider: 'bg-coral/15 text-coral',
};

export function getActorPillClass(actorKind: string): string {
  return ACTOR_PILL_COLORS[actorKind] ?? 'bg-white/40 text-text-secondary';
}

import { truncate } from '@/lib/format';

export function getEventDetails(payload: Record<string, unknown> | undefined): string {
  if (!payload) return '';
  if (typeof payload.details === 'string') return payload.details;
  if (typeof payload.summary === 'string') return payload.summary;
  if (typeof payload.message === 'string') return payload.message;
  if (typeof payload.reason === 'string') return payload.reason;
  const entries = Object.entries(payload).slice(0, 3);
  return entries.map(([k, v]) => `${k}: ${truncate(renderPayloadValue(v), 120)}`).join(', ');
}

function renderPayloadValue(value: unknown): string {
  if (value === null || value === undefined) return '—';
  if (typeof value === 'string') return value;
  if (typeof value === 'number' || typeof value === 'boolean') return String(value);
  try {
    return JSON.stringify(value);
  } catch {
    return '[unserializable]';
  }
}

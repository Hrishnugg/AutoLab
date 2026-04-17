import { describe, expect, it } from 'vitest';
import { getEventDetails } from './audit-constants';

describe('getEventDetails', () => {
  it('returns empty string for undefined payload', () => {
    expect(getEventDetails(undefined)).toBe('');
  });

  it('prefers details over other keys', () => {
    expect(getEventDetails({ details: 'explicit', summary: 'other' })).toBe('explicit');
  });

  it('falls back through summary, message, reason', () => {
    expect(getEventDetails({ summary: 's' })).toBe('s');
    expect(getEventDetails({ message: 'm' })).toBe('m');
    expect(getEventDetails({ reason: 'r' })).toBe('r');
  });

  it('renders nested objects as JSON — never [object Object]', () => {
    const rendered = getEventDetails({
      effective_allocation: { tier: 'moonshot', budget: 4500 },
      actor: 'operator',
    });
    expect(rendered).not.toContain('[object Object]');
    expect(rendered).toContain('tier');
    expect(rendered).toContain('moonshot');
  });

  it('truncates long nested values to 120 chars', () => {
    const longValue = { tier: 'x'.repeat(500) };
    const rendered = getEventDetails({ allocation: longValue });
    const allocationPart = rendered.split(',')[0];
    expect(allocationPart.length).toBeLessThanOrEqual('allocation: '.length + 120);
  });

  it('handles null and undefined nested values gracefully', () => {
    const rendered = getEventDetails({ a: null, b: undefined, c: 1 });
    expect(rendered).not.toContain('[object Object]');
    expect(rendered).toContain('a: —');
    expect(rendered).toContain('b: —');
    expect(rendered).toContain('c: 1');
  });
});

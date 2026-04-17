import { describe, expect, it } from 'vitest';
import { formatApiError, formatConfidence, truncate } from './format';
import { ApiError } from './api-client';

describe('truncate', () => {
  it('leaves short strings unchanged', () => {
    expect(truncate('hello', 10)).toBe('hello');
  });

  it('truncates long strings with ellipsis', () => {
    const out = truncate('a'.repeat(50), 10);
    expect(out).toHaveLength(10);
    expect(out.endsWith('…')).toBe(true);
  });
});

describe('formatConfidence', () => {
  it('scales 0–1 fractions to percentages', () => {
    expect(formatConfidence(0.86)).toBe('86.0%');
    expect(formatConfidence(0.81)).toBe('81.0%');
    expect(formatConfidence(1)).toBe('100.0%');
  });

  it('treats values >1 as already percent', () => {
    expect(formatConfidence(85)).toBe('85.0%');
    expect(formatConfidence(72.5)).toBe('72.5%');
  });

  it('handles non-finite values', () => {
    expect(formatConfidence(NaN)).toBe('—');
    expect(formatConfidence(Infinity)).toBe('—');
  });
});

describe('formatApiError', () => {
  it('maps known codes to human text', () => {
    expect(formatApiError(new ApiError(500, 'internal_error'))).toMatch(/check the job detail/i);
    expect(formatApiError(new ApiError(501, 'not_implemented'))).toMatch(/isn't wired up/i);
    expect(formatApiError(new ApiError(400, 'contract_violation'))).toMatch(/unexpected response shape/i);
  });

  it('uses server message for unknown codes', () => {
    const err = new ApiError(400, 'custom_code', 'budget exceeded');
    expect(formatApiError(err)).toBe('budget exceeded');
  });

  it('falls back when only a string message is available', () => {
    expect(formatApiError(new Error('boom'))).toBe('boom');
  });

  it('uses fallback for nullish input', () => {
    expect(formatApiError(null, 'default')).toBe('default');
    expect(formatApiError(undefined, 'default')).toBe('default');
  });
});

import { describe, expect, it } from 'vitest';
import { formatCount, formatNumber, formatPct } from './format';

describe('format', () => {
  it('formatNumber', () => {
    expect(formatNumber(86.666)).toBe('۸۶٫۶۷');
    expect(formatNumber(50)).toBe('۵۰');
    expect(formatNumber(0)).toBe('۰');
    expect(formatNumber(-33.333)).toBe('−۳۳٫۳۳');
    expect(formatNumber(1234.5)).toBe('۱٬۲۳۴٫۵');
    expect(formatNumber(12.1)).toBe('۱۲٫۱');
    expect(formatNumber(0.005)).toBe('۰٫۰۱');
  });

  it('formatPct', () => {
    expect(formatPct(null)).toBe('—');
    expect(formatPct(0)).toBe('۰٪');
    expect(formatPct(100)).toBe('۱۰۰٪');
    expect(formatPct(-20)).toBe('−۲۰٪');
  });

  it('formatCount', () => {
    expect(formatCount(1200)).toBe('۱٬۲۰۰');
  });
});

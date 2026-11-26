import { describe, expect, it } from 'vitest';
import { formatCount, formatDuration, formatMinutes, formatNumber, formatPct } from './format';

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

  it('formatMinutes', () => {
    expect(formatMinutes(null)).toBe('ثبت نشده');
    expect(formatMinutes(0)).toBe('۰ دقیقه');
    expect(formatMinutes(45)).toBe('۴۵ دقیقه');
    expect(formatMinutes(60)).toBe('۱ ساعت');
    expect(formatMinutes(90)).toBe('۱ ساعت و ۳۰ دقیقه');
    expect(formatMinutes(1440)).toBe('۲۴ ساعت');
  });

  it('formatDuration', () => {
    expect(formatDuration(900)).toBe('۱۵ دقیقه');
    expect(formatDuration(845)).toBe('۱۴ دقیقه و ۵ ثانیه');
    expect(formatDuration(45)).toBe('۴۵ ثانیه');
    expect(formatDuration(44.2)).toBe('۴۵ ثانیه');
    expect(formatDuration(0)).toBe('۰ ثانیه');
    expect(formatDuration(60)).toBe('۱ دقیقه');
  });
});

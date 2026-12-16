import { describe, expect, it } from 'vitest';
import { addDays, datesInRange, daysInclusive, isIsoDate, nextTehranMidnight, tehranToday } from './dates';

describe('dates', () => {
  it('finds the next Tehran midnight from server time across year boundaries', () => {
    expect(nextTehranMidnight('2026-12-31T23:59:50+03:30')).toBe(Date.parse('2027-01-01T00:00:00+03:30'));
    expect(nextTehranMidnight('2026-10-08T00:00:00+03:30')).toBe(Date.parse('2026-10-09T00:00:00+03:30'));
  });
  it('tehranToday uses UTC+03:30', () => {
    expect(tehranToday(new Date('2026-10-08T20:30:00Z'))).toBe('2026-10-09');
    expect(tehranToday(new Date('2026-10-08T20:29:59Z'))).toBe('2026-10-08');
  });

  it('tehranToday is always a zero-padded YYYY-MM-DD string', () => {
    const samples = ['2026-01-02T10:00:00Z', '2026-03-20T20:30:00Z', '2026-12-31T23:59:59Z'];
    for (const iso of samples) {
      expect(tehranToday(new Date(iso))).toMatch(/^\d{4}-\d{2}-\d{2}$/);
    }
    expect(tehranToday()).toMatch(/^\d{4}-\d{2}-\d{2}$/);
    expect(tehranToday(new Date('2026-01-02T10:00:00Z'))).toBe('2026-01-02');
  });

  it('addDays', () => {
    expect(addDays('2026-12-31', 1)).toBe('2027-01-01');
    expect(addDays('2026-03-01', -1)).toBe('2026-02-28');
  });

  it('daysInclusive', () => {
    expect(daysInclusive('2026-10-01', '2026-10-14')).toBe(14);
    expect(daysInclusive('2026-10-08', '2026-10-08')).toBe(1);
  });

  it('datesInRange', () => {
    expect(datesInRange('2026-10-30', '2026-11-02')).toEqual([
      '2026-10-30',
      '2026-10-31',
      '2026-11-01',
      '2026-11-02',
    ]);
  });

  it('isIsoDate', () => {
    expect(isIsoDate('2026-02-30')).toBe(false);
    expect(isIsoDate('2026-10-08')).toBe(true);
  });
});

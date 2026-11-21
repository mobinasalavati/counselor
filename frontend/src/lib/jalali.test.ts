import { describe, expect, it } from 'vitest';
import { addDays } from './dates';
import {
  formatJalali,
  formatJalaliNumeric,
  isoToJalali,
  jalaliMonthLength,
  jalaliToIso,
  weekdayName,
} from './jalali';

describe('jalali', () => {
  it('converts ISO to Jalali', () => {
    expect(isoToJalali('2026-10-07')).toEqual({ jy: 1405, jm: 7, jd: 15 });
    expect(isoToJalali('2025-03-21')).toEqual({ jy: 1404, jm: 1, jd: 1 });
    expect(isoToJalali('2025-03-20')).toEqual({ jy: 1403, jm: 12, jd: 30 });
  });

  it('converts Jalali to ISO', () => {
    expect(jalaliToIso({ jy: 1405, jm: 7, jd: 16 })).toBe('2026-10-08');
  });

  it('month lengths', () => {
    expect(jalaliMonthLength(1403, 12)).toBe(30);
    expect(jalaliMonthLength(1404, 12)).toBe(29);
    expect(jalaliMonthLength(1405, 1)).toBe(31);
    expect(jalaliMonthLength(1405, 7)).toBe(30);
  });

  it('formats', () => {
    expect(formatJalali('2026-10-08')).toBe('۱۶ مهر ۱۴۰۵');
    expect(formatJalali('2026-10-07', { weekday: true })).toBe('چهارشنبه ۱۵ مهر ۱۴۰۵');
    expect(formatJalaliNumeric('2026-10-08')).toBe('۱۴۰۵/۰۷/۱۶');
  });

  it('weekdayName starts the week on Saturday', () => {
    expect(weekdayName('2026-10-10')).toBe('شنبه');
  });

  it('round trips every day of 2025 and 2026', () => {
    let d = '2025-01-01';
    while (d <= '2026-12-31') {
      expect(jalaliToIso(isoToJalali(d))).toBe(d);
      d = addDays(d, 1);
    }
  });
});

import { jalaaliMonthLength, toGregorian, toJalaali } from 'jalaali-js';
import { toFaDigits } from './digits';

export type JDate = { jy: number; jm: number; jd: number };

export const JALALI_MONTHS: readonly string[] = [
  'فروردین',
  'اردیبهشت',
  'خرداد',
  'تیر',
  'مرداد',
  'شهریور',
  'مهر',
  'آبان',
  'آذر',
  'دی',
  'بهمن',
  'اسفند',
];

export const WEEKDAYS_FROM_SATURDAY: readonly string[] = [
  'شنبه',
  'یکشنبه',
  'دوشنبه',
  'سه‌شنبه',
  'چهارشنبه',
  'پنجشنبه',
  'جمعه',
];

function splitIso(iso: string): [number, number, number] {
  const [y, m, d] = iso.split('-').map(Number) as [number, number, number];
  return [y, m, d];
}

export function isoToJalali(iso: string): JDate {
  const [y, m, d] = splitIso(iso);
  const { jy, jm, jd } = toJalaali(y, m, d);
  return { jy, jm, jd };
}

export function jalaliToIso(j: JDate): string {
  const { gy, gm, gd } = toGregorian(j.jy, j.jm, j.jd);
  return `${String(gy).padStart(4, '0')}-${String(gm).padStart(2, '0')}-${String(gd).padStart(2, '0')}`;
}

export function jalaliMonthLength(jy: number, jm: number): number {
  return jalaaliMonthLength(jy, jm);
}

export function weekdayName(iso: string): string {
  const [y, m, d] = splitIso(iso);
  const sundayBased = new Date(Date.UTC(y, m - 1, d)).getUTCDay(); // 0 = Sunday
  return WEEKDAYS_FROM_SATURDAY[(sundayBased + 1) % 7] as string;
}

export function formatJalali(iso: string, opts?: { weekday?: boolean }): string {
  const { jy, jm, jd } = isoToJalali(iso);
  const text = toFaDigits(`${jd} ${JALALI_MONTHS[jm - 1]} ${jy}`);
  return opts?.weekday ? `${weekdayName(iso)} ${text}` : text;
}

export function formatJalaliNumeric(iso: string): string {
  const { jy, jm, jd } = isoToJalali(iso);
  return toFaDigits(
    `${jy}/${String(jm).padStart(2, '0')}/${String(jd).padStart(2, '0')}`,
  );
}

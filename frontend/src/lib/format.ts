import { toFaDigits } from './digits';

const MINUS = '−';
const GROUP = '٬';
const DECIMAL = '٫';

/**
 * Formats a number with Persian digits, grouping and decimal separators.
 * Built by hand (no ICU `fa` data) so output is identical in Node and browsers.
 * Rounds half away from zero to at most `maxFraction` fraction digits.
 */
export function formatNumber(n: number, maxFraction = 2): string {
  const f = maxFraction;
  const scale = 10 ** f;
  const rounded = (Math.sign(n) * Math.round(Math.abs(n) * scale)) / scale;
  const negative = rounded < 0;
  const [intPart = '0', fracPart = ''] = Math.abs(rounded)
    .toFixed(f)
    .split('.');
  const grouped = intPart.replace(/\B(?=(\d{3})+(?!\d))/g, GROUP);
  const frac = fracPart.replace(/0+$/, '');
  const body = frac ? `${grouped}${DECIMAL}${frac}` : grouped;
  return toFaDigits(`${negative ? MINUS : ''}${body}`);
}

/** Percentage with a Persian percent sign; null renders as an em dash. */
export function formatPct(n: number | null): string {
  if (n === null) return '—';
  return `${formatNumber(n)}٪`;
}

/** Integer count with grouping. */
export function formatCount(n: number): string {
  return formatNumber(Math.round(n), 0);
}

/**
 * Study time in Persian: «۱ ساعت و ۳۰ دقیقه», «۴۵ دقیقه», «۲ ساعت». `null` (a legacy report with no
 * recorded time) is «ثبت نشده», never zero.
 */
export function formatMinutes(m: number | null): string {
  if (m === null) return 'ثبت نشده';
  const total = Math.max(0, Math.round(m));
  const hours = Math.floor(total / 60);
  const mins = total % 60;
  if (hours === 0) return `${toFaDigits(String(mins))} دقیقه`;
  if (mins === 0) return `${toFaDigits(String(hours))} ساعت`;
  return `${toFaDigits(String(hours))} ساعت و ${toFaDigits(String(mins))} دقیقه`;
}

/** A wait in Persian: rounds up to whole seconds, then «m دقیقه و s ثانیه» (zero parts omitted). */
export function formatDuration(seconds: number): string {
  const total = Math.max(0, Math.ceil(seconds));
  const minutes = Math.floor(total / 60);
  const secs = total % 60;
  if (minutes === 0) return `${toFaDigits(String(secs))} ثانیه`;
  if (secs === 0) return `${toFaDigits(String(minutes))} دقیقه`;
  return `${toFaDigits(String(minutes))} دقیقه و ${toFaDigits(String(secs))} ثانیه`;
}

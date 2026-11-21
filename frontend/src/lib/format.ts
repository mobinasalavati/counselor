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

const DAY_MS = 86_400_000;

const tehranFormat = new Intl.DateTimeFormat('en-CA', {
  timeZone: 'Asia/Tehran',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
});

function pad(n: number, width: number): string {
  return String(n).padStart(width, '0');
}

function parseIso(iso: string): number {
  const [y, m, d] = iso.split('-').map(Number) as [number, number, number];
  return Date.UTC(y, m - 1, d);
}

function toIso(ms: number): string {
  const dt = new Date(ms);
  return `${pad(dt.getUTCFullYear(), 4)}-${pad(dt.getUTCMonth() + 1, 2)}-${pad(dt.getUTCDate(), 2)}`;
}

/**
 * Today's calendar date in Tehran as YYYY-MM-DD. Built from the formatter's parts rather than its
 * formatted string, whose layout differs between ICU/CLDR versions.
 */
export function tehranToday(now: Date = new Date()): string {
  const parts: Record<string, string> = {};
  for (const part of tehranFormat.formatToParts(now)) parts[part.type] = part.value;
  return `${(parts.year ?? '').padStart(4, '0')}-${(parts.month ?? '').padStart(2, '0')}-${(parts.day ?? '').padStart(2, '0')}`;
}

/** Next local date transition, based on the server instant rather than the device clock. */
export function nextTehranMidnight(serverTime: string): number {
  const start = Date.parse(serverTime);
  if (!Number.isFinite(start)) return Number.NaN;
  const day = tehranToday(new Date(start));
  let low = start, high = start + 36 * 3_600_000;
  while (high - low > 1) {
    const middle = Math.floor((low + high) / 2);
    if (tehranToday(new Date(middle)) === day) low = middle;
    else high = middle;
  }
  return high;
}

export function addDays(iso: string, n: number): string {
  return toIso(parseIso(iso) + n * DAY_MS);
}

/** Number of days from start to end, both included. */
export function daysInclusive(start: string, end: string): number {
  return Math.round((parseIso(end) - parseIso(start)) / DAY_MS) + 1;
}

export function datesInRange(start: string, end: string): string[] {
  const count = daysInclusive(start, end);
  const out: string[] = [];
  for (let i = 0; i < count; i++) out.push(addDays(start, i));
  return out;
}

/** True for a real calendar date in YYYY-MM-DD form. */
export function isIsoDate(s: string): boolean {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s);
  if (!m) return false;
  const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const dt = new Date(Date.UTC(y, mo - 1, d));
  return dt.getUTCFullYear() === y && dt.getUTCMonth() === mo - 1 && dt.getUTCDate() === d;
}

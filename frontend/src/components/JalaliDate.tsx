import { formatJalali } from '../lib/jalali';

/** A Gregorian `YYYY-MM-DD` shown as a Jalali date. */
export function JalaliDate({
  iso,
  weekday,
}: {
  iso: string;
  weekday?: boolean;
}) {
  return <time dateTime={iso}>{formatJalali(iso, { weekday })}</time>;
}

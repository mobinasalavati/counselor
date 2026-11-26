import { formatCount } from '../../lib/format';
import { formatJalali, isoToJalali } from '../../lib/jalali';

// Drawing geometry in SVG user units (the viewBox scales it to the container).
export const WIDTH = 640;
export const HEIGHT = 300;
export const GUTTER = 56; // the y-axis label column, on the inline-start (right) side
export const PAD_TOP = 16;
export const PAD_BOTTOM = 40; // the day labels
export const PAD_END = 16;

/** The right edge of the plot, where the first day starts. */
export const PLOT_START = WIDTH - GUTTER;
export const PLOT_BOTTOM = HEIGHT - PAD_BOTTOM;

/** The width of one day's slot when `count` days share the plot. */
export function slotWidth(count: number): number {
  return (PLOT_START - PAD_END) / Math.max(1, count);
}

/** The x of the centre of day `index`: the first day is at the right, as the page reads. */
export function dayX(index: number, count: number): number {
  return PLOT_START - slotWidth(count) * (index + 0.5);
}

/** The x-axis label of day `index`: the Jalali day number of every day up to ten days, else of every fifth. */
export function dayTick(iso: string, index: number, count: number): string | null {
  if (count > 10 && index % 5 !== 0) return null;
  return formatCount(isoToJalali(iso).jd);
}

/** A day's name in the text tables, e.g. weekday, day, month and year. */
export function dayRowLabel(iso: string): string {
  return formatJalali(iso, { weekday: true });
}

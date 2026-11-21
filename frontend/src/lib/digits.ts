const FA_DIGITS = '۰۱۲۳۴۵۶۷۸۹';

/** Replaces Latin digits 0-9 with Persian digits. */
export function toFaDigits(s: string): string {
  return s.replace(/[0-9]/g, (d) => FA_DIGITS[Number(d)] as string);
}

/**
 * Maps Persian (۰-۹) and Arabic-Indic (٠-٩) digits to Latin, the Arabic
 * decimal separator (٫) to '.', and drops grouping separators (٬ and ,).
 */
export function toLatinDigits(s: string): string {
  return s
    .replace(/[۰-۹]/g, (d) => String(d.charCodeAt(0) - 0x06f0))
    .replace(/[٠-٩]/g, (d) => String(d.charCodeAt(0) - 0x0660))
    .replace(/٫/g, '.')
    .replace(/[٬,]/g, '');
}

/** Parses a non-negative plain decimal typed in any digit script; null if invalid. */
export function parseLatinNumber(s: string): number | null {
  const latin = toLatinDigits(s).trim();
  if (!/^\d+(\.\d+)?$/.test(latin)) return null;
  return Number(latin);
}

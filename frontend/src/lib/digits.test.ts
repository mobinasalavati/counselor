import { describe, expect, it } from 'vitest';
import { parseLatinNumber, toFaDigits, toLatinDigits } from './digits';

describe('digits', () => {
  it('toFaDigits maps Latin digits', () => {
    expect(toFaDigits('2026-10-08')).toBe('۲۰۲۶-۱۰-۰۸');
  });

  it('toLatinDigits maps Persian and Arabic-Indic digits and separators', () => {
    expect(toLatinDigits('۱۲۰')).toBe('120');
    expect(toLatinDigits('٣٫٥')).toBe('3.5');
    expect(toLatinDigits('۱٬۲۰۰')).toBe('1200');
  });

  it('parseLatinNumber parses plain non-negative numbers', () => {
    expect(parseLatinNumber(' ۱۲۰ ')).toBe(120);
    expect(parseLatinNumber('2.5')).toBe(2.5);
  });

  it('parseLatinNumber rejects everything else', () => {
    for (const s of ['', '-1', '1e3', 'abc', '1.2.3']) {
      expect(parseLatinNumber(s)).toBeNull();
    }
  });
});

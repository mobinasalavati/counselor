import { describe, expect, it } from 'vitest';
import { polylinePoints, segments } from './geometry';

describe('geometry', () => {
  const a = { x: 1, y: 2 };
  const b = { x: 3, y: 4 };
  const c = { x: 5, y: 6 };

  it('splits the values into runs at every null', () => {
    expect(segments([a, null, b, c])).toEqual([[a], [b, c]]);
  });

  it('has no run for no values or only nulls', () => {
    expect(segments([])).toEqual([]);
    expect(segments([null, null])).toEqual([]);
  });

  it('writes one decimal per coordinate', () => {
    expect(polylinePoints([{ x: 1.234, y: 5 }, b])).toBe('1.2,5.0 3.0,4.0');
  });
});

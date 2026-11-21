import { describe, expect, it } from 'vitest';
import { safeNext } from './safeNext';

describe('safeNext', () => {
  it.each(['/plans/3', '/students?archived=true', '/'])(
    'keeps the in-app path %s',
    (next) => {
      expect(safeNext(next)).toBe(next);
    },
  );

  it.each([
    null,
    '',
    '//evil.example',
    '/\\evil',
    'https://evil.example',
    'plans/3',
    '/\t/evil.example',
    '/\n/evil',
    '/\r/evil',
    '/\u0000x',
    '/plans/3\u007f',
  ])('falls back to / for %j', (next) => {
    expect(safeNext(next)).toBe('/');
  });
});

import { describe, expect, it } from 'vitest';
import {
  STUDENT_HOME,
  isAccessToken,
  isStudentPath,
  pinPath,
  reportPath,
} from './paths';

describe('isStudentPath', () => {
  it.each([
    `/s/${'A'.repeat(43)}`,
    '/s/abc/',
    '/me',
    '/me/',
    '/me/report/2026-10-08',
  ])('is true for %s', (path) => {
    expect(isStudentPath(path)).toBe(true);
  });

  it.each(['/', '/meeting', '/students', '/s/abc/verify-pin', '/s/', '/plans/1'])(
    'is false for %s',
    (path) => {
      expect(isStudentPath(path)).toBe(false);
    },
  );
});

describe('isAccessToken', () => {
  it('accepts exactly 43 base64url characters', () => {
    expect(isAccessToken('A'.repeat(43))).toBe(true);
    expect(isAccessToken(`${'a'.repeat(20)}-_${'9'.repeat(21)}`)).toBe(true);
  });

  it.each([
    ['A'.repeat(42)],
    ['A'.repeat(44)],
    [`${'A'.repeat(20)}+${'A'.repeat(22)}`],
    [`${'A'.repeat(20)}/${'A'.repeat(22)}`],
    [''],
  ])('rejects %j', (value) => {
    expect(isAccessToken(value)).toBe(false);
  });
});

describe('path builders', () => {
  it('builds the student paths', () => {
    expect(STUDENT_HOME).toBe('/me');
    expect(pinPath('abc')).toBe('/s/abc');
    expect(reportPath('2026-10-08')).toBe('/me/report/2026-10-08');
  });
});

import { describe, expect, it } from 'vitest';
import { ApiError } from '../api/client';
import { retryAfterSeconds, studentErrorMessage } from './studentErrors';

const err = (status: number, code: string, details: Record<string, unknown> = {}) =>
  new ApiError(status, code, 'server message', details);

describe('studentErrorMessage', () => {
  it('uses the student wording for invalid_credentials', () => {
    expect(studentErrorMessage(err(401, 'invalid_credentials'))).toBe('PIN یا لینک نامعتبر است.');
  });

  it('formats the lock wait for pin_locked', () => {
    const msg = studentErrorMessage(err(429, 'pin_locked', { retry_after_seconds: 900 }));
    expect(msg).toBe(
      'به دلیل تلاش‌های ناموفق، ورود موقتاً قفل شده است؛ ۱۵ دقیقه دیگر دوباره تلاش کنید.',
    );
    expect(msg).toContain('۱۵ دقیقه');
  });

  it('formats the wait for rate_limited', () => {
    const msg = studentErrorMessage(err(429, 'rate_limited', { retry_after_seconds: 45 }));
    expect(msg).toBe('تلاش‌ها بیش از حد مجاز بود؛ ۴۵ ثانیه دیگر دوباره تلاش کنید.');
    expect(msg).toContain('۴۵ ثانیه');
  });

  it('ends the sentence early without a wait', () => {
    expect(studentErrorMessage(err(429, 'pin_locked'))).toBe(
      'به دلیل تلاش‌های ناموفق، ورود موقتاً قفل شده است.',
    );
    expect(studentErrorMessage(err(429, 'rate_limited'))).toBe('تلاش‌ها بیش از حد مجاز بود.');
  });

  it('words plan_not_active, student_archived and unauthenticated for the student', () => {
    expect(studentErrorMessage(err(409, 'plan_not_active'))).toBe(
      'در حال حاضر برنامهٔ فعالی ندارید؛ گزارش ثبت نشد.',
    );
    expect(studentErrorMessage(err(403, 'student_archived'))).toBe(
      'حساب شما غیرفعال شده است؛ با مشاورتان تماس بگیرید.',
    );
    expect(studentErrorMessage(err(401, 'unauthenticated'))).toBe(
      'نشست شما پایان یافته است؛ دوباره PIN را وارد کنید.',
    );
  });

  it('falls back to the shared text', () => {
    expect(studentErrorMessage(err(0, 'network_error'))).toBe('ارتباط با سرور برقرار نشد.');
    expect(studentErrorMessage(new Error('x'))).toBe('خطای ناشناخته');
  });
});

describe('retryAfterSeconds', () => {
  it('returns the positive integer of a 429', () => {
    expect(retryAfterSeconds(err(429, 'pin_locked', { retry_after_seconds: 900 }))).toBe(900);
  });

  it('is null for a non-429, a missing, a negative or a non-integer value', () => {
    expect(retryAfterSeconds(err(401, 'invalid_credentials', { retry_after_seconds: 5 }))).toBeNull();
    expect(retryAfterSeconds(err(429, 'pin_locked'))).toBeNull();
    expect(retryAfterSeconds(err(429, 'pin_locked', { retry_after_seconds: -3 }))).toBeNull();
    expect(retryAfterSeconds(err(429, 'pin_locked', { retry_after_seconds: 0 }))).toBeNull();
    expect(retryAfterSeconds(err(429, 'pin_locked', { retry_after_seconds: 1.5 }))).toBeNull();
    expect(retryAfterSeconds(new Error('x'))).toBeNull();
  });
});

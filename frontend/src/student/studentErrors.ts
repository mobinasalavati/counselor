import { errorMessage, isApiError } from '../api/errors';
import { formatDuration } from '../lib/format';

/** The positive integer `retry_after_seconds` of a 429, or null. */
export function retryAfterSeconds(err: unknown): number | null {
  if (!isApiError(err) || err.status !== 429) return null;
  const secs = err.details.retry_after_seconds;
  return typeof secs === 'number' && Number.isInteger(secs) && secs > 0 ? secs : null;
}

/** With a known wait, «<sentence>؛ <d> دیگر دوباره تلاش کنید.», else «<sentence>.». */
function withWait(sentence: string, err: unknown): string {
  const secs = retryAfterSeconds(err);
  if (secs === null) return `${sentence}.`;
  return `${sentence}؛ ${formatDuration(secs)} دیگر دوباره تلاش کنید.`;
}

/** The Persian text shown to the student for any failed request: student wording first, then the shared text. */
export function studentErrorMessage(err: unknown): string {
  if (isApiError(err)) {
    switch (err.code) {
      case 'invalid_credentials':
        return 'PIN یا لینک نامعتبر است.';
      case 'pin_locked':
        return withWait('به دلیل تلاش‌های ناموفق، ورود موقتاً قفل شده است', err);
      case 'rate_limited':
        return withWait('تلاش‌ها بیش از حد مجاز بود', err);
      case 'plan_not_active':
        return 'در حال حاضر برنامهٔ فعالی ندارید؛ گزارش ثبت نشد.';
      case 'student_archived':
        return 'حساب شما غیرفعال شده است؛ با مشاورتان تماس بگیرید.';
      case 'unauthenticated':
        return 'نشست شما پایان یافته است؛ دوباره PIN را وارد کنید.';
    }
  }
  return errorMessage(err);
}

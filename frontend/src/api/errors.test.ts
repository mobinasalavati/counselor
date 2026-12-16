import { describe, expect, it } from 'vitest';
import { ApiError } from './client';
import { errorMessage, fieldErrors, fieldMessage, isApiError } from './errors';

const conflict = (code: string, details: Record<string, unknown> = {}) =>
  new ApiError(409, code, 'server message', details);

describe('errorMessage', () => {
  const table: Array<[string, string]> = [
    ['plan_not_draft', 'این کار فقط روی برنامهٔ پیش‌نویس ممکن است.'],
    ['plan_not_cancellable', 'فقط برنامهٔ پیش‌نویس یا فعال را می‌توان لغو کرد.'],
    ['plan_not_editable', 'برنامهٔ بسته‌شده یا لغوشده قابل ویرایش نیست.'],
    ['task_has_reports', 'این تسک گزارش ثبت‌شده دارد؛ عنوان، هدف و وزن آن قابل ویرایش است، اما حذف یا تغییر درس، نوع و واحد ممکن نیست.'],
    ['last_active_task', 'برنامهٔ فعال باید دست‌کم یک تسک داشته باشد؛ ابتدا تسک جدید اضافه کنید.'],
    ['plan_empty', 'برنامهٔ بدون تسک را نمی‌توان تأیید کرد؛ ابتدا تسک اضافه کنید.'],
    ['active_plan_exists', 'این دانش‌آموز هم‌اکنون یک برنامهٔ فعال دارد.'],
    ['draft_plan_exists', 'این دانش‌آموز از قبل یک برنامهٔ پیش‌نویس دارد؛ همان را ویرایش کنید.'],
    ['plan_overlap', 'بازهٔ این برنامه با برنامهٔ فعال یا بسته‌شدهٔ دیگری همپوشانی دارد.'],
    ['plan_referenced', 'برنامهٔ بعدی بر پایهٔ این برنامه ساخته شده و حذف نمی‌شود؛ آن را لغو کنید.'],
    ['reports_outside_range', 'با این تغییر، گزارش‌های ثبت‌شده بیرون از بازهٔ برنامه می‌افتند.'],
    ['subject_name_taken', 'درسی با این نام برای این دانش‌آموز وجود دارد (درس‌های بایگانی‌شده هم حساب می‌شوند).'],
    ['student_archived', 'این دانش‌آموز بایگانی شده است.'],
    ['plan_not_active', 'فقط برنامهٔ فعال را می‌توان بست.'],
    ['plan_not_started', 'این برنامه هنوز شروع نشده؛ به‌جای بستن، آن را لغو کنید.'],
    ['plan_not_completed', 'این برنامه هنوز بسته نشده است.'],
    ['plan_not_latest', 'فقط از آخرین برنامهٔ بسته‌شده می‌توان برنامهٔ بعدی ساخت.'],
    ['analysis_not_stored', 'این تحلیل هنگام بستن ذخیره نشده است و تحلیل کیفی برایش ساخته نمی‌شود.'],
  ];

  it.each(table)('maps the 409 code %s to its Persian text', (code, text) => {
    expect(errorMessage(conflict(code))).toBe(text);
  });

  const others: Array<[number, string, string]> = [
    [404, 'not_found', 'موردی پیدا نشد؛ ممکن است حذف شده باشد یا به شما تعلق نداشته باشد.'],
    [401, 'unauthenticated', 'نشست شما پایان یافته است؛ دوباره وارد شوید.'],
    [401, 'invalid_credentials', 'ایمیل یا رمز عبور نادرست است.'],
    [400, 'validation_failed', 'لطفاً خطاهای فرم را برطرف کنید.'],
    [413, 'payload_too_large', 'حجم داده‌های ارسالی بیش از حد مجاز است.'],
    [403, 'origin_not_allowed', 'درخواست از مبدأ نامعتبر رد شد؛ صفحه را دوباره بارگذاری کنید.'],
    [500, 'internal_error', 'خطای داخلی سرور؛ کمی بعد دوباره تلاش کنید.'],
    [0, 'network_error', 'ارتباط با سرور برقرار نشد.'],
    [502, 'unexpected_response', 'پاسخ نامعتبر از سرور دریافت شد.'],
    [503, 'ai_not_configured', 'سرویس هوش مصنوعی پیکربندی نشده است.'],
    [502, 'backend_unavailable', 'سرور در دسترس نیست؛ کمی بعد دوباره تلاش کنید.'],
    [504, 'gateway_timeout', 'پاسخ سرور بیش از حد طول کشید؛ دوباره تلاش کنید.'],
  ];

  it.each(others)('maps %i %s to its Persian text', (status, code, text) => {
    expect(errorMessage(new ApiError(status, code, 'server message', {}))).toBe(text);
  });

  it('formats the rate limit wait with Persian digits', () => {
    const err = new ApiError(429, 'rate_limited', 'x', { retry_after_seconds: 30 });
    expect(errorMessage(err)).toBe('تعداد درخواست‌ها زیاد است؛ ۳۰ ثانیه دیگر دوباره تلاش کنید.');
  });

  it('falls back to the server message for an unknown code', () => {
    expect(errorMessage(new ApiError(418, 'teapot', 'پیام', {}))).toBe('پیام');
  });

  it('answers «خطای ناشناخته» for anything that is not an ApiError', () => {
    expect(errorMessage(new Error('boom'))).toBe('خطای ناشناخته');
    expect(errorMessage('boom')).toBe('خطای ناشناخته');
    expect(errorMessage(undefined)).toBe('خطای ناشناخته');
  });
});

describe('fieldErrors', () => {
  const err = new ApiError(400, 'validation_failed', 'x', {
    fields: {
      'tasks[1].title': 'too_long',
      'tasks[1].weight': 'out_of_range',
      name: 'required',
    },
  });

  it('returns only the prefixed row, with the prefix stripped', () => {
    expect(fieldErrors(err, 'tasks[1].')).toEqual({
      title: 'طولانی‌تر از حد مجاز است',
      weight: 'خارج از محدودهٔ مجاز است',
    });
  });

  it('returns every field, unstripped, without a prefix', () => {
    expect(fieldErrors(err)).toEqual({
      'tasks[1].title': 'طولانی‌تر از حد مجاز است',
      'tasks[1].weight': 'خارج از محدودهٔ مجاز است',
      name: 'این فیلد الزامی است',
    });
  });

  it('is empty for a non-validation error', () => {
    expect(fieldErrors(conflict('plan_empty'))).toEqual({});
    expect(fieldErrors(new Error('x'))).toEqual({});
  });
});

describe('fieldMessage', () => {
  it('special-cases the end_date length limit', () => {
    expect(fieldMessage('end_date', 'too_long')).toBe('طول برنامه حداکثر ۳۶۶ روز است');
  });

  it('maps pin reasons', () => {
    expect(fieldMessage('pin', 'must_be_4_digits')).toBe('PIN باید ۴ رقم باشد');
  });

  it('maps the student report reasons and keeps the counselor ones', () => {
    expect(fieldMessage('date', 'too_old')).toBe('مهلت ثبت این روز تمام شده است');
    expect(fieldMessage('entries', 'too_many_minutes')).toBe(
      'جمع زمان یک روز نمی‌تواند از ۲۴ ساعت بیشتر باشد',
    );
    expect(fieldMessage('minutes', 'invalid_minutes')).toBe('زمان باید بین ۰ و ۲۴ ساعت باشد');
    expect(fieldMessage('date', 'in_the_future')).toBe('تاریخ آینده مجاز نیست');
    expect(fieldMessage('date', 'outside_plan_range')).toBe('این روز بیرون از بازهٔ برنامه است');
    expect(fieldMessage('entries[0].task_id', 'unknown_task')).toBe('این تسک در برنامهٔ فعال شما نیست');
    expect(fieldMessage('entries[0].amount', 'invalid_number')).toBe(
      'عدد نامعتبر است (نامنفی، حداکثر دو رقم اعشار)',
    );
    expect(fieldMessage('entries[0].correct', 'invalid_count')).toBe(
      'باید عدد صحیح بین ۰ و ۱٬۰۰۰٬۰۰۰ باشد',
    );
    expect(fieldMessage('entries[1]', 'shape_mismatch')).toBe('مقادیر با نوع تسک سازگار نیست');
    expect(fieldMessage('entries[1]', 'mixed_shape')).toBe('مقادیر با نوع تسک سازگار نیست');
    expect(fieldMessage('entries[1]', 'empty_entry')).toBe('مقداری وارد نشده است');
    expect(fieldMessage('from', 'after_to')).toBe('تاریخ شروع بعد از تاریخ پایان است');
    expect(fieldMessage('to', 'range_too_large')).toBe('بازهٔ تاریخ بیش از حد بزرگ است');
    expect(fieldMessage('pin', 'must_be_4_digits')).toBe('PIN باید ۴ رقم باشد');
  });

  it('maps every documented reason and falls back for unknown ones', () => {
    const cases: Array<[string, string]> = [
      ['required', 'این فیلد الزامی است'],
      ['too_long', 'طولانی‌تر از حد مجاز است'],
      ['invalid', 'مقدار نامعتبر است'],
      ['invalid_date', 'تاریخ نامعتبر است'],
      ['before_start', 'تاریخ پایان نباید پیش از تاریخ شروع باشد'],
      ['out_of_range', 'خارج از محدودهٔ مجاز است'],
      ['invalid_choice', 'گزینهٔ نامعتبر'],
      ['invalid_for_task_type', 'واحد با نوع تسک سازگار نیست (تست فقط «سؤال»)'],
      ['must_be_positive', 'باید بزرگ‌تر از صفر باشد'],
      ['duplicate', 'تکراری است'],
      ['unknown_subject', 'درس نامعتبر است'],
      ['subject_archived', 'این درس بایگانی شده است'],
      ['empty', 'حداقل یک مورد لازم است'],
      ['too_many', 'تعداد موارد بیش از حد مجاز است'],
      ['invalid_json', 'داده‌های ارسالی نامعتبر است'],
      ['something_new', 'مقدار نامعتبر است'],
    ];
    for (const [reason, text] of cases) {
      expect(fieldMessage('name', reason)).toBe(text);
    }
  });
});

describe('isApiError', () => {
  it('narrows by type and optionally by code', () => {
    const err = conflict('plan_empty');
    expect(isApiError(err)).toBe(true);
    expect(isApiError(err, 'plan_empty')).toBe(true);
    expect(isApiError(err, 'plan_overlap')).toBe(false);
    expect(isApiError(new Error('x'))).toBe(false);
    expect(isApiError(null)).toBe(false);
  });
});

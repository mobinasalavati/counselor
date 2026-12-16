import { formatCount } from '../lib/format';
import { ApiError } from './client';

const UNKNOWN = 'خطای ناشناخته';

/** Shown for `analysis_not_stored` and, as a muted line, where an analysis has no stored AI status. */
export const ANALYSIS_NOT_STORED =
  'این تحلیل هنگام بستن ذخیره نشده است و تحلیل کیفی برایش ساخته نمی‌شود.';

const CODE_MESSAGES: Record<string, string> = {
  report_required: 'ابتدا گزارش‌های معوق را ثبت کنید.',
  report_obligations_unresolved: 'پیش از بستن، جایگزینی یا بایگانی، روزهای منتظر گزارش را در بخش «گزارش شبانه» تعیین تکلیف کنید.',
  report_obligations_outside_range: 'روزهای خارج‌شونده هنوز گزارش لازم دارند؛ در بخش «گزارش شبانه» تعیین تکلیف کنید.',
  report_finalized: 'این گزارش نهایی شده و قابل تغییر نیست.',
  report_tasks_changed: 'تسک‌ها تغییر کرده‌اند؛ نسخهٔ تازه را باز کنید و مقادیر را مرور کنید.',
  report_changed: 'گزارش در جای دیگری تغییر کرده؛ نسخهٔ تازه را مرور کنید.',
  report_form_updated: 'فرم این روز تغییر کرده؛ صفحه را دوباره باز کنید.',
  plan_not_draft: 'این کار فقط روی برنامهٔ پیش‌نویس ممکن است.',
  plan_not_cancellable: 'فقط برنامهٔ پیش‌نویس یا فعال را می‌توان لغو کرد.',
  plan_not_editable: 'برنامهٔ بسته‌شده یا لغوشده قابل ویرایش نیست.',
  task_has_reports:
    'این تسک گزارش ثبت‌شده دارد؛ عنوان، هدف و وزن آن قابل ویرایش است، اما حذف یا تغییر درس، نوع و واحد ممکن نیست.',
  last_active_task: 'برنامهٔ فعال باید دست‌کم یک تسک داشته باشد؛ ابتدا تسک جدید اضافه کنید.',
  plan_empty: 'برنامهٔ بدون تسک را نمی‌توان تأیید کرد؛ ابتدا تسک اضافه کنید.',
  active_plan_exists: 'این دانش‌آموز هم‌اکنون یک برنامهٔ فعال دارد.',
  draft_plan_exists:
    'این دانش‌آموز از قبل یک برنامهٔ پیش‌نویس دارد؛ همان را ویرایش کنید.',
  plan_overlap: 'بازهٔ این برنامه با برنامهٔ فعال یا بسته‌شدهٔ دیگری همپوشانی دارد.',
  plan_referenced:
    'برنامهٔ بعدی بر پایهٔ این برنامه ساخته شده و حذف نمی‌شود؛ آن را لغو کنید.',
  reports_outside_range:
    'با این تغییر، گزارش‌های ثبت‌شده بیرون از بازهٔ برنامه می‌افتند.',
  subject_name_taken:
    'درسی با این نام برای این دانش‌آموز وجود دارد (درس‌های بایگانی‌شده هم حساب می‌شوند).',
  student_archived: 'این دانش‌آموز بایگانی شده است.',
  plan_not_active: 'فقط برنامهٔ فعال را می‌توان بست.',
  plan_not_started: 'این برنامه هنوز شروع نشده؛ به‌جای بستن، آن را لغو کنید.',
  plan_not_completed: 'این برنامه هنوز بسته نشده است.',
  plan_not_latest: 'فقط از آخرین برنامهٔ بسته‌شده می‌توان برنامهٔ بعدی ساخت.',
  analysis_not_stored: ANALYSIS_NOT_STORED,
  ai_not_configured: 'سرویس هوش مصنوعی پیکربندی نشده است.',
  not_found: 'موردی پیدا نشد؛ ممکن است حذف شده باشد یا به شما تعلق نداشته باشد.',
  unauthenticated: 'نشست شما پایان یافته است؛ دوباره وارد شوید.',
  invalid_credentials: 'ایمیل یا رمز عبور نادرست است.',
  validation_failed: 'لطفاً خطاهای فرم را برطرف کنید.',
  payload_too_large: 'حجم داده‌های ارسالی بیش از حد مجاز است.',
  origin_not_allowed: 'درخواست از مبدأ نامعتبر رد شد؛ صفحه را دوباره بارگذاری کنید.',
  internal_error: 'خطای داخلی سرور؛ کمی بعد دوباره تلاش کنید.',
  backend_unavailable: 'سرور در دسترس نیست؛ کمی بعد دوباره تلاش کنید.',
  gateway_timeout: 'پاسخ سرور بیش از حد طول کشید؛ دوباره تلاش کنید.',
  network_error: 'ارتباط با سرور برقرار نشد.',
  unexpected_response: 'پاسخ نامعتبر از سرور دریافت شد.',
};

const FIELD_REASONS: Record<string, string> = {
  activity_required: 'مقدار یا زمان مطالعه لازم است؛ اگر مطالعه نداشتید گزینهٔ مربوط را انتخاب کنید',
  must_be_empty: 'برای این وضعیت، تسک وارد نکنید',
  required: 'این فیلد الزامی است',
  too_long: 'طولانی‌تر از حد مجاز است',
  invalid: 'مقدار نامعتبر است',
  invalid_date: 'تاریخ نامعتبر است',
  before_start: 'تاریخ پایان نباید پیش از تاریخ شروع باشد',
  out_of_range: 'خارج از محدودهٔ مجاز است',
  invalid_choice: 'گزینهٔ نامعتبر',
  invalid_for_task_type: 'واحد با نوع تسک سازگار نیست (تست فقط «سؤال»)',
  must_be_positive: 'باید بزرگ‌تر از صفر باشد',
  duplicate: 'تکراری است',
  unknown_subject: 'درس نامعتبر است',
  subject_archived: 'این درس بایگانی شده است',
  empty: 'حداقل یک مورد لازم است',
  too_many: 'تعداد موارد بیش از حد مجاز است',
  invalid_json: 'داده‌های ارسالی نامعتبر است',
  must_be_4_digits: 'PIN باید ۴ رقم باشد',
  in_the_future: 'تاریخ آینده مجاز نیست',
  too_old: 'مهلت ثبت این روز تمام شده است',
  too_many_minutes: 'جمع زمان یک روز نمی‌تواند از ۲۴ ساعت بیشتر باشد',
  invalid_minutes: 'زمان باید بین ۰ و ۲۴ ساعت باشد',
  outside_plan_range: 'این روز بیرون از بازهٔ برنامه است',
  unknown_task: 'این تسک در برنامهٔ فعال شما نیست',
  invalid_number: 'عدد نامعتبر است (نامنفی، حداکثر دو رقم اعشار)',
  invalid_count: 'باید عدد صحیح بین ۰ و ۱٬۰۰۰٬۰۰۰ باشد',
  mixed_shape: 'مقادیر با نوع تسک سازگار نیست',
  shape_mismatch: 'مقادیر با نوع تسک سازگار نیست',
  empty_entry: 'مقداری وارد نشده است',
  after_to: 'تاریخ شروع بعد از تاریخ پایان است',
  range_too_large: 'بازهٔ تاریخ بیش از حد بزرگ است',
};

const FALLBACK_REASON = 'مقدار نامعتبر است';

export function isApiError(err: unknown, code?: string): err is ApiError {
  return err instanceof ApiError && (code === undefined || err.code === code);
}

/** The Persian text shown to the counselor for any failed request. */
export function errorMessage(err: unknown): string {
  if (!isApiError(err)) return UNKNOWN;
  if (err.code === 'rate_limited') {
    const secs = err.details.retry_after_seconds;
    if (typeof secs === 'number') {
      return `تعداد درخواست‌ها زیاد است؛ ${formatCount(secs)} ثانیه دیگر دوباره تلاش کنید.`;
    }
    return 'تعداد درخواست‌ها زیاد است؛ کمی بعد دوباره تلاش کنید.';
  }
  return CODE_MESSAGES[err.code] ?? (err.message || UNKNOWN);
}

/** Persian message for one field error reason from `details.fields`. */
export function fieldMessage(field: string, reason: string): string {
  if (field === 'end_date' && reason === 'too_long') {
    return 'طول برنامه حداکثر ۳۶۶ روز است';
  }
  return FIELD_REASONS[reason] ?? FALLBACK_REASON;
}

/**
 * Field -> Persian message map of a 400 `validation_failed`. With `prefix` (e.g. `'tasks[2].'`) only
 * that row's fields are returned, with the prefix stripped.
 */
export function fieldErrors(err: unknown, prefix = ''): Record<string, string> {
  if (!isApiError(err, 'validation_failed')) return {};
  const fields = err.details.fields;
  if (typeof fields !== 'object' || fields === null) return {};
  const out: Record<string, string> = {};
  for (const [key, reason] of Object.entries(fields)) {
    if (!key.startsWith(prefix)) continue;
    const field = key.slice(prefix.length);
    out[field] = fieldMessage(field, String(reason));
  }
  return out;
}

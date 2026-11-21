export const PLAN_STATUS_LABEL = {
  draft: 'پیش‌نویس',
  active: 'فعال',
  completed: 'بسته‌شده',
  cancelled: 'لغوشده',
} as const;

export const TASK_TYPE_LABEL = {
  study: 'مطالعه',
  test: 'تست',
} as const;

export const UNIT_LABEL = {
  question: 'سؤال',
  page: 'صفحه',
  session: 'جلسه',
  chapter: 'فصل',
  item: 'مورد',
} as const;

export const UNITS_FOR_TYPE = {
  test: ['question'],
  study: ['page', 'session', 'chapter', 'item'],
} as const;

export const BASELINE_LABEL = {
  weak: 'ضعیف',
  medium: 'متوسط',
  good: 'خوب',
} as const;

export const TREND_LABEL = {
  improving: 'رو به بهبود',
  declining: 'رو به افت',
  stable: 'ثابت',
  baseline: 'اولین اندازه‌گیری',
  insufficient_data: 'دادهٔ ناکافی',
} as const;

export const PRIORITY_LABEL = {
  high: 'بالا',
  medium: 'متوسط',
  low: 'پایین',
} as const;

export const COLOR_LABEL = {
  green: 'مطابق برنامه',
  yellow: 'کمی عقب',
  red: 'نیاز به توجه',
} as const;

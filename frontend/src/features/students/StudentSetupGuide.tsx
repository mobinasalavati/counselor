import type { ReportingStatus } from '../../api/accountability';
import type { StudentDetail } from '../../api/types';
import { CounselorSpotlight } from '../../components/CounselorSpotlight';

export function StudentSetupGuide({ student, plans, reporting }: { student: StudentDetail; plans?: { activated_at: string | null }[]; reporting?: ReportingStatus }) {
  const hasSubjects = student.subjects.some(subject => !subject.is_archived);
  const issued = plans?.some(plan => plan.activated_at !== null);
  const enabled = reporting ? reporting.current_policy.enabled || reporting.pending_policy?.enabled === true : undefined;
  return <CounselorSpotlight id="counselor-setup" title="راهنمای آماده‌سازی دانش‌آموز" autoShow={!student.is_archived && plans !== undefined && reporting !== undefined && (!hasSubjects || !issued || !enabled)} steps={[
    { id: 'overview', target: '[data-tour="student-overview"]', title: 'نمای کلی', body: 'خلاصهٔ روند، وضعیت گزارش امروز و برنامهٔ اخیر دانش‌آموز اینجاست. بعد از راه‌اندازی، هر روز از همین‌جا شروع کن.' },
    { id: 'subjects', target: '[data-tour="student-subjects"]', title: 'گام اول: درس‌ها', body: 'اول درس‌های دانش‌آموز رو اضافه کن؛ هر تسک برنامه به یک درس وصله، پس بدون درس نمی‌شه برنامه ساخت. درس بایگانی‌شده برگشت نداره.', done: hasSubjects },
    { id: 'plans', target: '[data-tour="student-plans"]', title: 'گام دوم: برنامه', body: 'پیش‌نویس بساز، تسک‌ها رو اضافه کن و با «تأیید و فعال‌سازی» برای دانش‌آموز منتشرش کن (حداقل یک تسک لازمه). تا فعال نشده، دانش‌آموز برنامه رو نمی‌بینه. وقتی برنامه تموم شد، ببندش و برنامهٔ بعدی رو از روی همون بساز.', done: issued === true },
    { id: 'reports', target: '[data-tour="student-reports"]', title: 'گام سوم: گزارش و مهلت ارسال', body: 'در این بخش گزارش‌ها و نمودارها رو می‌بینی و برای هر گزارش بازخورد می‌ذاری. دکمهٔ «تنظیم مهلت گزارش» ساعت و الزام ارسال رو مشخص می‌کنه؛ اگه دانش‌آموزی دلیل موجه داشت، گزارش اون روز رو با ثبت دلیل می‌بخشی.', done: enabled === true },
    { id: 'access', target: '[data-tour="student-access"]', title: 'دسترسی دانش‌آموز', body: 'لینک ورود و مدیریت PIN اینجاست. PIN فقط یک‌بار نمایش داده می‌شه؛ اگه گم شد PIN جدید بساز و اطلاعات ورود رو فقط به همین دانش‌آموز بده.' },
  ]} />;
}

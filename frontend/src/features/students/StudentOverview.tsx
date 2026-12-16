import { useQuery } from '@tanstack/react-query';
import { useEffect } from 'react';
import { Link } from 'react-router';
import { deadlineLabel } from '../../api/accountability';
import { getDashboard, getStudentStats } from '../../api/analytics';
import { listStudentPlans } from '../../api/plans';
import { qk } from '../../api/queryKeys';
import type { StudentDetail } from '../../api/types';
import { JalaliDate } from '../../components/JalaliDate';
import { formatCount, formatMinutes, formatPct } from '../../lib/format';
import { PLAN_STATUS_LABEL } from '../../lib/labels';
import { formatJalali } from '../../lib/jalali';
import { useReportingPolicy } from './useReportingPolicy';
import { StudentSetupGuide } from './StudentSetupGuide';

export function StudentOverview({ student, active }: { student: StudentDetail; active: boolean }) {
  const status = useReportingPolicy(student.id, active);
  const dashboard = useQuery({ queryKey: qk.dashboard, queryFn: getDashboard, enabled: active && !student.is_archived });
  const stats = useQuery({ queryKey: qk.studentStats(student.id, 'week'), queryFn: () => getStudentStats(student.id, 'week'), enabled: active });
  const plans = useQuery({ queryKey: qk.studentPlans(student.id), queryFn: () => listStudentPlans(student.id), enabled: active });
  const card = dashboard.data?.students.find(item => item.student_id === student.id);
  const today = status.data?.today;
  const refetchStats = stats.refetch;
  useEffect(() => { if (active && today) void refetchStats(); }, [active, today, refetchStats]);
  const duty = status.data?.obligations.find(item => item.report_date === today && item.state !== 'cancelled');
  const evidenceReady = stats.data?.today === today && !stats.isError;
  const reported = (evidenceReady && stats.data?.days.some(day => day.date === today && day.status === 'recorded')) || (dashboard.data?.today === today && card?.active_plan?.last_report_date === today);
  const plan = student.active_plan;
  const latest = plans.data?.filter(item => item.activated_at !== null).sort((a, b) => Date.parse(b.activated_at as string) - Date.parse(a.activated_at as string) || b.id - a.id)[0];
  const oldestOverdue = status.data?.obligations.filter(item => item.state === 'overdue').sort((a, b) => a.report_date.localeCompare(b.report_date))[0];
  const personalDeadline = duty ? deadlineLabel(duty.due_at) : status.data ? `${String(Math.floor(status.data.current_policy.deadline_minutes / 60)).padStart(2, '0')}:${String(status.data.current_policy.deadline_minutes % 60).padStart(2, '0')}` : '';
  const inPlan = today !== undefined && plan !== null && plan.start_date <= today && today <= plan.end_date;
  let reportLabel = 'در حال بررسی…';
  if (status.isError) reportLabel = 'وضعیت گزارش در دسترس نیست';
  else if (status.data) {
    if (duty?.state === 'overdue') reportLabel = 'گزارش امروز معوق است';
    else if (duty?.state === 'pending' || duty?.state === 'reminder') reportLabel = `تا ساعت ${deadlineLabel(duty.due_at)} فرصت دارد`;
    else if (duty?.state === 'waived') reportLabel = 'از گزارش امروز معاف است';
    else if (duty?.state === 'on_time' || duty?.state === 'late' || reported) reportLabel = 'گزارش امروز ثبت شده است';
    else if (!inPlan) reportLabel = 'برای امروز گزارش الزامی ندارد';
    else if (!status.data.current_policy.enabled) reportLabel = !evidenceReady ? (stats.isError ? 'وضعیت گزارش اختیاری نامشخص است' : 'در حال بررسی گزارش امروز…') : 'هنوز گزارش نداده؛ الزام گزارش خاموش است';
    else reportLabel = 'برای امروز تعهد گزارش ثبت نشده است';
  }
  const progress = card?.active_plan?.plan_id === plan?.id && (card?.active_plan?.elapsed_days ?? 0) > 0 ? card?.active_plan?.overall_completion_pct : undefined;
  return <>
    <StudentSetupGuide student={student} plans={plans.isError ? undefined : plans.data} reporting={status.isError ? undefined : status.data} />
    <section className="card section" aria-labelledby="student-today-title">
      <h2 id="student-today-title">وضعیت امروز</h2>
      <p className={duty?.state === 'overdue' ? 'alert' : 'student-report-state'}>{reportLabel}</p>
      {status.data && <p className="muted">مهلت گزارش امروز: <bdi>{personalDeadline}</bdi> به وقت تهران{!status.data.current_policy.enabled && !duty ? ' · الزام خاموش است' : ''}</p>}
      {oldestOverdue && <p className="muted">قدیمی‌ترین گزارش معوق: {formatJalali(oldestOverdue.report_date)}</p>}
      {duty?.waiver_reason && <p className="muted">دلیل معافیت: {duty.waiver_reason}</p>}
      {status.data && status.data.overdue_count > 0 && <p className="alert">{formatCount(status.data.overdue_count)} گزارش معوق نیازمند پیگیری است. <Link to={`/students/${student.id}/reports?settings=1`}>بررسی گزارش‌ها</Link></p>}
      {status.isError && <button className="btn btn-quiet" type="button" onClick={() => void status.refetch()}>بررسی دوبارهٔ گزارش</button>}
      <div className="student-overview-metrics">
        <dl><dt>مطالعهٔ این هفته</dt><dd>{stats.data ? formatMinutes(stats.data.total_minutes) : 'نامشخص'}</dd></dl>
        <dl><dt>روزهای گزارش‌شدهٔ هفته</dt><dd>{stats.data ? `${formatCount(stats.data.recorded_days)} از ${formatCount(stats.data.plan_days)} روز` : 'نامشخص'}</dd></dl>
        <dl><dt>پیشرفت برنامهٔ فعلی</dt><dd>{progress === undefined ? 'نامشخص / شروع‌نشده' : formatPct(progress)}</dd></dl>
      </div>
      {stats.isError && <p className="muted">خلاصهٔ مطالعه در دسترس نیست. <button className="btn btn-quiet" type="button" onClick={() => void stats.refetch()}>تلاش دوبارهٔ خلاصه</button></p>}
    </section>
    <section className="card section" aria-labelledby="student-current-plan-title">
      <h2 id="student-current-plan-title">{plan ? 'برنامهٔ فعلی' : 'آخرین برنامهٔ ارسال‌شده'}</h2>
      {plan ? <><p><JalaliDate iso={plan.start_date} /> تا <JalaliDate iso={plan.end_date} /></p><Link className="btn" to={`/plans/${plan.id}`}>مشاهدهٔ برنامهٔ فعلی</Link></> : latest ? <><p><JalaliDate iso={latest.start_date} /> تا <JalaliDate iso={latest.end_date} /> · {PLAN_STATUS_LABEL[latest.status]}</p><Link className="btn" to={`/plans/${latest.id}`}>مشاهدهٔ آخرین برنامه</Link></> : <p className="muted">{plans.isPending ? 'در حال بررسی برنامه‌ها…' : plans.isError ? 'اطلاعات برنامه‌ها در دسترس نیست.' : 'هنوز برنامه‌ای ارسال نشده است.'}</p>}
      {plan && today && today > plan.end_date && <p className="alert">بازهٔ برنامه تمام شده است. {status.data?.obligations.some(item => ['overdue', 'pending', 'reminder'].includes(item.state) && item.report_date <= today) ? <Link to={`/students/${student.id}/reports?settings=1`}>تعیین تکلیف گزارش‌ها</Link> : card?.active_plan?.plan_id === plan.id && card.active_plan.ready_to_close ? <Link to={`/plans/${plan.id}`}>بررسی و بستن برنامه</Link> : <Link to={`/plans/${plan.id}`}>بررسی وضعیت برنامه</Link>}</p>}
      <p><Link to={`/students/${student.id}/plans`}>همهٔ برنامه‌ها و ساخت برنامه</Link></p>
    </section>
  </>;
}

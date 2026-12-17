import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { useSearchParams } from 'react-router';
import { deadlineLabel } from '../../api/accountability';
import { getPlanReports, getStudentStats } from '../../api/analytics';
import { getPlan, listStudentPlans } from '../../api/plans';
import { qk } from '../../api/queryKeys';
import type { StatsScale, StudentDetail } from '../../api/types';
import { QueryState } from '../../components/QueryState';
import { ScalePicker } from '../../components/charts/ScalePicker';
import { StudyStatsView } from '../../components/charts/StudyStatsView';
import { isIsoDate } from '../../lib/dates';
import { formatJalali } from '../../lib/jalali';
import { ReportDays } from '../review/ReportsPage';
import { ReportingPolicySection } from './ReportingPolicySection';
import { useReportingPolicy } from './useReportingPolicy';
import { CounselorSpotlight } from '../../components/CounselorSpotlight';

export function StudentReportsSection({ student, active }: { student: StudentDetail; active: boolean }) {
  const [params, setParams] = useSearchParams();
  const settings = params.get('settings') === '1';
  const rawScale = params.get('scale');
  const scale: StatsScale = rawScale === 'day' || rawScale === 'month' ? rawScale : 'week';
  const rawDate = params.get('date');
  const date = rawDate !== null && isIsoDate(rawDate) ? rawDate : undefined;
  const stats = useQuery({ queryKey: qk.studentStats(student.id, scale, date), queryFn: () => getStudentStats(student.id, scale, date), placeholderData: keepPreviousData, staleTime: 0, enabled: active });
  const policy = useReportingPolicy(student.id, active);
  const plans = useQuery({ queryKey: qk.studentPlans(student.id), queryFn: () => listStudentPlans(student.id), enabled: active });
  const issued = plans.data?.filter(plan => plan.activated_at !== null) ?? [];
  const selected = issued.find(plan => String(plan.id) === params.get('plan')) ?? issued.find(plan => plan.id === student.active_plan?.id) ?? issued[0];
  function change(key: string, value?: string) { setParams(old => { const next = new URLSearchParams(old); if (value) next.set(key, value); else next.delete(key); return next; }, { replace: true }); }
  const todayDuty = policy.data?.obligations.find(duty => duty.report_date === policy.data?.today && duty.state !== 'cancelled');
  const deadline = todayDuty ? deadlineLabel(todayDuty.due_at) : policy.data ? `${String(Math.floor(policy.data.current_policy.deadline_minutes / 60)).padStart(2, '0')}:${String(policy.data.current_policy.deadline_minutes % 60).padStart(2, '0')}` : 'در حال بررسی…';
  return <>
    {active && <CounselorSpotlight id="report-deadline" title="راهنمای مهلت گزارش" autoShow steps={[{ id: 'deadline', target: '[data-tour="report-deadline"]', title: 'تنظیم مهلت گزارش', body: settings ? 'تنظیمات بازه؛ ساعت و الزام گزارش رو در فرم زیر مشخص کن و با دکمهٔ خود فرم ذخیره کن.' : 'برای مشخص‌کردن ساعت و الزام ارسال گزارش، این دکمه رو بزن. تاریخ اجرای تغییر هم در همین بخش نمایش داده می‌شه.', yieldOnClick: true }]} />}
    <section className="card section report-settings-bar" aria-label="مهلت ارسال گزارش">
      <div className="section-head"><h2>گزارش‌ها</h2><span>{policy.isError ? 'مهلت در دسترس نیست' : policy.data && !policy.data.current_policy.enabled ? 'الزام گزارش خاموش است' : `مهلت گزارش: ${deadline}`}</span><button data-tour="report-deadline" type="button" className="btn" aria-expanded={settings} aria-controls="student-report-settings" onClick={() => change('settings', settings ? undefined : '1')}>تنظیم مهلت گزارش</button></div>
      {policy.data?.pending_policy && <p className="muted">تغییر تنظیمات برای {formatJalali(policy.data.pending_policy.effective_date)} ثبت شده است.</p>}
      <div id="student-report-settings" hidden={!settings} className="student-workspace-panel"><ReportingPolicySection studentId={student.id} archived={student.is_archived} active={active && settings} /></div>
    </section>
    <QueryState query={stats}>{data => <div aria-busy={stats.isPlaceholderData}>
      <ScalePicker scale={data.scale} stats={data} onChange={(next, nextDate) => setParams(old => { const nextParams = new URLSearchParams(old); nextParams.set('scale', next); nextParams.set('date', nextDate); return nextParams; })} />
      <StudyStatsView stats={data} />
    </div>}</QueryState>
    <section className="card section" aria-labelledby="student-daily-records"><h2 id="student-daily-records">جزئیات گزارش‌های روزانه</h2>
      <QueryState query={plans} isEmpty={() => issued.length === 0} emptyText="هنوز برنامهٔ ارسال‌شده‌ای برای نمایش گزارش وجود ندارد.">{() => <>
        <div className="field"><label htmlFor="student-report-plan">برنامهٔ گزارش‌ها</label><select id="student-report-plan" value={selected?.id ?? ''} onChange={event => change('plan', event.target.value)}>{issued.map(plan => <option key={plan.id} value={plan.id}>{formatJalali(plan.start_date)} تا {formatJalali(plan.end_date)}</option>)}</select></div>
        {selected && <DailyRecords key={selected.id} planId={selected.id} active={active} />}
      </>}</QueryState>
    </section>
  </>;
}

function DailyRecords({ planId, active }: { planId: number; active: boolean }) {
  const plan = useQuery({ queryKey: qk.plan(planId), queryFn: () => getPlan(planId), enabled: active });
  const reports = useQuery({ queryKey: qk.reports(planId), queryFn: () => getPlanReports(planId), enabled: active });
  return <QueryState query={plan}>{detail => <QueryState query={reports}>{list => <ReportDays plan={detail} reports={list} />}</QueryState>}</QueryState>;
}

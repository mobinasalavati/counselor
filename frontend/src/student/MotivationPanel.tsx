import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { getMotivation, motivationKey, setGoal, type MotivationStatus } from '../api/motivation';
import { formatCount } from '../lib/format';
import { formatJalali } from '../lib/jalali';
import { ReportingWeek } from './ReportingWeek';
import { useReportingStatus } from './ReportingStatusContext';

const badgeLabels: Record<string, string> = { first_report: 'اولین گزارش به‌موقع', three_days: 'سه گزارش به‌موقع پشت‌سرهم', full_week: 'اولین هفتهٔ کامل و منظم' };
export function MotivationPanel({ showWeek = true }: { showWeek?: boolean }) {
  const client = useQueryClient();
  const query = useQuery({ queryKey: motivationKey, queryFn: getMotivation, retry: false, staleTime: 0, refetchOnWindowFocus: 'always' });
  const status = useReportingStatus();
  const [goalNotice, setGoalNotice] = useState(false);
  useEffect(() => { if (status?.today && query.data?.today && query.data.today !== status.today) void client.invalidateQueries({ queryKey: motivationKey }); }, [client, status?.today, query.data?.today]);
  const data = query.data;
  if (!data || (status && data.today !== status.today)) return <section className="card section motivation-panel" aria-label="گزارش‌هات، قدم‌به‌قدم"><h2>گزارش‌هات، قدم‌به‌قدم</h2><p className="muted">{query.isError ? 'فعلاً نتونستیم خلاصهٔ گزارش‌هات رو بگیریم. می‌تونی گزارشت رو مثل همیشه ثبت کنی.' : 'داریم خلاصهٔ گزارش‌هات رو آماده می‌کنیم…'}</p>{query.isError && <button className="btn btn-quiet" type="button" onClick={() => void query.refetch()}>دوباره امتحان کن</button>}</section>;
  const current = data.current;
  return <section className="card section motivation-panel" aria-labelledby="report-motivation-title">
    <h2 id="report-motivation-title">گزارش‌هات، قدم‌به‌قدم</h2>
    {query.isError && <p className="muted">اطلاعات تازه رو نتونستیم بگیریم؛ فعلاً آخرین خلاصهٔ ذخیره‌شده رو می‌بینی.</p>}
    <div className="motivation-goal">
      {current.target > 0 ? <>
        <p className="motivation-goal-count">{formatCount(current.progress)} از {formatCount(current.target)} گزارش به‌موقع این هفته</p>
        <progress max={current.target} value={Math.min(current.progress, current.target)} aria-label="پیشرفت هدف گزارش این هفته" />
        {current.progress >= current.target && <p className="motivation-success">به هدفت رسیدی! همین قدم‌های کوچیک رو ادامه بده.</p>}
      </> : <p className="muted">فعلاً برای این هفته هدف گزارش‌دادن نداری. هر گزارشی که ثبت کنی، به شناخت بهتر مسیرت کمک می‌کنه.</p>}
      {current.target_adjusted && <p className="muted">تعداد روزهای گزارش‌دادنت تغییر کرده؛ هدفت از {formatCount(current.requested_target)} به {formatCount(current.target)} گزارش رسیده.</p>}
    </div>
    {showWeek && <ReportingWeek start={current.start} today={data.today} />}
    <details className="motivation-details"><summary>بیشتر ببین</summary>
    <p className="muted">این هدف برای تمرین نظمه؛ گزارش روزهای دیگهٔ برنامه‌ات رو هم بفرست.</p>
    <section className="motivation-stats" aria-label="امتیازها و رکوردها">
      <dl><dt>امتیازهای تو</dt><dd>{formatCount(data.points)}</dd></dl>
      <dl><dt>روزهای پشت‌سرهم</dt><dd>{formatCount(data.streak)} روز</dd></dl>
      <dl><dt>بهترین رکوردت</dt><dd>{formatCount(data.best_streak)} روز</dd></dl>
    </section>
    {data.badges.length > 0 && <ul className="motivation-badges" aria-label="نشان‌هایی که گرفتی">{data.badges.map(badge => <li className="badge" key={badge.code}>{badgeLabels[badge.code] ?? badge.code}</li>)}</ul>}
    <p className="muted">یک روز جاافتاده، موفقیت‌های قبلیت رو پاک نمی‌کنه؛ از قدم بعدی ادامه بده.</p>
    {(current.eligible > 0 || (data.previous && data.previous.due > 0)) && <div className="motivation-week-summary">
      <h3>نگاهی به گزارش‌هات</h3>
      {current.due > 0 ? <p>از {formatCount(current.due)} روزی که تا حالا مهلت گزارشش تموم شده، {formatCount(current.on_time)} روز رو به‌موقع گزارش دادی.</p> : current.eligible > 0 && <p>هنوز مهلت اولین گزارش این هفته نرسیده؛ برای شروع فرصت داری.</p>}
      {data.previous && data.previous.due > 0 ? <>
        <p>هفتهٔ قبل: {formatCount(data.previous.on_time)} از {formatCount(data.previous.due)} روز رو به‌موقع گزارش دادی.</p>
        <p className="muted">این هفته هنوز ادامه داره؛ قدم‌به‌قدم جلو برو.</p>
        {data.previous.corrections > 0 && <p className="muted">بعد از پایان هفته، برای {formatCount(data.previous.corrections)} روز معافیت ثبت شد. عددهای هفتهٔ قبل مربوط به پایان همون هفته‌اند.</p>}
      </> : <p className="muted">وقتی اطلاعات هفتهٔ قبل کامل باشه، می‌تونی همین‌جا مسیرت رو مقایسه کنی.</p>}
    </div>}
    {goalNotice && <p role="status">زمان یا تعداد روزهای هدفت تغییر کرده؛ هدف تازه رو دوباره انتخاب کن.</p>}
    {data.goal_editable && <GoalEditor key={`${data.current.start}/${data.goal_week.start}`} data={data} onPeriodChange={setGoalNotice} />}
    <details className="motivation-help"><summary>امتیازها چطور حساب می‌شن؟</summary>
      <p>برای روزهایی که مشاورت گزارش رو الزامی کرده، هر گزارش به‌موقع یک امتیاز داره.</p>
      <p>گزارش صادقانهٔ «مطالعه نکردم» هم اگر به‌موقع باشه، امتیاز داره. روزهایی که گزارش الزامی ندارن، زنجیرهٔ گزارش‌های پشت‌سرهمت رو قطع نمی‌کنن.</p>
    </details>
    </details>
  </section>;
}

function GoalEditor({ data, onPeriodChange }: { data: MotivationStatus; onPeriodChange: (changed: boolean) => void }) {
  const client = useQueryClient();
  const [target, setTarget] = useState('');
  const [savedFor, setSavedFor] = useState<string | null>(null);
  const goal = data.goal_week;
  const requested = Number(target || goal.target);
  const selected = requested >= 1 && requested <= goal.eligible ? requested : Math.min(goal.target, goal.eligible);
  const valid = Number.isInteger(selected) && selected >= 1 && selected <= goal.eligible;
  const mutation = useMutation({ mutationFn: async () => {
    const fresh = await getMotivation();
    if (fresh.current.start !== data.current.start || fresh.goal_week.start !== goal.start || !fresh.goal_editable || selected > fresh.goal_week.eligible) {
      onPeriodChange(true); client.setQueryData(motivationKey, fresh); throw new Error('goal_period_changed');
    }
    return setGoal(selected);
  }, onSuccess: result => { onPeriodChange(false); client.setQueryData(motivationKey, result); setSavedFor(result.goal_week.start); } });
  return <>
    <form className="motivation-goal-form" onSubmit={event => { event.preventDefault(); if (valid && !mutation.isPending) { setSavedFor(null); mutation.mutate(); } }}>
      <div className="field"><label htmlFor="personal-report-goal">{goal.start === data.current.start ? 'هدف این هفته‌ات' : 'هدف هفتهٔ بعدت'}</label><select id="personal-report-goal" value={selected} disabled={mutation.isPending || !valid} onChange={event => { onPeriodChange(false); setTarget(event.target.value); }}>{Array.from({ length: goal.eligible }, (_, index) => index + 1).map(value => <option key={value} value={value}>{formatCount(value)} گزارش به‌موقع</option>)}</select><small>از {formatJalali(goal.start)} تا {formatJalali(goal.end)}</small></div>
      <button className="btn" type="submit" disabled={mutation.isPending || !valid}>ذخیره هدف</button>
    </form>
    {savedFor && <p role="status">هدفت برای هفتهٔ {formatJalali(savedFor)} ثبت شد.</p>}
    {mutation.isError && <p role="alert" className="alert">هدفت ذخیره نشد. دوباره تعداد گزارش‌ها رو انتخاب کن و امتحان کن.</p>}
  </>;
}

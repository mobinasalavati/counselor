import { useEffect, useRef, useState, type ReactNode } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Link, useLocation } from 'react-router';
import { deadlineLabel, getReportingStatus, reportingKey } from '../api/accountability';
import { isApiError } from '../api/errors';
import { formatJalali } from '../lib/jalali';
import { ObligationReport } from './ObligationReport';
import { ReportSummary } from './ReportSummary';
import { reportPath } from './paths';
import { studentErrorMessage } from './studentErrors';
import { useReportDrafts } from './ReportDrafts';
import { ReportingStatusContext } from './ReportingStatusContext';
import { nextTehranMidnight } from '../lib/dates';
import { motivationKey } from '../api/motivation';
import { sqk } from '../api/student';

export function ReportingGate({ children }: { children: ReactNode }) {
  const client = useQueryClient();
  const location = useLocation();
  const route = `${location.pathname}${location.search}${location.hash}`;
  const [verifiedRoute, setVerifiedRoute] = useState('');
  const { notice, receipt, clearReceipt } = useReportDrafts();
  const lastRoute = useRef(route);
  const lastToday = useRef<string | null>(null);
  const query = useQuery({ queryKey: reportingKey, queryFn: getReportingStatus, staleTime: 0, retry: false, refetchOnWindowFocus: 'always' });
  const [expired, setExpired] = useState(false);
  const [chosen, setChosen] = useState<number | null>(null);
  const refetch = query.refetch;
  useEffect(() => {
    if (lastRoute.current !== route) {
      lastRoute.current = route;
      clearReceipt();
    }
    let active = true;
    setExpired(true);
    void refetch().then(result => { if (active && !result.isError) { setVerifiedRoute(route); setExpired(false); } });
    return () => { active = false; };
  }, [route, refetch, clearReceipt]);
  useEffect(() => {
    if (!query.data || query.isError) return;
    setExpired(false);
    const next = query.data.next_check_at;
    const midnight = nextTehranMidnight(query.data.server_time);
    const transition = next ? Math.min(Date.parse(next), midnight) : midnight;
    if (!Number.isFinite(transition)) return;
    const delay = Math.max(0, transition - Date.parse(query.data.server_time) - (Date.now() - query.dataUpdatedAt));
    const timer = window.setTimeout(() => { setExpired(true); void client.invalidateQueries({ queryKey: reportingKey }); }, Math.min(delay + 20, 2_147_000_000));
    return () => window.clearTimeout(timer);
  }, [client, query.data, query.dataUpdatedAt, query.isError]);
  useEffect(() => {
    const today = query.data?.today;
    if (!today || query.isError) return;
    const previous = lastToday.current;
    lastToday.current = today;
    if (previous && previous !== today) {
      for (const queryKey of [motivationKey, sqk.plan, sqk.reports, ['student', 'stats']]) void client.invalidateQueries({ queryKey });
    }
  }, [client, query.data?.today, query.isError]);
  useEffect(() => client.getQueryCache().subscribe(event => {
    if (event.type === 'updated' && event.action.type === 'error' && isApiError(event.query.state.error, 'report_required')) {
      setExpired(true); void client.invalidateQueries({ queryKey: reportingKey });
    }
  }), [client]);
  if (query.isError) return <div className="page-status"><p role="alert">{studentErrorMessage(query.error)}</p><button className="btn" type="button" onClick={() => void refetch().then(result => { if (!result.isError) { setVerifiedRoute(route); setExpired(false); } })}>بررسی دوباره</button></div>;
  if (!query.data || expired || verifiedRoute !== route) return <p role="status">در حال بررسی وضعیت گزارش‌ها…</p>;
  const status = query.data;
  const overdue = status.obligations.filter(o => o.state === 'overdue');
  const selected = overdue.find(o => o.id === chosen) ?? overdue[0];
  return <ReportingStatusContext.Provider value={status}>
    {notice && <p className="alert" role="status">{notice}</p>}
    {receipt && <ReportSummary report={receipt.report} tasks={receipt.tasks} />}
    {status.blocked && selected ? <section className="section" aria-labelledby="report-recovery-title">
      <h1 id="report-recovery-title">گزارش‌های منتظر شما</h1>
      <p>برای ادامهٔ استفاده از برنامه، گزارش‌های معوق را ثبت کن. گزارش واقعی، حتی اگر مطالعه نکرده‌ای، به مشاورت کمک می‌کند.</p>
      <p className="muted">گزارش دیرهنگام پس از ارسال نهایی قابل ویرایش نیست.</p>
      <div className="report-obligation-list">{overdue.map(o => <button className={`btn ${o.id === selected.id ? 'btn-primary' : 'btn-quiet'}`} type="button" key={o.id} onClick={() => setChosen(o.id)}>{formatJalali(o.report_date)}</button>)}</div>
      <ObligationReport key={selected.id} id={selected.id} />
    </section> : <>
      {status.reminder && <p className="alert" role="status">مهلت گزارش {formatJalali(status.reminder.report_date)} تا ساعت {deadlineLabel(status.reminder.due_at)} است. {!(location.pathname === '/me' && status.reminder.report_date === status.today) && <Link to={reportPath(status.reminder.report_date)}>ثبت گزارش</Link>}</p>}
      {status.current_policy.enabled && <p className="muted">مهلت گزارش شبانه: ساعت {String(Math.floor(status.current_policy.deadline_minutes / 60)).padStart(2, '0')}:{String(status.current_policy.deadline_minutes % 60).padStart(2, '0')} به وقت تهران</p>}
      {children}
    </>}
  </ReportingStatusContext.Provider>;
}

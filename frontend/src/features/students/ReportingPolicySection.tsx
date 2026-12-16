import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState, type FormEvent } from 'react';
import { deadlineLabel, obligationStateLabel, policyKey, setReportingPolicy, waiveReports, type ReportingStatus } from '../../api/accountability';
import { errorMessage } from '../../api/errors';
import { ConfirmDialog } from '../../components/ConfirmDialog';
import { QueryState } from '../../components/QueryState';
import { formatJalali } from '../../lib/jalali';
import { formatCount } from '../../lib/format';
import { useReportingPolicy } from './useReportingPolicy';

export function ReportingPolicySection({ studentId, archived, active = true }: { studentId: number; archived: boolean; active?: boolean }) {
  const query = useReportingPolicy(studentId, active);
  return <section className="card section" aria-labelledby="nightly-policy-title"><h2 id="nightly-policy-title">گزارش شبانه</h2><QueryState query={query}>{status => <PolicyControls key={studentId} studentId={studentId} archived={archived} status={status} />}</QueryState></section>;
}
function PolicyControls({ studentId, archived, status }: { studentId: number; archived: boolean; status: ReportingStatus }) {
  const client = useQueryClient();
  const policy = status.pending_policy ?? status.current_policy;
  const [enabled, setEnabled] = useState(policy.enabled);
  const [time, setTime] = useState(`${String(Math.floor(policy.deadline_minutes / 60)).padStart(2, '0')}:${String(policy.deadline_minutes % 60).padStart(2, '0')}`);
  const [selected, setSelected] = useState<number[]>([]);
  const [reason, setReason] = useState('');
  const [confirming, setConfirming] = useState(false);
  const [saved, setSaved] = useState(false);
  const [dirty, setDirty] = useState(false);
  useEffect(() => { if (!dirty) { setEnabled(policy.enabled); setTime(`${String(Math.floor(policy.deadline_minutes / 60)).padStart(2, '0')}:${String(policy.deadline_minutes % 60).padStart(2, '0')}`); } }, [dirty, policy.enabled, policy.deadline_minutes]);
  async function refresh(next: ReportingStatus) { await client.cancelQueries({ queryKey: policyKey(studentId) }); client.setQueryData(policyKey(studentId), next); void client.invalidateQueries({ queryKey: ['dashboard'] }); }
  const cancelRead = () => client.cancelQueries({ queryKey: policyKey(studentId) });
  const save = useMutation({ mutationFn: () => { const [h, m] = time.split(':').map(Number); return setReportingPolicy(studentId, enabled, h * 60 + m); }, onMutate: cancelRead, onSuccess: async next => { await refresh(next); setDirty(false); setSaved(true); } });
  const waive = useMutation({ mutationFn: () => waiveReports(studentId, selected, reason), onMutate: cancelRead, onSuccess: async next => { await refresh(next); setSelected([]); setReason(''); setConfirming(false); } });
  const open = status.obligations.filter(o => ['pending', 'reminder', 'overdue'].includes(o.state) && o.report_date <= status.today);
  const visible = status.obligations.filter(o => o.state !== 'cancelled' && o.report_date <= status.today);
  function submit(e: FormEvent) { e.preventDefault(); setSaved(false); save.mutate(); }
  return <>
    <p>وضعیت امروز: {status.current_policy.enabled ? 'گزارش شبانه الزامی است.' : 'الزام گزارش خاموش است.'}</p>
    {status.pending_policy && <p className="alert" role="status">از {formatJalali(status.pending_policy.effective_date)}: {status.pending_policy.enabled ? `گزارش الزامی، ساعت ${String(Math.floor(status.pending_policy.deadline_minutes / 60)).padStart(2, '0')}:${String(status.pending_policy.deadline_minutes % 60).padStart(2, '0')}` : 'الزام گزارش خاموش می‌شود.'}</p>}
    {!archived && <form onSubmit={submit} className="reporting-policy-form">
      <label><input type="checkbox" checked={enabled} onChange={e => { setDirty(true); setEnabled(e.target.checked); }} /> الزام گزارش شبانه برای این دانش‌آموز</label>
      <div className="field"><label htmlFor={`deadline-${studentId}`}>آخرین ساعت ارسال گزارش</label><input id={`deadline-${studentId}`} type="time" dir="ltr" min="00:01" max="23:59" required value={time} onChange={e => { setDirty(true); setTime(e.target.value); }} /><p className="muted">به وقت تهران؛ تغییر از فردا اعمال می‌شود. گزارش‌های قبلی تعیین تکلیف خودشان را حفظ می‌کنند.</p></div>
      <button className="btn btn-primary" type="submit" disabled={save.isPending}>ذخیره تنظیمات گزارش</button>
      {saved && <p role="status">تنظیمات ذخیره شد.</p>}{save.error && <p role="alert" className="alert">{errorMessage(save.error)}</p>}
    </form>}
    <p>گزارش معوق: {formatCount(status.overdue_count)} · نیازمند تعیین تکلیف پیش از بستن برنامه: {formatCount(open.length)}</p>
    {status.adherence_pct !== null && <p className="muted">پایبندی به مهلت در برنامهٔ فعلی: {status.adherence_pct.toLocaleString('fa-IR')}٪؛ مستقل از درصد انجام تکالیف.</p>}
    {visible.length > 0 && <ul className="report-obligation-list">{visible.map(o => <li key={o.id}>
      {open.some(item => item.id === o.id) ? <label><input type="checkbox" checked={selected.includes(o.id)} onChange={e => setSelected(old => e.target.checked ? [...old, o.id] : old.filter(id => id !== o.id))} /> {formatJalali(o.report_date)}</label> : <span>{formatJalali(o.report_date)}</span>}
      {' · '}{obligationStateLabel[o.state]}{' · '}{deadlineLabel(o.due_at)}{o.waiver_reason && <p className="muted">دلیل معافیت: {o.waiver_reason}</p>}
    </li>)}</ul>}
    {open.length > 0 && <div className="reporting-waiver"><div className="field"><label htmlFor={`waiver-${studentId}`}>دلیل معافیت از گزارش</label><textarea id={`waiver-${studentId}`} maxLength={1000} value={reason} onChange={e => setReason(e.target.value)} /></div><button className="btn btn-quiet" type="button" disabled={selected.length === 0 || !reason.trim()} onClick={() => setConfirming(true)}>معاف کردن روزهای انتخاب‌شده</button></div>}
    <ConfirmDialog open={confirming} title="معافیت از گزارش" confirmLabel="ثبت معافیت" busy={waive.isPending} error={waive.error ? errorMessage(waive.error) : undefined} onConfirm={() => waive.mutate()} onCancel={() => { if (!waive.isPending) setConfirming(false); }}><p>برای {formatCount(selected.length)} روز معافیت با دلیل «{reason}» ثبت می‌شود. این کار گزارش مطالعه یا زمان ساختگی ایجاد نمی‌کند.</p></ConfirmDialog>
  </>;
}

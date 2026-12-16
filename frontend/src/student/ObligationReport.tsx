import { useEffect, useState, useRef, type FormEvent } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { deadlineLabel, getObligationForm, obligationKey, reportingKey, submitObligation, type ActivityKind, type ObligationForm, type ObligationInput } from '../api/accountability';
import { isApiError } from '../api/errors';
import { sqk } from '../api/student';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { QueryState } from '../components/QueryState';
import { formatJalali } from '../lib/jalali';
import { ReportTaskFields } from './ReportTaskFields';
import { ReportReadOnly } from './ReportReadOnly';
import { buildReportInput, initialValues } from './reportForm';
import { useReportDrafts, type ReportDraft } from './ReportDrafts';
import { studentErrorMessage } from './studentErrors';
import { formatCount, formatMinutes, formatNumber } from '../lib/format';
import { UNIT_LABEL } from '../lib/labels';
import type { Report } from '../api/types';
import { useReportingStatus } from './ReportingStatusContext';
import { usePersistentReportDraft } from './usePersistentReportDraft';
import { DraftStatus } from './DraftStatus';
import { FeedbackReceipt } from '../components/ReportFeedback';
import { motivationKey } from '../api/motivation';
import { FirstReportGuide } from './FirstReportGuide';
import { useFirstReport } from './useFirstReport';

export function ObligationReport({ id }: { id: number }) {
  const client = useQueryClient();
  const today = useReportingStatus()?.today;
  const query = useQuery({ queryKey: obligationKey(id), queryFn: () => getObligationForm(id), staleTime: 0 });
  useEffect(() => { if (today !== undefined) void client.invalidateQueries({ queryKey: obligationKey(id) }); }, [client, id, today]);
  return <QueryState query={query} errorText={studentErrorMessage}>{form => <NightlyForm key={id} id={id} form={form} />}</QueryState>;
}
function NightlyForm({ id, form }: { id: number; form: ObligationForm }) {
  const client = useQueryClient();
  const { drafts, put, drop, announce } = useReportDrafts();
  const key = `${form.obligation.plan_id}/${form.obligation.report_date}`;
  const [draft, setDraft] = useState<ReportDraft>(() => ({ kind: drafts[key]?.kind ?? (form.report?.activity_kind === 'no_study' || form.report?.activity_kind === 'unassigned' ? form.report.activity_kind : 'tasks'), taskRevision: drafts[key]?.taskRevision ?? form.task_revision, reportRevision: drafts[key]?.reportRevision ?? form.report?.revision ?? 0, values: drafts[key]?.values ?? initialValues(form.tasks, form.report ?? undefined), tasks: drafts[key]?.tasks ?? form.tasks }));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [failure, setFailure] = useState<string | null>(null);
  const [confirm, setConfirm] = useState<ObligationInput | null>(null);
  const [busy, setBusy] = useState(false);
  const [previousDraft, setPreviousDraft] = useState<ReportDraft | null>(null);
  const persistence = usePersistentReportDraft({ planId: form.obligation.plan_id, date: form.obligation.report_date, draft, onRestore: restored => { setDraft(restored); put(key, restored); }, active: form.editable && !busy, hasLocalDraft: drafts[key] !== undefined });
  const sending = useRef(false);
  const firstReport = useFirstReport(form.report === null && form.editable);
  const changed = (draft.taskRevision !== undefined && draft.taskRevision !== form.task_revision) || (draft.reportRevision !== undefined && draft.reportRevision !== (form.report?.revision ?? 0));
  function update(patch: Partial<ReportDraft>) { const next = { ...draft, ...patch }; setDraft(next); put(key, next); setFailure(null); }
  function reviewFresh() {
    setPreviousDraft(draft);
    const values: ReportDraft['values'] = { ...initialValues(form.tasks, form.report ?? undefined), note: draft.values.note ?? '' };
    for (const task of form.tasks) {
      const old = draft.tasks?.find(t => t.id === task.id);
      if (!old || old.subject_id !== task.subject_id || old.subject_name !== task.subject_name || old.title !== task.title || old.unit !== task.unit || old.task_type !== task.task_type) continue;
      for (const [field, value] of Object.entries(draft.values)) if (field.startsWith(`${task.id}.`)) values[field] = value;
    }
    update({ values, tasks: form.tasks, taskRevision: form.task_revision, reportRevision: form.report?.revision ?? 0 });
  }
  async function finish(saved: Report) {
    const accepted: ReportDraft = { kind: saved.activity_kind === 'no_study' || saved.activity_kind === 'unassigned' ? saved.activity_kind : 'tasks', values: initialValues(form.tasks, saved), tasks: form.tasks, taskRevision: form.task_revision, reportRevision: saved.revision ?? 1 };
    persistence.markSubmitted(accepted, saved.revision ?? 1); setDraft(accepted);
    drop(key); setConfirm(null); announce(`گزارش ${formatJalali(saved.report_date)} ثبت شد.`, { report: saved, tasks: form.tasks });
    void client.invalidateQueries({ queryKey: motivationKey });
    await client.invalidateQueries({ queryKey: obligationKey(id) });
    await client.invalidateQueries({ queryKey: reportingKey });
    await Promise.all([client.invalidateQueries({ queryKey: sqk.plan }), client.invalidateQueries({ queryKey: sqk.reports }), client.invalidateQueries({ queryKey: ['student', 'stats'] })]);
  }
  function matches(saved: Report, input: ObligationInput) {
    return saved.activity_kind === input.activity_kind && (saved.note ?? '') === (input.note ?? '').trim() && saved.entries.length === input.entries.length && input.entries.every(entry => {
      const found = saved.entries.find(e => e.task_id === entry.task_id);
      return found && (found.amount ?? null) === ('amount' in entry ? entry.amount : null) && (found.correct ?? null) === ('correct' in entry ? entry.correct : null) && (found.wrong ?? null) === ('wrong' in entry ? entry.wrong : null) && (found.blank ?? null) === ('blank' in entry ? entry.blank : null) && found.minutes === entry.minutes;
    });
  }
  function prepare(e: FormEvent) {
    e.preventDefault(); setFailure(null);
    const result = buildReportInput(draft.kind === 'tasks' ? form.tasks : [], draft.values);
    setErrors(result.errors);
    if (!result.input) return;
    if (draft.kind === 'tasks' && result.input.entries.length === 0) { setFailure('مقدار یا زمان مطالعه را وارد کن؛ اگر مطالعه نداشتی گزینهٔ مربوط را انتخاب کن.'); return; }
    if (draft.kind !== 'tasks' && !draft.values.note?.trim()) { setFailure('توضیح گزارش را وارد کن.'); return; }
    setConfirm({ ...result.input, activity_kind: draft.kind ?? 'tasks', task_revision: draft.taskRevision ?? form.task_revision, report_revision: draft.reportRevision ?? form.report?.revision ?? 0 });
  }
  async function send() {
    if (!confirm || sending.current) return;
    sending.current = true; setBusy(true);
    try {
      const saved = await submitObligation(id, confirm); await finish(saved);
    } catch (err) {
      if (isApiError(err) && ['network_error', 'gateway_timeout', 'backend_unavailable'].includes(err.code)) {
        try {
          const checked = await getObligationForm(id); client.setQueryData(obligationKey(id), checked);
          if (checked.report && matches(checked.report, confirm)) { await finish(checked.report); return; }
        } catch { /* Preserve the draft until a receipt can be verified. */ }
        setFailure('نتیجهٔ ارسال مشخص نیست. ورودی‌ها حفظ شده‌اند؛ پس از برقراری ارتباط دوباره تلاش کن. ارسال مجدد همین محتوا گزارش تکراری نمی‌سازد.');
      } else { setFailure(studentErrorMessage(err)); }
      setConfirm(null);
      if (isApiError(err) && ['report_tasks_changed', 'report_changed', 'report_finalized'].includes(err.code)) await client.invalidateQueries({ queryKey: obligationKey(id) });
    } finally { sending.current = false; setBusy(false); }
  }
  return <div className="nightly-report card section">
    <h2>گزارش {formatJalali(form.obligation.report_date)}</h2>
    <p className="muted">مهلت: ساعت {deadlineLabel(form.obligation.due_at)} به وقت تهران</p>
    {failure && <p role="alert" className="alert">{failure}</p>}
    {form.editable && form.report?.feedback?.review && <FeedbackReceipt value={form.report.feedback} />}
    {form.editable && <FirstReportGuide first={firstReport} nightly />}
    {!form.editable ? <>{form.report && <ReportReadOnly report={form.report} tasks={form.tasks} />}<p>این گزارش قابل ویرایش نیست.</p></> : <form onSubmit={prepare} onBlur={() => void persistence.save()}>
      <DraftStatus persistence={persistence} draft={draft} />
      {changed && <div role="alert" className="alert"><p>اطلاعات برنامه یا گزارش تغییر کرده است. با باز کردن نسخهٔ تازه، مقادیر تسک‌های بدون تغییر حفظ می‌شوند و ورودی‌های قبلی برای مرور در دسترس می‌مانند.</p><button type="button" className="btn" onClick={reviewFresh}>باز کردن نسخهٔ تازه</button></div>}
      {previousDraft && <details><summary>مشاهدهٔ ورودی‌های قبل از تغییر</summary><ul>{previousDraft.tasks?.map(task => <li key={task.id}>{task.subject_name} — {task.title} ({UNIT_LABEL[task.unit]}): {task.task_type === 'study' ? `مقدار ${previousDraft.values[`${task.id}.amount`] ?? '۰'}` : `درست ${previousDraft.values[`${task.id}.correct`] ?? '۰'}، غلط ${previousDraft.values[`${task.id}.wrong`] ?? '۰'}، نزده ${previousDraft.values[`${task.id}.blank`] ?? '۰'}`}؛ ساعت {previousDraft.values[`${task.id}.hours`] ?? '۰'}، دقیقه {previousDraft.values[`${task.id}.minutes`] ?? '۰'}</li>)}</ul></details>}
      <div className="field"><label htmlFor={`kind-${id}`}>وضعیت مطالعه</label><select id={`kind-${id}`} value={draft.kind ?? 'tasks'} disabled={busy || changed} onChange={e => update({ kind: e.target.value as ActivityKind })}><option value="tasks">طبق تسک‌های برنامه مطالعه کردم</option><option value="no_study">مطالعه نداشتم</option><option value="unassigned">خارج از تسک‌های برنامه مطالعه کردم</option></select></div>
      {draft.kind === 'tasks' && form.tasks.map(task => <ReportTaskFields key={task.id} task={task} values={draft.values} errors={errors} readOnly={busy || changed} onChange={(field, value) => update({ values: { ...draft.values, [field]: value } })} />)}
      <div className="field"><label htmlFor={`note-${id}`}>توضیح گزارش</label><textarea id={`note-${id}`} maxLength={2000} value={draft.values.note ?? ''} readOnly={busy} onChange={e => update({ values: { ...draft.values, note: e.target.value } })} /></div>
      <p className="muted">{draft.kind === 'unassigned' ? 'این توضیح ثبت می‌شود؛ زمان نامشخص را صفر حساب نمی‌کنیم.' : 'اگر مشکلی داشتی، همین‌جا برای مشاورت بنویس.'}</p>
      <button type="submit" className="btn btn-primary" disabled={busy || changed}>ثبت گزارش</button>
    </form>}
    <ConfirmDialog open={confirm !== null} title="ارسال گزارش شبانه" confirmLabel="تأیید و ارسال" busy={busy} onConfirm={() => void send()} onCancel={() => { if (!busy) setConfirm(null); }}>
      <p>گزارش {formatJalali(form.obligation.report_date)}؛ اگر مهلت گذشته باشد، این ارسال نهایی خواهد بود.</p>
      {confirm && <><p>{confirm.activity_kind === 'no_study' ? 'مطالعه نداشتم؛ زمان مطالعه صفر' : confirm.activity_kind === 'unassigned' ? 'مطالعه خارج از تسک‌ها؛ زمان نامشخص' : 'مطالعه طبق تسک‌های برنامه'}</p><ul>{confirm.entries.map(entry => { const task = form.tasks.find(t => t.id === entry.task_id); return <li key={entry.task_id}>{task?.subject_name} — {task?.title}: {'amount' in entry ? `${formatNumber(entry.amount)} ${task ? UNIT_LABEL[task.unit] : ''}` : `درست ${formatCount(entry.correct)}، غلط ${formatCount(entry.wrong)}، نزده ${formatCount(entry.blank)}`} · زمان: {formatMinutes(entry.minutes)}</li>; })}</ul>{confirm.note && <p className="report-note">توضیح: {confirm.note}</p>}</>}
    </ConfirmDialog>
  </div>;
}

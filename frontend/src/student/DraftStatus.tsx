import type { ReportDraft } from './ReportDrafts';
import type { DraftPersistence } from './usePersistentReportDraft';
import { ReportReadOnly } from './ReportReadOnly';

export function DraftPreview({ draft }: { draft: ReportDraft }) {
  return <div className="draft-preview">
    {draft.values.note && <p>{draft.values.note}</p>}
    <ul>{draft.tasks?.map(task => <li key={task.id}>{task.subject_name} — {task.title}: {task.task_type === 'study' ? `مقدار ${draft.values[`${task.id}.amount`] ?? '—'}` : `درست ${draft.values[`${task.id}.correct`] ?? '—'}، غلط ${draft.values[`${task.id}.wrong`] ?? '—'}، نزده ${draft.values[`${task.id}.blank`] ?? '—'}`} · زمان: {draft.values[`${task.id}.hours`] ?? '—'} ساعت و {draft.values[`${task.id}.minutes`] ?? '—'} دقیقه</li>)}</ul>
  </div>;
}
export function DraftStatus({ persistence, draft }: { persistence: DraftPersistence; draft: ReportDraft }) {
  const { phase, conflict } = persistence;
  return <div className="draft-status">
    <p className="muted" role="status">{phase === 'saved' ? 'پیش‌نویس روی سرور ذخیره شد.' : phase === 'saving' ? 'در حال ذخیرهٔ پیش‌نویس…' : phase === 'pending' ? 'تغییرات در انتظار ذخیرهٔ پیش‌نویس است.' : phase === 'loading' ? 'در حال بررسی پیش‌نویس…' : phase === 'error' ? 'ذخیرهٔ پیش‌نویس تأیید نشد؛ ورودی‌های این تب حفظ شده‌اند.' : 'پیش‌نویس با گزارش نهایی تفاوت دارد؛ برای ارسال باید گزارش را ثبت کنی.'}</p>
    {phase === 'error' && !conflict && <button className="btn btn-quiet" type="button" onClick={persistence.retry}>تلاش دوبارهٔ پیش‌نویس</button>}
    {conflict && <div className="alert" role="alert"><p>نسخهٔ دیگری ذخیره شده است. پیش از ادامه هر دو را مرور کن.</p>
      <details><summary>نسخهٔ من</summary><DraftPreview draft={draft} /></details>
      <details open><summary>نسخهٔ ذخیره‌شده در دستگاه دیگر</summary>{conflict.draft ? <DraftPreview draft={conflict.draft.data} /> : conflict.report ? <ReportReadOnly report={conflict.report} tasks={draft.tasks ?? []} /> : <p>گزارش نهایی تغییر کرده است؛ قبل از بازنویسی، نسخهٔ تازهٔ گزارش را بررسی کن.</p>}</details>
      <div className="row-actions"><button type="button" className="btn" onClick={() => persistence.choose(true)}>نگه‌داشتن نسخهٔ من</button>{(conflict.draft || conflict.report) && <button type="button" className="btn" onClick={() => persistence.choose(false)}>{conflict.draft ? 'استفاده از نسخهٔ ذخیره‌شده' : 'استفاده از گزارش ثبت‌شده'}</button>}</div>
    </div>}
  </div>;
}

import { useQueryClient, useQuery } from '@tanstack/react-query';
import { type FormEvent, useCallback, useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router';
import { isApiError } from '../api/errors';
import { getMyPlan, listMyReports, putMyReport, sqk } from '../api/student';
import type { Report, ReportInput, StudentPlan } from '../api/types';
import { STUDENT_APP_NAME, useDocumentTitle } from '../app/useDocumentTitle';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { AppIcon } from '../components/AppIcon';
import { StudyArtwork } from '../components/StudyArtwork';
import { FieldMessage, fieldProps } from '../components/FieldMessage';
import { QueryState } from '../components/QueryState';
import { formatJalali } from '../lib/jalali';
import { STUDENT_HOME } from './paths';
import { dayLabel, isReportable, reportFor } from './planView';
import { ReportReadOnly } from './ReportReadOnly';
import { ReportTaskFields } from './ReportTaskFields';
import { FirstReportGuide } from './FirstReportGuide';
import { useFirstReport } from './useFirstReport';
import {
  buildReportInput,
  initialValues,
  mapServerErrors,
  type FieldValues,
} from './reportForm';
import { studentErrorMessage } from './studentErrors';
import { useReportingStatus } from './ReportingStatusContext';
import { ObligationReport } from './ObligationReport';
import { useReportDrafts, type ReportDraft } from './ReportDrafts';
import { usePersistentReportDraft } from './usePersistentReportDraft';
import { DraftStatus } from './DraftStatus';
import { FeedbackReceipt } from '../components/ReportFeedback';
import { motivationKey } from '../api/motivation';

const HOME = { to: STUDENT_HOME, label: 'بازگشت به برنامه' };
const GENERIC_TITLE = 'گزارش روزانه';
const LOCKED_TEXT = 'مهلت ثبت این روز تمام شده است';

function dayTitle(date: string, today: string): string {
  const label = dayLabel(date, today);
  const jalali = formatJalali(date, { weekday: true });
  return `گزارش ${label === jalali ? jalali : `${label} — ${jalali}`}`;
}

export function ReportPage() {
  const { date = '' } = useParams();
  const status = useReportingStatus();
  const obligation = status?.obligations.find(o => o.report_date === date && o.state !== 'cancelled');
  return obligation ? <ObligationReport id={obligation.id} key={obligation.id} /> : <LegacyReportPage />;
}

function LegacyReportPage() {
  const { date = '' } = useParams();
  const plan = useQuery({ queryKey: sqk.plan, queryFn: getMyPlan });
  const reports = useQuery({ queryKey: sqk.reports, queryFn: listMyReports });

  const noPlan = isApiError(plan.error, 'plan_not_active') && plan.error.status === 409;
  const reportable = plan.data !== undefined && !noPlan && isReportable(plan.data, date);
  const title = reportable && plan.data ? dayTitle(date, plan.data.today) : GENERIC_TITLE;
  useDocumentTitle(title, STUDENT_APP_NAME);

  // The last failed save of this day. It lives here, above the form / empty / not-reportable switch,
  // because the refetch that follows a 409 or a date error can close the form and take its own
  // alert with it; the student must still read why the report was not saved.
  const [saveFailure, setSaveFailure] = useState<{ date: string; message: string } | null>(null);
  const failure = saveFailure?.date === date ? saveFailure.message : null;
  const onSaveFailed = useCallback(
    (message: string | null) => setSaveFailure(message === null ? null : { date, message }),
    [date],
  );
  const failureAlert =
    failure !== null ? (
      <p className="alert" role="alert">
        {failure}
      </p>
    ) : null;

  return (
    <>
      <Link className="back-link" to={STUDENT_HOME}>
        <AppIcon name="arrow" />برنامهٔ من
      </Link>
      <div className="report-intro">
        <div>
          <p className="eyebrow"><AppIcon name="leaf" /> یک قدم برای شناخت مسیرت</p>
          <h1>{title}</h1>
          <p className="muted">این روز را مرور کن؛ همین قدم‌های کوچک ارزشمندند.</p>
        </div>
        <StudyArtwork variant="report" />
      </div>
      {noPlan ? (
        <div className="page-status">
          {failureAlert}
          <p>هنوز برنامهٔ فعالی برای شما ثبت نشده است.</p>
          {failureAlert !== null ? <Link to={HOME.to}>{HOME.label}</Link> : null}
        </div>
      ) : (
        <QueryState query={plan} home={HOME} errorText={studentErrorMessage}>
          {(p) =>
            isReportable(p, date) ? (
              <QueryState query={reports} home={HOME} errorText={studentErrorMessage}>
                {(list) => (
                  <ReportForm
                    key={date}
                    plan={p}
                    reports={list}
                    date={date}
                    onSaveFailed={onSaveFailed}
                  />
                )}
              </QueryState>
            ) : (
              <QueryState query={reports} home={HOME} errorText={studentErrorMessage}>
                {(list) => {
                  const saved = reportFor(list, p.plan.id, date);
                  return saved !== undefined ? (
                    <div className="page-status">
                      {failure !== LOCKED_TEXT ? failureAlert : null}
                      <p className="alert">{`${LOCKED_TEXT}.`}</p>
                      <ReportReadOnly report={saved} tasks={p.tasks} />
                      <Link to={HOME.to}>{HOME.label}</Link>
                    </div>
                  ) : (
                    <div className="page-status">
                      {failureAlert}
                      <p>برای این روز نمی‌توان گزارش ثبت کرد.</p>
                      <Link to={HOME.to}>{HOME.label}</Link>
                    </div>
                  );
                }}
              </QueryState>
            )
          }
        </QueryState>
      )}
    </>
  );
}

/**
 * The form of one day. Its values are initialized once (the page keys it by date), so a background
 * refetch of the plan or the reports never overwrites what the student has typed.
 */
function ReportForm({
  plan,
  reports,
  date,
  onSaveFailed,
}: {
  plan: StudentPlan;
  reports: Report[];
  date: string;
  /** Hands the message of a failed save (or `null` when a new save starts) to the page. */
  onSaveFailed: (message: string | null) => void;
}) {
  const firstReport = useFirstReport(reports.length === 0);
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const existing = reportFor(reports, plan.plan.id, date);
  const { drafts, put, drop } = useReportDrafts();
  const draftKey = `${plan.plan.id}/${date}`;
  const [draft, setLocalDraft] = useState<ReportDraft>(() => drafts[draftKey] ?? { values: initialValues(plan.tasks, existing), reportRevision: existing?.revision ?? (existing ? 1 : 0), tasks: plan.tasks });
  const values = draft.values;
  function setValues(update: FieldValues | ((old: FieldValues) => FieldValues)) { const next = { ...draft, values: typeof update === 'function' ? update(values) : update }; setLocalDraft(next); put(draftKey, next); }
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const persistence = usePersistentReportDraft({ planId: plan.plan.id, date, draft, onRestore: restored => { setLocalDraft(restored); put(draftKey, restored); }, active: !pending, hasLocalDraft: drafts[draftKey] !== undefined });
  const [confirming, setConfirming] = useState<ReportInput | null>(null);
  const sending = useRef(false);
  const formRef = useRef<HTMLFormElement>(null);
  const [focusRequest, setFocusRequest] = useState(0);

  useEffect(() => {
    if (focusRequest === 0) return;
    formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
  }, [focusRequest]);

  function change(key: string, value: string) {
    setValues((prev) => ({ ...prev, [key]: value }));
    setErrors((prev) => {
      if (!(key in prev)) return prev;
      const { [key]: _removed, ...rest } = prev;
      return rest;
    });
    setErrors((prev) => {
      if (!('minutes_total' in prev) || !/\.(hours|minutes)$/.test(key)) return prev;
      const { minutes_total: _total, ...rest } = prev;
      return rest;
    });
  }

  async function send(input: ReportInput) {
    if (sending.current) return;
    sending.current = true;
    setPending(true);
    setFormError(null);
    setErrors({});
    onSaveFailed(null);
    let saved: Report;
    try {
      saved = await putMyReport(date, { ...input, report_revision: draft.reportRevision ?? 0 });
      persistence.markSubmitted({ ...draft, values: initialValues(plan.tasks, saved), reportRevision: saved.revision ?? 1 }, saved.revision ?? 1);
      drop(draftKey);
    } catch (err) {
      const mapped = mapServerErrors(err, input);
      setFocusRequest((n) => n + 1);
      setErrors(mapped.fields);
      setFormError(mapped.form);
      if (mapped.form !== null) onSaveFailed(mapped.form);
      if ((isApiError(err, 'plan_not_active') && err.status === 409) || hasDateError(err)) {
        void queryClient.invalidateQueries({ queryKey: sqk.plan });
      }
      sending.current = false;
      setPending(false);
      return;
    }
    // Refetch before leaving so the today page and a reopened form never show the old numbers.
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: sqk.plan }),
      queryClient.invalidateQueries({ queryKey: sqk.reports }),
      // A prefix match: the previous-plans list and every plan archive show this report too.
      queryClient.invalidateQueries({ queryKey: sqk.plans }),
      // The charts page: its totals and bars change with this report.
      queryClient.invalidateQueries({ queryKey: ['student', 'stats'] }),
    ]);
    void queryClient.invalidateQueries({ queryKey: motivationKey });
    navigate(STUDENT_HOME, { state: { notice: `گزارش ${formatJalali(date)} ثبت شد.`, reportReceipt: saved } });
  }

  function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (sending.current) return;
    const { input, errors: found } = buildReportInput(plan.tasks, values);
    setFormError(null);
    if (input === undefined) {
      setFocusRequest((n) => n + 1);
      setErrors(found);
      return;
    }
    setErrors({});
    if (input.entries.length === 0 && input.note === null) {
      setConfirming(input);
      return;
    }
    void send(input);
  }

  function onConfirm() {
    const input = confirming;
    setConfirming(null);
    if (input !== null) void send(input);
  }

  return (
    <>
      {existing !== undefined ? (
        <p className="student-replace">
          این روز قبلاً ثبت شده؛ با ذخیره، گزارش قبلی جایگزین می‌شود.
        </p>
      ) : null}
      {existing?.feedback?.review ? <FeedbackReceipt value={existing.feedback} /> : null}
      <FirstReportGuide first={firstReport} />
      <form ref={formRef} className="form student-report-form" onSubmit={onSubmit} onBlur={() => void persistence.save()} noValidate>
        <DraftStatus persistence={persistence} draft={draft} />
        {plan.tasks.map((task) => (
          <ReportTaskFields
            key={task.id}
            task={task}
            values={values}
            errors={errors}
            readOnly={pending}
            onChange={change}
          />
        ))}
        <div className="field card report-note-card">
          <label htmlFor="report-note"><AppIcon name="edit" /> یادداشت (اختیاری)</label>
          <textarea
            {...fieldProps('report-note', errors.note)}
            rows={3}
            readOnly={pending}
            value={values.note ?? ''}
            onChange={(e) => change('note', e.target.value)}
          />
          <FieldMessage id="report-note" message={errors.note} />
        </div>
        {errors.minutes_total !== undefined ? (
          <p className="alert" role="alert">
            {errors.minutes_total}
          </p>
        ) : null}
        {formError !== null ? (
          <p className="alert" role="alert">
            {formError}
          </p>
        ) : null}
        <div className="report-submit">
          <p><AppIcon name="leaf" /> این گزارش کمک می‌کنه مشاورت بهتر همراهت باشه.</p>
          <button type="submit" className="btn btn-primary" disabled={pending}>
            <AppIcon name={pending ? 'edit' : 'check'} />
            {pending ? 'در حال ثبت…' : 'ثبت گزارش'}
          </button>
        </div>
      </form>
      <ConfirmDialog
        open={confirming !== null}
        title="ثبت روز بدون مطالعه"
        confirmLabel="ثبت"
        onConfirm={onConfirm}
        onCancel={() => setConfirming(null)}
      >
        <p>هیچ مقداری وارد نشده است. این روز به‌عنوان روز بدون مطالعه ثبت شود؟</p>
      </ConfirmDialog>
    </>
  );
}

function hasDateError(err: unknown): boolean {
  if (!isApiError(err)) return false;
  const fields = err.details.fields;
  return typeof fields === 'object' && fields !== null && 'date' in fields;
}

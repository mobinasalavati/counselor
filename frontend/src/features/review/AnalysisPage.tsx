import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { getAnalysis } from '../../api/analytics';
import { errorMessage, isApiError } from '../../api/errors';
import { getPlan } from '../../api/plans';
import { qk } from '../../api/queryKeys';
import type { PlanAnalysis, PlanDetail, SubjectAnalysis } from '../../api/types';
import { NotFoundPage } from '../../app/NotFoundPage';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { useIdParam } from '../../app/useIdParam';
import { JalaliDate } from '../../components/JalaliDate';
import { Count, Pct, Score } from '../../components/Num';
import { QueryState } from '../../components/QueryState';
import { RouteNotice } from '../../components/RouteNotice';
import { formatCount } from '../../lib/format';
import { BASELINE_LABEL, PRIORITY_LABEL, TREND_LABEL } from '../../lib/labels';
import { StatusChip } from '../../components/StatusChip';

const NOT_STORED =
  'این تحلیل هنگام بستن ذخیره نشده و اکنون از داده‌های خام محاسبه شده است؛ روزهای پس از پایان واقعی برنامه هم در شمار روزها آمده‌اند.';

export function AnalysisPage() {
  const planId = useIdParam('planId');
  if (planId === null) return <NotFoundPage />;
  return <AnalysisView key={planId} planId={planId} />;
}

function AnalysisView({ planId }: { planId: number }) {
  useDocumentTitle('تحلیل برنامه');
  const analysis = useQuery({
    queryKey: qk.analysis(planId),
    queryFn: () => getAnalysis(planId),
  });
  const plan = useQuery({ queryKey: qk.plan(planId), queryFn: () => getPlan(planId) });

  return (
    <>
      <nav aria-label="مسیر" className="breadcrumb">
        <Link to={`/plans/${planId}`}>بازگشت به برنامه</Link>
      </nav>
      <h1>تحلیل برنامه</h1>
      <RouteNotice />
      {analysis.data === undefined && isApiError(analysis.error, 'plan_not_completed') ? (
        <div className="page-status">
          <p className="alert" role="alert">
            {errorMessage(analysis.error)}
          </p>
        </div>
      ) : (
        <QueryState query={analysis}>
          {(data) => (
            <QueryState query={plan}>
              {(detail) => <AnalysisBody analysis={data} plan={detail} />}
            </QueryState>
          )}
        </QueryState>
      )}
    </>
  );
}

function AnalysisBody({ analysis, plan }: { analysis: PlanAnalysis; plan: PlanDetail }) {
  const hasNotes = analysis.subjects.some((s) => s.ai_notes !== null);
  return (
    <>
      {!analysis.stored && <p className="note-block">{NOT_STORED}</p>}

      <section aria-labelledby="summary-heading" className="card section">
        <h2 id="summary-heading">خلاصه</h2>
        <dl className="profile-list">
          <dt>وضعیت</dt>
          <dd>
            <StatusChip color={analysis.status_color} />
          </dd>
          <dt>پیشرفت کل</dt>
          <dd>
            <Pct value={analysis.overall_completion_pct} />
          </dd>
          <dt>پایبندی به گزارش‌دهی</dt>
          <dd>
            <Pct value={analysis.adherence_pct} /> ·{' '}
            <span>
              {formatCount(analysis.reported_days)} از {formatCount(analysis.plan_days)} روز
            </span>
          </dd>
          <dt>بازهٔ برنامه</dt>
          <dd>
            <JalaliDate iso={plan.start_date} /> تا <JalaliDate iso={plan.end_date} />
          </dd>
        </dl>
        {plan.planned_end_date !== null && (
          <p>
            پایان واقعی: <JalaliDate iso={plan.end_date} /> — پایان برنامه‌ریزی‌شده:{' '}
            <JalaliDate iso={plan.planned_end_date} />
          </p>
        )}
        <p className="row-actions">
          <Link to={`/plans/${plan.id}/reports`}>گزارش‌های روزانه</Link>
        </p>
      </section>

      <section aria-labelledby="ai-heading" className="card section">
        <h2 id="ai-heading">تحلیل کیفی</h2>
        {analysis.ai_summary !== null && analysis.ai_summary !== '' ? (
          <p className="plain-text">{analysis.ai_summary}</p>
        ) : (
          <p className="muted">تحلیل کیفی هنوز در دسترس نیست</p>
        )}
      </section>

      <section aria-labelledby="subjects-heading" className="card section">
        <h2 id="subjects-heading">درس‌ها</h2>
        {analysis.subjects.length === 0 ? (
          <p className="page-status">درسی در این برنامه نبود</p>
        ) : (
          <div className="table-wrap">
            <table className="table">
              <caption className="sr-only">تحلیل درس‌های برنامه</caption>
              <thead>
                <tr>
                  <th scope="col">درس</th>
                  <th scope="col">سطح اولیه</th>
                  <th scope="col">تکمیل</th>
                  <th scope="col">درصد تست</th>
                  <th scope="col">سؤال کارشده</th>
                  <th scope="col">روند</th>
                  <th scope="col">اولویت</th>
                  {hasNotes && <th scope="col">یادداشت تحلیل</th>}
                </tr>
              </thead>
              <tbody>
                {analysis.subjects.map((subject) => (
                  <SubjectRow
                    key={subject.subject_id}
                    subject={subject}
                    studentId={plan.student_id}
                    showNotes={hasNotes}
                  />
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </>
  );
}

function SubjectRow({
  subject,
  studentId,
  showNotes,
}: {
  subject: SubjectAnalysis;
  studentId: number;
  showNotes: boolean;
}) {
  const high = subject.priority === 'high';
  return (
    <tr className={high ? 'row-priority-high' : undefined}>
      <th scope="row">
        <Link to={`/students/${studentId}/subjects/${subject.subject_id}/history`}>
          {subject.subject_name}
        </Link>
      </th>
      <td>{BASELINE_LABEL[subject.baseline_level]}</td>
      <td>
        <Pct value={subject.completion_pct} />
      </td>
      <td>
        <Score value={subject.score_pct} />
      </td>
      <td>
        <Count value={subject.attempted_total} />
      </td>
      <td>{TREND_LABEL[subject.trend]}</td>
      <td>
        {high ? (
          <>
            <strong>{PRIORITY_LABEL.high}</strong> <span className="priority-flag">نیازمند توجه</span>
          </>
        ) : (
          PRIORITY_LABEL[subject.priority]
        )}
      </td>
      {showNotes && <td className="plain-text">{subject.ai_notes ?? '—'}</td>}
    </tr>
  );
}

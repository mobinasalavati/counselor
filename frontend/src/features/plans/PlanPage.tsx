import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { getPlan } from '../../api/plans';
import { qk } from '../../api/queryKeys';
import { getStudent, listSubjects } from '../../api/students';
import type { PlanDetail, StudentDetail } from '../../api/types';
import { NotFoundPage } from '../../app/NotFoundPage';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { useIdParam } from '../../app/useIdParam';
import { QueryState } from '../../components/QueryState';
import { RouteNotice } from '../../components/RouteNotice';
import { CopyMessagePanel } from './CopyMessagePanel';
import { PlanActions } from './PlanActions';
import { PlanHeader } from './PlanHeader';
import { TaskEditor } from './TaskEditor';
import { TaskTable } from './TaskTable';
import { StudentReportLinks } from '../progress/StudentReportLinks';
import { PlanExplanationEditor } from './PlanExplanationEditor';

export function PlanPage() {
  const planId = useIdParam('planId');
  if (planId === null) return <NotFoundPage />;
  // Keyed so no local state (an open dialog or editor) carries over to another plan.
  return <PlanDetailView key={planId} planId={planId} />;
}

function PlanDetailView({ planId }: { planId: number }) {
  const plan = useQuery({ queryKey: qk.plan(planId), queryFn: () => getPlan(planId) });
  const studentId = plan.data?.student_id;
  const student = useQuery({
    queryKey: qk.student(studentId ?? 0),
    queryFn: () => getStudent(studentId as number),
    enabled: studentId !== undefined,
  });
  const name = student.data?.name;
  useDocumentTitle(name === undefined ? 'برنامه' : `برنامهٔ ${name}`);

  return (
    <>
      {name !== undefined && studentId !== undefined && (
        <nav aria-label="مسیر" className="breadcrumb">
          <Link to={`/students/${studentId}`}>{name}</Link>
        </nav>
      )}
      <h1>{name === undefined ? 'برنامه' : `برنامهٔ ${name}`}</h1>
      {studentId !== undefined && <StudentReportLinks studentId={studentId} planId={planId} />}
      <RouteNotice />
      <QueryState query={plan}>
        {(detail) => (
          <QueryState query={student}>
            {(owner) => <PlanBody plan={detail} student={owner} />}
          </QueryState>
        )}
      </QueryState>
    </>
  );
}

function PlanBody({ plan, student }: { plan: PlanDetail; student: StudentDetail }) {
  const archived = student.is_archived;
  const editable = (plan.status === 'draft' || plan.status === 'active') && !archived;
  const subjects = useQuery({
    queryKey: qk.subjects(plan.student_id, false),
    queryFn: () => listSubjects(plan.student_id, false),
    enabled: editable,
  });
  const activeSubjects = subjects.data ?? [];

  return (
    <>
      <PlanHeader plan={plan} canEdit={!archived} />
      <PlanActions plan={plan} archivedStudent={archived} />
      <PlanExplanationEditor planId={plan.id} editable={editable} contentVersion={JSON.stringify([plan.start_date, plan.end_date, plan.tasks])} />
      {plan.status === 'active' && <CopyMessagePanel planId={plan.id} />}
      {plan.status === 'completed' && <p className="row-actions">
          <Link to={`/plans/${plan.id}/analysis`}>تحلیل برنامه</Link>
      </p>}
      <section aria-labelledby="tasks-heading" className="card section">
        <h2 id="tasks-heading">تسک‌ها</h2>
        {editable && plan.status === 'active' && (
          <p className="muted">
            تغییرات ذخیره‌شده در برنامهٔ دانش‌آموز هم نمایش داده می‌شوند. تسک دارای گزارش را
            می‌توانید از نظر عنوان، هدف و وزن ویرایش کنید؛ حذف یا تغییر درس، نوع و واحد آن ممکن نیست.
          </p>
        )}
        <TaskTable
          tasks={plan.tasks}
          editable={editable}
          subjects={activeSubjects}
          studentId={plan.student_id}
        />
      </section>
      {editable && (
        <QueryState query={subjects}>
          {(list) => (
            <TaskEditor planId={plan.id} studentId={plan.student_id} subjects={list} />
          )}
        </QueryState>
      )}
    </>
  );
}

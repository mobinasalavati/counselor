import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { type FormEvent, useId, useState } from 'react';
import { Link, useNavigate } from 'react-router';
import { errorMessage } from '../../api/errors';
import { createPlan, listStudentPlans } from '../../api/plans';
import { qk } from '../../api/queryKeys';
import type { ISODate, Plan } from '../../api/types';
import { JalaliDate } from '../../components/JalaliDate';
import { QueryState } from '../../components/QueryState';
import { addDays, tehranToday } from '../../lib/dates';
import { PLAN_STATUS_LABEL } from '../../lib/labels';
import {
  checkRange,
  DateRangeFields,
  type RangeErrors,
  rangeServerErrors,
} from './DateRangeFields';
import { daysText, invalidatePlan } from './planUtils';

/**
 * The student's plans, newest first (the server's order), each linking to its page. A new draft can be
 * started unless the student is archived or already has one (then the draft is linked instead).
 */
export function StudentPlansSection({
  studentId,
  archivedStudent,
}: {
  studentId: number;
  archivedStudent: boolean;
}) {
  const [creating, setCreating] = useState(false);
  const plans = useQuery({
    queryKey: qk.studentPlans(studentId),
    queryFn: () => listStudentPlans(studentId),
  });
  const draft = plans.data?.find((p) => p.status === 'draft');
  // The buttons wait for the list: whether a draft exists decides which one is offered.
  const canWrite = plans.data !== undefined && !archivedStudent;

  return (
    <section aria-labelledby="plans-heading" className="card section">
      <div className="section-head">
        <h2 id="plans-heading">برنامه‌ها</h2>
        {canWrite && draft !== undefined && (
          <Link className="btn" to={`/plans/${draft.id}`}>
            ادامهٔ ویرایش پیش‌نویس
          </Link>
        )}
        {canWrite && draft === undefined && !creating && (
          <button type="button" className="btn btn-primary" onClick={() => setCreating(true)}>
            برنامهٔ جدید
          </button>
        )}
      </div>
      {creating && canWrite && draft === undefined && (
        <NewPlanForm studentId={studentId} onCancel={() => setCreating(false)} />
      )}
      <QueryState
        query={plans}
        isEmpty={(list) => list.length === 0}
        emptyText="هنوز برنامه‌ای ساخته نشده است"
      >
        {(list) => <PlansTable plans={list} />}
      </QueryState>
    </section>
  );
}

function PlansTable({ plans }: { plans: Plan[] }) {
  return (
    <div className="table-wrap">
      <table className="table">
        <caption className="sr-only">برنامه‌های دانش‌آموز</caption>
        <thead>
          <tr>
            <th scope="col">بازه</th>
            <th scope="col">وضعیت</th>
            <th scope="col">طول</th>
          </tr>
        </thead>
        <tbody>
          {plans.map((plan) => (
            <tr key={plan.id}>
              <th scope="row">
                <Link to={`/plans/${plan.id}`}>
                  <JalaliDate iso={plan.start_date} /> تا <JalaliDate iso={plan.end_date} />
                </Link>
                {plan.planned_end_date !== null && (
                  <p className="hint muted">
                    پایان برنامه‌ریزی‌شده: <JalaliDate iso={plan.planned_end_date} />
                  </p>
                )}
              </th>
              <td>{PLAN_STATUS_LABEL[plan.status]}</td>
              <td>{daysText(plan.start_date, plan.end_date)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function NewPlanForm({ studentId, onCancel }: { studentId: number; onCancel: () => void }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const uid = useId();
  const [start, setStart] = useState<ISODate | ''>(() => tehranToday());
  const [end, setEnd] = useState<ISODate | ''>(() => addDays(tehranToday(), 13));
  const [clientErrors, setClientErrors] = useState<RangeErrors>({});

  const create = useMutation({
    mutationFn: (range: { start_date: ISODate; end_date: ISODate }) =>
      createPlan(studentId, range),
    onSuccess: async (plan) => {
      navigate(`/plans/${plan.id}`);
      await invalidatePlan(queryClient, plan.id, studentId);
    },
  });

  function edit(apply: () => void) {
    if (create.isError) create.reset();
    setClientErrors({});
    apply();
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (create.isPending) return;
    const errors = checkRange(start, end);
    setClientErrors(errors);
    if (start === '' || end === '' || Object.keys(errors).length > 0) return;
    create.mutate({ start_date: start, end_date: end });
  }

  const server = rangeServerErrors(create.error);
  const errors: RangeErrors = {
    start_date: clientErrors.start_date ?? server.start_date,
    end_date: clientErrors.end_date ?? server.end_date,
  };
  const generalError =
    create.error && server.start_date === undefined && server.end_date === undefined
      ? errorMessage(create.error)
      : undefined;

  return (
    <form className="form plan-new" aria-label="برنامهٔ جدید" onSubmit={submit} noValidate>
      <DateRangeFields
        idPrefix={uid}
        start={start}
        end={end}
        onStart={(iso) => edit(() => setStart(iso))}
        onEnd={(iso) => edit(() => setEnd(iso))}
        errors={errors}
      />
      {generalError && (
        <p className="alert" role="alert">
          {generalError}
        </p>
      )}
      <div className="row-actions">
        <button type="submit" className="btn btn-primary" disabled={create.isPending}>
          ساخت برنامه
        </button>
        <button type="button" className="btn btn-quiet" disabled={create.isPending} onClick={onCancel}>
          انصراف
        </button>
      </div>
    </form>
  );
}

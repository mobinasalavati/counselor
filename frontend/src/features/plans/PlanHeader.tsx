import { useMutation, useQueryClient } from '@tanstack/react-query';
import { type FormEvent, useId, useState } from 'react';
import { Link } from 'react-router';
import { errorMessage } from '../../api/errors';
import { patchPlan } from '../../api/plans';
import type { ISODate, Plan } from '../../api/types';
import { JalaliDate } from '../../components/JalaliDate';
import { PLAN_STATUS_LABEL } from '../../lib/labels';
import {
  checkRange,
  DateRangeFields,
  type RangeErrors,
  rangeServerErrors,
} from './DateRangeFields';
import { daysText, invalidatePlan, planMutationKey } from './planUtils';

/**
 * The plan's status, range and length, the planned end of a plan closed early, a link to the plan it
 * was built from and, for a draft or active plan (of a student who is not archived), the date editor.
 */
export function PlanHeader({ plan, canEdit }: { plan: Plan; canEdit: boolean }) {
  const [editing, setEditing] = useState(false);
  const editable = canEdit && (plan.status === 'draft' || plan.status === 'active');

  return (
    <section aria-labelledby="plan-info-heading" className="card section">
      <h2 id="plan-info-heading">مشخصات برنامه</h2>
      <dl className="profile-list">
        <dt>وضعیت</dt>
        <dd>{PLAN_STATUS_LABEL[plan.status]}</dd>
        <dt>شروع</dt>
        <dd>
          <JalaliDate iso={plan.start_date} />
        </dd>
        <dt>پایان</dt>
        <dd>
          <JalaliDate iso={plan.end_date} />
        </dd>
        <dt>طول</dt>
        <dd>{daysText(plan.start_date, plan.end_date)}</dd>
      </dl>
      {plan.planned_end_date !== null && (
        <p>
          پایان واقعی: <JalaliDate iso={plan.end_date} /> — پایان برنامه‌ریزی‌شده:{' '}
          <JalaliDate iso={plan.planned_end_date} />
        </p>
      )}
      {plan.previous_plan_id !== null && (
        <p>
          <Link to={`/plans/${plan.previous_plan_id}`}>برنامهٔ قبلی</Link>
        </p>
      )}
      {editable &&
        (editing ? (
          <DatesForm plan={plan} onDone={() => setEditing(false)} />
        ) : (
          <p>
            <button type="button" className="btn" onClick={() => setEditing(true)}>
              ویرایش تاریخ‌ها
            </button>
          </p>
        ))}
    </section>
  );
}

function DatesForm({ plan, onDone }: { plan: Plan; onDone: () => void }) {
  const queryClient = useQueryClient();
  const uid = useId();
  const [start, setStart] = useState<ISODate | ''>(plan.start_date);
  const [end, setEnd] = useState<ISODate | ''>(plan.end_date);
  const [clientErrors, setClientErrors] = useState<RangeErrors>({});

  const patch = useMutation({
    mutationKey: planMutationKey(plan.id),
    mutationFn: (range: { start_date: ISODate; end_date: ISODate }) => patchPlan(plan.id, range),
    onSuccess: () => invalidatePlan(queryClient, plan.id, plan.student_id),
  });

  function edit(apply: () => void) {
    if (patch.isError) patch.reset();
    setClientErrors({});
    apply();
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (patch.isPending) return;
    const errors = checkRange(start, end);
    setClientErrors(errors);
    if (start === '' || end === '' || Object.keys(errors).length > 0) return;
    try {
      await patch.mutateAsync({ start_date: start, end_date: end });
    } catch {
      // Shown through `patch.error`.
      return;
    }
    onDone();
  }

  const server = rangeServerErrors(patch.error);
  const errors: RangeErrors = {
    start_date: clientErrors.start_date ?? server.start_date,
    end_date: clientErrors.end_date ?? server.end_date,
  };
  const generalError =
    patch.error && server.start_date === undefined && server.end_date === undefined
      ? errorMessage(patch.error)
      : undefined;

  return (
    <form className="form plan-dates" aria-label="ویرایش تاریخ‌ها" onSubmit={submit} noValidate>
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
        <button type="submit" className="btn btn-primary" disabled={patch.isPending}>
          ذخیرهٔ تاریخ‌ها
        </button>
        <button type="button" className="btn btn-quiet" disabled={patch.isPending} onClick={onDone}>
          انصراف
        </button>
      </div>
    </form>
  );
}

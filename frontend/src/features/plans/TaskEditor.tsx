import { useMutation, useQueryClient } from '@tanstack/react-query';
import { type FormEvent, useId, useRef, useState } from 'react';
import { Link } from 'react-router';
import { fieldErrors } from '../../api/errors';
import { createTasks } from '../../api/plans';
import type { Subject, TaskInput, TaskType, Unit } from '../../api/types';
import { FieldMessage, fieldProps } from '../../components/FieldMessage';
import { formatCount } from '../../lib/format';
import { invalidatePlan, planMutationKey } from './planUtils';
import {
  batchGeneralError,
  checkTask,
  SubjectOptions,
  type TaskDraft,
  type TaskErrors,
  TypeOptions,
  UnitOptions,
  withType,
} from './taskFields';

interface DraftRow extends TaskDraft {
  key: number;
}

/**
 * The draft's add-tasks form: any number of rows sent as ONE `POST /plans/:id/tasks`. A 400 marks the
 * failing rows (`tasks[<i>].<field>`); any edit of the rows clears it, since it refers to positions.
 */
export function TaskEditor({
  planId,
  studentId,
  subjects,
}: {
  planId: number;
  studentId: number;
  subjects: Subject[];
}) {
  const queryClient = useQueryClient();
  const uid = useId();
  const nextKey = useRef(1);
  const makeRow = (): DraftRow => ({
    key: nextKey.current++,
    subjectId: '',
    title: '',
    type: 'study',
    unit: 'page',
    target: '',
    weight: '1',
  });
  const [rows, setRows] = useState<DraftRow[]>(() => [makeRow()]);
  const [clientErrors, setClientErrors] = useState<Record<number, TaskErrors>>({});

  const batch = useMutation({
    mutationKey: planMutationKey(planId),
    mutationFn: (items: TaskInput[]) => createTasks(planId, items),
    onSuccess: async () => {
      setRows([makeRow()]);
      await invalidatePlan(queryClient, planId, studentId);
    },
  });

  function change(update: (current: DraftRow[]) => DraftRow[]) {
    if (batch.isError) batch.reset();
    setClientErrors({});
    setRows(update);
  }

  function updateRow(key: number, next: (row: DraftRow) => DraftRow) {
    change((current) => current.map((r) => (r.key === key ? next(r) : r)));
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (batch.isPending) return;
    const errors: Record<number, TaskErrors> = {};
    const items: TaskInput[] = [];
    for (const row of rows) {
      const checked = checkTask(row);
      if (checked.input === undefined) errors[row.key] = checked.errors;
      else items.push(checked.input);
    }
    setClientErrors(errors);
    if (Object.keys(errors).length > 0) return;
    batch.mutate(items);
  }

  if (subjects.length === 0) {
    return (
      <section aria-labelledby="add-tasks-heading" className="card section">
        <h2 id="add-tasks-heading">افزودن تسک</h2>
        <p>
          این دانش‌آموز درس فعالی ندارد؛ ابتدا در{' '}
          <Link to={`/students/${studentId}`}>صفحهٔ دانش‌آموز</Link> درس تعریف کنید.
        </p>
      </section>
    );
  }

  const generalError = batchGeneralError(batch.error);

  return (
    <section aria-labelledby="add-tasks-heading" className="card section">
      <h2 id="add-tasks-heading">افزودن تسک</h2>
      <form className="form" onSubmit={submit} noValidate>
        <div className="subject-rows">
          {rows.map((row, i) => {
            const errors: TaskErrors = {
              ...fieldErrors(batch.error, `tasks[${i}].`),
              ...clientErrors[row.key],
            };
            const id = (field: string) => `${uid}-${row.key}-${field}`;
            const n = formatCount(i + 1);
            return (
              <fieldset key={row.key} className="subject-row task-row">
                <legend>{`ردیف ${n}`}</legend>
                <div className="field">
                  <label htmlFor={id('subject')}>درس</label>
                  <select
                    {...fieldProps(id('subject'), errors.subject_id)}
                    value={row.subjectId}
                    onChange={(e) => updateRow(row.key, (r) => ({ ...r, subjectId: e.target.value }))}
                  >
                    <SubjectOptions subjects={subjects} placeholder />
                  </select>
                  <FieldMessage id={id('subject')} message={errors.subject_id} />
                </div>
                <div className="field">
                  <label htmlFor={id('title')}>عنوان</label>
                  <input
                    {...fieldProps(id('title'), errors.title)}
                    type="text"
                    autoComplete="off"
                    value={row.title}
                    onChange={(e) => updateRow(row.key, (r) => ({ ...r, title: e.target.value }))}
                  />
                  <FieldMessage id={id('title')} message={errors.title} />
                </div>
                <div className="field">
                  <label htmlFor={id('type')}>نوع</label>
                  <select
                    {...fieldProps(id('type'), errors.task_type)}
                    value={row.type}
                    onChange={(e) =>
                      updateRow(row.key, (r) => ({
                        ...withType(r, e.target.value as TaskType),
                        key: r.key,
                      }))
                    }
                  >
                    <TypeOptions />
                  </select>
                  <FieldMessage id={id('type')} message={errors.task_type} />
                </div>
                <div className="field">
                  <label htmlFor={id('unit')}>واحد</label>
                  <select
                    {...fieldProps(id('unit'), errors.unit)}
                    value={row.unit}
                    onChange={(e) =>
                      updateRow(row.key, (r) => ({ ...r, unit: e.target.value as Unit }))
                    }
                  >
                    <UnitOptions type={row.type} />
                  </select>
                  <FieldMessage id={id('unit')} message={errors.unit} />
                </div>
                <div className="field">
                  <label htmlFor={id('target')}>هدف</label>
                  <input
                    {...fieldProps(id('target'), errors.target_value)}
                    type="text"
                    inputMode="decimal"
                    autoComplete="off"
                    value={row.target}
                    onChange={(e) => updateRow(row.key, (r) => ({ ...r, target: e.target.value }))}
                  />
                  <FieldMessage id={id('target')} message={errors.target_value} />
                </div>
                <div className="field">
                  <label htmlFor={id('weight')}>وزن</label>
                  <input
                    {...fieldProps(id('weight'), errors.weight)}
                    type="text"
                    inputMode="numeric"
                    autoComplete="off"
                    value={row.weight}
                    onChange={(e) => updateRow(row.key, (r) => ({ ...r, weight: e.target.value }))}
                  />
                  <FieldMessage id={id('weight')} message={errors.weight} />
                </div>
                <div className="subject-row-remove">
                  <button
                    type="button"
                    className="btn btn-quiet"
                    disabled={rows.length === 1 || batch.isPending}
                    onClick={() => change((current) => current.filter((r) => r.key !== row.key))}
                  >
                    حذف ردیف <span className="sr-only">{n}</span>
                  </button>
                </div>
              </fieldset>
            );
          })}
        </div>
        {generalError && (
          <p className="alert" role="alert">
            {generalError}
          </p>
        )}
        <div className="row-actions">
          <button
            type="button"
            className="btn"
            disabled={batch.isPending}
            onClick={() => change((current) => [...current, makeRow()])}
          >
            افزودن ردیف
          </button>
          <button type="submit" className="btn btn-primary" disabled={batch.isPending}>
            افزودن تسک‌ها
          </button>
        </div>
      </form>
    </section>
  );
}

import { errorMessage, fieldErrors, isApiError } from '../../api/errors';
import type { Subject, TaskInput, TaskType, Unit } from '../../api/types';
import { parseLatinNumber } from '../../lib/digits';
import { TASK_TYPE_LABEL, UNIT_LABEL, UNITS_FOR_TYPE } from '../../lib/labels';

/** A task as typed in a form: every field is the raw control value. */
export interface TaskDraft {
  subjectId: string;
  title: string;
  type: TaskType;
  unit: Unit;
  target: string;
  weight: string;
}

export type TaskErrors = Partial<Record<keyof TaskInput, string>>;

const TYPE_OPTIONS = Object.entries(TASK_TYPE_LABEL) as Array<[TaskType, string]>;

export function unitsFor(type: TaskType): readonly Unit[] {
  return UNITS_FOR_TYPE[type];
}

/** The draft with a new type; the unit falls back to the type's first unit when it no longer fits. */
export function withType(draft: TaskDraft, type: TaskType): TaskDraft {
  const units = unitsFor(type);
  return { ...draft, type, unit: units.includes(draft.unit) ? draft.unit : (units[0] as Unit) };
}

/** Client checks of a task; the input is set only when there is no error. */
export function checkTask(draft: TaskDraft): { errors: TaskErrors; input?: TaskInput } {
  const errors: TaskErrors = {};
  const subjectId = Number(draft.subjectId);
  if (draft.subjectId === '' || !Number.isSafeInteger(subjectId)) {
    errors.subject_id = 'درس را انتخاب کنید';
  }
  const title = draft.title.trim();
  if (title === '') errors.title = 'این فیلد الزامی است';
  const target = parseLatinNumber(draft.target);
  if (target === null) errors.target_value = 'عدد معتبر وارد کنید';
  else if (target <= 0) errors.target_value = 'باید بزرگ‌تر از صفر باشد';
  const weight = parseLatinNumber(draft.weight);
  if (weight === null || !Number.isInteger(weight) || weight < 1 || weight > 100) {
    errors.weight = 'عدد صحیح بین ۱ تا ۱۰۰ وارد کنید';
  }
  if (Object.keys(errors).length > 0) return { errors };
  return {
    errors,
    input: {
      subject_id: subjectId,
      title,
      task_type: draft.type,
      target_value: target as number,
      unit: draft.unit,
      weight: weight as number,
    },
  };
}

/** The message(s) of a batch failure that belong to no row (`body: 'too_many'`, a 409, a network error). */
export function batchGeneralError(error: unknown): string | undefined {
  if (error === null || error === undefined) return undefined;
  if (isApiError(error, 'validation_failed')) {
    const fields = fieldErrors(error);
    const keys = Object.keys(fields);
    if (keys.length === 0) return errorMessage(error);
    const rest = keys.filter((key) => !key.startsWith('tasks['));
    return rest.length === 0 ? undefined : rest.map((key) => fields[key]).join('؛ ');
  }
  return errorMessage(error);
}

/** Options of the active subjects, plus `extra` (a task's archived subject) when it is not among them. */
export function SubjectOptions({
  subjects,
  extra,
  placeholder,
}: {
  subjects: Subject[];
  extra?: { id: number; name: string };
  placeholder?: boolean;
}) {
  const missing = extra !== undefined && !subjects.some((s) => s.id === extra.id);
  return (
    <>
      {placeholder && <option value="">انتخاب درس</option>}
      {subjects.map((s) => (
        <option key={s.id} value={s.id}>
          {s.name}
        </option>
      ))}
      {missing && <option value={extra.id}>{extra.name}</option>}
    </>
  );
}

export function TypeOptions() {
  return (
    <>
      {TYPE_OPTIONS.map(([value, label]) => (
        <option key={value} value={value}>
          {label}
        </option>
      ))}
    </>
  );
}

export function UnitOptions({ type }: { type: TaskType }) {
  return (
    <>
      {unitsFor(type).map((unit) => (
        <option key={unit} value={unit}>
          {UNIT_LABEL[unit]}
        </option>
      ))}
    </>
  );
}

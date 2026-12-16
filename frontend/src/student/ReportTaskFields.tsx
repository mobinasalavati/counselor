import type { StudentPlanTask } from '../api/types';
import { FieldMessage, fieldProps } from '../components/FieldMessage';
import { AppIcon } from '../components/AppIcon';
import { formatNumber } from '../lib/format';
import { UNIT_LABEL } from '../lib/labels';
import { type FieldValues, fieldKey } from './reportForm';

const COUNT_LABELS = [
  ['correct', 'درست'],
  ['wrong', 'غلط'],
  ['blank', 'نزده'],
] as const;

function selectZero(input: HTMLInputElement) {
  // Keep zero as a valid value, but let the next typed digit replace it directly.
  if (/^[0۰٠]$/.test(input.value)) input.select();
}

/**
 * The inputs of one task: a single amount for a study task, correct / wrong / blank for a test task.
 * An empty input means "not reported"; the page turns that into an omitted entry.
 */
export function ReportTaskFields({
  task,
  values,
  errors,
  readOnly,
  onChange,
}: {
  task: Pick<StudentPlanTask, 'id' | 'subject_name' | 'title' | 'task_type' | 'unit'> & Partial<Pick<StudentPlanTask, 'target_value' | 'done_so_far'>>;
  values: FieldValues;
  errors: Record<string, string>;
  readOnly: boolean;
  onChange: (key: string, value: string) => void;
}) {
  const unit = UNIT_LABEL[task.unit];
  const entryId = `report-${task.id}-entry`;
  const entryError = errors[fieldKey(task.id, 'entry')];

  function input(
    field: 'amount' | 'correct' | 'wrong' | 'blank' | 'hours' | 'minutes',
    label: string,
    mode: 'decimal' | 'numeric',
  ) {
    const key = fieldKey(task.id, field);
    const id = `report-${task.id}-${field}`;
    return (
      <div className="field" key={field}>
        <label htmlFor={id}>{label}</label>
        <input
          {...fieldProps(id, errors[key])}
          type="text"
          inputMode={mode}
          autoComplete="off"
          readOnly={readOnly}
          value={values[key] ?? ''}
          onFocus={(e) => selectZero(e.currentTarget)}
          onClick={(e) => selectZero(e.currentTarget)}
          onChange={(e) => onChange(key, e.target.value)}
        />
        <FieldMessage id={id} message={errors[key]} />
      </div>
    );
  }

  return (
    <fieldset
      className="student-report-task"
      aria-describedby={entryError ? `${entryId}-error` : undefined}
    >
      <legend><span className="subject-icon"><AppIcon name={task.task_type === 'test' ? 'edit' : 'book'} /></span>{`${task.subject_name} — ${task.title}`}</legend>
      {task.target_value !== undefined && task.done_so_far !== undefined && <p className="muted student-hint">
        {`هدف: ${formatNumber(task.target_value)} ${unit} · تا امروز: ${formatNumber(task.done_so_far)}`}
      </p>}
      {task.task_type === 'study' ? (
        input('amount', `مقدار این روز (${unit})`, 'decimal')
      ) : (
        <div className="student-report-counts">
          {COUNT_LABELS.map(([field, label]) => input(field, label, 'numeric'))}
        </div>
      )}
      <p className="student-report-time-title">زمان مطالعه</p>
      <div className="student-report-time">
        {input('hours', 'ساعت', 'numeric')}
        {input('minutes', 'دقیقه', 'numeric')}
      </div>
      <FieldMessage id={entryId} message={entryError} />
    </fieldset>
  );
}

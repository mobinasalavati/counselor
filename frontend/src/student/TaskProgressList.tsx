import type { StudentPlanTask } from '../api/types';
import { Pct } from '../components/Num';
import { AppIcon } from '../components/AppIcon';
import { formatNumber } from '../lib/format';
import { TASK_TYPE_LABEL, UNIT_LABEL } from '../lib/labels';

/** A card per task with the API's progress, shown exactly as sent (never recomputed or capped). */
export function TaskProgressList({ tasks }: { tasks: StudentPlanTask[] }) {
  return (
    <ul className="student-tasks" aria-label="پیشرفت تسک‌ها">
      {tasks.map((t) => (
        <li key={t.id} className="card student-task">
          <h3 className="student-task-title"><span className="subject-icon"><AppIcon name={t.task_type === 'test' ? 'edit' : 'book'} /></span>{`${t.subject_name} — ${t.title}`}</h3>
          <p className="muted student-task-type">{TASK_TYPE_LABEL[t.task_type]}</p>
          <div className="student-task-bar">
            <progress max={100} value={t.progress_pct} aria-label={`پیشرفت ${t.title}`} />
            <Pct value={t.progress_pct} />
          </div>
          <p className="student-task-done">
            {`${formatNumber(t.done_so_far)} از ${formatNumber(t.target_value)} ${UNIT_LABEL[t.unit]}`}
          </p>
          {t.task_type === 'test' ? (
            <p className="student-task-answers">
              {`درست ${formatNumber(t.correct_total ?? 0)} · غلط ${formatNumber(t.wrong_total ?? 0)} · نزده ${formatNumber(t.blank_total ?? 0)}`}
            </p>
          ) : null}
        </li>
      ))}
    </ul>
  );
}

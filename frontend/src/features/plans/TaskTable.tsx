import type { Subject, TaskProgress } from '../../api/types';
import { DraftTaskRow } from './DraftTaskRow';
import { TaskDisplayRow } from './TaskRow';

/** Tasks grouped by subject, in the order each subject first appears. */
function groupBySubject(tasks: TaskProgress[]): Array<[string, TaskProgress[]]> {
  const groups = new Map<string, TaskProgress[]>();
  for (const task of tasks) {
    const group = groups.get(task.subject_name);
    if (group) group.push(task);
    else groups.set(task.subject_name, [task]);
  }
  return Array.from(groups);
}

/**
 * The plan's tasks with the API's live progress, one `<tbody>` per subject. With `editable` (a draft)
 * each row gets inline edit and delete.
 */
export function TaskTable({
  tasks,
  editable,
  subjects,
  studentId,
}: {
  tasks: TaskProgress[];
  editable: boolean;
  subjects: Subject[];
  studentId: number;
}) {
  if (tasks.length === 0) {
    return <p className="page-status">هنوز تسکی اضافه نشده است</p>;
  }
  const showSource = tasks.some((t) => t.source === 'ai');
  return (
    <div className="table-wrap">
      <table className="table task-table">
        <caption className="sr-only">تسک‌های برنامه</caption>
        <thead>
          <tr>
            <th scope="col">درس</th>
            <th scope="col">عنوان</th>
            <th scope="col">نوع</th>
            <th scope="col">هدف</th>
            <th scope="col">وزن</th>
            <th scope="col">انجام‌شده</th>
            <th scope="col">پیشرفت</th>
            <th scope="col">سؤال کارشده</th>
            <th scope="col">درصد تست</th>
            {showSource && <th scope="col">منبع</th>}
            {editable && <th scope="col">عملیات</th>}
          </tr>
        </thead>
        {groupBySubject(tasks).map(([subject, group]) => (
          <tbody key={subject} className="task-group">
            {group.map((task) =>
              editable ? (
                <DraftTaskRow
                  key={task.id}
                  task={task}
                  subjects={subjects}
                  showSource={showSource}
                  studentId={studentId}
                />
              ) : (
                <TaskDisplayRow key={task.id} task={task} showSource={showSource} />
              ),
            )}
          </tbody>
        ))}
      </table>
    </div>
  );
}

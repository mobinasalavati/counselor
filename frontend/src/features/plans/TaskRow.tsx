import type { ReactNode } from 'react';
import type { TaskProgress, Unit } from '../../api/types';
import { Count, Pct, Score } from '../../components/Num';
import { formatNumber } from '../../lib/format';
import { TASK_TYPE_LABEL, UNIT_LABEL } from '../../lib/labels';

export const SOURCE_LABEL = { counselor: 'مشاور', ai: 'هوش مصنوعی' } as const;

/** The columns after «وزن» that only the API computes (the editor leaves them empty). */
export const LIVE_COLUMNS = 4;

/** An amount with its unit, e.g. «۴۰ صفحه». */
export function amountText(value: number, unit: Unit): string {
  return `${formatNumber(value)} ${UNIT_LABEL[unit]}`;
}

/** One task, read-only. Every number is the API's own value, only formatted. */
export function TaskDisplayRow({
  task,
  showSource,
  actions,
}: {
  task: TaskProgress;
  showSource: boolean;
  actions?: ReactNode;
}) {
  const isTest = task.task_type === 'test';
  return (
    <tr>
      <td>{task.subject_name}</td>
      <th scope="row">{task.title}</th>
      <td>{TASK_TYPE_LABEL[task.task_type]}</td>
      <td>{amountText(task.target_value, task.unit)}</td>
      <td>
        <Count value={task.weight} />
      </td>
      <td>{amountText(task.done_so_far, task.unit)}</td>
      <td>
        <Pct value={task.progress_pct} />
      </td>
      <td>{isTest && task.attempted !== null ? <Count value={task.attempted} /> : '—'}</td>
      <td>
        <Score value={isTest ? task.score_pct : null} />
      </td>
      {showSource && <td>{SOURCE_LABEL[task.source]}</td>}
      {actions !== undefined && <td>{actions}</td>}
    </tr>
  );
}

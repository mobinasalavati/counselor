import { useIsMutating, useMutation, useQueryClient } from '@tanstack/react-query';
import { type FormEvent, useId, useState } from 'react';
import { errorMessage, fieldErrors } from '../../api/errors';
import { deleteTask, patchTask } from '../../api/plans';
import type { Subject, TaskInput, TaskProgress, TaskType, Unit } from '../../api/types';
import { ConfirmDialog } from '../../components/ConfirmDialog';
import { FieldMessage, fieldProps } from '../../components/FieldMessage';
import { invalidatePlan, planMutationKey } from './planUtils';
import { LIVE_COLUMNS, SOURCE_LABEL, TaskDisplayRow } from './TaskRow';
import {
  checkTask,
  SubjectOptions,
  type TaskDraft,
  type TaskErrors,
  TypeOptions,
  UnitOptions,
  withType,
} from './taskFields';

function draftOf(task: TaskProgress): TaskDraft {
  return {
    subjectId: String(task.subject_id),
    title: task.title,
    type: task.task_type,
    unit: task.unit,
    target: String(task.target_value),
    weight: String(task.weight),
  };
}

/** Only the fields that differ from the stored task. */
function changedFields(task: TaskProgress, input: TaskInput): Partial<TaskInput> {
  const diff: Partial<TaskInput> = {};
  if (input.subject_id !== task.subject_id) diff.subject_id = input.subject_id;
  if (input.title !== task.title) diff.title = input.title;
  if (input.task_type !== task.task_type) diff.task_type = input.task_type;
  if (input.target_value !== task.target_value) diff.target_value = input.target_value;
  if (input.unit !== task.unit) diff.unit = input.unit;
  if (input.weight !== task.weight) diff.weight = input.weight;
  return diff;
}

/** An editable plan task: display with «ویرایش» and «حذف», or its inline editor. */
export function DraftTaskRow({
  task,
  subjects,
  showSource,
  studentId,
}: {
  task: TaskProgress;
  subjects: Subject[];
  showSource: boolean;
  studentId: number;
}) {
  const queryClient = useQueryClient();
  const busy = useIsMutating({ mutationKey: planMutationKey(task.plan_id) }) > 0;
  const [editing, setEditing] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);

  const remove = useMutation({
    mutationKey: planMutationKey(task.plan_id),
    mutationFn: () => deleteTask(task.id),
    onSuccess: async () => {
      setConfirmDelete(false);
      await invalidatePlan(queryClient, task.plan_id, studentId);
    },
  });

  function closeDelete() {
    setConfirmDelete(false);
    remove.reset();
  }

  if (editing) {
    return (
      <TaskEditRow
        task={task}
        subjects={subjects}
        showSource={showSource}
        studentId={studentId}
        onDone={() => setEditing(false)}
      />
    );
  }

  return (
    <TaskDisplayRow
      task={task}
      showSource={showSource}
      actions={
        <>
          <div className="row-actions">
            <button type="button" className="btn" disabled={busy} onClick={() => setEditing(true)}>
              ویرایش <span className="sr-only">{task.title}</span>
            </button>
            <button
              type="button"
              className="btn btn-danger"
              disabled={busy}
              onClick={() => setConfirmDelete(true)}
            >
              حذف <span className="sr-only">{task.title}</span>
            </button>
          </div>
          <ConfirmDialog
            open={confirmDelete}
            title="حذف تسک"
            confirmLabel="تأیید حذف"
            tone="danger"
            busy={remove.isPending}
            error={remove.error ? errorMessage(remove.error) : undefined}
            onConfirm={() => {
              if (!remove.isPending) remove.mutate();
            }}
            onCancel={closeDelete}
          >
            <p>«{task.title}» از این برنامه حذف می‌شود.</p>
          </ConfirmDialog>
        </>
      }
    />
  );
}

function TaskEditRow({
  task,
  subjects,
  showSource,
  studentId,
  onDone,
}: {
  task: TaskProgress;
  subjects: Subject[];
  showSource: boolean;
  studentId: number;
  onDone: () => void;
}) {
  const queryClient = useQueryClient();
  const uid = useId();
  const [draft, setDraft] = useState<TaskDraft>(() => draftOf(task));
  const [clientErrors, setClientErrors] = useState<TaskErrors>({});

  const patch = useMutation({
    mutationKey: planMutationKey(task.plan_id),
    mutationFn: (input: Partial<TaskInput>) => patchTask(task.id, input),
    onSuccess: () => invalidatePlan(queryClient, task.plan_id, studentId),
  });

  function update(next: TaskDraft) {
    if (patch.isError) patch.reset();
    setClientErrors({});
    setDraft(next);
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (patch.isPending) return;
    const { errors, input } = checkTask(draft);
    setClientErrors(errors);
    if (input === undefined) return;
    const diff = changedFields(task, input);
    if (Object.keys(diff).length > 0) {
      try {
        await patch.mutateAsync(diff);
      } catch {
        // Shown through `patch.error`.
        return;
      }
    }
    onDone();
  }

  const server = fieldErrors(patch.error);
  const errors: TaskErrors = { ...server, ...clientErrors };
  const generalError =
    patch.error && Object.keys(server).length === 0 ? errorMessage(patch.error) : undefined;
  const id = (field: string) => `${uid}-${field}`;
  const formId = id('form');

  return (
    <tr>
      <td>
        <div className="field">
          <select
            {...fieldProps(id('subject'), errors.subject_id)}
            form={formId}
            aria-label="درس"
            value={draft.subjectId}
            onChange={(e) => update({ ...draft, subjectId: e.target.value })}
          >
            <SubjectOptions
              subjects={subjects}
              extra={{ id: task.subject_id, name: task.subject_name }}
            />
          </select>
          <FieldMessage id={id('subject')} message={errors.subject_id} />
        </div>
      </td>
      <td>
        <div className="field">
          <input
            {...fieldProps(id('title'), errors.title)}
            form={formId}
            type="text"
            aria-label="عنوان"
            autoComplete="off"
            value={draft.title}
            onChange={(e) => update({ ...draft, title: e.target.value })}
          />
          <FieldMessage id={id('title')} message={errors.title} />
        </div>
      </td>
      <td>
        <div className="field">
          <select
            {...fieldProps(id('type'), errors.task_type)}
            form={formId}
            aria-label="نوع"
            value={draft.type}
            onChange={(e) => update(withType(draft, e.target.value as TaskType))}
          >
            <TypeOptions />
          </select>
          <FieldMessage id={id('type')} message={errors.task_type} />
        </div>
      </td>
      <td>
        <div className="field">
          <input
            {...fieldProps(id('target'), errors.target_value)}
            form={formId}
            type="text"
            inputMode="decimal"
            aria-label="هدف"
            autoComplete="off"
            value={draft.target}
            onChange={(e) => update({ ...draft, target: e.target.value })}
          />
          <FieldMessage id={id('target')} message={errors.target_value} />
        </div>
        <div className="field">
          <select
            {...fieldProps(id('unit'), errors.unit)}
            form={formId}
            aria-label="واحد"
            value={draft.unit}
            onChange={(e) => update({ ...draft, unit: e.target.value as Unit })}
          >
            <UnitOptions type={draft.type} />
          </select>
          <FieldMessage id={id('unit')} message={errors.unit} />
        </div>
      </td>
      <td>
        <div className="field">
          <input
            {...fieldProps(id('weight'), errors.weight)}
            form={formId}
            type="text"
            inputMode="numeric"
            aria-label="وزن"
            autoComplete="off"
            value={draft.weight}
            onChange={(e) => update({ ...draft, weight: e.target.value })}
          />
          <FieldMessage id={id('weight')} message={errors.weight} />
        </div>
      </td>
      <td colSpan={LIVE_COLUMNS} />
      {showSource && <td>{SOURCE_LABEL[task.source]}</td>}
      <td>
        <form id={formId} className="row-actions" onSubmit={save} noValidate>
          <button type="submit" className="btn btn-primary" disabled={patch.isPending}>
            ذخیره <span className="sr-only">{task.title}</span>
          </button>
          <button
            type="button"
            className="btn btn-quiet"
            disabled={patch.isPending}
            onClick={onDone}
          >
            انصراف <span className="sr-only">{task.title}</span>
          </button>
        </form>
        {generalError && (
          <p className="alert" role="alert">
            {generalError}
          </p>
        )}
      </td>
    </tr>
  );
}

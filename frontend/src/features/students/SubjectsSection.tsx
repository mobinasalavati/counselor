import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { type FormEvent, useId, useRef, useState } from 'react';
import { Link } from 'react-router';
import { errorMessage, fieldErrors, isApiError } from '../../api/errors';
import { qk } from '../../api/queryKeys';
import {
  archiveSubject,
  createSubjects,
  listSubjects,
  patchSubject,
} from '../../api/students';
import type { BaselineLevel, Subject, SubjectInput } from '../../api/types';
import { ConfirmDialog } from '../../components/ConfirmDialog';
import { FieldMessage, fieldProps } from '../../components/FieldMessage';
import { QueryState } from '../../components/QueryState';
import { formatCount } from '../../lib/format';
import { BASELINE_LABEL } from '../../lib/labels';
import { invalidateStudent } from './studentUtils';

const BASELINE_OPTIONS = Object.entries(BASELINE_LABEL) as Array<[BaselineLevel, string]>;
const ARCHIVED_NAMES_HINT =
  'نام درس‌های بایگانی‌شده هم رزرو است؛ فهرست «نمایش درس‌های بایگانی‌شده» را ببینید.';

function blankToNull(text: string): string | null {
  const trimmed = text.trim();
  return trimmed === '' ? null : trimmed;
}

function historyPath(subject: Subject): string {
  return `/students/${subject.student_id}/subjects/${subject.id}/history`;
}

/**
 * The student's subjects: a table of the active ones (inline edit and archive), a batch add form and
 * a toggle that lists the archived ones read-only. An archived student gets the read-only views only.
 */
export function SubjectsSection({
  studentId,
  archivedStudent,
}: {
  studentId: number;
  archivedStudent: boolean;
}) {
  const [showArchived, setShowArchived] = useState(false);
  const toggleId = useId();
  const active = useQuery({
    queryKey: qk.subjects(studentId, false),
    queryFn: () => listSubjects(studentId, false),
  });

  return (
    <section aria-labelledby="subjects-heading" className="card section">
      <h2 id="subjects-heading">درس‌ها</h2>
      <QueryState
        query={active}
        isEmpty={(list) => list.length === 0}
        emptyText="هنوز درسی تعریف نشده است"
      >
        {(list) => (
          <div className="table-wrap">
            <table className="table">
              <caption className="sr-only">درس‌های فعال</caption>
              <SubjectsHead />
              <tbody>
                {list.map((subject) => (
                  <ActiveRow
                    key={subject.id}
                    subject={subject}
                    studentId={studentId}
                    canWrite={!archivedStudent}
                  />
                ))}
              </tbody>
            </table>
          </div>
        )}
      </QueryState>

      {!archivedStudent && <AddSubjectsForm studentId={studentId} />}

      <div className="subjects-archived-toggle">
        <input
          id={toggleId}
          type="checkbox"
          checked={showArchived}
          onChange={(e) => setShowArchived(e.target.checked)}
        />{' '}
        <label htmlFor={toggleId}>نمایش درس‌های بایگانی‌شده</label>
      </div>
      {showArchived && <ArchivedSubjects studentId={studentId} />}
    </section>
  );
}

function SubjectsHead() {
  return (
    <thead>
      <tr>
        <th scope="col">نام</th>
        <th scope="col">سطح اولیه</th>
        <th scope="col">منبع</th>
        <th scope="col">توضیح</th>
        <th scope="col">عملیات</th>
      </tr>
    </thead>
  );
}

function Dash({ text }: { text: string | null }) {
  return <>{text === null || text === '' ? '—' : text}</>;
}

function ArchivedSubjects({ studentId }: { studentId: number }) {
  const archived = useQuery({
    queryKey: qk.subjects(studentId, true),
    queryFn: () => listSubjects(studentId, true),
  });
  return (
    <QueryState
      query={archived}
      isEmpty={(list) => list.length === 0}
      emptyText="درس بایگانی‌شده‌ای وجود ندارد"
    >
      {(list) => (
        <div className="table-wrap">
          <table className="table">
            <caption className="sr-only">درس‌های بایگانی‌شده</caption>
            <SubjectsHead />
            <tbody>
              {list.map((subject) => (
                <tr key={subject.id}>
                  <th scope="row">{subject.name}</th>
                  <td>{BASELINE_LABEL[subject.baseline_level]}</td>
                  <td>
                    <Dash text={subject.resource} />
                  </td>
                  <td>
                    <Dash text={subject.note} />
                  </td>
                  <td>
                    <Link to={historyPath(subject)}>
                      روند <span className="sr-only">{subject.name}</span>
                    </Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </QueryState>
  );
}

function ActiveRow({
  subject,
  studentId,
  canWrite,
}: {
  subject: Subject;
  studentId: number;
  canWrite: boolean;
}) {
  const queryClient = useQueryClient();
  const uid = useId();
  const [editing, setEditing] = useState(false);
  const [confirmArchive, setConfirmArchive] = useState(false);
  const [name, setName] = useState(subject.name);
  const [level, setLevel] = useState<BaselineLevel>(subject.baseline_level);
  const [resource, setResource] = useState(subject.resource ?? '');
  const [note, setNote] = useState(subject.note ?? '');

  const patch = useMutation({
    mutationFn: (input: Partial<SubjectInput>) => patchSubject(subject.id, input),
    onSuccess: () => invalidateStudent(queryClient, studentId),
  });
  const archive = useMutation({
    mutationFn: () => archiveSubject(subject.id),
    onSuccess: async () => {
      setConfirmArchive(false);
      await invalidateStudent(queryClient, studentId);
    },
  });

  function startEditing() {
    setName(subject.name);
    setLevel(subject.baseline_level);
    setResource(subject.resource ?? '');
    setNote(subject.note ?? '');
    patch.reset();
    setEditing(true);
  }

  function cancelEditing() {
    patch.reset();
    setEditing(false);
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (patch.isPending) return;
    const diff: Partial<SubjectInput> = {};
    if (name.trim() !== subject.name) diff.name = name.trim();
    if (level !== subject.baseline_level) diff.baseline_level = level;
    if (blankToNull(resource) !== subject.resource) diff.resource = blankToNull(resource);
    if (blankToNull(note) !== subject.note) diff.note = blankToNull(note);
    if (Object.keys(diff).length > 0) {
      try {
        await patch.mutateAsync(diff);
      } catch {
        // The failure is shown through `patch.error`.
        return;
      }
    }
    setEditing(false);
  }

  function closeArchive() {
    setConfirmArchive(false);
    archive.reset();
  }

  if (!editing) {
    return (
      <tr>
        <th scope="row">{subject.name}</th>
        <td>{BASELINE_LABEL[subject.baseline_level]}</td>
        <td>
          <Dash text={subject.resource} />
        </td>
        <td>
          <Dash text={subject.note} />
        </td>
        <td>
          <div className="row-actions">
            <Link to={historyPath(subject)}>
              روند <span className="sr-only">{subject.name}</span>
            </Link>
            {canWrite && (
              <>
                <button
                  type="button"
                  className="btn"
                  disabled={archive.isPending}
                  onClick={startEditing}
                >
                  ویرایش <span className="sr-only">{subject.name}</span>
                </button>
                <button
                  type="button"
                  className="btn btn-danger"
                  disabled={archive.isPending}
                  onClick={() => setConfirmArchive(true)}
                >
                  بایگانی <span className="sr-only">{subject.name}</span>
                </button>
              </>
            )}
          </div>
          <ConfirmDialog
            open={confirmArchive}
            title="بایگانی درس"
            confirmLabel="تأیید بایگانی"
            tone="danger"
            busy={archive.isPending}
            error={archive.error ? errorMessage(archive.error) : undefined}
            onConfirm={() => archive.mutate()}
            onCancel={closeArchive}
          >
            <p>
              «{subject.name}» از فهرست درس‌های فعال خارج می‌شود. نام آن برای این دانش‌آموز رزرو
              می‌ماند و سابقهٔ آن حفظ می‌شود.
            </p>
          </ConfirmDialog>
        </td>
      </tr>
    );
  }

  const server = fieldErrors(patch.error);
  const generalError =
    patch.error && Object.keys(server).length === 0 ? errorMessage(patch.error) : undefined;
  const ids = {
    name: `${uid}-name`,
    level: `${uid}-level`,
    resource: `${uid}-resource`,
    note: `${uid}-note`,
  };
  const formId = `${uid}-form`;
  return (
    <tr>
      <td>
        <div className="field">
          <input
            {...fieldProps(ids.name, server.name)}
            form={formId}
            type="text"
            aria-label="نام درس"
            autoComplete="off"
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <FieldMessage id={ids.name} message={server.name} />
        </div>
      </td>
      <td>
        <div className="field">
          <select
            {...fieldProps(ids.level, server.baseline_level)}
            form={formId}
            aria-label="سطح اولیه"
            value={level}
            onChange={(e) => setLevel(e.target.value as BaselineLevel)}
          >
            {BASELINE_OPTIONS.map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
          <FieldMessage id={ids.level} message={server.baseline_level} />
        </div>
      </td>
      <td>
        <div className="field">
          <input
            {...fieldProps(ids.resource, server.resource)}
            form={formId}
            type="text"
            aria-label="منبع"
            autoComplete="off"
            value={resource}
            onChange={(e) => setResource(e.target.value)}
          />
          <FieldMessage id={ids.resource} message={server.resource} />
        </div>
      </td>
      <td>
        <div className="field">
          <input
            {...fieldProps(ids.note, server.note)}
            form={formId}
            type="text"
            aria-label="توضیح"
            autoComplete="off"
            value={note}
            onChange={(e) => setNote(e.target.value)}
          />
          <FieldMessage id={ids.note} message={server.note} />
        </div>
      </td>
      <td>
        <form id={formId} className="row-actions" onSubmit={save} noValidate>
          <button type="submit" className="btn btn-primary" disabled={patch.isPending}>
            ذخیره <span className="sr-only">{subject.name}</span>
          </button>
          <button
            type="button"
            className="btn btn-quiet"
            disabled={patch.isPending}
            onClick={cancelEditing}
          >
            انصراف <span className="sr-only">{subject.name}</span>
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

interface DraftRow {
  key: number;
  name: string;
  level: BaselineLevel;
  resource: string;
  note: string;
}

/** The message(s) of a batch failure that belong to no row (`body: 'too_many'`, a 409, a network error). */
function batchGeneralError(error: unknown): string | undefined {
  if (error === null || error === undefined) return undefined;
  if (isApiError(error, 'validation_failed')) {
    const fields = fieldErrors(error);
    const keys = Object.keys(fields);
    if (keys.length === 0) return errorMessage(error);
    const rest = keys.filter((key) => !key.startsWith('subjects['));
    return rest.length === 0 ? undefined : rest.map((key) => fields[key]).join('؛ ');
  }
  return errorMessage(error);
}

function AddSubjectsForm({ studentId }: { studentId: number }) {
  const queryClient = useQueryClient();
  const uid = useId();
  const nextKey = useRef(1);
  const makeRow = (): DraftRow => ({
    key: nextKey.current++,
    name: '',
    level: 'medium',
    resource: '',
    note: '',
  });
  const [rows, setRows] = useState<DraftRow[]>(() => [makeRow()]);

  const batch = useMutation({
    mutationFn: (items: SubjectInput[]) => createSubjects(studentId, items),
    onSuccess: async () => {
      setRows([makeRow()]);
      await invalidateStudent(queryClient, studentId);
    },
  });

  // A server error refers to row positions, so any edit of the rows clears it.
  function change(update: (current: DraftRow[]) => DraftRow[]) {
    if (batch.isError) batch.reset();
    setRows(update);
  }

  function updateRow(key: number, patch: Partial<DraftRow>) {
    change((current) => current.map((r) => (r.key === key ? { ...r, ...patch } : r)));
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (batch.isPending) return;
    batch.mutate(
      rows.map((r) => ({
        name: r.name.trim(),
        baseline_level: r.level,
        resource: blankToNull(r.resource),
        note: blankToNull(r.note),
      })),
    );
  }

  const generalError = batchGeneralError(batch.error);
  const nameTaken = isApiError(batch.error, 'subject_name_taken');

  return (
    <form className="form subjects-add" onSubmit={submit} noValidate>
      <h3>افزودن درس</h3>
      <div className="subject-rows">
        {rows.map((row, i) => {
          const server = fieldErrors(batch.error, `subjects[${i}].`);
          const id = (field: string) => `${uid}-${row.key}-${field}`;
          return (
            <fieldset key={row.key} className="subject-row">
              <legend>{`ردیف ${formatCount(i + 1)}`}</legend>
              <div className="field">
                <label htmlFor={id('name')}>نام درس</label>
                <input
                  {...fieldProps(id('name'), server.name)}
                  type="text"
                  autoComplete="off"
                  value={row.name}
                  onChange={(e) => updateRow(row.key, { name: e.target.value })}
                />
                <FieldMessage id={id('name')} message={server.name} />
              </div>
              <div className="field">
                <label htmlFor={id('level')}>سطح اولیه</label>
                <select
                  {...fieldProps(id('level'), server.baseline_level)}
                  value={row.level}
                  onChange={(e) =>
                    updateRow(row.key, { level: e.target.value as BaselineLevel })
                  }
                >
                  {BASELINE_OPTIONS.map(([value, label]) => (
                    <option key={value} value={value}>
                      {label}
                    </option>
                  ))}
                </select>
                <FieldMessage id={id('level')} message={server.baseline_level} />
              </div>
              <div className="field">
                <label htmlFor={id('resource')}>منبع</label>
                <input
                  {...fieldProps(id('resource'), server.resource)}
                  type="text"
                  autoComplete="off"
                  value={row.resource}
                  onChange={(e) => updateRow(row.key, { resource: e.target.value })}
                />
                <FieldMessage id={id('resource')} message={server.resource} />
              </div>
              <div className="field">
                <label htmlFor={id('note')}>توضیح</label>
                <input
                  {...fieldProps(id('note'), server.note)}
                  type="text"
                  autoComplete="off"
                  value={row.note}
                  onChange={(e) => updateRow(row.key, { note: e.target.value })}
                />
                <FieldMessage id={id('note')} message={server.note} />
              </div>
              <div className="subject-row-remove">
                <button
                  type="button"
                  className="btn btn-quiet"
                  disabled={rows.length === 1 || batch.isPending}
                  onClick={() => change((current) => current.filter((r) => r.key !== row.key))}
                >
                  حذف ردیف <span className="sr-only">{formatCount(i + 1)}</span>
                </button>
              </div>
            </fieldset>
          );
        })}
      </div>
      {generalError && (
        <p className="alert" role="alert">
          {generalError}
          {nameTaken && <> {ARCHIVED_NAMES_HINT}</>}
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
          افزودن درس‌ها
        </button>
      </div>
    </form>
  );
}

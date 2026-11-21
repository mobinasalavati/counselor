import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { errorMessage } from '../../api/errors';
import { qk } from '../../api/queryKeys';
import { archiveStudent, getStudent, patchStudent } from '../../api/students';
import type { StudentDetail, StudentInput } from '../../api/types';
import { NotFoundPage } from '../../app/NotFoundPage';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { useIdParam } from '../../app/useIdParam';
import { ConfirmDialog } from '../../components/ConfirmDialog';
import { JalaliDate } from '../../components/JalaliDate';
import { OneTimeSecretDialog } from '../../components/OneTimeSecretDialog';
import { QueryState } from '../../components/QueryState';
import { RouteNotice } from '../../components/RouteNotice';
import { formatCount } from '../../lib/format';
import { StudentPlansSection } from '../plans/StudentPlansSection';
import { CredentialsSection } from './CredentialsSection';
import { StudentForm } from './StudentForm';
import { SubjectsSection } from './SubjectsSection';
import { invalidateStudent } from './studentUtils';

export function StudentPage() {
  const studentId = useIdParam('studentId');
  if (studentId === null) return <NotFoundPage />;
  // Keyed so no local state (the one-time PIN dialog) can leak to another student.
  return <StudentDetailView key={studentId} studentId={studentId} />;
}

/** Only the fields that differ from the stored student. */
function changedFields(
  student: StudentDetail,
  input: StudentInput,
): Partial<StudentInput> {
  const diff: Partial<StudentInput> = {};
  if (input.name !== student.name) diff.name = input.name;
  if (input.track !== student.track) diff.track = input.track;
  if (input.grade !== student.grade) diff.grade = input.grade;
  if (input.target_rank !== student.target_rank) diff.target_rank = input.target_rank;
  if (input.exam_date !== student.exam_date) diff.exam_date = input.exam_date;
  return diff;
}

function StudentDetailView({ studentId }: { studentId: number }) {
  const query = useQuery({
    queryKey: qk.student(studentId),
    queryFn: () => getStudent(studentId),
  });
  const name = query.data?.name;
  useDocumentTitle(name ?? 'دانش‌آموز');
  // The one-time PIN lives here, above the query gate, so no refetch result can unmount its dialog.
  const [secretPin, setSecretPin] = useState<string | null>(null);

  return (
    <>
      <h1>{name ?? 'دانش‌آموز'}</h1>
      <RouteNotice />
      <QueryState query={query}>
        {(student) => <StudentSections student={student} onSecretPin={setSecretPin} />}
      </QueryState>
      <OneTimeSecretDialog
        open={secretPin !== null}
        title="PIN جدید دانش‌آموز"
        secretLabel="PIN"
        secret={secretPin ?? ''}
        onClose={() => setSecretPin(null)}
      />
    </>
  );
}

function StudentSections({
  student,
  onSecretPin,
}: {
  student: StudentDetail;
  onSecretPin: (pin: string) => void;
}) {
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState(false);
  const [confirmArchive, setConfirmArchive] = useState(false);

  const patch = useMutation({
    mutationFn: (input: Partial<StudentInput>) => patchStudent(student.id, input),
    onSuccess: () => invalidateStudent(queryClient, student.id),
  });
  const archive = useMutation({
    mutationFn: () => archiveStudent(student.id),
    onSuccess: async () => {
      setConfirmArchive(false);
      setEditing(false);
      await invalidateStudent(queryClient, student.id);
    },
  });

  async function save(input: StudentInput) {
    const diff = changedFields(student, input);
    if (Object.keys(diff).length > 0) await patch.mutateAsync(diff);
    setEditing(false);
  }

  function startEditing() {
    patch.reset();
    setEditing(true);
  }

  function closeArchive() {
    setConfirmArchive(false);
    archive.reset();
  }

  return (
    <>
      <section aria-labelledby="profile-heading" className="card section">
        <div className="section-head">
          <h2 id="profile-heading">مشخصات</h2>
          {student.is_archived && <span className="badge">بایگانی‌شده</span>}
        </div>
        {editing && !student.is_archived ? (
          <>
            <StudentForm
              initial={{
                name: student.name,
                track: student.track,
                grade: student.grade,
                target_rank: student.target_rank,
                exam_date: student.exam_date,
              }}
              submitLabel="ذخیره"
              onSubmit={save}
              error={patch.error}
              pending={patch.isPending}
            />
            <p>
              <button
                type="button"
                className="btn btn-quiet"
                onClick={() => setEditing(false)}
              >
                انصراف
              </button>
            </p>
          </>
        ) : (
          <>
            <dl className="profile-list">
              <dt>رشته</dt>
              <dd>{student.track || '—'}</dd>
              <dt>پایه</dt>
              <dd>{student.grade || '—'}</dd>
              <dt>رتبهٔ هدف</dt>
              <dd>
                {student.target_rank === null ? '—' : <bdi>{formatCount(student.target_rank)}</bdi>}
              </dd>
              <dt>تاریخ کنکور</dt>
              <dd>
                {student.exam_date === null ? '—' : <JalaliDate iso={student.exam_date} />}
              </dd>
            </dl>
            {!student.is_archived && (
              <p>
                <button type="button" className="btn" onClick={startEditing}>
                  ویرایش
                </button>
              </p>
            )}
          </>
        )}
      </section>

      <StudentPlansSection studentId={student.id} archivedStudent={student.is_archived} />
      <SubjectsSection studentId={student.id} archivedStudent={student.is_archived} />

      <CredentialsSection student={student} onSecretPin={onSecretPin} />

      {!student.is_archived && (
        <section aria-labelledby="archive-heading" className="card section">
          <h2 id="archive-heading">بایگانی</h2>
          <p className="muted">
            دانش‌آموز بایگانی‌شده از داشبورد و فهرست فعال‌ها خارج می‌شود و دیگر قابل ویرایش
            نیست.
          </p>
          <p>
            <button
              type="button"
              className="btn btn-danger"
              disabled={archive.isPending}
              onClick={() => setConfirmArchive(true)}
            >
              بایگانی دانش‌آموز
            </button>
          </p>
        </section>
      )}

      <ConfirmDialog
        open={confirmArchive}
        title="بایگانی دانش‌آموز"
        confirmLabel="تأیید بایگانی"
        tone="danger"
        busy={archive.isPending}
        error={archive.error ? errorMessage(archive.error) : undefined}
        onConfirm={() => archive.mutate()}
        onCancel={closeArchive}
      >
        <p>
          «{student.name}» از داشبورد و فهرست فعال‌ها خارج می‌شود و دیگر نمی‌توانید مشخصات، PIN
          یا لینک او را تغییر دهید. این کار را نمی‌توان از همین برنامه برگرداند.
        </p>
      </ConfirmDialog>
    </>
  );
}

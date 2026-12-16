import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { patchStudent } from '../../api/students';
import type { StudentDetail, StudentInput } from '../../api/types';
import { JalaliDate } from '../../components/JalaliDate';
import { formatCount } from '../../lib/format';
import { StudentForm } from './StudentForm';
import { invalidateStudent } from './studentUtils';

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


export function StudentProfileSection({ student }: { student: StudentDetail }) {
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState(false);
  const patch = useMutation({ mutationFn: (input: Partial<StudentInput>) => patchStudent(student.id, input), onSuccess: () => invalidateStudent(queryClient, student.id) });
  async function save(input: StudentInput) {
    const diff = changedFields(student, input);
    if (Object.keys(diff).length) await patch.mutateAsync(diff);
    setEditing(false);
  }
  function startEditing() { patch.reset(); setEditing(true); }
  return (
      <section aria-labelledby="profile-heading" className="card section">
        <div className="section-head">
          <h2 id="profile-heading">مشخصات</h2>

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


  );
}

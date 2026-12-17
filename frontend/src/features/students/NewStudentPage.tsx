import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate } from 'react-router';
import { createStudent } from '../../api/students';
import type { StudentInput } from '../../api/types';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { OneTimeSecretDialog } from '../../components/OneTimeSecretDialog';
import { StudentForm } from './StudentForm';
import { invalidateStudent } from './studentUtils';

/** What the one-time dialog shows; it lives only in this component's state. */
type Created = { id: number; pin: string; link: string };

export function NewStudentPage() {
  useDocumentTitle('دانش‌آموز جدید');
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [created, setCreated] = useState<Created | null>(null);

  const create = useMutation({
    // The PIN goes straight into component state; only the id is returned, so the PIN never reaches
    // the mutation cache.
    mutationFn: async (input: StudentInput) => {
      const result = await createStudent(input);
      setCreated({
        id: result.student.id,
        pin: result.pin,
        link: `${window.location.origin}${result.access_path}`,
      });
      return result.student.id;
    },
    onSuccess: () => invalidateStudent(queryClient),
  });

  function close() {
    if (created === null) return;
    const { id } = created;
    setCreated(null);
    navigate(`/students/${id}`);
  }

  return (
    <>
      <div className="form-page">
      <h1>دانش‌آموز جدید</h1>
      <div className="card form-card">
        <StudentForm
          submitLabel="ثبت دانش‌آموز"
          onSubmit={(input) => create.mutateAsync(input)}
          error={create.error}
          pending={create.isPending}
        />
      </div>
      </div>
      <OneTimeSecretDialog
        open={created !== null}
        title="دانش‌آموز ساخته شد"
        secretLabel="PIN"
        secret={created?.pin ?? ''}
        link={created?.link}
        onClose={close}
      />
    </>
  );
}

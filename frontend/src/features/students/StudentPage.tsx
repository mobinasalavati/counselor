import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { Navigate, NavLink, useLocation, useParams } from 'react-router';
import { errorMessage } from '../../api/errors';
import { qk } from '../../api/queryKeys';
import { archiveStudent, getStudent } from '../../api/students';
import type { StudentDetail } from '../../api/types';
import { NotFoundPage } from '../../app/NotFoundPage';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { useIdParam } from '../../app/useIdParam';
import { ConfirmDialog } from '../../components/ConfirmDialog';
import { OneTimeSecretDialog } from '../../components/OneTimeSecretDialog';
import { QueryState } from '../../components/QueryState';
import { RouteNotice } from '../../components/RouteNotice';
import { StudentPlansSection } from '../plans/StudentPlansSection';
import { CredentialsSection } from './CredentialsSection';
import { StudentProfileSection } from './StudentProfileSection';
import { StudentOverview } from './StudentOverview';
import { StudentReportsSection } from './StudentReportsSection';
import { SubjectsSection } from './SubjectsSection';
import { invalidateStudent } from './studentUtils';

const sections = [
  ['overview', 'نمای کلی'], ['plans', 'برنامه‌ها'], ['reports', 'گزارش‌ها'],
  ['subjects', 'درس‌ها'], ['access', 'دسترسی دانش‌آموز'],
] as const;
type Section = typeof sections[number][0];

export function StudentPage() {
  const studentId = useIdParam('studentId');
  const { section = 'overview' } = useParams();
  const location = useLocation();
  if (studentId === null) return <NotFoundPage />;
  if (section === 'progress' || section === 'reporting') return <Navigate replace to={`/students/${studentId}/reports${section === 'reporting' ? '?settings=1' : location.search}`} />;
  if (!sections.some(([id]) => id === section)) return <NotFoundPage />;
  return <StudentWorkspace key={studentId} studentId={studentId} section={section as Section} />;
}

function StudentWorkspace({ studentId, section }: { studentId: number; section: Section }) {
  const query = useQuery({ queryKey: qk.student(studentId), queryFn: () => getStudent(studentId) });
  const [secretPin, setSecretPin] = useState<string | null>(null);
  const [visited, setVisited] = useState<Set<Section>>(() => new Set([section]));
  useEffect(() => { setVisited(old => old.has(section) ? old : new Set([...old, section])); }, [section]);
  useDocumentTitle(query.data ? `${query.data.name} — ${sections.find(([id]) => id === section)?.[1]}` : 'دانش‌آموز');
  return <>
    <header className="student-workspace-header">
      <div><h1>{query.data?.name ?? 'دانش‌آموز'}</h1>{query.data && <p className="muted">{query.data.track} · {query.data.grade}</p>}</div>
      {query.data?.is_archived && <span className="badge">بایگانی‌شده</span>}
      {query.data && <StudentManagement student={query.data} />}
    </header>
    <nav aria-label="پروندهٔ دانش‌آموز" className="student-workspace-nav">
      {sections.map(([id, label]) => <NavLink data-tour={`student-${id}`} key={id} end to={`/students/${studentId}${id === 'overview' ? '' : `/${id}`}`}>{label}</NavLink>)}
    </nav>
    <RouteNotice />
    <QueryState query={query}>{student => <>
      {sections.filter(([id]) => visited.has(id) || id === section).map(([id]) => <div key={id} hidden={id !== section} className="student-workspace-panel">
        {id === 'overview' && <><StudentOverview student={student} active={section === id} /><StudentProfileSection student={student} /></>}
        {id === 'plans' && <StudentPlansSection studentId={student.id} archivedStudent={student.is_archived} />}
        {id === 'reports' && <StudentReportsSection student={student} active={section === id} />}
        {id === 'subjects' && <SubjectsSection studentId={student.id} archivedStudent={student.is_archived} />}
        {id === 'access' && <CredentialsSection student={student} onSecretPin={setSecretPin} />}
      </div>)}
    </>}</QueryState>
    <OneTimeSecretDialog open={secretPin !== null} title="PIN جدید دانش‌آموز" secretLabel="PIN" secret={secretPin ?? ''} onClose={() => setSecretPin(null)} />
  </>;
}

function StudentManagement({ student }: { student: StudentDetail }) {
  const client = useQueryClient();
  const [confirm, setConfirm] = useState(false);
  const archive = useMutation({ mutationFn: () => archiveStudent(student.id), onSuccess: async () => { setConfirm(false); await invalidateStudent(client, student.id); } });
  if (student.is_archived) return null;
  return <>
    <details className="student-management"><summary>مدیریت دانش‌آموز</summary>
      <p className="muted">بایگانی، ورود دانش‌آموز را متوقف می‌کند و نیازمند تعیین تکلیف گزارش‌های لازم است.</p>
      <button type="button" className="btn btn-danger" onClick={() => { archive.reset(); setConfirm(true); }}>بایگانی دانش‌آموز</button>
    </details>
    <ConfirmDialog open={confirm} title="بایگانی دانش‌آموز" confirmLabel="تأیید بایگانی" tone="danger" busy={archive.isPending} error={archive.error ? errorMessage(archive.error) : undefined} onConfirm={() => archive.mutate()} onCancel={() => { if (!archive.isPending) setConfirm(false); }}>
      <p>«{student.name}» از فهرست فعال‌ها خارج می‌شود و نمی‌تواند وارد شود. بازگرداندن از بایگانی در این سامانه در دسترس نیست.</p>
    </ConfirmDialog>
  </>;
}

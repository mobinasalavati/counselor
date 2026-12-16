import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { qk } from '../../api/queryKeys';
import { getStudent } from '../../api/students';
import { NotFoundPage } from '../../app/NotFoundPage';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { useIdParam } from '../../app/useIdParam';
import { QueryState } from '../../components/QueryState';
import { StudentReportLinks } from '../progress/StudentReportLinks';
import { ReportingPolicySection } from './ReportingPolicySection';

export function ReportingSettingsPage() {
  const studentId = useIdParam('studentId');
  return studentId === null ? <NotFoundPage /> : <ReportingSettingsView key={studentId} studentId={studentId} />;
}

function ReportingSettingsView({ studentId }: { studentId: number }) {
  const student = useQuery({ queryKey: qk.student(studentId), queryFn: () => getStudent(studentId) });
  useDocumentTitle(student.data ? `مهلت گزارش ${student.data.name}` : 'تنظیم مهلت گزارش');
  return <QueryState query={student}>{(owner) => <>
    <nav className="breadcrumb" aria-label="مسیر"><Link to={`/students/${studentId}`}>{owner.name}</Link></nav>
    <h1>مهلت گزارش {owner.name}</h1>
    <p className="muted">ابتدا «الزام گزارش شبانه» را فعال کنید، ساعت دلخواه را تعیین کنید و «ذخیره تنظیمات گزارش» را بزنید. تغییر از فردا، به وقت تهران، اعمال می‌شود.</p>
    <StudentReportLinks studentId={studentId} current="reporting" />
    <ReportingPolicySection studentId={studentId} archived={owner.is_archived} />
  </>}</QueryState>;
}

import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { Link, useSearchParams } from 'react-router';
import { getStudentStats } from '../../api/analytics';
import { qk } from '../../api/queryKeys';
import { getStudent } from '../../api/students';
import type { ISODate, StatsScale } from '../../api/types';
import { NotFoundPage } from '../../app/NotFoundPage';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { useIdParam } from '../../app/useIdParam';
import { QueryState } from '../../components/QueryState';
import { ScalePicker } from '../../components/charts/ScalePicker';
import { StudyStatsView } from '../../components/charts/StudyStatsView';
import { isIsoDate } from '../../lib/dates';
import { StudentReportLinks } from './StudentReportLinks';

export { progressPath } from './paths';

export function StudentProgressPage() {
  const studentId = useIdParam('studentId');
  return studentId === null ? <NotFoundPage /> : <StudentProgressView key={studentId} studentId={studentId} />;
}

function StudentProgressView({ studentId }: { studentId: number }) {
  const student = useQuery({ queryKey: qk.student(studentId), queryFn: () => getStudent(studentId) });
  const [params, setParams] = useSearchParams();
  const rawScale = params.get('scale');
  const scale: StatsScale = rawScale === 'day' || rawScale === 'month' ? rawScale : 'week';
  const rawDate = params.get('date');
  const date: ISODate | undefined = rawDate !== null && isIsoDate(rawDate) ? rawDate : undefined;
  const stats = useQuery({
    queryKey: qk.studentStats(studentId, scale, date),
    queryFn: () => getStudentStats(studentId, scale, date),
    placeholderData: keepPreviousData,
    // Reopening a student's charts should include reports sent since the counselor last visited.
    staleTime: 0,
  });
  useDocumentTitle(student.data ? `پیشرفت ${student.data.name}` : 'گزارش‌ها و نمودارها');

  return (
    <QueryState query={student}>
      {(owner) => <>
        <nav className="breadcrumb" aria-label="مسیر"><Link to={`/students/${studentId}`}>{owner.name}</Link></nav>
        <h1>پیشرفت {owner.name}</h1>
        <p className="muted">گزارش‌های مطالعه و نتایج تست این دانش‌آموز، با همان نمودارهای پنل دانش‌آموز.</p>
        <StudentReportLinks studentId={studentId} current="progress" />
        <QueryState query={stats}>
          {(data) => <div aria-busy={stats.isPlaceholderData}>
            <ScalePicker scale={data.scale} stats={data} onChange={(next, nextDate) => setParams({ scale: next, date: nextDate })} />
            <StudyStatsView stats={data} />
          </div>}
        </QueryState>
      </>}
    </QueryState>
  );
}

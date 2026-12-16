import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { useSearchParams } from 'react-router';
import { getMyStats, sqk } from '../api/student';
import type { ISODate, StatsScale } from '../api/types';
import { STUDENT_APP_NAME, useDocumentTitle } from '../app/useDocumentTitle';
import { QueryState } from '../components/QueryState';
import { ScalePicker } from '../components/charts/ScalePicker';
import { StudyStatsView } from '../components/charts/StudyStatsView';
import { isIsoDate } from '../lib/dates';
import { STUDENT_HOME } from './paths';
import { studentErrorMessage } from './studentErrors';
import { MotivationPanel } from './MotivationPanel';
import { SavedDrafts } from './SavedDrafts';
import { StudyArtwork } from '../components/StudyArtwork';

const HOME = { to: STUDENT_HOME, label: 'بازگشت به برنامه' };

function parseScale(raw: string | null): StatsScale {
  return raw === 'day' || raw === 'week' || raw === 'month' ? raw : 'week';
}

/**
 * The student's own study time and test results by day, week or month. The scale and the day shown
 * live in the URL (`?scale=week&date=2026-10-07`), so a reload or the back button keeps the view. The
 * server resolves the range and every figure; this page only draws them.
 */
export function MyStatsPage() {
  useDocumentTitle('گزارش‌های من', STUDENT_APP_NAME);
  const [params, setParams] = useSearchParams();
  const scale = parseScale(params.get('scale'));
  const rawDate = params.get('date');
  const date: ISODate | undefined = rawDate !== null && isIsoDate(rawDate) ? rawDate : undefined;

  const stats = useQuery({
    queryKey: sqk.stats(scale, date),
    queryFn: () => getMyStats(scale, date),
    // Keeps the picker (and the focus on its button) on screen while the next range loads.
    placeholderData: keepPreviousData,
  });

  return (
    <>
      <header className="stats-artwork-intro"><div><h1>گزارش‌های من</h1><p className="muted">زمان مطالعه و درصد تست‌هایت در هر روز، هفته یا ماه.</p></div><StudyArtwork variant="progress" /></header>
      <MotivationPanel showWeek={false} />
      <SavedDrafts />
      <QueryState query={stats} home={HOME} errorText={studentErrorMessage}>
        {(data) => (
          <div aria-busy={stats.isPlaceholderData}>
            <ScalePicker
              scale={data.scale}
              stats={data}
              onChange={(next, nextDate) => setParams({ scale: next, date: nextDate })}
            />
            <StudyStatsView stats={data} />
          </div>
        )}
      </QueryState>
    </>
  );
}

import { Link } from 'react-router';
import type { ISODate, Report } from '../api/types';
import { JalaliDate } from '../components/JalaliDate';
import { AppIcon } from '../components/AppIcon';
import { dayLabel, reportFor } from './planView';
import { reportPath } from './paths';

/** One row per reportable day, newest first; the dedicated today region carries the primary action. */
export function DayList({
  days,
  today,
  planId,
  reports,
}: {
  days: ISODate[];
  today: ISODate;
  planId: number;
  reports: Report[];
}) {
  return (
    <ul className="student-days" aria-label="روزهای گزارش">
      {days.map((date) => {
        const reported = reportFor(reports, planId, date) !== undefined;
        const label = dayLabel(date, today);
        const labelId = `day-${date}`;
        const named = date === today || label === 'دیروز';
        return (
          <li key={date} className={`student-day${date === today ? ' student-day-today' : ''}`}>
            <span className="student-day-name">
              <span id={labelId} className="student-day-label">
                <AppIcon name="calendar" />{label}
              </span>
              {named ? (
                <span className="muted student-day-date">
                  <JalaliDate iso={date} />
                </span>
              ) : null}
            </span>
            <span className={`chip ${reported ? 'chip-green' : 'chip-yellow'} student-day-status`}>
              {reported ? <AppIcon name="check" /> : null}{reported ? 'ثبت شده' : 'ثبت نشده'}
            </span>
            <Link
              to={reportPath(date)}
              aria-describedby={labelId}
              className="btn student-day-link"
            >
              {reported ? 'ویرایش گزارش' : 'ثبت گزارش'}
              <AppIcon name={reported ? 'edit' : 'arrow'} />
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

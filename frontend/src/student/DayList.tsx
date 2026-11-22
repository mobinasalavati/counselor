import { Link } from 'react-router';
import type { ISODate, Report } from '../api/types';
import { JalaliDate } from '../components/JalaliDate';
import { dayLabel, reportFor } from './planView';
import { reportPath } from './paths';

/** One row per reportable day (already newest first); the row of `today` carries the primary action. */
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
          <li key={date} className="student-day">
            <span className="student-day-name">
              <span id={labelId} className="student-day-label">
                {label}
              </span>
              {named ? (
                <span className="muted student-day-date">
                  <JalaliDate iso={date} />
                </span>
              ) : null}
            </span>
            <span className={`chip ${reported ? 'chip-green' : 'chip-yellow'} student-day-status`}>
              {reported ? 'ثبت شده' : 'ثبت نشده'}
            </span>
            <Link
              to={reportPath(date)}
              aria-describedby={labelId}
              className={`btn student-day-link${date === today ? ' btn-primary' : ''}`}
            >
              {reported ? 'ویرایش گزارش' : 'ثبت گزارش'}
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

import { Link } from 'react-router';
import type { ISODate, Report } from '../api/types';
import { JalaliDate } from '../components/JalaliDate';
import { AppIcon } from '../components/AppIcon';
import { dayLabel, reportFor } from './planView';
import { reportPath } from './paths';
import { useReportingStatus } from './ReportingStatusContext';

/** One row per reportable day, newest first; the dedicated today region carries the primary action. */
export function DayList({
  days,
  today,
  planId,
  reports,
  todayActionElsewhere = false,
}: {
  days: ISODate[];
  today: ISODate;
  planId: number;
  reports: Report[];
  todayActionElsewhere?: boolean;
}) {
  const status = useReportingStatus();
  return (
    <ul className="student-days" aria-label="روزهای گزارش">
      {days.map((date) => {
        const duty = status?.obligations.find(item => item.plan_id === planId && item.report_date === date);
        const reported = reportFor(reports, planId, date) !== undefined || !!duty && (duty.submitted_at !== null || duty.state === 'on_time' || duty.state === 'late');
        const waived = duty?.state === 'waived';
        const finalized = !!duty && (duty.state === 'late' || !!status && Date.parse(duty.due_at) <= Date.parse(status.server_time));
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
                  <JalaliDate iso={date} weekday />
                </span>
              ) : null}
            </span>
            <span className={`chip ${waived ? '' : reported ? 'chip-green' : 'chip-yellow'} student-day-status`}>
              {reported && !waived ? <AppIcon name="check" /> : null}{waived ? 'معاف' : reported ? 'ثبت شده' : 'ثبت نشده'}
            </span>
            {!waived && !(todayActionElsewhere && date === today) && <Link
              to={reportPath(date)}
              aria-describedby={labelId}
              className="btn student-day-link"
            >
              {reported ? finalized ? 'مشاهدهٔ گزارش' : 'ویرایش گزارش' : 'ثبت گزارش'}
              <AppIcon name={reported && !finalized ? 'edit' : 'arrow'} />
            </Link>}
          </li>
        );
      })}
    </ul>
  );
}

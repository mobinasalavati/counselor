import { Link } from 'react-router';
import { formatCount } from '../../lib/format';
import { dashboardSummary, type CohortEntry } from '../students/cohort';

export function DashboardSummary({ entries, today }: { entries: CohortEntry[]; today: string }) {
  const summary = dashboardSummary(entries, today);
  const items = [
    { label: 'دانش‌آموزان فعال', to: '/students', count: summary.total, known: summary.total },
    { label: 'نیازمند پیگیری', to: '/students?status=attention', ...summary.attention },
    { label: 'دارای گزارش معوق', to: '/students?status=overdue', ...summary.overdue },
    { label: 'برنامهٔ پایان‌یافته و هنوز فعال', to: '/students?status=ended_plan', ...summary.ended },
  ];
  return <section aria-label="خلاصهٔ داشبورد" className="cohort-summary dashboard-summary">
    {items.map((item, index) => <Link data-tour={index === 0 ? 'counselor-summary' : undefined} className="card dashboard-summary-item" key={item.to} to={item.to}>
      <dl><dt>{item.label}</dt><dd>{summary.total > 0 && item.known === 0 ? 'نامشخص' : `${formatCount(item.count)} نفر`}</dd></dl>
      {item.known < summary.total && <small>اطلاعات {formatCount(item.known)} از {formatCount(summary.total)} نفر</small>}
    </Link>)}
  </section>;
}

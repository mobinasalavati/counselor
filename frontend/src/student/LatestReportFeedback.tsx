import { useQuery } from '@tanstack/react-query';
import { getReview } from '../api/motivation';
import type { Report } from '../api/types';
import { FeedbackReceipt } from '../components/ReportFeedback';
import { formatJalali } from '../lib/jalali';

export function LatestReportFeedback({ report }: { report: Report }) {
  const query = useQuery({ queryKey: ['student', 'report-review', report.plan_id, report.report_date], queryFn: () => getReview(report.plan_id, report.report_date, true), enabled: report.feedback === undefined, retry: false, staleTime: 0 });
  const feedback = report.feedback ?? query.data;
  if (!feedback?.review) return null;
  const current = feedback.current && (report.revision === undefined || (feedback.report_revision === report.revision && feedback.review.report_revision === report.revision));
  return <section className="card section latest-report-feedback" aria-label="پیام مشاور دربارهٔ گزارشت"><h2>گزارش {formatJalali(report.report_date)}؛ پیام مشاورت</h2><FeedbackReceipt value={{ ...feedback, current }} /></section>;
}

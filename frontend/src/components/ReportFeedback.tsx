import { useQuery } from '@tanstack/react-query';
import { getReview, reactionLabels, type ReviewView } from '../api/motivation';

export const feedbackTime = (at: string) => new Date(at).toLocaleString('fa-IR', { timeZone: 'Asia/Tehran' });
export function FeedbackReceipt({ value }: { value: ReviewView }) {
  const review = value.review;
  if (!review) return null;
  return <aside className="report-feedback" aria-label="بازخورد واقعی مشاور">
    <p><strong>{review.counselor_name}</strong>: {reactionLabels[review.reaction]}</p>
    {review.message && <p>{review.message}</p>}
    <p className="muted">{feedbackTime(review.updated_at)}{!value.current && ' · این بازخورد برای نسخهٔ قبلی گزارش است.'}</p>
  </aside>;
}
export function StudentReportFeedback({ planId, date, feedback }: { planId: number; date: string; feedback?: ReviewView }) {
  const query = useQuery({ queryKey: ['student', 'report-review', planId, date], queryFn: () => getReview(planId, date, true), retry: false, staleTime: 0, enabled: feedback === undefined });
  const value = feedback ?? query.data;
  return value ? <FeedbackReceipt value={value} /> : null;
}

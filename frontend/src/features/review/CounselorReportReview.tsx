import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { getReview, reactionLabels, saveReview, type Review } from '../../api/motivation';
import { qk } from '../../api/queryKeys';
import type { Report } from '../../api/types';
import { FeedbackReceipt } from '../../components/ReportFeedback';

export function CounselorReportReview({ report }: { report: Report }) {
  const client = useQueryClient();
  const key = ['report-review', report.plan_id, report.report_date, report.revision ?? 1];
  const query = useQuery({ queryKey: key, queryFn: () => getReview(report.plan_id, report.report_date), retry: false, staleTime: 0, enabled: report.feedback === undefined, initialData: report.feedback });
  const [message, setMessage] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const currentMessage = message ?? query.data?.review?.message ?? '';
  const mutation = useMutation({ mutationFn: (reaction: Review['reaction']) => saveReview(report.plan_id, report.report_date, report.revision ?? 1, reaction, currentMessage), onSuccess: data => { client.setQueryData(key, data); setMessage(null); setSaved(true); }, onError: () => { void client.invalidateQueries({ queryKey: qk.reports(report.plan_id) }); void query.refetch(); } });
  return <div className="counselor-report-review">
    {query.data && <FeedbackReceipt value={query.data} />}
    <details><summary>ثبت یا تغییر بازخورد مشاور</summary><div className="field"><label htmlFor={`feedback-${report.plan_id}-${report.report_date}`}>پیام کوتاه (اختیاری)</label><textarea id={`feedback-${report.plan_id}-${report.report_date}`} maxLength={1000} value={currentMessage} disabled={mutation.isPending} onChange={event => setMessage(event.target.value)} /></div></details>
    <div className="row-actions">{(Object.keys(reactionLabels) as Review['reaction'][]).map(reaction => <button className="btn btn-quiet" type="button" key={reaction} disabled={query.isPending || query.isError || mutation.isPending || (query.data?.report_revision !== (report.revision ?? 1))} onClick={() => { setSaved(false); mutation.mutate(reaction); }}>{reactionLabels[reaction]}</button>)}</div>
    {saved && <p role="status">بازخورد ثبت شد.</p>}
    {(query.isError || mutation.isError || (query.data && query.data.report_revision !== (report.revision ?? 1))) && <p className="muted">بازخورد تأیید نشد یا نسخهٔ گزارش تغییر کرده است؛ گزارش تازه را مرور کنید. <button className="btn btn-quiet" type="button" onClick={() => { void client.invalidateQueries({ queryKey: qk.reports(report.plan_id) }); void query.refetch(); }}>دریافت نسخهٔ تازهٔ گزارش</button></p>}
  </div>;
}

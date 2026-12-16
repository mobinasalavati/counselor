import { useIsMutating, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { getExplanation, saveExplanation, type ExplanationView } from '../../api/motivation';
import { feedbackTime } from '../../components/ReportFeedback';

export function ExplanationReceipt({ value }: { value: ExplanationView }) {
  if (!value.explanation) return null;
  return <aside className="report-feedback"><p>{value.explanation.message}</p><p className="muted">{value.explanation.counselor_name} · {feedbackTime(value.explanation.updated_at)}{!value.current && ' · مربوط به نسخهٔ قبلی برنامه'}</p></aside>;
}
export function PlanExplanationEditor({ planId, editable, contentVersion = '' }: { planId: number; editable: boolean; contentVersion?: string }) {
  const client = useQueryClient();
  const key = ['plan-explanation', planId, contentVersion];
  const query = useQuery({ queryKey: key, queryFn: () => getExplanation(planId), retry: false, staleTime: 0 });
  const [text, setText] = useState<string | null>(null);
  const [editingHash, setEditingHash] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const busy = useIsMutating() > 0;
  const mutation = useMutation({ mutationFn: () => saveExplanation(planId, editingHash ?? query.data?.content_hash ?? '', text ?? query.data?.explanation?.message ?? ''), onSuccess: value => { client.setQueryData(key, value); setText(null); setEditingHash(null); setSaved(true); }, onError: () => { void query.refetch(); } });
  const changed = editingHash !== null && editingHash !== query.data?.content_hash;
  return <section className="card section" aria-label="توضیح مشاور دربارهٔ برنامه"><h2>توضیح مشاور دربارهٔ برنامه</h2>
    {query.data && <ExplanationReceipt value={query.data} />}
    {editable && <form onSubmit={event => { event.preventDefault(); setSaved(false); mutation.mutate(); }}>
      <div className="field"><label htmlFor={`plan-explanation-${planId}`}>توضیح مشاور دربارهٔ برنامه</label><textarea id={`plan-explanation-${planId}`} maxLength={2000} value={text ?? query.data?.explanation?.message ?? ''} disabled={query.isPending || mutation.isPending} onChange={event => { setText(event.target.value); setEditingHash(old => old ?? query.data?.content_hash ?? null); }} /><p className="muted">اختیاری؛ ابتدا تغییرات برنامه را ذخیره کنید. توضیح برای همین نسخهٔ ذخیره‌شده ثبت می‌شود و دانش‌آموز پس از ارسال برنامه آن را می‌بیند.</p></div>
      {changed && <p className="alert">برنامه از زمان نوشتن توضیح تغییر کرده است. پس از مرور تغییرات، <button className="btn btn-quiet" type="button" onClick={() => setEditingHash(query.data?.content_hash ?? null)}>تأیید نسخهٔ تازه برای این توضیح</button></p>}
      <button className="btn" type="submit" disabled={busy || query.isPending || query.isError || changed || !(text ?? query.data?.explanation?.message ?? '').trim()}>ذخیره توضیح برنامه</button>
    </form>}
    {saved && <p role="status">توضیح برنامه ذخیره شد.</p>}
    {(query.isError || mutation.isError) && <p className="muted">توضیح ذخیره یا دریافت نشد؛ متن واردشده حفظ شده است. <button className="btn btn-quiet" type="button" onClick={() => void query.refetch()}>بررسی دوبارهٔ توضیح</button></p>}
  </section>;
}

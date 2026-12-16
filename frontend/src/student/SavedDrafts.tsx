import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { listDrafts } from '../api/motivation';
import { formatJalali } from '../lib/jalali';
import { DraftPreview } from './DraftStatus';
import { reportPath } from './paths';

export function SavedDrafts() {
  const query = useQuery({ queryKey: ['student', 'saved-report-drafts'], queryFn: listDrafts, retry: false, staleTime: 0 });
  if (!query.data?.drafts.length) return null;
  return <section className="card section"><h2>پیش‌نویس‌های من</h2><p className="muted">پیش‌نویس، گزارش نهایی نیست. نسخه‌های بسته‌شده فقط برای مرور خصوصی و تا پایان فرصت نگهداری نمایش داده می‌شوند.</p>{query.data.drafts.map(item => item.draft && <details key={`${item.draft.plan_id}/${item.draft.date}`}><summary>{formatJalali(item.draft.date)} · {item.editable ? 'قابل ادامه' : 'فقط‌خواندنی'}</summary><DraftPreview draft={item.draft.data} />{item.editable && <Link to={reportPath(item.draft.date)}>ادامهٔ ثبت گزارش</Link>}</details>)}</section>;
}

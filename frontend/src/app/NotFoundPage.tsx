import { Link } from 'react-router';
import { useDocumentTitle } from './useDocumentTitle';

export function NotFoundPage() {
  useDocumentTitle('صفحه پیدا نشد');
  return (
    <section>
      <h1>صفحه پیدا نشد</h1>
      <p>نشانی درخواستی وجود ندارد یا شناسهٔ آن نامعتبر است.</p>
      <p>
        <Link to="/">بازگشت به داشبورد</Link>
      </p>
    </section>
  );
}

import { Link } from 'react-router';
import { STUDENT_APP_NAME, useDocumentTitle } from '../app/useDocumentTitle';
import { STUDENT_HOME } from './paths';

export function StudentNotFound() {
  useDocumentTitle('صفحه پیدا نشد', STUDENT_APP_NAME);
  return (
    <main className="student-main student-narrow" id="main">
      <h1>صفحه پیدا نشد</h1>
      <p>نشانی درخواستی وجود ندارد.</p>
      <p>
        <Link to={STUDENT_HOME}>بازگشت به برنامه</Link>
      </p>
    </main>
  );
}

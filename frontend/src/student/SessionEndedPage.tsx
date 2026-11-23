import { STUDENT_APP_NAME, useDocumentTitle } from '../app/useDocumentTitle';
import type { StudentAnonymousReason } from './StudentSession';
import { StudyArtwork } from '../components/StudyArtwork';

const HEADINGS: Record<StudentAnonymousReason, string> = {
  expired: 'نشست شما پایان یافته است',
  signed_out: 'از حساب خارج شدید',
};

/** Shown when there is no session and no access link in memory to go back to. */
export function SessionEndedPage({ reason }: { reason: StudentAnonymousReason }) {
  useDocumentTitle(HEADINGS[reason], STUDENT_APP_NAME);
  return (
    <main className="student-main student-narrow student-entry" id="main">
      <StudyArtwork />
      <h1>{HEADINGS[reason]}</h1>
      <p>برای ورود دوباره، لینک اختصاصی‌ای را که مشاورتان فرستاده باز کنید.</p>
    </main>
  );
}

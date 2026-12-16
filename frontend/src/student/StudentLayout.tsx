import { useState } from 'react';
import { NavLink, Outlet } from 'react-router';
import { AppIcon } from '../components/AppIcon';
import { RouteNotice } from '../components/RouteNotice';
import { STUDENT_HOME, STUDENT_PLANS, STUDENT_STATS } from './paths';
import { useStudentSession } from './StudentSession';
import { ReportDraftProvider } from './ReportDrafts';
import { ReportingGate } from './ReportingGate';

export function StudentLayout() {
  const { profile, signOut } = useStudentSession();
  const [leaving, setLeaving] = useState(false);

  async function onSignOut() {
    setLeaving(true);
    // Signing out makes the session anonymous; `RequireStudentSession` then moves on.
    await signOut();
  }

  return (
    <div className="student-layout">
      <a className="skip-link" href="#main">
        پرش به محتوای اصلی
      </a>
      <header className="student-header">
        <span className="student-brand"><span className="brand-mark"><AppIcon name="book" /></span>برنامهٔ مطالعهٔ من</span>
        <span className="student-name">{profile?.name}</span>
        <button
          type="button"
          className="btn btn-quiet student-logout"
          onClick={onSignOut}
          disabled={leaving}
        >
          <AppIcon name="logout" /> خروج
        </button>
      </header>
      <nav className="student-nav" aria-label="بخش‌ها">
        <NavLink className="student-nav-link" to={STUDENT_HOME} end>برنامهٔ من</NavLink>
        <NavLink className="student-nav-link" to={STUDENT_PLANS}>برنامه‌های قبلی</NavLink>
        <NavLink className="student-nav-link" to={STUDENT_STATS}>گزارش‌های من</NavLink>
      </nav>
      <main id="main" tabIndex={-1} className="student-main">
        <RouteNotice showSuccessIcon />
        <ReportDraftProvider><ReportingGate><Outlet /></ReportingGate></ReportDraftProvider>
        <footer className="student-footer"><AppIcon name="leaf" /> قدم‌های کوچک هم بخشی از مسیرند.</footer>
      </main>
    </div>
  );
}

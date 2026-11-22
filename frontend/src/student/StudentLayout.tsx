import { useState } from 'react';
import { Outlet } from 'react-router';
import { RouteNotice } from '../components/RouteNotice';
import { useStudentSession } from './StudentSession';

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
        <span className="student-brand">برنامهٔ مطالعهٔ من</span>
        <span className="student-name">{profile?.name}</span>
        <button
          type="button"
          className="btn btn-quiet student-logout"
          onClick={onSignOut}
          disabled={leaving}
        >
          خروج
        </button>
      </header>
      <main id="main" tabIndex={-1} className="student-main">
        <RouteNotice />
        <Outlet />
      </main>
    </div>
  );
}

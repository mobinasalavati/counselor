import { useState } from 'react';
import { NavLink, Outlet } from 'react-router';
import { useAuth } from '../auth/AuthProvider';
import { APP_NAME } from './useDocumentTitle';

export function Layout() {
  const { counselor, signOut } = useAuth();
  const [leaving, setLeaving] = useState(false);

  async function onSignOut() {
    setLeaving(true);
    // Signing out makes the session anonymous; `RequireAuth` then moves to /login.
    await signOut();
  }

  return (
    <div className="layout">
      <a className="skip-link" href="#main">
        پرش به محتوای اصلی
      </a>
      <header className="app-header">
        <span className="brand">{APP_NAME}</span>
        <nav aria-label="ناوبری اصلی" className="app-nav">
          <NavLink to="/" end>
            داشبورد
          </NavLink>
          <NavLink to="/students">دانش‌آموزان</NavLink>
        </nav>
        <div className="app-user">
          <span className="counselor-name">{counselor?.name}</span>
          <button
            type="button"
            className="btn btn-quiet"
            onClick={onSignOut}
            disabled={leaving}
          >
            خروج
          </button>
        </div>
      </header>
      <main id="main" tabIndex={-1} className="app-main">
        <Outlet />
      </main>
    </div>
  );
}

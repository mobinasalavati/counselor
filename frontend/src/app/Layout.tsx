import { useState } from 'react';
import { NavLink, Outlet } from 'react-router';
import { useAuth } from '../auth/AuthProvider';
import { APP_NAME } from './useDocumentTitle';
import { AppIcon } from '../components/AppIcon';

export function Layout() {
  const { counselor, signOut } = useAuth();
  const counselorName = counselor?.name?.trim();
  const displayedName = counselorName?.toLowerCase() === 'counselor' ? 'مشاور' : counselorName;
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
        <span className="brand">
          <span className="brand-mark"><AppIcon name="book" /></span>
          <span className="counselor-brand-text"><span>{APP_NAME}</span><small>پنل مشاور</small></span>
        </span>
        <nav aria-label="ناوبری اصلی" className="app-nav">
          <NavLink to="/" end>
            <AppIcon name="home" />داشبورد
          </NavLink>
          <NavLink data-tour="counselor-students" to="/students"><AppIcon name="users" />دانش‌آموزان</NavLink>
        </nav>
        <div className="app-user">
          <span className="counselor-name">{displayedName}</span>
          <button
            type="button"
            className="btn btn-quiet"
            onClick={onSignOut}
            disabled={leaving}
          >
            <AppIcon name="logout" />خروج
          </button>
        </div>
      </header>
      <main id="main" tabIndex={-1} className="app-main">
        <Outlet />
      </main>
    </div>
  );
}

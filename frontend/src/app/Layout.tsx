import { useState } from 'react';
import { NavLink, Outlet, useNavigate } from 'react-router';
import { useAuth } from '../auth/AuthProvider';
import { APP_NAME } from './useDocumentTitle';

export function Layout() {
  const { counselor, signOut } = useAuth();
  const navigate = useNavigate();
  const [leaving, setLeaving] = useState(false);

  async function onSignOut() {
    setLeaving(true);
    await signOut();
    navigate('/login', { replace: true });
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

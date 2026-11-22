import type { ReactNode } from 'react';
import { Navigate, useLocation } from 'react-router';
import { useAuth } from './AuthProvider';

export function RequireAuth({ children }: { children: ReactNode }) {
  const { status, anonymousReason } = useAuth();
  const { pathname, search } = useLocation();

  if (status === 'loading') {
    return (
      <div className="page-status" role="status">
        در حال بارگذاری…
      </div>
    );
  }
  if (status === 'anonymous') {
    // An explicit logout must not leave this page behind for the next counselor to land on.
    if (anonymousReason === 'signed_out') return <Navigate to="/login" replace />;
    const next = encodeURIComponent(`${pathname}${search}`);
    return <Navigate to={`/login?next=${next}`} replace />;
  }
  return <>{children}</>;
}

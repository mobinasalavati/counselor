import type { ReactNode } from 'react';
import { Navigate } from 'react-router';
import { SessionEndedPage } from './SessionEndedPage';
import { pinPath } from './paths';
import { useStudentSession } from './StudentSession';

const NOTICES = {
  expired: 'نشست شما پایان یافته است؛ دوباره PIN را وارد کنید.',
  signed_out: 'از حساب خارج شدید.',
} as const;

export function RequireStudentSession({ children }: { children: ReactNode }) {
  const { status, anonymousReason, token } = useStudentSession();

  if (status === 'loading') {
    return (
      <div className="page-status" role="status">
        در حال بارگذاری…
      </div>
    );
  }
  if (status === 'anonymous') {
    const reason = anonymousReason ?? 'expired';
    if (token !== null) {
      return <Navigate to={pinPath(token)} replace state={{ notice: NOTICES[reason] }} />;
    }
    return <SessionEndedPage reason={reason} />;
  }
  return <>{children}</>;
}

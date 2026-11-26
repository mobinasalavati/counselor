import type { ISODate } from '../api/types';

export const STUDENT_HOME = '/me';

/** The student SPA's paths: the PIN page `/s/<token>` (the only SPA path under `/s/`) and everything under `/me`. */
export function isStudentPath(pathname: string): boolean {
  return /^\/s\/[^/]+\/?$/.test(pathname) || /^\/me(\/|$)/.test(pathname);
}

/** The shape of `auth.NewAccessToken` on the backend: 43 base64url characters. */
export function isAccessToken(s: string): boolean {
  return /^[A-Za-z0-9_-]{43}$/.test(s);
}

export const STUDENT_PLANS = '/me/plans';
/** The charts page added with the student statistics (Task 6). */
export const STUDENT_STATS = '/me/stats';

export function planArchivePath(id: number): string {
  return `/me/plans/${id}`;
}

export function pinPath(token: string): string {
  return `/s/${token}`;
}

export function reportPath(date: ISODate): string {
  return `/me/report/${date}`;
}

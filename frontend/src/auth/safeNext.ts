/**
 * The in-app path to go to after login. Only a same-origin absolute path is accepted: it must start
 * with `/` and its second character must be neither `/` nor `\` (`//host` and `/\host` are
 * protocol-relative URLs to browsers); anything else falls back to the dashboard.
 */
export function safeNext(next: string | null): string {
  if (next === null || !next.startsWith('/')) return '/';
  const second = next.charAt(1);
  if (second === '/' || second === '\\') return '/';
  return next;
}

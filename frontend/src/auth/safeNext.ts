// biome-ignore lint/suspicious/noControlCharactersInRegex: rejecting control characters is the point.
const CONTROL_CHARACTERS = /[\u0000-\u001f\u007f]/;
const STRIPPED_BY_URL_PARSER = /[\t\r\n]/g;

function isProtocolRelative(path: string): boolean {
  return path.startsWith('//') || path.startsWith('/\\');
}

/**
 * The in-app path to go to after login. Only a same-origin absolute path is accepted: it must start
 * with `/` and its second character must be neither `/` nor `\` (`//host` and `/\host` are
 * protocol-relative URLs to browsers); anything else falls back to the dashboard. Control characters
 * are rejected outright, because URL parsers strip tab, CR and LF anywhere, so `/<TAB>/host` would
 * otherwise become `//host`.
 */
export function safeNext(next: string | null): string {
  if (next === null || !next.startsWith('/')) return '/';
  if (CONTROL_CHARACTERS.test(next)) return '/';
  if (isProtocolRelative(next)) return '/';
  if (isProtocolRelative(next.replace(STRIPPED_BY_URL_PARSER, ''))) return '/';
  return next;
}

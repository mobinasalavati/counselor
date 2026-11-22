const BASE = '/api/v1';

export class ApiError extends Error {
  status: number;
  code: string;
  details: Record<string, unknown>;

  constructor(
    status: number,
    code: string,
    message: string,
    details: Record<string, unknown> = {},
  ) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

let onUnauthenticated: (() => void) | null = null;

/** Registers the callback run when the server answers 401 `unauthenticated` (a lost session). */
export function setUnauthenticatedHandler(fn: (() => void) | null): void {
  onUnauthenticated = fn;
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

function isJson(res: Response): boolean {
  const type = res.headers.get('Content-Type') ?? '';
  return /\bjson\b/i.test(type);
}

function parseJson(text: string): { ok: true; value: unknown } | { ok: false } {
  try {
    return { ok: true, value: JSON.parse(text) };
  } catch {
    return { ok: false };
  }
}

function unexpected(status: number): ApiError {
  return new ApiError(status, 'unexpected_response', 'unexpected_response');
}

export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';

/**
 * Calls the JSON API (`path` is relative to `/api/v1`). Resolves the parsed body (`undefined` for an
 * empty one, e.g. 204) and rejects with an ApiError for every failure, including a network error
 * (status 0) and a response that is not the documented JSON shape.
 */
export function apiRequest<T>(
  method: HttpMethod,
  path: string,
  body?: unknown,
): Promise<T> {
  return send<T>(method, `${BASE}${path}`, body);
}

/**
 * Like `apiRequest`, but `path` is used as is (no `/api/v1` prefix): for the student routes under `/s/`
 * that the backend serves outside the API prefix.
 */
export function rootRequest<T>(
  method: HttpMethod,
  path: string,
  body?: unknown,
): Promise<T> {
  return send<T>(method, path, body);
}

async function send<T>(method: HttpMethod, url: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' };
  const init: RequestInit = { method, credentials: 'same-origin', headers };
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
    init.body = JSON.stringify(body);
  }

  let res: Response;
  let text: string;
  try {
    res = await fetch(url, init);
    text = await res.text();
  } catch {
    throw new ApiError(0, 'network_error', 'network_error');
  }

  if (res.ok) {
    if (res.status === 204 || text === '') return undefined as T;
    const parsed = isJson(res) ? parseJson(text) : { ok: false as const };
    if (!parsed.ok) throw unexpected(res.status);
    return parsed.value as T;
  }

  const parsed = isJson(res) ? parseJson(text) : { ok: false as const };
  const envelope =
    parsed.ok && isRecord(parsed.value) ? parsed.value.error : undefined;
  if (
    !isRecord(envelope) ||
    typeof envelope.code !== 'string' ||
    typeof envelope.message !== 'string'
  ) {
    throw unexpected(res.status);
  }
  const details = isRecord(envelope.details) ? envelope.details : {};
  const err = new ApiError(res.status, envelope.code, envelope.message, details);
  if (res.status === 401 && err.code === 'unauthenticated') {
    try {
      onUnauthenticated?.();
    } catch {
      // A throwing handler must not replace the ApiError the caller is waiting for.
    }
  }
  throw err;
}

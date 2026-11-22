import { vi } from 'vitest';

export type MockReply = { status?: number; json?: unknown };
type RouteValue = MockReply | ((req: { body: unknown; url: URL }) => MockReply);

const API_PREFIX = '/api/v1';

/**
 * Stubs `fetch` with canned replies. Route keys are `'GET /dashboard'` (path after `/api/v1`, no query
 * string; a path outside `/api/v1`, like `/s/logout`, keeps its full pathname). `calls` records every
 * request with its path (query string included), its `url` (pathname + search before the `/api/v1`
 * stripping, to tell `/s/logout` from `/api/v1/s/logout`) and parsed JSON body.
 * A request no route matches rejects with `Error('unmocked: <METHOD> <path>')`, is listed in `unmatched`
 * and is logged with `console.error` (apiRequest turns the rejection into a `network_error`, which
 * would otherwise hide the missing route).
 */
export function mockApi(routes: Record<string, RouteValue>): {
  calls: Array<{ method: string; path: string; url: string; body: unknown }>;
  unmatched: string[];
} {
  const calls: Array<{ method: string; path: string; url: string; body: unknown }> = [];
  const unmatched: string[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = new URL(String(input), 'http://localhost');
      const method = (init?.method ?? 'GET').toUpperCase();
      const path = url.pathname.startsWith(API_PREFIX)
        ? url.pathname.slice(API_PREFIX.length)
        : url.pathname;
      const body =
        typeof init?.body === 'string' ? JSON.parse(init.body) : undefined;
      calls.push({
        method,
        path: path + url.search,
        url: url.pathname + url.search,
        body,
      });
      const route = routes[`${method} ${path}`];
      if (route === undefined) {
        const message = `unmocked: ${method} ${path}`;
        unmatched.push(`${method} ${path}`);
        console.error(message);
        throw new Error(message);
      }
      const reply = typeof route === 'function' ? route({ body, url }) : route;
      const status = reply.status ?? 200;
      const noBody = status === 204 || reply.json === undefined;
      return new Response(noBody ? null : JSON.stringify(reply.json), {
        status,
        headers: noBody ? {} : { 'Content-Type': 'application/json' },
      });
    }),
  );
  return { calls, unmatched };
}

/** The server's error envelope with a Persian message. */
export function apiError(
  status: number,
  code: string,
  details: object = {},
): MockReply {
  return {
    status,
    json: { error: { code, message: 'پیام آزمایشی سرور', details } },
  };
}

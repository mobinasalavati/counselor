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
      // Legacy screen tests start with reporting disabled, matching the production default.
      // Feature tests override this route explicitly when exercising policies and recovery.
      const defaultStatus = { server_time: '2026-10-08T12:30:00+03:30', today: '2026-10-08', current_policy: { enabled: false, deadline_minutes: 1380, effective_date: '' }, pending_policy: null, obligations: [], blocked: false, overdue_count: 0, on_time_count: 0, due_count: 0, adherence_pct: null, reminder: null, next_check_at: null };
      let motivationDefault: MockReply | undefined;
      const emptyWeek = { start: '2026-10-03', end: '2026-10-09', closed: false, eligible: 0, progress: 0, due: 0, on_time: 0, requested_target: 0, target: 0, target_adjusted: false, corrections: 0 };
      if (method === 'GET' && path === '/s/me/motivation') motivationDefault = { json: { server_time: defaultStatus.server_time, today: defaultStatus.today, enrolled_at: null, current: emptyWeek, previous: null, goal_week: emptyWeek, goal_editable: false, points: 0, streak: 0, best_streak: 0, badges: [] } };
      if (method === 'GET' && path === '/s/me/report-drafts') motivationDefault = { json: { drafts: [] } };
      if (/^\/s\/me\/report-drafts\/\d+\/\d{4}-\d{2}-\d{2}$/.test(path)) {
        if (method === 'GET') motivationDefault = { json: { draft: null, editable: true, expires_at: null, report_revision: 0, report: null } };
        else if (method === 'PUT') { const value = body as { revision: number; base_report_revision: number; task_revision: string; data: unknown }; const parts = path.split('/'); motivationDefault = { json: { editable: true, expires_at: null, report_revision: value.base_report_revision, report: null, draft: { plan_id: Number(parts[4]), date: parts[5], revision: value.revision + 1, base_report_revision: value.base_report_revision, task_revision: value.task_revision, data: value.data, updated_at: defaultStatus.server_time } } }; }
      }
      if (method === 'GET' && /^\/(s\/me\/)?plans\/\d+\/reports\/\d{4}-\d{2}-\d{2}\/review$/.test(path)) motivationDefault = { json: { review: null, current: false, report_revision: 1 } };
      if (method === 'GET' && /^\/(s\/me\/)?plans\/\d+\/explanation$/.test(path)) motivationDefault = { json: { explanation: null, current: false, content_hash: '0'.repeat(32) } };
      const route = routes[`${method} ${path}`] ?? motivationDefault ?? (method === 'GET' && (path === '/s/me/reporting-status' || /^\/students\/\d+\/reporting-status$/.test(path)) ? { json: defaultStatus } : undefined);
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

import { vi } from 'vitest';
import type { Counselor, PlanDetail, StudentDetail, Subject } from '../../api/types';
import { aCounselor, aPlan, aStudentDetail, aSubject } from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/render';

/** The active subjects every plan test offers in the editor. */
export const SUBJECTS: Subject[] = [
  aSubject({ id: 9, student_id: 4, name: 'ریاضی' }),
  aSubject({ id: 12, student_id: 4, name: 'فیزیک' }),
];

/** A plan detail of student 4 (plan 5 unless overridden). */
export function aPlanDetail(over: Partial<PlanDetail> = {}): PlanDetail {
  return { ...aPlan({ id: 5, student_id: 4 }), tasks: [], ...over };
}

/**
 * Mocks everything `/plans/5` loads (the session, the plan, its student and the student's subjects;
 * `GET /plans/5` answers `state.plan`, so a route can change it) and renders the app there.
 */
export function setupPlanPage(
  opts: {
    plan?: Partial<PlanDetail>;
    student?: Partial<StudentDetail>;
    subjects?: Subject[];
    counselor?: Partial<Counselor>;
    path?: string;
  } = {},
  extra: Parameters<typeof mockApi>[0] = {},
) {
  const state = { plan: aPlanDetail(opts.plan) };
  const api = mockApi({
    'GET /auth/me': { json: aCounselor(opts.counselor) },
    'GET /plans/5': () => ({ json: state.plan }),
    'GET /students/4': {
      json: aStudentDetail({ id: 4, name: 'سارا احمدی', ...opts.student }),
    },
    'GET /students/4/subjects': { json: { subjects: opts.subjects ?? SUBJECTS } },
    ...extra,
  });
  return { api, state, ...renderApp(opts.path ?? '/plans/5') };
}

/** Requests other than GET. */
export function writes(api: ReturnType<typeof mockApi>) {
  return api.calls.filter((c) => c.method !== 'GET');
}

/**
 * Holds every request whose `METHOD path` equals `route` until `release()` is called, so a test can act
 * while it is pending. Call after `mockApi`; `held()` counts the requests that reached the gate.
 */
export function holdRequests(route: string): { release: () => void; held: () => number } {
  const inner = globalThis.fetch;
  let open: () => void = () => {};
  const gate = new Promise<void>((resolve) => {
    open = resolve;
  });
  let count = 0;
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = new URL(String(input), 'http://localhost');
      const method = (init?.method ?? 'GET').toUpperCase();
      if (`${method} ${url.pathname.replace(/^\/api\/v1/, '')}` === route) {
        count++;
        await gate;
      }
      return inner(input, init);
    }),
  );
  return { release: () => open(), held: () => count };
}

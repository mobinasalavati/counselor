import { apiRequest, rootRequest } from './client';
import type {
  ISODate,
  Report,
  ReportInput,
  StudentPlan,
  StudentPlanDetail,
  StudentPlanItem,
  StudentProfile,
  Stats,
  StatsScale,
} from './types';

/** Verifies the PIN for an access token; on success the server sets the `st_session` cookie (204). */
export function verifyPin(token: string, pin: string): Promise<void> {
  return rootRequest<void>('POST', `/s/${encodeURIComponent(token)}/verify-pin`, {
    pin,
  });
}

export function studentLogout(): Promise<void> {
  return rootRequest<void>('POST', '/s/logout');
}

export function getStudentMe(): Promise<StudentProfile> {
  return apiRequest<StudentProfile>('GET', '/s/me');
}

export function getMyPlan(): Promise<StudentPlan> {
  return apiRequest<StudentPlan>('GET', '/s/me/plan');
}

export async function listMyReports(): Promise<Report[]> {
  const res = await apiRequest<{ reports: Report[] }>('GET', '/s/me/reports');
  return res.reports;
}

export async function listMyPlans(): Promise<StudentPlanItem[]> {
  const res = await apiRequest<{ plans: StudentPlanItem[] }>('GET', '/s/me/plans');
  return res.plans;
}

export function getMyPlanDetail(id: number): Promise<StudentPlanDetail> {
  return apiRequest<StudentPlanDetail>('GET', `/s/me/plans/${id}`);
}

/** The student's own study statistics for the day, week or month holding `date` (default: today). */
export function getMyStats(scale: StatsScale, date?: ISODate): Promise<Stats> {
  const query = date === undefined ? `scale=${scale}` : `scale=${scale}&date=${date}`;
  return apiRequest<Stats>('GET', `/s/me/stats?${query}`);
}

export function putMyReport(date: ISODate, input: ReportInput): Promise<Report> {
  return apiRequest<Report>('PUT', `/s/me/reports/${date}`, input);
}

/** Query keys of the student app. */
export const sqk = {
  me: ['student', 'me'],
  plan: ['student', 'plan'],
  reports: ['student', 'reports'],
  plans: ['student', 'plans'],
  planDetail: (id: number) => ['student', 'plans', id] as const,
  stats: (scale: StatsScale, date?: ISODate) =>
    ['student', 'stats', scale, date ?? 'today'] as const,
} as const;

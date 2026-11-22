import { apiRequest, rootRequest } from './client';
import type {
  ISODate,
  Report,
  ReportInput,
  StudentPlan,
  StudentProfile,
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

export function putMyReport(date: ISODate, input: ReportInput): Promise<Report> {
  return apiRequest<Report>('PUT', `/s/me/reports/${date}`, input);
}

/** Query keys of the student app. */
export const sqk = {
  me: ['student', 'me'],
  plan: ['student', 'plan'],
  reports: ['student', 'reports'],
} as const;

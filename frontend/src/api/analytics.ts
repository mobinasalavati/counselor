import { apiRequest } from './client';
import type { Dashboard, ISODate, PlanAnalysis, Report, Stats, StatsScale, SubjectHistory } from './types';

/** The same server-computed charts as the student view, scoped to a counselor-owned student. */
export function getStudentStats(studentId: number, scale: StatsScale, date?: ISODate): Promise<Stats> {
  const query = date === undefined ? `scale=${scale}` : `scale=${scale}&date=${date}`;
  return apiRequest<Stats>('GET', `/students/${studentId}/stats?${query}`);
}

export function getDashboard(): Promise<Dashboard> {
  return apiRequest<Dashboard>('GET', '/dashboard');
}

export function getAnalysis(planId: number): Promise<PlanAnalysis> {
  return apiRequest<PlanAnalysis>('GET', `/plans/${planId}/analysis`);
}

/** Asks the AI service again for the closed plan's qualitative notes; resolves the updated analysis. */
export function regenerateNotes(planId: number): Promise<PlanAnalysis> {
  return apiRequest<PlanAnalysis>(
    'POST',
    `/plans/${planId}/analysis/regenerate-notes`,
  );
}

export async function getPlanReports(planId: number): Promise<Report[]> {
  const res = await apiRequest<{ reports: Report[] }>(
    'GET',
    `/plans/${planId}/reports`,
  );
  return res.reports;
}

export function getSubjectHistory(
  studentId: number,
  subjectId: number,
): Promise<SubjectHistory> {
  return apiRequest<SubjectHistory>(
    'GET',
    `/students/${studentId}/subjects/${subjectId}/history`,
  );
}

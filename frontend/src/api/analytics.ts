import { apiRequest } from './client';
import type { Dashboard, PlanAnalysis, Report, SubjectHistory } from './types';

export function getDashboard(): Promise<Dashboard> {
  return apiRequest<Dashboard>('GET', '/dashboard');
}

export function getAnalysis(planId: number): Promise<PlanAnalysis> {
  return apiRequest<PlanAnalysis>('GET', `/plans/${planId}/analysis`);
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

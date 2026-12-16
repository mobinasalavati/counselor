import { apiRequest } from './client';
import type { Report, ReportInput, StudentPlanTask } from './types';

export interface ReportingPolicy { enabled: boolean; deadline_minutes: number; effective_date: string }
export interface ReportObligation {
  id: number; plan_id: number; report_date: string; due_at: string;
  state: 'pending' | 'reminder' | 'overdue' | 'on_time' | 'late' | 'waived' | 'cancelled';
  submitted_at: string | null; waiver_reason: string | null;
}
export interface ReportingStatus {
  server_time: string; today: string; current_policy: ReportingPolicy; pending_policy: ReportingPolicy | null;
  obligations: ReportObligation[]; blocked: boolean; overdue_count: number; on_time_count: number; due_count: number;
  adherence_pct: number | null; reminder: ReportObligation | null; next_check_at: string | null;
}
export type RecoveryTask = Pick<StudentPlanTask, 'id' | 'subject_id' | 'subject_name' | 'title' | 'task_type' | 'unit'>;
export type ActivityKind = 'tasks' | 'no_study' | 'unassigned';
export interface ObligationForm { obligation: ReportObligation; task_revision: string; tasks: RecoveryTask[]; report: Report | null; editable: boolean }
export interface ObligationInput extends ReportInput { activity_kind: ActivityKind; task_revision: string; report_revision: number }
export const reportingKey = ['student', 'reporting-status'] as const;
export const policyKey = (id: number) => ['students', id, 'reporting-status'] as const;
export const obligationKey = (id: number) => ['student', 'obligations', id] as const;
export const getReportingStatus = () => apiRequest<ReportingStatus>('GET', '/s/me/reporting-status');
export const getObligationForm = (id: number) => apiRequest<ObligationForm>('GET', `/s/me/report-obligations/${id}`);
export const submitObligation = (id: number, input: ObligationInput) => apiRequest<Report>('PUT', `/s/me/report-obligations/${id}`, input);
export const getReportingPolicy = (id: number) => apiRequest<ReportingStatus>('GET', `/students/${id}/reporting-status`);
export const setReportingPolicy = (id: number, enabled: boolean, deadline_minutes: number) => apiRequest<ReportingStatus>('PUT', `/students/${id}/reporting-policy`, { enabled, deadline_minutes });
export const waiveReports = (id: number, obligation_ids: number[], reason: string) => apiRequest<ReportingStatus>('POST', `/students/${id}/reporting-waivers`, { obligation_ids, reason });
export const obligationStateLabel: Record<ReportObligation['state'], string> = { pending: 'منتظر گزارش', reminder: 'نزدیک مهلت', overdue: 'معوق', on_time: 'به‌موقع', late: 'با تأخیر', waived: 'معاف', cancelled: 'لغوشده' };
export function deadlineLabel(at: string) { return new Intl.DateTimeFormat('fa-IR', { timeZone: 'Asia/Tehran', hour: '2-digit', minute: '2-digit' }).format(new Date(at)); }

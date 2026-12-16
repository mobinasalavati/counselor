import { apiRequest } from './client';
import type { ReportDraft } from '../student/ReportDrafts';
import type { Report } from './types';

export interface SavedDraft { plan_id: number; date: string; revision: number; base_report_revision: number; task_revision: string; data: ReportDraft; updated_at: string }
export interface DraftEnvelope { draft: SavedDraft | null; editable: boolean; expires_at: string | null; report_revision: number; report?: Report | null }
export const draftKey = (id: number, date: string) => ['student', 'report-draft', id, date] as const;
export const getDraft = (id: number, date: string) => apiRequest<DraftEnvelope>('GET', `/s/me/report-drafts/${id}/${date}`);
export const saveDraft = (id: number, date: string, revision: number, data: ReportDraft) => apiRequest<DraftEnvelope>('PUT', `/s/me/report-drafts/${id}/${date}`, { revision, base_report_revision: data.reportRevision ?? 0, task_revision: data.taskRevision ?? '', data });
export const listDrafts = () => apiRequest<{ drafts: DraftEnvelope[] }>('GET', '/s/me/report-drafts');
export interface Week { start: string; end: string; closed: boolean; eligible: number; progress: number; due: number; on_time: number; requested_target: number; target: number; target_adjusted: boolean; corrections: number }
export interface MotivationStatus { server_time: string; today: string; enrolled_at: string | null; current: Week; previous: Week | null; goal_week: Week; goal_editable: boolean; points: number; streak: number; best_streak: number; badges: { code: string; earned_at: string }[] }
export const motivationKey = ['student', 'motivation'] as const;
export const getMotivation = () => apiRequest<MotivationStatus>('GET', '/s/me/motivation');
export const setGoal = (target: number) => apiRequest<MotivationStatus>('PUT', '/s/me/motivation/goal', { target });
export interface Review { report_revision: number; reaction: 'seen' | 'encourage' | 'discuss'; message: string; counselor_name: string; reviewed_at: string; updated_at: string }
export interface ReviewView { review: Review | null; current: boolean; report_revision: number }
export const reactionLabels = { seen: 'گزارشت را دیدم', encourage: 'ادامه بده', discuss: 'دربارهٔ این روز صحبت می‌کنیم' } as const;
export const getReview = (id: number, date: string, student = false) => apiRequest<ReviewView>('GET', `${student ? '/s/me' : ''}/plans/${id}/reports/${date}/review`);
export const saveReview = (id: number, date: string, report_revision: number, reaction: Review['reaction'], message: string) => apiRequest<ReviewView>('PUT', `/plans/${id}/reports/${date}/review`, { report_revision, reaction, message });
export interface ExplanationView { explanation: { message: string; counselor_name: string; updated_at: string } | null; content_hash: string; current: boolean }
export const getExplanation = (id: number, student = false) => apiRequest<ExplanationView>('GET', `${student ? '/s/me' : ''}/plans/${id}/explanation`);
export const saveExplanation = (id: number, content_hash: string, message: string) => apiRequest<ExplanationView>('PUT', `/plans/${id}/explanation`, { content_hash, message });

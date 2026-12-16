import { afterEach, describe, expect, it, vi } from 'vitest';
import { ACCESS_TOKEN, aStats, aCopyMessage, aNextPlan, aPlan, aStudent, aStudentDetail, aStudentPlan, aStudentPlanDetail, aStudentPlanItem, aStudentProfile, aSubject, aTaskProgress, anAnalysis, aDashboardCard, aReport } from '../test/fixtures';
import { getMyPlan, getMyPlanDetail, getMyStats, getStudentMe, listMyPlans, listMyReports, putMyReport, sqk, studentLogout, verifyPin } from './student';
import { mockApi } from '../test/mockApi';
import { getAnalysis, getDashboard, getPlanReports, getStudentStats, getSubjectHistory, regenerateNotes } from './analytics';
import { login, logout, me } from './auth';
import {
  approvePlan,
  cancelPlan,
  completePlan,
  createPlan,
  createTasks,
  deletePlan,
  deleteTask,
  generateNext,
  getCopyMessage,
  getPlan,
  listStudentPlans,
  patchPlan,
  patchTask,
} from './plans';
import {
  archiveStudent,
  archiveSubject,
  createStudent,
  createSubjects,
  getStudent,
  listStudents,
  listSubjects,
  patchStudent,
  patchSubject,
  regenerateToken,
  setPin,
} from './students';
import { qk } from './queryKeys';

const student = aStudent();
const subject = aSubject();
const plan = aPlan();
const task = aTaskProgress();
const range = { start_date: '2026-10-01', end_date: '2026-10-14' };
const counselor = { id: 1, email: 'a@b.c', name: 'مشاور' };
const history = { subject_id: 9, subject_name: 'ریاضی', points: [] };
const analysis = anAnalysis();
const dashboard = { today: '2026-10-08', students: [aDashboardCard()] };
const completion = { plan, analysis };
const nextPlan = aNextPlan({ ...plan, tasks: [task] });
const regenerated = anAnalysis({ ai_status: 'ok', ai_summary: 'خلاصهٔ تازه' });
const copyMessage = aCopyMessage();
const created = { student, pin: '1234', access_token: 't', access_path: '/s/t' };

type Row = {
  name: string;
  call: () => Promise<unknown>;
  /** Route key: method and path without the query string. */
  route: string;
  /** Path as requested, query string included. */
  path: string;
  body: unknown;
  reply: { status?: number; json?: unknown };
  result: unknown;
};

const rows: Row[] = [
  { name: 'login', call: () => login('a@b.c', 'pw'), route: 'POST /auth/login', path: '/auth/login', body: { email: 'a@b.c', password: 'pw' }, reply: { json: counselor }, result: counselor },
  { name: 'logout', call: () => logout(), route: 'POST /auth/logout', path: '/auth/logout', body: undefined, reply: { status: 204 }, result: undefined },
  { name: 'me', call: () => me(), route: 'GET /auth/me', path: '/auth/me', body: undefined, reply: { json: counselor }, result: counselor },

  { name: 'listStudents', call: () => listStudents(), route: 'GET /students', path: '/students?archived=false', body: undefined, reply: { json: { students: [student] } }, result: [student] },
  { name: 'listStudents(true)', call: () => listStudents(true), route: 'GET /students', path: '/students?archived=true', body: undefined, reply: { json: { students: [student] } }, result: [student] },
  { name: 'createStudent', call: () => createStudent({ name: 'x', track: 'ریاضی', grade: 'دهم', target_rank: null, exam_date: null }), route: 'POST /students', path: '/students', body: { name: 'x', track: 'ریاضی', grade: 'دهم', target_rank: null, exam_date: null }, reply: { status: 201, json: created }, result: created },
  { name: 'getStudent', call: () => getStudent(3), route: 'GET /students/3', path: '/students/3', body: undefined, reply: { json: aStudentDetail() }, result: aStudentDetail() },
  { name: 'patchStudent', call: () => patchStudent(3, { target_rank: null }), route: 'PATCH /students/3', path: '/students/3', body: { target_rank: null }, reply: { json: student }, result: student },
  { name: 'archiveStudent', call: () => archiveStudent(3), route: 'POST /students/3/archive', path: '/students/3/archive', body: undefined, reply: { json: student }, result: student },
  { name: 'setPin without a pin', call: () => setPin(3), route: 'POST /students/3/pin', path: '/students/3/pin', body: {}, reply: { json: { generated: true, pin: '4821' } }, result: { generated: true, pin: '4821' } },
  { name: 'setPin with a pin', call: () => setPin(3, '0042'), route: 'POST /students/3/pin', path: '/students/3/pin', body: { pin: '0042' }, reply: { json: { generated: false } }, result: { generated: false } },
  { name: 'regenerateToken', call: () => regenerateToken(3), route: 'POST /students/3/regenerate-token', path: '/students/3/regenerate-token', body: undefined, reply: { json: { access_token: 'n' } }, result: { access_token: 'n' } },
  { name: 'listSubjects', call: () => listSubjects(2), route: 'GET /students/2/subjects', path: '/students/2/subjects?archived=false', body: undefined, reply: { json: { subjects: [subject] } }, result: [subject] },
  { name: 'listSubjects(archived)', call: () => listSubjects(2, true), route: 'GET /students/2/subjects', path: '/students/2/subjects?archived=true', body: undefined, reply: { json: { subjects: [subject] } }, result: [subject] },
  { name: 'createSubjects', call: () => createSubjects(2, [{ name: 'ریاضی', baseline_level: 'weak', resource: null, note: null }]), route: 'POST /students/2/subjects', path: '/students/2/subjects', body: [{ name: 'ریاضی', baseline_level: 'weak', resource: null, note: null }], reply: { status: 201, json: { subjects: [subject] } }, result: [subject] },
  { name: 'patchSubject', call: () => patchSubject(9, { note: 'n' }), route: 'PATCH /subjects/9', path: '/subjects/9', body: { note: 'n' }, reply: { json: subject }, result: subject },
  { name: 'archiveSubject', call: () => archiveSubject(9), route: 'POST /subjects/9/archive', path: '/subjects/9/archive', body: undefined, reply: { json: subject }, result: subject },

  { name: 'listStudentPlans', call: () => listStudentPlans(2), route: 'GET /students/2/plans', path: '/students/2/plans', body: undefined, reply: { json: { plans: [plan] } }, result: [plan] },
  { name: 'createPlan', call: () => createPlan(2, range), route: 'POST /students/2/plans', path: '/students/2/plans', body: range, reply: { status: 201, json: plan }, result: plan },
  { name: 'getPlan', call: () => getPlan(5), route: 'GET /plans/5', path: '/plans/5', body: undefined, reply: { json: { ...plan, tasks: [task] } }, result: { ...plan, tasks: [task] } },
  { name: 'patchPlan', call: () => patchPlan(5, range), route: 'PATCH /plans/5', path: '/plans/5', body: range, reply: { json: plan }, result: plan },
  { name: 'deletePlan', call: () => deletePlan(5), route: 'DELETE /plans/5', path: '/plans/5', body: undefined, reply: { status: 204 }, result: undefined },
  { name: 'approvePlan', call: () => approvePlan(5), route: 'POST /plans/5/approve', path: '/plans/5/approve', body: undefined, reply: { json: plan }, result: plan },
  { name: 'approvePlan(replace)', call: () => approvePlan(5, true), route: 'POST /plans/5/approve', path: '/plans/5/approve', body: { replace_active: true }, reply: { json: plan }, result: plan },
  { name: 'cancelPlan', call: () => cancelPlan(5), route: 'POST /plans/5/cancel', path: '/plans/5/cancel', body: undefined, reply: { json: plan }, result: plan },
  { name: 'completePlan', call: () => completePlan(5), route: 'POST /plans/5/complete', path: '/plans/5/complete', body: undefined, reply: { json: completion }, result: completion },
  { name: 'generateNext (created)', call: () => generateNext(5), route: 'POST /plans/5/generate-next', path: '/plans/5/generate-next', body: undefined, reply: { status: 201, json: nextPlan }, result: nextPlan },
  { name: 'generateNext (already existed)', call: () => generateNext(5), route: 'POST /plans/5/generate-next', path: '/plans/5/generate-next', body: undefined, reply: { json: { ...nextPlan, already_existed: true } }, result: { ...nextPlan, already_existed: true } },
  { name: 'createTasks', call: () => createTasks(5, [{ subject_id: 10, title: 't', task_type: 'study', target_value: 3, unit: 'page', weight: 1 }]), route: 'POST /plans/5/tasks', path: '/plans/5/tasks', body: [{ subject_id: 10, title: 't', task_type: 'study', target_value: 3, unit: 'page', weight: 1 }], reply: { status: 201, json: { tasks: [task] } }, result: [task] },
  { name: 'patchTask', call: () => patchTask(100, { weight: 2 }), route: 'PATCH /tasks/100', path: '/tasks/100', body: { weight: 2 }, reply: { json: task }, result: task },
  { name: 'deleteTask', call: () => deleteTask(100), route: 'DELETE /tasks/100', path: '/tasks/100', body: undefined, reply: { status: 204 }, result: undefined },

  { name: 'getDashboard', call: () => getDashboard(), route: 'GET /dashboard', path: '/dashboard', body: undefined, reply: { json: dashboard }, result: dashboard },
  { name: 'getAnalysis', call: () => getAnalysis(5), route: 'GET /plans/5/analysis', path: '/plans/5/analysis', body: undefined, reply: { json: analysis }, result: analysis },
  { name: 'getPlanReports', call: () => getPlanReports(5), route: 'GET /plans/5/reports', path: '/plans/5/reports', body: undefined, reply: { json: { reports: [aReport()] } }, result: [aReport()] },
  { name: 'getSubjectHistory', call: () => getSubjectHistory(2, 9), route: 'GET /students/2/subjects/9/history', path: '/students/2/subjects/9/history', body: undefined, reply: { json: history }, result: history },
  { name: 'getStudentStats(week)', call: () => getStudentStats(3, 'week'), route: 'GET /students/3/stats', path: '/students/3/stats?scale=week', body: undefined, reply: { json: aStats() }, result: aStats() },
  { name: 'getStudentStats(day, date)', call: () => getStudentStats(3, 'day', '2026-10-07'), route: 'GET /students/3/stats', path: '/students/3/stats?scale=day&date=2026-10-07', body: undefined, reply: { json: aStats({ scale: 'day' }) }, result: aStats({ scale: 'day' }) },
  { name: 'regenerateNotes', call: () => regenerateNotes(5), route: 'POST /plans/5/analysis/regenerate-notes', path: '/plans/5/analysis/regenerate-notes', body: undefined, reply: { json: regenerated }, result: regenerated },
  { name: 'getCopyMessage', call: () => getCopyMessage(5), route: 'GET /plans/5/copy-message', path: '/plans/5/copy-message', body: undefined, reply: { json: copyMessage }, result: copyMessage },
];

describe('endpoints', () => {
  afterEach(() => vi.unstubAllGlobals());

  it.each(rows)('$name', async ({ call, route, path, body, reply, result }) => {
    const { calls } = mockApi({ [route]: reply });
    await expect(call()).resolves.toEqual(result);
    expect(calls).toEqual([
      { method: route.split(' ')[0], path, body, url: `/api/v1${path}` },
    ]);
  });
});

const studentRows: Array<{
  name: string;
  call: () => Promise<unknown>;
  route: string;
  method: string;
  url: string;
  body: unknown;
  reply: { status?: number; json?: unknown };
  result: unknown;
}> = [
  { name: 'verifyPin', call: () => verifyPin(ACCESS_TOKEN, '1234'), route: `POST /s/${ACCESS_TOKEN}/verify-pin`, method: 'POST', url: `/s/${ACCESS_TOKEN}/verify-pin`, body: { pin: '1234' }, reply: { status: 204 }, result: undefined },
  { name: 'studentLogout', call: () => studentLogout(), route: 'POST /s/logout', method: 'POST', url: '/s/logout', body: undefined, reply: { status: 204 }, result: undefined },
  { name: 'getStudentMe', call: () => getStudentMe(), route: 'GET /s/me', method: 'GET', url: '/api/v1/s/me', body: undefined, reply: { json: aStudentProfile() }, result: aStudentProfile() },
  { name: 'getMyPlan', call: () => getMyPlan(), route: 'GET /s/me/plan', method: 'GET', url: '/api/v1/s/me/plan', body: undefined, reply: { json: aStudentPlan() }, result: aStudentPlan() },
  { name: 'listMyReports', call: () => listMyReports(), route: 'GET /s/me/reports', method: 'GET', url: '/api/v1/s/me/reports', body: undefined, reply: { json: { reports: [aReport()] } }, result: [aReport()] },
  { name: 'listMyPlans', call: () => listMyPlans(), route: 'GET /s/me/plans', method: 'GET', url: '/api/v1/s/me/plans', body: undefined, reply: { json: { plans: [aStudentPlanItem()] } }, result: [aStudentPlanItem()] },
  { name: 'getMyPlanDetail', call: () => getMyPlanDetail(7), route: 'GET /s/me/plans/7', method: 'GET', url: '/api/v1/s/me/plans/7', body: undefined, reply: { json: aStudentPlanDetail() }, result: aStudentPlanDetail() },
  { name: 'putMyReport', call: () => putMyReport('2026-10-08', { note: 'خوب', entries: [{ task_id: 100, amount: 12.5, minutes: 30 }] }), route: 'PUT /s/me/reports/2026-10-08', method: 'PUT', url: '/api/v1/s/me/reports/2026-10-08', body: { note: 'خوب', entries: [{ task_id: 100, amount: 12.5, minutes: 30 }] }, reply: { json: aReport() }, result: aReport() },
  { name: 'getMyStats(week)', call: () => getMyStats('week'), route: 'GET /s/me/stats', method: 'GET', url: '/api/v1/s/me/stats?scale=week', body: undefined, reply: { json: aStats() }, result: aStats() },
  { name: 'getMyStats(month, date)', call: () => getMyStats('month', '2026-11-23'), route: 'GET /s/me/stats', method: 'GET', url: '/api/v1/s/me/stats?scale=month&date=2026-11-23', body: undefined, reply: { json: aStats({ scale: 'month' }) }, result: aStats({ scale: 'month' }) },
];

describe('student endpoints', () => {
  afterEach(() => vi.unstubAllGlobals());

  it.each(studentRows)('$name', async ({ call, route, method, url, body, reply, result }) => {
    const { calls } = mockApi({ [route]: reply });
    await expect(call()).resolves.toEqual(result);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.method).toBe(method);
    expect(calls[0]?.url).toBe(url);
    expect(calls[0]?.body).toEqual(body);
  });
});

describe('sqk', () => {
  it('builds the student query keys', () => {
    expect(sqk.me).toEqual(['student', 'me']);
    expect(sqk.plan).toEqual(['student', 'plan']);
    expect(sqk.reports).toEqual(['student', 'reports']);
    expect(sqk.plans).toEqual(['student', 'plans']);
    expect(sqk.planDetail(7)).toEqual(['student', 'plans', 7]);
    expect(sqk.stats('week')).toEqual(['student', 'stats', 'week', 'today']);
    expect(sqk.stats('day', '2026-10-07')).toEqual(['student', 'stats', 'day', '2026-10-07']);
  });
});

describe('qk', () => {
  it('builds the query keys', () => {
    expect(qk.me).toEqual(['me']);
    expect(qk.dashboard).toEqual(['dashboard']);
    expect(qk.students(true)).toEqual(['students', { archived: true }]);
    expect(qk.student(3)).toEqual(['student', 3]);
    expect(qk.subjects(3, false)).toEqual(['subjects', 3, { archived: false }]);
    expect(qk.studentPlans(3)).toEqual(['studentPlans', 3]);
    expect(qk.plan(5)).toEqual(['plan', 5]);
    expect(qk.analysis(5)).toEqual(['analysis', 5]);
    expect(qk.reports(5)).toEqual(['reports', 5]);
    expect(qk.history(2, 9)).toEqual(['history', 2, 9]);
    expect(qk.studentStats(3, 'week')).toEqual(['studentStats', 3, 'week', 'today']);
    expect(qk.studentStats(3, 'day', '2026-10-07')).toEqual(['studentStats', 3, 'day', '2026-10-07']);
  });
});

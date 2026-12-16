/**
 * Query keys. Invalidation rules (Tasks 7-10):
 * - a student or subject mutation invalidates ['students'], qk.student(id), ['subjects', id], qk.dashboard;
 * - a plan or task mutation invalidates qk.plan(id), qk.studentPlans(studentId), qk.student(studentId),
 *   ['students'], qk.dashboard, and on completion also qk.analysis(id).
 */
export const qk = {
  studentStats: (id: number, scale: 'day' | 'week' | 'month', date?: string) =>
    ['studentStats', id, scale, date ?? 'today'] as const,
  me: ['me'],
  dashboard: ['dashboard'],
  students: (archived: boolean) => ['students', { archived }],
  student: (id: number) => ['student', id],
  subjects: (studentId: number, archived: boolean) => [
    'subjects',
    studentId,
    { archived },
  ],
  studentPlans: (studentId: number) => ['studentPlans', studentId],
  plan: (id: number) => ['plan', id],
  analysis: (planId: number) => ['analysis', planId],
  reports: (planId: number) => ['reports', planId],
  history: (studentId: number, subjectId: number) => [
    'history',
    studentId,
    subjectId,
  ],
} as const;

import type { QueryClient } from '@tanstack/react-query';
import { qk } from '../../api/queryKeys';

/**
 * The Task 3 invalidation rule for a student mutation: the lists, this student, its subjects and the
 * dashboard. (`['students']` is a prefix of every `qk.students(archived)`.)
 */
export function invalidateStudent(
  queryClient: QueryClient,
  studentId?: number,
): Promise<unknown> {
  const keys: ReadonlyArray<readonly unknown[]> = [
    ['students'],
    qk.dashboard,
    ...(studentId === undefined
      ? []
      : [qk.student(studentId), ['subjects', studentId], ['studentStats', studentId]]),
  ];
  return Promise.all(keys.map((queryKey) => queryClient.invalidateQueries({ queryKey })));
}

/** Whether the PIN is locked right now (`Date.now()`, never a calendar-date parse). */
export function isPinLocked(pinLockedUntil: string | null): boolean {
  if (pinLockedUntil === null) return false;
  const until = Date.parse(pinLockedUntil);
  return Number.isFinite(until) && until > Date.now();
}

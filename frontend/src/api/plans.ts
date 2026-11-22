import { apiRequest } from './client';
import type {
  Completion,
  CopyMessage,
  ISODate,
  NextPlan,
  Plan,
  PlanDetail,
  Task,
  TaskInput,
} from './types';

type DateRange = { start_date: ISODate; end_date: ISODate };

export async function listStudentPlans(studentId: number): Promise<Plan[]> {
  const res = await apiRequest<{ plans: Plan[] }>(
    'GET',
    `/students/${studentId}/plans`,
  );
  return res.plans;
}

export function createPlan(studentId: number, range: DateRange): Promise<Plan> {
  return apiRequest<Plan>('POST', `/students/${studentId}/plans`, range);
}

export function getPlan(id: number): Promise<PlanDetail> {
  return apiRequest<PlanDetail>('GET', `/plans/${id}`);
}

export function patchPlan(id: number, range: DateRange): Promise<Plan> {
  return apiRequest<Plan>('PATCH', `/plans/${id}`, range);
}

export function deletePlan(id: number): Promise<void> {
  return apiRequest<void>('DELETE', `/plans/${id}`);
}

/** No body unless `replaceActive`: then the server completes the current active plan and activates this one. */
export function approvePlan(id: number, replaceActive = false): Promise<Plan> {
  return apiRequest<Plan>(
    'POST',
    `/plans/${id}/approve`,
    replaceActive ? { replace_active: true } : undefined,
  );
}

export function cancelPlan(id: number): Promise<Plan> {
  return apiRequest<Plan>('POST', `/plans/${id}/cancel`);
}

export function completePlan(id: number): Promise<Completion> {
  return apiRequest<Completion>('POST', `/plans/${id}/complete`);
}

export function generateNext(id: number): Promise<NextPlan> {
  return apiRequest<NextPlan>('POST', `/plans/${id}/generate-next`);
}

export function getCopyMessage(id: number): Promise<CopyMessage> {
  return apiRequest<CopyMessage>('GET', `/plans/${id}/copy-message`);
}

export async function createTasks(
  planId: number,
  items: TaskInput[],
): Promise<Task[]> {
  const res = await apiRequest<{ tasks: Task[] }>(
    'POST',
    `/plans/${planId}/tasks`,
    items,
  );
  return res.tasks;
}

export function patchTask(id: number, input: Partial<TaskInput>): Promise<Task> {
  return apiRequest<Task>('PATCH', `/tasks/${id}`, input);
}

export function deleteTask(id: number): Promise<void> {
  return apiRequest<void>('DELETE', `/tasks/${id}`);
}

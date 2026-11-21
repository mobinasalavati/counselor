import { apiRequest } from './client';
import type {
  PinResult,
  Student,
  StudentCreated,
  StudentDetail,
  StudentInput,
  StudentListItem,
  Subject,
  SubjectInput,
} from './types';

export async function listStudents(archived = false): Promise<StudentListItem[]> {
  const res = await apiRequest<{ students: StudentListItem[] }>(
    'GET',
    `/students?archived=${archived}`,
  );
  return res.students;
}

export function createStudent(input: StudentInput): Promise<StudentCreated> {
  return apiRequest<StudentCreated>('POST', '/students', input);
}

export function getStudent(id: number): Promise<StudentDetail> {
  return apiRequest<StudentDetail>('GET', `/students/${id}`);
}

export function patchStudent(
  id: number,
  input: Partial<StudentInput>,
): Promise<Student> {
  return apiRequest<Student>('PATCH', `/students/${id}`, input);
}

export function archiveStudent(id: number): Promise<Student> {
  return apiRequest<Student>('POST', `/students/${id}/archive`);
}

/** Without a pin the server generates one (and returns it once); with one it sets that PIN. */
export function setPin(id: number, pin?: string): Promise<PinResult> {
  return apiRequest<PinResult>(
    'POST',
    `/students/${id}/pin`,
    pin === undefined ? {} : { pin },
  );
}

export function regenerateToken(id: number): Promise<{ access_token: string }> {
  return apiRequest<{ access_token: string }>(
    'POST',
    `/students/${id}/regenerate-token`,
  );
}

export async function listSubjects(
  studentId: number,
  archived = false,
): Promise<Subject[]> {
  const res = await apiRequest<{ subjects: Subject[] }>(
    'GET',
    `/students/${studentId}/subjects?archived=${archived}`,
  );
  return res.subjects;
}

export async function createSubjects(
  studentId: number,
  items: SubjectInput[],
): Promise<Subject[]> {
  const res = await apiRequest<{ subjects: Subject[] }>(
    'POST',
    `/students/${studentId}/subjects`,
    items,
  );
  return res.subjects;
}

export function patchSubject(
  id: number,
  input: Partial<SubjectInput>,
): Promise<Subject> {
  return apiRequest<Subject>('PATCH', `/subjects/${id}`, input);
}

export function archiveSubject(id: number): Promise<Subject> {
  return apiRequest<Subject>('POST', `/subjects/${id}/archive`);
}

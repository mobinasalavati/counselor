import { apiRequest } from './client';
import type { Counselor } from './types';

export function login(email: string, password: string): Promise<Counselor> {
  return apiRequest<Counselor>('POST', '/auth/login', { email, password });
}

export function logout(): Promise<void> {
  return apiRequest<void>('POST', '/auth/logout');
}

export function me(): Promise<Counselor> {
  return apiRequest<Counselor>('GET', '/auth/me');
}

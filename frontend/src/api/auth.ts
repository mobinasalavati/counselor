import { apiRequest } from './client';
import type { Counselor } from './types';

/** The login reply is the bare profile: only `GET /auth/me` carries `ai_enabled`. */
export function login(email: string, password: string): Promise<Omit<Counselor, 'ai_enabled'>> {
  return apiRequest<Omit<Counselor, 'ai_enabled'>>('POST', '/auth/login', { email, password });
}

export function logout(): Promise<void> {
  return apiRequest<void>('POST', '/auth/logout');
}

export function me(): Promise<Counselor> {
  return apiRequest<Counselor>('GET', '/auth/me');
}

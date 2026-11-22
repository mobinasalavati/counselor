import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { describe, expect, it } from 'vitest';
import { RootSwitch } from './RootSwitch';
import { apiError, mockApi } from './test/mockApi';

describe('RootSwitch', () => {
  it('renders the student app for an access link without asking for the counselor session', async () => {
    const api = mockApi({ 'GET /s/me': apiError(401, 'unauthenticated') });
    render(
      <MemoryRouter initialEntries={[`/s/${'A'.repeat(43)}`]}>
        <RootSwitch />
      </MemoryRouter>,
    );
    expect(
      await screen.findByRole('heading', { name: 'ورود به برنامهٔ مطالعه' }),
    ).toBeInTheDocument();
    expect(api.calls.some((c) => c.path === '/auth/me')).toBe(false);
  });

  it('renders the counselor app for any other path', async () => {
    mockApi({ 'GET /auth/me': apiError(401, 'unauthenticated') });
    render(
      <MemoryRouter initialEntries={['/plans/1']}>
        <RootSwitch />
      </MemoryRouter>,
    );
    // The first load of the counselor chunk compiles the whole counselor tree: allow it time.
    expect(
      await screen.findByRole('heading', { level: 1, name: 'ورود' }, { timeout: 10_000 }),
    ).toBeInTheDocument();
  }, 15_000);
});
